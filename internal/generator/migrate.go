package generator

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

const DefaultMigrationPreviewFile = "migration-preview.md"

type MigrateOptions struct {
	Dir        string
	TargetArch string
	OutFile    string
	Apply      bool
}

type MigratedFile struct {
	From string
	To   string
}

type MigrateResult struct {
	FromArch    []string
	ToArch      []string
	PreviewFile string
	Applied     bool
	Migrated    []MigratedFile
	Added       []string
	Removed     []string
	Regenerated []string
	Preserved   []string
	Warnings    []string
}

type moduleMigrationPair struct {
	oldMod    config.ModuleSpec
	targetMod string
	oldL      arch.ModuleLayout
	newL      arch.ModuleLayout
}

type fileMapping struct {
	srcRel    string
	dstRel    string
	oldImport string
	dstImport string
	dstPkg    string
	modName   string
	layer     string // domain, port, event, app, infra, http, cmd, domaintest, apptest, entrypoint, common, bootstrap, custom
}

func MigrateProject(opts MigrateOptions) (*MigrateResult, error) {
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, err
	}
	origCfg, err := config.Load(absDir)
	if err != nil {
		return nil, err
	}
	oldSpec, err := arch.Parse(strings.Join(origCfg.Arch, ","))
	if err != nil {
		return nil, err
	}
	newSpec, err := arch.Parse(opts.TargetArch)
	if err != nil {
		return nil, err
	}
	if sameArchList(oldSpec.Raw, newSpec.Raw) {
		return nil, fmt.Errorf("project already uses architecture %q", strings.Join(oldSpec.Raw, ","))
	}

	outRel := strings.TrimSpace(opts.OutFile)
	if outRel == "" {
		outRel = DefaultMigrationPreviewFile
	}
	outRel = filepath.ToSlash(filepath.Clean(outRel))

	w, err := NewWriter(absDir, true)
	if err != nil {
		return nil, err
	}
	if _, err := w.resolveSafe(outRel); err != nil {
		return nil, err
	}

	// 1. Discover any manual edits/additions in memory (without mutating .vitru.json during preview).
	syncedCfg, _ := syncConfigInMemory(absDir, origCfg, oldSpec)

	// Build module mappings (old module name -> target module name).
	pairs := buildModuleMigrationPairs(syncedCfg, oldSpec, newSpec)

	// Build staging-safe config (filtering attributes to what constructors & Vitru CRUD templates accept).
	stageCfg := buildStagingConfig(absDir, origCfg, syncedCfg, oldSpec)

	beforeFiles, err := collectFiles(absDir, outRel)
	if err != nil {
		return nil, err
	}
	beforeSet := toSet(beforeFiles)

	// 2. Stage clean old baseline (to detect which existing files are untouched boilerplate vs user code)
	//    and clean target skeleton in isolated temp directories.
	oldBaselineDir, err := os.MkdirTemp("", "vitru-migrate-base-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(oldBaselineDir)

	if err := stageProject(absDir, oldBaselineDir, origCfg, stageCfg, oldSpec, oldSpec, nil); err != nil {
		return nil, err
	}

	stageDir, err := os.MkdirTemp("", "vitru-migrate-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stageDir)

	if err := stageProject(absDir, stageDir, origCfg, stageCfg, oldSpec, newSpec, pairs); err != nil {
		return nil, err
	}

	// 3. Classify every existing file in srcDir and build symbol-aware AST rewrite plan.
	managedRoots := oldManagedPaths(syncedCfg, oldSpec, newSpec)
	isManaged := func(rel string) bool {
		return matchesAnyManaged(rel, managedRoots)
	}

	preserveMain := oldSpec.Topology != arch.TopologyMicroservices &&
		newSpec.Topology != arch.TopologyMicroservices &&
		beforeSet["main.go"]

	plan := buildMigrationASTPlan(absDir, syncedCfg.Project, oldSpec, newSpec, pairs, beforeFiles)

	// Map every managed file in srcDir and determine whether it's customized/user-created.
	mappingsBySrc := map[string]fileMapping{}
	customizedSrc := map[string]bool{}
	untouchedSrc := map[string]bool{}

	for _, rel := range beforeFiles {
		if !isManaged(rel) || rel == config.FileName || rel == "go.mod" || (preserveMain && rel == "main.go") {
			continue
		}
		if filepath.Base(rel) == ".gitkeep" {
			untouchedSrc[rel] = true
			continue
		}
		// Generated Swagger docs are always regenerated cleanly from synced config.
		if strings.HasPrefix(rel, "docs/") || strings.Contains(rel, "/docs/") {
			untouchedSrc[rel] = true
			continue
		}

		srcBytes, err := os.ReadFile(filepath.Join(absDir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}

		fm, ok := mapManagedFile(rel, srcBytes, syncedCfg.Project, oldSpec, newSpec, pairs)
		if ok {
			mappingsBySrc[rel] = fm
		}

		if isUntouchedBoilerplate(absDir, oldBaselineDir, rel, srcBytes, syncedCfg) {
			untouchedSrc[rel] = true
		} else {
			customizedSrc[rel] = true
		}
	}

	// Apply sibling preservation dependencies so preserved customized files stay compile-compatible.
	expandSiblingPreservation(absDir, oldSpec, newSpec, pairs, mappingsBySrc, customizedSrc, untouchedSrc)

	// 4. Overlay all customized/user-created files onto stageDir (AST-rewritten to target arch!).
	var warnings []string
	var migrated []MigratedFile
	migratedDstSet := map[string]bool{}
	migratedSrcSet := map[string]bool{}
	customBootstrapPreserved := false

	// Check if carried-over user files still require common/mediator or common/eventbus.
	needOldMediator := false
	needOldEventBus := false
	oldCommonImport := path.Join(syncedCfg.Project, filepath.ToSlash(oldSpec.CommonRel()))
	newCommonImport := path.Join(syncedCfg.Project, filepath.ToSlash(newSpec.CommonRel()))

	customRelList := sortedKeys(customizedSrc)
	for _, srcRel := range customRelList {
		fm, ok := mappingsBySrc[srcRel]
		if !ok {
			// Managed path with no mapped target (e.g., customized non-layer file): keep in place rather than dropping!
			fm = fileMapping{srcRel: srcRel, dstRel: srcRel}
		}
		srcBytes, err := os.ReadFile(filepath.Join(absDir, filepath.FromSlash(srcRel)))
		if err != nil {
			return nil, err
		}

		outBytes := srcBytes
		if strings.HasSuffix(srcRel, ".go") {
			rewritten, _, rerr := plan.rewriteGoFileAST(srcBytes, fm.oldImport, fm.dstImport, fm.dstPkg)
			if rerr != nil {
				warnings = append(warnings, fmt.Sprintf("copied %s verbatim (Go parse warning: %v)", srcRel, rerr))
			} else {
				outBytes = rewritten
			}
			if bytes.Contains(outBytes, []byte(newCommonImport+"/mediator")) || bytes.Contains(srcBytes, []byte(oldCommonImport+"/mediator")) {
				needOldMediator = true
			}
			if bytes.Contains(outBytes, []byte(newCommonImport+"/eventbus")) || bytes.Contains(srcBytes, []byte(oldCommonImport+"/eventbus")) {
				needOldEventBus = true
			}
		}

		dstPath := filepath.Join(stageDir, filepath.FromSlash(fm.dstRel))
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dstPath, outBytes, 0o644); err != nil {
			return nil, err
		}
		// Remove stale .gitkeep in target dir if present.
		_ = os.Remove(filepath.Join(filepath.Dir(dstPath), ".gitkeep"))

		migrated = append(migrated, MigratedFile{From: srcRel, To: fm.dstRel})
		migratedDstSet[fm.dstRel] = true
		migratedSrcSet[srcRel] = true
		if fm.layer == "bootstrap" {
			customBootstrapPreserved = true
		}
	}

	// If preserved user files still reference common/mediator or common/eventbus when leaving CQRS/EDA, carry them over.
	if needOldMediator {
		carryCommonSubpkg(absDir, stageDir, oldSpec.CommonRel(), newSpec.CommonRel(), "mediator", plan)
	}
	if needOldEventBus {
		carryCommonSubpkg(absDir, stageDir, oldSpec.CommonRel(), newSpec.CommonRel(), "eventbus", plan)
	}

	// Remove incompatible auto-generated domain tests for custom manual domains that lack Vitru constructors.
	pruneIncompatibleGeneratedDomainTests(stageDir, pairs, mappingsBySrc, customizedSrc)

	// Re-sync final target config in stageDir (preserving full synced Attributes including custom Go types)
	// and regenerate app/bootstrap.go (unless user customized it) + Swagger artifacts.
	if err := finalizeStageDir(stageDir, syncedCfg, newSpec, pairs, customBootstrapPreserved); err != nil {
		return nil, err
	}

	// Rewrite imports in preserved non-managed Go files (e.g., main.go, internal/database/db.go).
	inPlaceRewrites := map[string][]byte{}
	for _, rel := range beforeFiles {
		if (isManaged(rel) && !(preserveMain && rel == "main.go")) || !strings.HasSuffix(rel, ".go") {
			continue
		}
		srcBytes, err := os.ReadFile(filepath.Join(absDir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		curImp := path.Join(syncedCfg.Project, filepath.ToSlash(filepath.Dir(rel)))
		if filepath.Dir(rel) == "." {
			curImp = syncedCfg.Project
		}
		rewritten, changed, rerr := plan.rewriteGoFileAST(srcBytes, curImp, curImp, "")
		if rerr != nil {
			warnings = append(warnings, fmt.Sprintf("preserved %s verbatim (Go parse warning: %v)", rel, rerr))
			continue
		}
		if changed {
			inPlaceRewrites[rel] = rewritten
			migrated = append(migrated, MigratedFile{From: rel, To: rel})
			migratedDstSet[rel] = true
			migratedSrcSet[rel] = true
		}
	}

	sort.Slice(migrated, func(i, j int) bool {
		if migrated[i].From != migrated[j].From {
			return migrated[i].From < migrated[j].From
		}
		return migrated[i].To < migrated[j].To
	})

	stagedFiles, err := collectFiles(stageDir, outRel)
	if err != nil {
		return nil, err
	}
	stagedSet := toSet(stagedFiles)

	var preserved []string
	afterSet := map[string]bool{}

	for _, f := range beforeFiles {
		if !isManaged(f) {
			afterSet[f] = true
			if !migratedSrcSet[f] {
				preserved = append(preserved, f)
			}
		}
	}
	for _, f := range stagedFiles {
		afterSet[f] = true
	}
	if beforeSet["go.mod"] && !slices.Contains(preserved, "go.mod") {
		preserved = append(preserved, "go.mod")
	}
	if preserveMain && !migratedSrcSet["main.go"] && !slices.Contains(preserved, "main.go") {
		preserved = append(preserved, "main.go")
	}
	sort.Strings(preserved)

	afterFiles := sortedKeys(afterSet)

	var added, removed, regenerated, obsoleteOnDisk []string
	for _, f := range afterFiles {
		if migratedDstSet[f] {
			continue
		}
		if !beforeSet[f] {
			added = append(added, f)
		} else if stagedSet[f] && f != "go.mod" && !(preserveMain && f == "main.go") {
			regenerated = append(regenerated, f)
		}
	}
	for _, f := range beforeFiles {
		if !afterSet[f] {
			obsoleteOnDisk = append(obsoleteOnDisk, f)
			if !migratedSrcSet[f] {
				removed = append(removed, f)
			}
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	sort.Strings(regenerated)

	res := &MigrateResult{
		FromArch:    oldSpec.Raw,
		ToArch:      newSpec.Raw,
		PreviewFile: outRel,
		Applied:     opts.Apply,
		Migrated:    migrated,
		Added:       added,
		Removed:     removed,
		Regenerated: regenerated,
		Preserved:   preserved,
		Warnings:    warnings,
	}

	md := renderMigrationMarkdown(syncedCfg.Project, res, beforeFiles, afterFiles)

	if opts.Apply {
		// 1. Remove obsolete old files (both replaced boilerplate and old paths of moved files).
		for _, rel := range obsoleteOnDisk {
			full, err := w.resolveSafe(rel)
			if err != nil {
				return nil, err
			}
			if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
				return nil, fmt.Errorf("remove %s: %w", rel, err)
			}
		}
		pruneEmptyDirs(absDir, managedRoots)

		// 2. Copy all final target files from stageDir (preserving existing go.mod & main.go).
		for _, rel := range stagedFiles {
			if rel == "go.mod" && beforeSet["go.mod"] {
				continue
			}
			if preserveMain && rel == "main.go" {
				continue
			}
			srcPath := filepath.Join(stageDir, filepath.FromSlash(rel))
			data, err := os.ReadFile(srcPath)
			if err != nil {
				return nil, err
			}
			dstPath, err := w.resolveSafe(rel)
			if err != nil {
				return nil, err
			}
			if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(dstPath, data, 0o644); err != nil {
				return nil, err
			}
		}

		// 3. Apply AST import rewrites on preserved non-managed Go files (e.g. main.go, internal/database/db.go).
		for rel, data := range inPlaceRewrites {
			dstPath, err := w.resolveSafe(rel)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(dstPath, data, 0o644); err != nil {
				return nil, err
			}
		}
	}

	if err := w.WriteGenerated(outRel, md); err != nil {
		return nil, err
	}

	return res, nil
}

func buildModuleMigrationPairs(cfg *config.ProjectConfig, oldSpec, newSpec arch.Spec) []moduleMigrationPair {
	pairs := make([]moduleMigrationPair, 0, len(cfg.Modules))
	usedNames := map[string]int{}
	for _, m := range cfg.Modules {
		targetMod := resolveTargetModuleName(m, len(cfg.Modules), newSpec)
		if count := usedNames[targetMod]; count > 0 {
			targetMod = fmt.Sprintf("%s%d", targetMod, count+1)
		}
		usedNames[targetMod]++
		pairs = append(pairs, moduleMigrationPair{
			oldMod:    m,
			targetMod: targetMod,
			oldL:      oldSpec.Layout(cfg.Project, m.Name),
			newL:      newSpec.Layout(cfg.Project, targetMod),
		})
	}
	return pairs
}

func buildStagingConfig(absDir string, origCfg, syncedCfg *config.ProjectConfig, oldSpec arch.Spec) *config.ProjectConfig {
	out := *syncedCfg
	out.Modules = make([]config.ModuleSpec, len(syncedCfg.Modules))
	for i, m := range syncedCfg.Modules {
		mc := m
		l := oldSpec.Layout(syncedCfg.Project, m.Name)
		origMod := origCfg.FindModule(m.Name)
		mc.Domains = make([]config.DomainSpec, len(m.Domains))
		for j, d := range m.Domains {
			dc := d
			// Keep only Vitru-supported primitive types for template staging;
			// if the user's actual <Domain>.go constructors still match origCfg's attributes,
			// prefer those so untouched generated CRUD templates match the user's New<Domain> signature.
			domPath := filepath.Join(absDir, l.DomainRel, d.Name+".go")
			if _, err := os.Stat(domPath); err == nil {
				if parsed, ctorsMatch, perr := parseDomainFileAST(domPath, d.Name); perr == nil && ctorsMatch {
					dc.Attributes = parsed
				} else if origMod != nil {
					if origDom := origMod.FindDomain(d.Name); origDom != nil {
						dc.Attributes = filterSupportedAttrs(origDom.Attributes)
					} else {
						dc.Attributes = filterSupportedAttrs(d.Attributes)
					}
				} else {
					dc.Attributes = filterSupportedAttrs(d.Attributes)
				}
			} else {
				dc.Attributes = filterSupportedAttrs(d.Attributes)
			}
			mc.Domains[j] = dc
		}
		out.Modules[i] = mc
	}
	return &out
}

func filterSupportedAttrs(attrs []config.Attribute) []config.Attribute {
	var out []config.Attribute
	for _, a := range attrs {
		if norm, ok := allowedTypes[strings.ToLower(a.Type)]; ok {
			out = append(out, config.Attribute{Name: a.Name, Type: norm})
		}
	}
	return out
}

func stageProject(srcDir, stageDir string, origCfg, cfg *config.ProjectConfig, oldSpec, targetSpec arch.Spec, pairs []moduleMigrationPair) error {
	if _, err := InitProject(InitOptions{
		Dir:     stageDir,
		Arch:    strings.Join(targetSpec.Raw, ","),
		HTTP:    cfg.HTTPFramework(),
		Project: cfg.Project,
		Swagger: cfg.Swagger,
	}); err != nil {
		return err
	}

	if rawGoMod, err := os.ReadFile(filepath.Join(srcDir, "go.mod")); err == nil {
		_ = os.WriteFile(filepath.Join(stageDir, "go.mod"), rawGoMod, 0o644)
	}

	targetNameFor := func(idx int, m config.ModuleSpec) string {
		if pairs != nil && idx < len(pairs) {
			return pairs[idx].targetMod
		}
		return m.Name
	}

	for idx, m := range cfg.Modules {
		targetMod := targetNameFor(idx, m)
		modFlag := targetMod
		if targetSpec.Topology == arch.TopologyFlat && targetMod == "app" {
			modFlag = ""
		}

		if len(m.Domains) == 0 && len(m.Repos) == 0 && len(m.Presentations) == 0 {
			if _, err := InitModule(ModuleOptions{Dir: stageDir, Module: targetMod}); err != nil {
				return err
			}
			continue
		}

		createdAny := false
		for _, d := range m.Domains {
			// Skip generating Vitru domain boilerplate for manually created extra domains
			// (not originally tracked in .vitru.json and lacking Vitru's <Domain>Errors.go)
			// so their actual user files move cleanly via AST rewrite without colliding
			// on package-level EmptyData()/NotFound() helpers in <Domain>Errors.go.
			if origMod := origCfg.FindModule(m.Name); origMod == nil || origMod.FindDomain(d.Name) == nil {
				oldL := oldSpec.Layout(cfg.Project, m.Name)
				if _, err := os.Stat(filepath.Join(srcDir, oldL.DomainRel, d.Name+"Errors.go")); os.IsNotExist(err) {
					continue
				}
			}
			if _, err := CreateDomain(DomainOptions{
				Dir:       stageDir,
				Module:    modFlag,
				Name:      d.Name,
				Attribute: formatAttributes(d.Attributes),
			}); err != nil {
				return err
			}
			createdAny = true
		}
		if !createdAny && len(m.Repos) == 0 && len(m.Presentations) == 0 {
			if _, err := InitModule(ModuleOptions{Dir: stageDir, Module: targetMod}); err != nil {
				return err
			}
			continue
		}
		for _, r := range m.Repos {
			if _, err := CreateRepo(RepoOptions{
				Dir:    stageDir,
				Module: modFlag,
				Name:   r.Name,
				Domain: r.Domain,
				Init:   r.Init,
			}); err != nil {
				return err
			}
		}
		if len(m.Presentations) > 0 {
			if _, err := CreatePresentation(PresentationOptions{
				Dir:    stageDir,
				Module: modFlag,
				Kinds:  strings.Join(m.Presentations, ","),
			}); err != nil {
				return err
			}
		}
	}

	_ = oldSpec
	return nil
}

func buildMigrationASTPlan(absDir, project string, oldSpec, newSpec arch.Spec, pairs []moduleMigrationPair, beforeFiles []string) *astRewritePlan {
	plan := newASTRewritePlan()

	// 1. Common subpackages (e.g. common/domain -> pkg/common/domain).
	oldCommonRel := filepath.ToSlash(oldSpec.CommonRel())
	newCommonRel := filepath.ToSlash(newSpec.CommonRel())
	oldCommonImp := path.Join(project, oldCommonRel)
	newCommonImp := path.Join(project, newCommonRel)
	for _, sub := range []string{"domain", "presentation", "mediator", "eventbus"} {
		plan.DirMap[oldCommonImp+"/"+sub] = pkgTarget{Import: newCommonImp + "/" + sub, Pkg: sub}
	}
	// Also map any custom subpackage under common/.
	for _, rel := range beforeFiles {
		if strings.HasSuffix(rel, ".go") && strings.HasPrefix(rel, oldCommonRel+"/") {
			subDir := filepath.ToSlash(filepath.Dir(strings.TrimPrefix(rel, oldCommonRel+"/")))
			if subDir != "." && subDir != "" {
				oldImp := oldCommonImp + "/" + subDir
				newImp := newCommonImp + "/" + subDir
				if _, exists := plan.DirMap[oldImp]; !exists {
					plan.DirMap[oldImp] = pkgTarget{Import: newImp, Pkg: path.Base(subDir)}
				}
			}
		}
	}

	// 2. Module layer directories + symbol-level registration from all existing Go files.
	for _, pair := range pairs {
		o, n := pair.oldL, pair.newL
		plan.DirMap[o.DomainImport] = pkgTarget{Import: n.DomainImport, Pkg: n.DomainPkg}
		plan.DirMap[o.EventImport] = pkgTarget{Import: n.EventImport, Pkg: n.EventPkg}
		plan.DirMap[o.InfraImport] = pkgTarget{Import: n.InfraImport, Pkg: n.InfraPkg}
		plan.DirMap[o.AppImport] = pkgTarget{Import: n.AppImport, Pkg: n.AppPkg}
		plan.DirMap[o.HttpImport] = pkgTarget{Import: n.HttpImport, Pkg: n.HttpPkg}
		if o.CmdImport != o.HttpImport {
			plan.DirMap[o.CmdImport] = pkgTarget{Import: n.CmdImport, Pkg: n.CmdPkg}
		} else {
			plan.CmdFallback[o.HttpImport] = pkgTarget{Import: n.CmdImport, Pkg: n.CmdPkg}
		}
		if o.PortImport != o.DomainImport && o.PortImport != o.AppImport {
			plan.DirMap[o.PortImport] = pkgTarget{Import: n.PortImport, Pkg: n.PortPkg}
		}

		plan.OldPkgName[o.DomainImport] = o.DomainPkg
		plan.OldPkgName[o.EventImport] = o.EventPkg
		plan.OldPkgName[o.PortImport] = o.PortPkg
		plan.OldPkgName[o.AppImport] = o.AppPkg
		plan.OldPkgName[o.InfraImport] = o.InfraPkg
		plan.OldPkgName[o.HttpImport] = o.HttpPkg
		plan.OldPkgName[o.CmdImport] = o.CmdPkg
	}

	// Scan every existing .go file to register exact per-symbol destinations (handles split packages!).
	for _, rel := range beforeFiles {
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		srcBytes, err := os.ReadFile(filepath.Join(absDir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		fm, ok := mapManagedFile(rel, srcBytes, project, oldSpec, newSpec, pairs)
		if !ok || fm.oldImport == "" || fm.dstImport == "" {
			continue
		}
		dstPkg := fm.dstPkg
		if dstPkg == "" {
			dstPkg = parseGoPackageName(srcBytes)
		}
		if dstPkg == "" {
			dstPkg = path.Base(fm.dstImport)
		}
		if _, exists := plan.DirMap[fm.oldImport]; !exists {
			plan.DirMap[fm.oldImport] = pkgTarget{Import: fm.dstImport, Pkg: dstPkg}
		}
		plan.registerFileSymbols(fm.oldImport, srcBytes, pkgTarget{Import: fm.dstImport, Pkg: dstPkg})
	}

	return plan
}

func mapManagedFile(rel string, srcBytes []byte, project string, oldSpec, newSpec arch.Spec, pairs []moduleMigrationPair) (fileMapping, bool) {
	rel = filepath.ToSlash(rel)
	oldCommonRel := filepath.ToSlash(oldSpec.CommonRel())
	newCommonRel := filepath.ToSlash(newSpec.CommonRel())

	if strings.HasPrefix(rel, oldCommonRel+"/") {
		sub := strings.TrimPrefix(rel, oldCommonRel+"/")
		dstRel := path.Join(newCommonRel, sub)
		return fileMapping{
			srcRel:    rel,
			dstRel:    dstRel,
			oldImport: path.Join(project, path.Dir(rel)),
			dstImport: path.Join(project, path.Dir(dstRel)),
			dstPkg:    "", // keep original package name inside common/
			layer:     "common",
		}, true
	}

	if rel == "app/bootstrap.go" {
		dstRel := "app/bootstrap.go"
		if newSpec.Topology == arch.TopologyMicroservices {
			dstRel = "app/bootstrap.go"
		}
		return fileMapping{
			srcRel:    rel,
			dstRel:    dstRel,
			oldImport: path.Join(project, "app"),
			dstImport: path.Join(project, "app"),
			dstPkg:    "app",
			layer:     "bootstrap",
		}, true
	}

	for _, pair := range pairs {
		o, n := pair.oldL, pair.newL
		modName := pair.oldMod.Name

		matchPrefix := func(prefix string) (string, bool) {
			p := filepath.ToSlash(prefix)
			if strings.HasPrefix(rel, p+"/") {
				return strings.TrimPrefix(rel, p+"/"), true
			}
			return "", false
		}

		mk := func(dstDir, sub, dstPkg, layer string) fileMapping {
			dstRel := path.Join(filepath.ToSlash(dstDir), sub)
			// Nested subpackages (e.g. application/CreateProduct/...) keep their own subpackage name.
			if strings.Contains(sub, "/") {
				dstPkg = ""
			}
			return fileMapping{
				srcRel:    rel,
				dstRel:    dstRel,
				oldImport: path.Join(project, path.Dir(rel)),
				dstImport: path.Join(project, path.Dir(dstRel)),
				dstPkg:    dstPkg,
				modName:   modName,
				layer:     layer,
			}
		}

		if sub, ok := matchPrefix(o.DomainTestRel); ok {
			return mk(n.DomainTestRel, sub, filepath.Base(n.DomainTestRel), "domaintest"), true
		}
		if sub, ok := matchPrefix(o.AppTestRel); ok {
			return mk(n.AppTestRel, sub, filepath.Base(n.AppTestRel), "apptest"), true
		}
		if sub, ok := matchPrefix(o.DomainRel); ok {
			if o.DomainRel == o.PortRel && isRepoInterfaceGoFile(srcBytes) {
				return mk(n.PortRel, sub, n.PortPkg, "port"), true
			}
			return mk(n.DomainRel, sub, n.DomainPkg, "domain"), true
		}
		if sub, ok := matchPrefix(o.PortRel); ok {
			if o.PortRel == o.AppRel {
				if !strings.Contains(sub, "/") && isRepoInterfaceGoFile(srcBytes) {
					return mk(n.PortRel, sub, n.PortPkg, "port"), true
				}
				return mk(n.AppRel, sub, n.AppPkg, "app"), true
			}
			return mk(n.PortRel, sub, n.PortPkg, "port"), true
		}
		if sub, ok := matchPrefix(o.EventRel); ok {
			return mk(n.EventRel, sub, n.EventPkg, "event"), true
		}
		if sub, ok := matchPrefix(o.AppRel); ok {
			return mk(n.AppRel, sub, n.AppPkg, "app"), true
		}
		if sub, ok := matchPrefix(o.InfraRel); ok {
			return mk(n.InfraRel, sub, n.InfraPkg, "infra"), true
		}
		if sub, ok := matchPrefix(o.HttpRel); ok {
			if o.HttpRel == o.CmdRel && isCmdPresentationGoFile(rel, srcBytes) {
				return mk(n.CmdRel, sub, n.CmdPkg, "cmd"), true
			}
			return mk(n.HttpRel, sub, n.HttpPkg, "http"), true
		}
		if sub, ok := matchPrefix(o.CmdRel); ok {
			return mk(n.CmdRel, sub, n.CmdPkg, "cmd"), true
		}

		// CLI / Service entrypoints.
		if oldSpec.Topology == arch.TopologyMicroservices {
			if sub, ok := matchPrefix(filepath.Join(o.ServiceCmdRel, "cli")); ok {
				if newSpec.Topology == arch.TopologyMicroservices {
					return mk(filepath.Join(n.ServiceCmdRel, "cli"), sub, "main", "entrypoint"), true
				}
				return mk(filepath.Join("cmd", pair.targetMod), sub, "main", "entrypoint"), true
			}
			if sub, ok := matchPrefix(filepath.Join(o.ServiceCmdRel, "http")); ok {
				if newSpec.Topology == arch.TopologyMicroservices {
					return mk(filepath.Join(n.ServiceCmdRel, "http"), sub, "main", "entrypoint"), true
				}
				return mk(filepath.Join("cmd", pair.targetMod+"-http"), sub, "main", "entrypoint"), true
			}
		} else if sub, ok := matchPrefix(filepath.Join("cmd", modName)); ok {
			if newSpec.Topology == arch.TopologyMicroservices {
				return mk(filepath.Join(n.ServiceCmdRel, "cli"), sub, "main", "entrypoint"), true
			}
			return mk(filepath.Join("cmd", pair.targetMod), sub, "main", "entrypoint"), true
		}

		// Any custom subdirectory inside a dedicated module directory (e.g. modules/product/dto/...).
		if !(oldSpec.Topology == arch.TopologyFlat && modName == "app") {
			if sub, ok := matchPrefix(o.BaseRel); ok {
				return mk(n.BaseRel, sub, "", "custom"), true
			}
		}
	}

	return fileMapping{}, false
}

func isUntouchedBoilerplate(absDir, oldBaselineDir, rel string, srcBytes []byte, cfg *config.ProjectConfig) bool {
	// Managed files explicitly stamped by Vitru ("// Code generated by vitru; DO NOT EDIT."),
	// such as app/bootstrap.go, plugins/<m>/Plugin.go, and docs/docs.go, are always regenerated cleanly.
	if bytes.HasPrefix(bytes.TrimSpace(srcBytes), []byte("// Code generated by vitru; DO NOT EDIT.")) {
		return true
	}
	// Stale generated cmd/<mod>/main.go for a module that no longer has a cmd presentation.
	if strings.HasPrefix(rel, "cmd/") && strings.HasSuffix(rel, "/main.go") && isGeneratedCmdMain(srcBytes) {
		parts := strings.Split(rel, "/")
		if len(parts) == 3 {
			if m := cfg.FindModule(parts[1]); m == nil || !containsStr(m.Presentations, "cmd") {
				return true
			}
		}
	}
	basePath := filepath.Join(oldBaselineDir, filepath.FromSlash(rel))
	if baseBytes, err := os.ReadFile(basePath); err == nil && bytes.Equal(srcBytes, baseBytes) {
		return true
	}
	// Also treat files matching recorded CRUD checksums in .vitru.json as untouched.
	for _, m := range cfg.Modules {
		if wantSum, ok := m.CRUDChecksums[rel]; ok {
			if actualSum, err := fileSHA256(filepath.Join(absDir, filepath.FromSlash(rel))); err == nil && actualSum == wantSum {
				return true
			}
		}
	}
	return false
}

func isGeneratedCmdMain(src []byte) bool {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	if err != nil || file.Name == nil || file.Name.Name != "main" {
		return false
	}
	// Vitru's generated cmd/<mod>/main.go has only `func main()` calling `cmdpres.Run<Domain>CLI(...)`.
	if len(file.Decls) > 2 { // import + func main
		return false
	}
	callsRunCLI := false
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "cmdpres" && strings.HasPrefix(sel.Sel.Name, "Run") && strings.HasSuffix(sel.Sel.Name, "CLI") {
				callsRunCLI = true
				return false
			}
		}
		return true
	})
	return callsRunCLI
}

func expandSiblingPreservation(
	absDir string,
	oldSpec, newSpec arch.Spec,
	pairs []moduleMigrationPair,
	mappingsBySrc map[string]fileMapping,
	customizedSrc, untouchedSrc map[string]bool,
) {
	markPreserve := func(rel string) {
		rel = filepath.ToSlash(rel)
		if _, exists := mappingsBySrc[rel]; exists {
			customizedSrc[rel] = true
			delete(untouchedSrc, rel)
		}
	}

	for _, pair := range pairs {
		o := pair.oldL
		hasCustomInLayer := func(layer string) bool {
			for srcRel := range customizedSrc {
				if fm, ok := mappingsBySrc[srcRel]; ok && fm.modName == pair.oldMod.Name && fm.layer == layer {
					return true
				}
			}
			return false
		}

		// If domain was customized, preserve its domain tests so target DDD tests expecting DomainEvents() don't fail.
		// Also preserve domain events if leaving a DDD/event-driven arch because customized domain code may still Raise() them.
		if hasCustomInLayer("domain") {
			for srcRel, fm := range mappingsBySrc {
				if fm.modName == pair.oldMod.Name && fm.layer == "domaintest" {
					markPreserve(srcRel)
				}
				if oldSpec.HasEvents() && !newSpec.HasEvents() && fm.modName == pair.oldMod.Name && fm.layer == "event" {
					markPreserve(srcRel)
				}
			}
		}

		// Keep repo interface + implementation paired if either was customized.
		if hasCustomInLayer("port") || hasCustomInLayer("infra") {
			for srcRel, fm := range mappingsBySrc {
				if fm.modName == pair.oldMod.Name && (fm.layer == "port" || fm.layer == "infra") {
					// Don't pull untouched Mediator.go when leaving CQRS unless presentation also needs it.
					if !newSpec.CQRS && strings.HasSuffix(srcRel, "Mediator.go") && !hasCustomInLayer("http") && !hasCustomInLayer("cmd") {
						continue
					}
					markPreserve(srcRel)
				}
			}
		}

		// If HTTP/CMD presentation was customized while switching CQRS <-> non-CQRS,
		// preserve the old application layer (Service or CQRS handlers + Mediator) that presentation calls!
		if oldSpec.CQRS != newSpec.CQRS && (hasCustomInLayer("http") || hasCustomInLayer("cmd")) {
			for srcRel, fm := range mappingsBySrc {
				if fm.modName == pair.oldMod.Name && (fm.layer == "app" || fm.layer == "infra" || fm.layer == "port") {
					markPreserve(srcRel)
				}
			}
		}

		// If customized presentation/http exists, keep Http_test.go in sync with it.
		if hasCustomInLayer("http") {
			httpTest := filepath.ToSlash(filepath.Join(o.HttpRel, "Http_test.go"))
			if _, err := os.Stat(filepath.Join(absDir, filepath.FromSlash(httpTest))); err == nil {
				markPreserve(httpTest)
			}
		}
	}
}

func carryCommonSubpkg(absDir, stageDir, oldCommonRel, newCommonRel, subpkg string, plan *astRewritePlan) {
	srcSubDir := filepath.Join(absDir, oldCommonRel, subpkg)
	entries, err := os.ReadDir(srcSubDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		dstPath := filepath.Join(stageDir, newCommonRel, subpkg, e.Name())
		if _, err := os.Stat(dstPath); err == nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(srcSubDir, e.Name()))
		if err != nil {
			continue
		}
		if rewritten, _, rerr := plan.rewriteGoFileAST(raw, "", "", ""); rerr == nil {
			raw = rewritten
		}
		_ = os.MkdirAll(filepath.Dir(dstPath), 0o755)
		_ = os.WriteFile(dstPath, raw, 0o644)
	}
}

func pruneIncompatibleGeneratedDomainTests(stageDir string, pairs []moduleMigrationPair, mappingsBySrc map[string]fileMapping, customizedSrc map[string]bool) {
	for _, pair := range pairs {
		for _, d := range pair.oldMod.Domains {
			oldDomRel := filepath.ToSlash(filepath.Join(pair.oldL.DomainRel, d.Name+".go"))
			if !customizedSrc[oldDomRel] {
				continue
			}
			// If user already had their own domain test, it was already overlaid onto stageDir.
			oldTestRel := filepath.ToSlash(filepath.Join(pair.oldL.DomainTestRel, d.Name+"_test.go"))
			if _, hadOldTest := mappingsBySrc[oldTestRel]; hadOldTest {
				continue
			}
			// Check whether the user's migrated domain file defines Vitru's New<D>/Update<D> constructors.
			newDomPath := filepath.Join(stageDir, pair.newL.DomainRel, d.Name+".go")
			if _, ctorsMatch, err := parseDomainFileAST(newDomPath, d.Name); err != nil || !ctorsMatch {
				_ = os.Remove(filepath.Join(stageDir, pair.newL.DomainTestRel, d.Name+"_test.go"))
			}
		}
	}
}

func finalizeStageDir(stageDir string, syncedCfg *config.ProjectConfig, newSpec arch.Spec, pairs []moduleMigrationPair, customBootstrapPreserved bool) error {
	stageCfg, err := config.Load(stageDir)
	if err != nil {
		return err
	}

	// Restore full synced attributes (including custom Go types like []string, *string) into stageDir/.vitru.json.
	for _, pair := range pairs {
		sm := stageCfg.UpsertModule(pair.targetMod)
		for _, origDom := range pair.oldMod.Domains {
			if sd := sm.FindDomain(origDom.Name); sd != nil {
				sd.Attributes = origDom.Attributes
			} else {
				sm.UpsertDomain(origDom)
			}
		}
	}
	if err := stageCfg.Save(stageDir); err != nil {
		return err
	}

	w, err := NewWriter(stageDir, true)
	if err != nil {
		return err
	}
	if !customBootstrapPreserved && newSpec.Topology != arch.TopologyMicroservices {
		if err := generateBootstrap(w, stageCfg, newSpec); err != nil {
			return err
		}
	}
	if stageCfg.Swagger {
		if err := writeSwaggerArtifacts(w, stageCfg, newSpec, ""); err != nil {
			return err
		}
	}
	return nil
}

func isRepoInterfaceGoFile(src []byte) bool {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return false
	}
	foundRepoIface := false
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			if _, isIface := ts.Type.(*ast.InterfaceType); isIface && strings.HasSuffix(ts.Name.Name, "Repository") {
				foundRepoIface = true
			} else if ts.Name.IsExported() {
				return false
			}
		}
	}
	return foundRepoIface
}

func isCmdPresentationGoFile(rel string, src []byte) bool {
	base := strings.ToLower(filepath.Base(rel))
	if strings.Contains(base, "cmd") || strings.Contains(base, "cli") {
		return true
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return false
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && (strings.HasPrefix(fn.Name.Name, "Run") && strings.HasSuffix(fn.Name.Name, "CLI")) {
			return true
		}
	}
	return false
}

func parseGoPackageName(src []byte) string {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.PackageClauseOnly)
	if err != nil || file.Name == nil {
		return ""
	}
	return file.Name.Name
}

func resolveTargetModuleName(m config.ModuleSpec, totalModules int, newSpec arch.Spec) string {
	if newSpec.RequiresModule() {
		if m.Name == "app" && len(m.Domains) > 0 {
			return ToPkgName(m.Domains[0].Name)
		}
		return m.Name
	}
	if totalModules == 1 {
		return "app"
	}
	return m.Name
}

func formatAttributes(attrs []config.Attribute) string {
	parts := make([]string, 0, len(attrs))
	for _, a := range attrs {
		parts = append(parts, a.Name+":"+a.Type)
	}
	return strings.Join(parts, ",")
}

func oldManagedPaths(cfg *config.ProjectConfig, oldSpec, newSpec arch.Spec) []string {
	roots := []string{
		config.FileName,
		filepath.ToSlash(oldSpec.CommonRel()),
	}
	if oldSpec.Topology == arch.TopologyMicrokernel {
		roots = append(roots, "kernel")
	}
	if oldSpec.Topology != arch.TopologyMicroservices {
		roots = append(roots, "app/bootstrap.go")
		if cfg.Swagger {
			roots = append(roots, "docs")
		}
	}
	if oldSpec.Topology != arch.TopologyMicroservices && newSpec.Topology == arch.TopologyMicroservices {
		roots = append(roots, "main.go")
	}
	for _, m := range cfg.Modules {
		l := oldSpec.Layout(cfg.Project, m.Name)
		if oldSpec.Topology == arch.TopologyFlat && m.Name == "app" {
			// Only mark actual Vitru layer folders as managed so custom packages like internal/database stay untouched!
			root := "internal"
			if oldSpec.Style == arch.StyleVertical {
				root = "features"
			}
			for sub := range flatRootLayerNames(root, l) {
				roots = append(roots, path.Join(root, sub))
			}
		} else {
			roots = append(roots, filepath.ToSlash(l.BaseRel))
		}
		if oldSpec.Topology == arch.TopologyMicroservices {
			roots = append(roots, "services/"+m.Name)
		} else {
			roots = append(roots, "cmd/"+m.Name)
		}
	}
	return roots
}

func matchesAnyManaged(rel string, managed []string) bool {
	rel = filepath.ToSlash(rel)
	for _, m := range managed {
		m = strings.TrimSuffix(filepath.ToSlash(m), "/")
		if rel == m || strings.HasPrefix(rel, m+"/") {
			return true
		}
	}
	return false
}

func pruneEmptyDirs(root string, managed []string) {
	candidates := map[string]bool{}
	for _, m := range managed {
		relRoot := filepath.FromSlash(m)
		fullRoot := filepath.Join(root, relRoot)
		// Collect all nested subdirectories under each managed root so deepest empty dirs are pruned first.
		_ = filepath.WalkDir(fullRoot, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if rel, rerr := filepath.Rel(root, p); rerr == nil && rel != "." && rel != "" {
				candidates[rel] = true
			}
			return nil
		})
		// Also include ancestor directories up to root (e.g. modules/, services/, common/).
		cur := relRoot
		for cur != "." && cur != "" && cur != string(filepath.Separator) {
			candidates[cur] = true
			cur = filepath.Dir(cur)
		}
	}
	// Remove deepest directories first.
	list := sortedKeys(candidates)
	sort.Slice(list, func(i, j int) bool {
		di := strings.Count(list[i], string(filepath.Separator))
		dj := strings.Count(list[j], string(filepath.Separator))
		if di != dj {
			return di > dj
		}
		return list[i] > list[j]
	})
	for _, rel := range list {
		full := filepath.Join(root, rel)
		entries, err := os.ReadDir(full)
		if err == nil && len(entries) == 0 {
			_ = os.Remove(full)
		}
	}
}

func collectFiles(root, excludeRel string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == excludeRel {
			return nil
		}
		files = append(files, rel)
		return nil
	})
	sort.Strings(files)
	return files, err
}

func toSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type treeNode struct {
	name     string
	children map[string]*treeNode
	isFile   bool
}

func renderASCIITree(paths []string) string {
	root := &treeNode{name: ".", children: map[string]*treeNode{}}
	for _, p := range paths {
		parts := strings.Split(filepath.ToSlash(p), "/")
		cur := root
		for i, part := range parts {
			child, ok := cur.children[part]
			if !ok {
				child = &treeNode{name: part, children: map[string]*treeNode{}}
				cur.children[part] = child
			}
			if i == len(parts)-1 {
				child.isFile = true
			}
			cur = child
		}
	}

	var b strings.Builder
	b.WriteString(".\n")
	writeTreeChildren(&b, root, "")
	return strings.TrimRight(b.String(), "\n")
}

func writeTreeChildren(b *strings.Builder, node *treeNode, prefix string) {
	names := make([]string, 0, len(node.children))
	for name := range node.children {
		names = append(names, name)
	}
	// Directories first, then files, alphabetically within each group.
	sort.Slice(names, func(i, j int) bool {
		ci, cj := node.children[names[i]], node.children[names[j]]
		di, dj := len(ci.children) > 0, len(cj.children) > 0
		if di != dj {
			return di
		}
		return names[i] < names[j]
	})

	for idx, name := range names {
		child := node.children[name]
		last := idx == len(names)-1
		connector := "├── "
		nextPrefix := prefix + "│   "
		if last {
			connector = "└── "
			nextPrefix = prefix + "    "
		}
		label := name
		if len(child.children) > 0 {
			label += "/"
		}
		b.WriteString(prefix + connector + label + "\n")
		if len(child.children) > 0 {
			writeTreeChildren(b, child, nextPrefix)
		}
	}
}

func renderMigrationMarkdown(project string, res *MigrateResult, beforeFiles, afterFiles []string) string {
	fromStr := strings.Join(res.FromArch, ",")
	toStr := strings.Join(res.ToArch, ",")

	status := "PREVIEW (belum mengubah file project)"
	if res.Applied {
		status = "APPLIED (migrasi sudah dijalankan)"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Architecture Migration Preview\n\n")
	fmt.Fprintf(&b, "- **Project:** `%s`\n", project)
	fmt.Fprintf(&b, "- **From Arch:** `%s`\n", fromStr)
	fmt.Fprintf(&b, "- **To Arch:** `%s`\n", toStr)
	fmt.Fprintf(&b, "- **Status:** %s\n", status)
	if !res.Applied {
		fmt.Fprintf(&b, "- **Apply Command:** `vitru migrate --arch=%s --apply`\n", toStr)
	}
	fmt.Fprintf(&b, "\n## Ringkasan Perubahan\n\n")
	fmt.Fprintf(&b, "| Kategori | Jumlah |\n| --- | ---: |\n")
	fmt.Fprintf(&b, "| Dipindah & Diformat Ulang (Migrated) | %d |\n", len(res.Migrated))
	fmt.Fprintf(&b, "| Ditambahkan (Added) | %d |\n", len(res.Added))
	fmt.Fprintf(&b, "| Dihapus (Removed) | %d |\n", len(res.Removed))
	fmt.Fprintf(&b, "| Diperbarui (Regenerated) | %d |\n", len(res.Regenerated))
	fmt.Fprintf(&b, "| Dipertahankan (Preserved) | %d |\n\n", len(res.Preserved))

	fmt.Fprintf(&b, "## Sebelum (`%s`)\n\n```text\n%s\n```\n\n", fromStr, renderASCIITree(beforeFiles))
	fmt.Fprintf(&b, "## Sesudah (`%s`)\n\n```text\n%s\n```\n\n", toStr, renderASCIITree(afterFiles))

	fmt.Fprintf(&b, "### Kode User Dipindah & Diformat Ulang (Migrated) (%d)\n\n", len(res.Migrated))
	if len(res.Migrated) == 0 {
		fmt.Fprintf(&b, "_(tidak ada)_\n\n")
	} else {
		for _, mf := range res.Migrated {
			if mf.From == mf.To {
				fmt.Fprintf(&b, "- `%s` *(import diformat ulang)*\n", mf.To)
			} else {
				fmt.Fprintf(&b, "- `%s` -> `%s`\n", mf.From, mf.To)
			}
		}
		fmt.Fprintf(&b, "\n")
	}

	writeFileSection(&b, "File Ditambahkan (Added)", res.Added)
	writeFileSection(&b, "File Dihapus (Removed)", res.Removed)
	writeFileSection(&b, "File Diperbarui (Regenerated)", res.Regenerated)
	writeFileSection(&b, "File Dipertahankan (Preserved)", res.Preserved)

	if len(res.Warnings) > 0 {
		writeFileSection(&b, "Peringatan (Warnings)", res.Warnings)
	}

	fmt.Fprintf(&b, "> **Catatan:** Seluruh file buatan/editan manual kamu di dalam maupun di luar layer arsitektur **dipertahankan dan diformat ulang** (package, import path, serta qualifier simbol disesuaikan ke arsitektur `%s` via Go AST). File boilerplate yang belum pernah diubah akan di-upgrade ke struktur target.\n", toStr)
	return b.String()
}

func writeFileSection(b *strings.Builder, title string, files []string) {
	fmt.Fprintf(b, "### %s (%d)\n\n", title, len(files))
	if len(files) == 0 {
		fmt.Fprintf(b, "_(tidak ada)_\n\n")
		return
	}
	for _, f := range files {
		fmt.Fprintf(b, "- `%s`\n", f)
	}
	fmt.Fprintf(b, "\n")
}
