package generator

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type SyncOptions struct {
	Dir    string
	Module string // optional Swagger filter for microservices
}

type SyncResult struct {
	Changed              bool     `json:"changed"`
	ModulesAdded         []string `json:"modules_added,omitempty"`
	ModulesRemoved       []string `json:"modules_removed,omitempty"`
	DomainsAdded         []string `json:"domains_added,omitempty"`
	DomainsUpdated       []string `json:"domains_updated,omitempty"`
	DomainsRemoved       []string `json:"domains_removed,omitempty"`
	ReposAdded           []string `json:"repos_added,omitempty"`
	ReposRemoved         []string `json:"repos_removed,omitempty"`
	PresentationsChanged []string `json:"presentations_changed,omitempty"`
	SwaggerRefreshed     bool     `json:"swagger_refreshed,omitempty"`
	Warnings             []string `json:"warnings,omitempty"`
}

// Summary returns a concise one-line description of what SyncProject changed.
func (r *SyncResult) Summary() string {
	var parts []string
	if len(r.ModulesAdded) > 0 {
		parts = append(parts, fmt.Sprintf("modules +%d", len(r.ModulesAdded)))
	}
	if len(r.ModulesRemoved) > 0 {
		parts = append(parts, fmt.Sprintf("modules -%d", len(r.ModulesRemoved)))
	}
	if len(r.DomainsAdded) > 0 {
		parts = append(parts, fmt.Sprintf("domains +%d", len(r.DomainsAdded)))
	}
	if len(r.DomainsUpdated) > 0 {
		parts = append(parts, fmt.Sprintf("domains ~%d", len(r.DomainsUpdated)))
	}
	if len(r.DomainsRemoved) > 0 {
		parts = append(parts, fmt.Sprintf("domains -%d", len(r.DomainsRemoved)))
	}
	if len(r.ReposAdded) > 0 {
		parts = append(parts, fmt.Sprintf("repos +%d", len(r.ReposAdded)))
	}
	if len(r.ReposRemoved) > 0 {
		parts = append(parts, fmt.Sprintf("repos -%d", len(r.ReposRemoved)))
	}
	if len(r.PresentationsChanged) > 0 {
		parts = append(parts, fmt.Sprintf("presentations ~%d", len(r.PresentationsChanged)))
	}
	if r.SwaggerRefreshed {
		parts = append(parts, "swagger refreshed")
	}
	if len(parts) == 0 {
		return "no changes"
	}
	return strings.Join(parts, ", ")
}

// SyncProject scans architecture layer directories using Go AST (read-only on user code)
// and updates .vitru.json so manually created or edited domains, repositories, and
// presentations stay in sync with Vitru CLI, Swagger, and MCP.
// Existing crud_checksums are strictly preserved so --update-crud tamper protection stays intact.
func SyncProject(opts SyncOptions) (*SyncResult, error) {
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(absDir)
	if err != nil {
		return nil, err
	}
	spec, err := arch.Parse(strings.Join(cfg.Arch, ","))
	if err != nil {
		return nil, err
	}

	syncedCfg, res := syncConfigInMemory(absDir, cfg, spec)
	if res.Changed {
		if err := syncedCfg.Save(absDir); err != nil {
			return nil, err
		}
	}

	// Keep generated Swagger artifacts fresh when Swagger is already enabled,
	// without touching app/bootstrap.go or any user-edited source files.
	if syncedCfg.Swagger && (res.Changed || swaggerSpecMissing(absDir, syncedCfg, spec, opts.Module)) {
		w, err := NewWriter(absDir, true)
		if err != nil {
			return nil, err
		}
		if err := writeSwaggerArtifacts(w, syncedCfg, spec, opts.Module); err != nil {
			return nil, err
		}
		res.SwaggerRefreshed = true
	}

	return res, nil
}

// syncConfigInMemory scans architecture layer folders read-only and returns an updated
// ProjectConfig copy without writing .vitru.json to disk.
func syncConfigInMemory(absDir string, cfg *config.ProjectConfig, spec arch.Spec) (*config.ProjectConfig, *SyncResult) {
	res := &SyncResult{}
	existingByName := make(map[string]config.ModuleSpec, len(cfg.Modules))
	var orderedNames []string
	for _, m := range cfg.Modules {
		existingByName[m.Name] = m
		orderedNames = append(orderedNames, m.Name)
	}

	discoveredNames := discoverModules(absDir, cfg.Project, spec, existingByName)
	discoveredSet := make(map[string]bool, len(discoveredNames))
	for _, name := range discoveredNames {
		discoveredSet[name] = true
		if _, existed := existingByName[name]; !existed {
			orderedNames = append(orderedNames, name)
		}
	}

	var syncedModules []config.ModuleSpec
	for _, name := range orderedNames {
		prev, existed := existingByName[name]
		l := spec.Layout(cfg.Project, name)
		baseFull := filepath.Join(absDir, l.BaseRel)

		if !discoveredSet[name] {
			// Prune module only if its base directory no longer exists on disk.
			if _, statErr := os.Stat(baseFull); os.IsNotExist(statErr) {
				if existed {
					res.ModulesRemoved = append(res.ModulesRemoved, name)
					res.Changed = true
				}
				continue
			}
		}

		if !existed {
			res.ModulesAdded = append(res.ModulesAdded, name)
			res.Changed = true
		}

		next, warnings := scanModuleLayers(absDir, name, l, spec, prev)
		res.Warnings = append(res.Warnings, warnings...)
		diffModule(name, prev, next, existed, res)
		syncedModules = append(syncedModules, next)
	}

	outCfg := *cfg
	if !modulesEqual(cfg.Modules, syncedModules) {
		outCfg.Modules = syncedModules
		res.Changed = true
	} else {
		outCfg.Modules = append([]config.ModuleSpec(nil), cfg.Modules...)
	}
	return &outCfg, res
}

func swaggerSpecMissing(absDir string, cfg *config.ProjectConfig, spec arch.Spec, onlyModule string) bool {
	if spec.Topology != arch.TopologyMicroservices {
		_, err := os.Stat(filepath.Join(absDir, "docs", "swagger.json"))
		return os.IsNotExist(err)
	}
	filter := ToPkgName(onlyModule)
	for _, m := range cfg.Modules {
		if filter != "" && m.Name != filter {
			continue
		}
		if !containsStr(m.Presentations, "http") {
			continue
		}
		if _, err := os.Stat(filepath.Join(absDir, "services", m.Name, "docs", "swagger.json")); os.IsNotExist(err) {
			return true
		}
	}
	return false
}

func discoverModules(absDir, project string, spec arch.Spec, existing map[string]config.ModuleSpec) []string {
	var found []string
	seen := map[string]bool{}
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		found = append(found, name)
	}

	switch spec.Topology {
	case arch.TopologyModular, arch.TopologyMicroservices, arch.TopologyMicrokernel:
		container := "modules"
		if spec.Topology == arch.TopologyMicroservices {
			container = "services"
		} else if spec.Topology == arch.TopologyMicrokernel {
			container = "plugins"
		}
		entries, err := os.ReadDir(filepath.Join(absDir, container))
		if err != nil {
			return nil
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			name := e.Name()
			l := spec.Layout(project, name)
			if _, ok := existing[name]; ok || hasAnyLayerGoFiles(absDir, l) {
				add(name)
			}
		}

	default: // TopologyFlat ("internal" or "features")
		root := "internal"
		if spec.Style == arch.StyleVertical {
			root = "features"
		}
		appLayout := spec.Layout(project, "app")
		rootLayerNames := flatRootLayerNames(root, appLayout)

		if _, ok := existing["app"]; ok || hasAnyLayerGoFiles(absDir, appLayout) {
			add("app")
		}

		entries, err := os.ReadDir(filepath.Join(absDir, root))
		if err != nil {
			return found
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			name := e.Name()
			if rootLayerNames[name] {
				continue
			}
			l := spec.Layout(project, name)
			if _, ok := existing[name]; ok || hasAnyLayerGoFiles(absDir, l) {
				add(name)
			}
		}
	}

	sort.Strings(found)
	return found
}

func flatRootLayerNames(root string, l arch.ModuleLayout) map[string]bool {
	names := map[string]bool{}
	for _, rel := range []string{
		l.DomainRel, l.EventRel, l.PortRel, l.AppRel,
		l.InfraRel, l.HttpRel, l.CmdRel, l.DomainTestRel, l.AppTestRel,
	} {
		sub, err := filepath.Rel(root, rel)
		if err != nil || sub == "." || strings.HasPrefix(sub, "..") {
			continue
		}
		first := strings.Split(filepath.ToSlash(sub), "/")[0]
		if first != "" {
			names[first] = true
		}
	}
	return names
}

func hasAnyLayerGoFiles(absDir string, l arch.ModuleLayout) bool {
	for _, rel := range []string{l.DomainRel, l.PortRel, l.AppRel, l.InfraRel, l.HttpRel, l.CmdRel} {
		if dirHasGoFiles(filepath.Join(absDir, rel)) {
			return true
		}
	}
	return false
}

func dirHasGoFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
			return true
		}
	}
	return false
}

func scanModuleLayers(absDir, modName string, l arch.ModuleLayout, spec arch.Spec, prev config.ModuleSpec) (config.ModuleSpec, []string) {
	var warnings []string

	domains, domWarns := scanDomainsDir(filepath.Join(absDir, l.DomainRel), prev.Domains)
	warnings = append(warnings, domWarns...)

	repos, repoWarns := scanReposDirs(absDir, l, spec, domains, prev.Repos)
	warnings = append(warnings, repoWarns...)

	presentations := scanPresentationsDirs(absDir, l, prev.Presentations)

	return config.ModuleSpec{
		Name:          modName,
		Domains:       domains,
		Repos:         repos,
		Presentations: presentations,
		CRUDChecksums: prev.CRUDChecksums, // preserve tamper-guard baseline verbatim
	}, warnings
}

var nonDomainStructSuffixes = []string{
	"Error", "Errors", "Event", "Repository", "Service", "Handler",
	"Controller", "DTO", "Request", "Response", "Params", "Filter",
	"Options", "Config", "Command", "Query", "Mediator", "Subscriber", "Plugin",
}

func isLikelyDomainStruct(name string) bool {
	if name == "" {
		return false
	}
	for _, suf := range nonDomainStructSuffixes {
		if len(name) > len(suf) && strings.HasSuffix(name, suf) {
			return false
		}
	}
	return true
}

func scanDomainsDir(dir string, prevDomains []config.DomainSpec) ([]config.DomainSpec, []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}

	discovered := map[string]config.DomainSpec{}
	var warnings []string
	fset := token.NewFileSet()

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		if strings.HasSuffix(e.Name(), "Errors.go") || strings.HasSuffix(e.Name(), "Error.go") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		file, err := parser.ParseFile(fset, full, nil, 0)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("skipping unparseable domain file %s: %v", e.Name(), err))
			continue
		}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, s := range gd.Specs {
				ts, ok := s.(*ast.TypeSpec)
				if !ok || !ts.Name.IsExported() || !isLikelyDomainStruct(ts.Name.Name) {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				attrs := extractStructAttributes(st)
				discovered[ts.Name.Name] = config.DomainSpec{
					Name:       ts.Name.Name,
					Attributes: attrs,
				}
			}
		}
	}

	if len(discovered) == 0 {
		return nil, warnings
	}

	// Keep previously registered order first, then append newly discovered domains sorted.
	var result []config.DomainSpec
	added := map[string]bool{}
	for _, pd := range prevDomains {
		if ds, ok := discovered[pd.Name]; ok {
			result = append(result, ds)
			added[pd.Name] = true
		}
	}
	var extra []string
	for name := range discovered {
		if !added[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		result = append(result, discovered[name])
	}
	return result, warnings
}

func extractStructAttributes(st *ast.StructType) []config.Attribute {
	var attrs []config.Attribute
	for _, field := range st.Fields.List {
		// Skip embedded fields (e.g. domain.Entity).
		if len(field.Names) == 0 {
			continue
		}
		typeStr := formatASTExpr(field.Type)
		if norm, ok := allowedTypes[strings.ToLower(typeStr)]; ok {
			typeStr = norm
		}
		for _, ident := range field.Names {
			if !ident.IsExported() {
				continue
			}
			if reservedAttrNames[strings.ToLower(ident.Name)] {
				continue
			}
			attrs = append(attrs, config.Attribute{
				Name: ident.Name,
				Type: typeStr,
			})
		}
	}
	return attrs
}

func formatASTExpr(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return formatASTExpr(t.X) + "." + t.Sel.Name
	case *ast.StarExpr:
		return "*" + formatASTExpr(t.X)
	case *ast.ArrayType:
		if t.Len == nil {
			return "[]" + formatASTExpr(t.Elt)
		}
		return "[" + formatASTExpr(t.Len) + "]" + formatASTExpr(t.Elt)
	case *ast.MapType:
		return "map[" + formatASTExpr(t.Key) + "]" + formatASTExpr(t.Value)
	case *ast.InterfaceType:
		return "any"
	case *ast.BasicLit:
		return t.Value
	case *ast.IndexExpr:
		return formatASTExpr(t.X) + "[" + formatASTExpr(t.Index) + "]"
	default:
		return "any"
	}
}

func scanReposDirs(absDir string, l arch.ModuleLayout, spec arch.Spec, domains []config.DomainSpec, prevRepos []config.RepoSpec) ([]config.RepoSpec, []string) {
	prevByName := make(map[string]config.RepoSpec, len(prevRepos))
	for _, r := range prevRepos {
		prevByName[r.Name] = r
	}

	discoveredNames := map[string]bool{}
	var warnings []string
	fset := token.NewFileSet()

	scanDir := func(rel string) {
		entries, err := os.ReadDir(filepath.Join(absDir, rel))
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			full := filepath.Join(absDir, rel, e.Name())
			file, err := parser.ParseFile(fset, full, nil, 0)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("skipping unparseable repo file %s: %v", e.Name(), err))
				continue
			}
			for _, decl := range file.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.TYPE {
					continue
				}
				for _, s := range gd.Specs {
					ts, ok := s.(*ast.TypeSpec)
					if !ok || !ts.Name.IsExported() {
						continue
					}
					if base := repoBaseName(ts.Name.Name, ts.Type); base != "" {
						discoveredNames[base] = true
					}
				}
			}
		}
	}

	scanDir(l.PortRel)
	if l.InfraRel != l.PortRel {
		scanDir(l.InfraRel)
	}

	if len(discoveredNames) == 0 {
		return nil, warnings
	}

	domainSet := map[string]bool{}
	for _, d := range domains {
		domainSet[d.Name] = true
	}

	buildSpec := func(name string) config.RepoSpec {
		prev, existed := prevByName[name]
		dom := name
		if existed && prev.Domain != "" && (len(domains) == 0 || domainSet[prev.Domain]) {
			dom = prev.Domain
		} else if !domainSet[dom] && len(domains) == 1 {
			dom = domains[0].Name
		}

		initMode := ""
		if existed && prev.Init != "" {
			initMode = prev.Init
		} else if hasCRUDAppArtifacts(absDir, l, spec, dom) {
			initMode = "crud"
		}
		return config.RepoSpec{Name: name, Domain: dom, Init: initMode}
	}

	var result []config.RepoSpec
	added := map[string]bool{}
	for _, pr := range prevRepos {
		if discoveredNames[pr.Name] {
			result = append(result, buildSpec(pr.Name))
			added[pr.Name] = true
		}
	}
	var extra []string
	for name := range discoveredNames {
		if !added[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		result = append(result, buildSpec(name))
	}
	return result, warnings
}

func repoBaseName(typeName string, expr ast.Expr) string {
	if !strings.HasSuffix(typeName, "Repository") {
		return ""
	}
	base := strings.TrimSuffix(typeName, "Repository")
	if _, isIface := expr.(*ast.InterfaceType); isIface {
		if len(base) > 1 && base[0] == 'I' && base[1] >= 'A' && base[1] <= 'Z' {
			base = base[1:]
		}
		return base
	}
	if _, isStruct := expr.(*ast.StructType); isStruct {
		return base
	}
	return ""
}

func hasCRUDAppArtifacts(absDir string, l arch.ModuleLayout, spec arch.Spec, domainName string) bool {
	if domainName == "" {
		return false
	}
	if spec.CQRS {
		_, err := os.Stat(filepath.Join(absDir, l.AppRel, "Create"+domainName))
		return err == nil
	}
	_, err := os.Stat(filepath.Join(absDir, l.AppRel, domainName+"Service.go"))
	return err == nil
}

func scanPresentationsDirs(absDir string, l arch.ModuleLayout, prev []string) []string {
	found := map[string]bool{}
	if l.HttpRel != l.CmdRel {
		if dirHasGoFiles(filepath.Join(absDir, l.HttpRel)) {
			found["http"] = true
		}
		if dirHasGoFiles(filepath.Join(absDir, l.CmdRel)) {
			found["cmd"] = true
		}
	} else {
		// Shared presentation directory (StyleDDD): inspect files to classify http vs cmd.
		entries, err := os.ReadDir(filepath.Join(absDir, l.HttpRel))
		if err != nil {
			return nil
		}
		fset := token.NewFileSet()
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			lower := strings.ToLower(e.Name())
			if strings.Contains(lower, "http") {
				found["http"] = true
			}
			if strings.Contains(lower, "cmd") || strings.Contains(lower, "cli") {
				found["cmd"] = true
			}
			file, err := parser.ParseFile(fset, filepath.Join(absDir, l.HttpRel, e.Name()), nil, 0)
			if err != nil {
				continue
			}
			for _, imp := range file.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if p == "net/http" || strings.Contains(p, "gofiber/fiber") || strings.Contains(p, "gin-gonic/gin") || strings.Contains(p, "labstack/echo") {
					found["http"] = true
				}
			}
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					if strings.HasPrefix(fn.Name.Name, "RegisterHTTP") || strings.HasPrefix(fn.Name.Name, "NewHTTP") {
						found["http"] = true
					}
					if strings.HasPrefix(fn.Name.Name, "RunCMD") {
						found["cmd"] = true
					}
				}
			}
		}
	}

	var out []string
	added := map[string]bool{}
	for _, p := range prev {
		if found[p] && !added[p] {
			out = append(out, p)
			added[p] = true
		}
	}
	for _, p := range []string{"http", "cmd"} {
		if found[p] && !added[p] {
			out = append(out, p)
			added[p] = true
		}
	}
	return out
}

func attrsEqual(a, b []config.Attribute) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}

func modulesEqual(a, b []config.ModuleSpec) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name ||
			!slices.Equal(a[i].Presentations, b[i].Presentations) ||
			!reflect.DeepEqual(a[i].Repos, b[i].Repos) ||
			len(a[i].Domains) != len(b[i].Domains) {
			return false
		}
		for j := range a[i].Domains {
			if a[i].Domains[j].Name != b[i].Domains[j].Name ||
				!attrsEqual(a[i].Domains[j].Attributes, b[i].Domains[j].Attributes) {
				return false
			}
		}
	}
	return true
}

func diffModule(modName string, prev, next config.ModuleSpec, existed bool, res *SyncResult) {
	qual := func(item string) string {
		if modName == "app" {
			return item
		}
		return modName + "." + item
	}

	prevDoms := map[string]config.DomainSpec{}
	for _, d := range prev.Domains {
		prevDoms[d.Name] = d
	}
	nextDoms := map[string]config.DomainSpec{}
	for _, d := range next.Domains {
		nextDoms[d.Name] = d
		if old, ok := prevDoms[d.Name]; !ok {
			res.DomainsAdded = append(res.DomainsAdded, qual(d.Name))
		} else if !attrsEqual(old.Attributes, d.Attributes) {
			res.DomainsUpdated = append(res.DomainsUpdated, qual(d.Name))
		}
	}
	if existed {
		for _, d := range prev.Domains {
			if _, ok := nextDoms[d.Name]; !ok {
				res.DomainsRemoved = append(res.DomainsRemoved, qual(d.Name))
			}
		}
	}

	prevRepos := map[string]bool{}
	for _, r := range prev.Repos {
		prevRepos[r.Name] = true
	}
	nextRepos := map[string]bool{}
	for _, r := range next.Repos {
		nextRepos[r.Name] = true
		if !prevRepos[r.Name] {
			res.ReposAdded = append(res.ReposAdded, qual(r.Name))
		}
	}
	if existed {
		for _, r := range prev.Repos {
			if !nextRepos[r.Name] {
				res.ReposRemoved = append(res.ReposRemoved, qual(r.Name))
			}
		}
	}

	if existed && !slices.Equal(prev.Presentations, next.Presentations) {
		res.PresentationsChanged = append(res.PresentationsChanged, modName)
	}
}
