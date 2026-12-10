package generator

import (
	"fmt"
	"io/fs"
	"os"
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

type MigrateResult struct {
	FromArch    []string
	ToArch      []string
	PreviewFile string
	Applied     bool
	Added       []string
	Removed     []string
	Regenerated []string
	Preserved   []string
}

func MigrateProject(opts MigrateOptions) (*MigrateResult, error) {
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(absDir)
	if err != nil {
		return nil, err
	}
	oldSpec, err := arch.Parse(strings.Join(cfg.Arch, ","))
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

	beforeFiles, err := collectFiles(absDir, outRel)
	if err != nil {
		return nil, err
	}
	beforeSet := toSet(beforeFiles)

	// Stage the full target architecture in an isolated temp directory first.
	stageDir, err := os.MkdirTemp("", "vitru-migrate-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stageDir)

	if err := stageTargetProject(absDir, stageDir, cfg, oldSpec, newSpec); err != nil {
		return nil, err
	}

	stagedFiles, err := collectFiles(stageDir, outRel)
	if err != nil {
		return nil, err
	}
	stagedSet := toSet(stagedFiles)

	managedRoots := oldManagedPaths(cfg, oldSpec, newSpec)
	isManaged := func(rel string) bool {
		return matchesAnyManaged(rel, managedRoots)
	}

	preserveMain := oldSpec.Topology != arch.TopologyMicroservices &&
		newSpec.Topology != arch.TopologyMicroservices &&
		beforeSet["main.go"]

	var preserved []string
	afterSet := map[string]bool{}

	for _, f := range beforeFiles {
		if !isManaged(f) {
			preserved = append(preserved, f)
			afterSet[f] = true
		}
	}
	for _, f := range stagedFiles {
		afterSet[f] = true
	}
	if beforeSet["go.mod"] && !slices.Contains(preserved, "go.mod") {
		preserved = append(preserved, "go.mod")
	}
	if preserveMain && !slices.Contains(preserved, "main.go") {
		preserved = append(preserved, "main.go")
	}
	sort.Strings(preserved)

	afterFiles := sortedKeys(afterSet)

	var added, removed, regenerated []string
	for _, f := range afterFiles {
		if !beforeSet[f] {
			added = append(added, f)
		} else if stagedSet[f] && f != "go.mod" && !(preserveMain && f == "main.go") {
			regenerated = append(regenerated, f)
		}
	}
	for _, f := range beforeFiles {
		if !afterSet[f] {
			removed = append(removed, f)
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
		Added:       added,
		Removed:     removed,
		Regenerated: regenerated,
		Preserved:   preserved,
	}

	md := renderMigrationMarkdown(cfg.Project, res, beforeFiles, afterFiles)

	if opts.Apply {
		// 1. Remove obsolete managed files.
		for _, rel := range removed {
			full, err := w.resolveSafe(rel)
			if err != nil {
				return nil, err
			}
			if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
				return nil, fmt.Errorf("remove %s: %w", rel, err)
			}
		}
		pruneEmptyDirs(absDir, managedRoots)

		// 2. Copy newly generated files from staging dir (preserving existing go.mod & main.go).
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
	}

	if err := w.WriteGenerated(outRel, md); err != nil {
		return nil, err
	}

	return res, nil
}

func stageTargetProject(srcDir, stageDir string, cfg *config.ProjectConfig, oldSpec, newSpec arch.Spec) error {
	if _, err := InitProject(InitOptions{
		Dir:     stageDir,
		Arch:    strings.Join(newSpec.Raw, ","),
		HTTP:    cfg.HTTPFramework(),
		Project: cfg.Project,
		Swagger: cfg.Swagger,
	}); err != nil {
		return err
	}

	// Copy existing go.mod into stage so any user dependencies stay represented.
	if rawGoMod, err := os.ReadFile(filepath.Join(srcDir, "go.mod")); err == nil {
		_ = os.WriteFile(filepath.Join(stageDir, "go.mod"), rawGoMod, 0o644)
	}

	usedNames := map[string]int{}
	for _, m := range cfg.Modules {
		targetMod := resolveTargetModuleName(m, len(cfg.Modules), newSpec)
		if count := usedNames[targetMod]; count > 0 {
			targetMod = fmt.Sprintf("%s%d", targetMod, count+1)
		}
		usedNames[targetMod]++

		modFlag := targetMod
		if newSpec.Topology == arch.TopologyFlat && targetMod == "app" {
			modFlag = ""
		}

		if len(m.Domains) == 0 && len(m.Repos) == 0 && len(m.Presentations) == 0 {
			if _, err := InitModule(ModuleOptions{Dir: stageDir, Module: targetMod}); err != nil {
				return err
			}
			continue
		}

		for _, d := range m.Domains {
			if _, err := CreateDomain(DomainOptions{
				Dir:       stageDir,
				Module:    modFlag,
				Name:      d.Name,
				Attribute: formatAttributes(d.Attributes),
			}); err != nil {
				return err
			}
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
		roots = append(roots, filepath.ToSlash(l.BaseRel))
		if oldSpec.Topology == arch.TopologyMicroservices {
			roots = append(roots, "services/"+m.Name)
		} else if containsStr(m.Presentations, "cmd") {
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
		cur := filepath.FromSlash(m)
		for cur != "." && cur != "" && cur != string(filepath.Separator) {
			candidates[cur] = true
			cur = filepath.Dir(cur)
		}
	}
	// Remove deepest directories first.
	list := sortedKeys(candidates)
	sort.Slice(list, func(i, j int) bool {
		return strings.Count(list[i], string(filepath.Separator)) > strings.Count(list[j], string(filepath.Separator))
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
	fmt.Fprintf(&b, "| Ditambahkan (Added) | %d |\n", len(res.Added))
	fmt.Fprintf(&b, "| Dihapus (Removed) | %d |\n", len(res.Removed))
	fmt.Fprintf(&b, "| Diperbarui (Regenerated) | %d |\n", len(res.Regenerated))
	fmt.Fprintf(&b, "| Dipertahankan (Preserved) | %d |\n\n", len(res.Preserved))

	fmt.Fprintf(&b, "## Sebelum (`%s`)\n\n```text\n%s\n```\n\n", fromStr, renderASCIITree(beforeFiles))
	fmt.Fprintf(&b, "## Sesudah (`%s`)\n\n```text\n%s\n```\n\n", toStr, renderASCIITree(afterFiles))

	writeFileSection(&b, "File Ditambahkan (Added)", res.Added)
	writeFileSection(&b, "File Dihapus (Removed)", res.Removed)
	writeFileSection(&b, "File Diperbarui (Regenerated)", res.Regenerated)
	writeFileSection(&b, "File Dipertahankan (Preserved)", res.Preserved)

	fmt.Fprintf(&b, "> **Catatan:** File kustom di luar struktur arsitektur (`go.mod`, `README.md`, `.env`, dll.) dipertahankan. Jika ada logika bisnis kustom di dalam file hasil generate sebelumnya, pastikan sudah di-commit ke Git sebelum menjalankan `vitru migrate --arch=%s --apply`.\n", toStr)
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
