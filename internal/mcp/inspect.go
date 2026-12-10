package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
	"github.com/adamf0/vitru/internal/generator"
)

type RouteInfo struct {
	Module      string `json:"module"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Summary     string `json:"summary"`
	HandlerFile string `json:"handler_file"`
}

type ModuleSummary struct {
	Name          string              `json:"name"`
	BaseDir       string              `json:"base_dir"`
	Domains       []config.DomainSpec `json:"domains,omitempty"`
	Repos         []config.RepoSpec   `json:"repos,omitempty"`
	Presentations []string            `json:"presentations,omitempty"`
	Routes        []RouteInfo         `json:"routes,omitempty"`
}

type ProjectOverview struct {
	Project     string            `json:"project"`
	Dir         string            `json:"dir"`
	Arch        []string          `json:"arch"`
	Topology    string            `json:"topology"`
	Style       string            `json:"style"`
	CQRS        bool              `json:"cqrs"`
	DDD         bool              `json:"ddd"`
	EventDriven bool              `json:"event_driven"`
	HTTP        string            `json:"http"`
	Swagger     bool              `json:"swagger"`
	CommonDir   string            `json:"common_dir"`
	Entrypoint  string            `json:"entrypoint"`
	KeyFiles    map[string]string `json:"key_files"`
	Modules     []ModuleSummary   `json:"modules"`
}

type CRUDIntegrity struct {
	TrackedCount  int      `json:"tracked_count"`
	Clean         bool     `json:"clean"`
	ModifiedFiles []string `json:"modified_files,omitempty"`
}

type ModuleFileMap struct {
	Module        string              `json:"module"`
	BaseDir       string              `json:"base_dir"`
	Layers        map[string]string   `json:"layers"`
	Files         map[string][]string `json:"files"`
	Domains       []config.DomainSpec `json:"domains,omitempty"`
	Repos         []config.RepoSpec   `json:"repos,omitempty"`
	Presentations []string            `json:"presentations,omitempty"`
	Routes        []RouteInfo         `json:"routes,omitempty"`
	CRUDIntegrity CRUDIntegrity       `json:"crud_integrity"`
}

// BuildProjectOverview reads ONLY .vitru.json to return full project architecture,
// layers, modules, domains, attributes, and HTTP routes without scanning the filesystem.
func BuildProjectOverview(dir string) (*ProjectOverview, error) {
	absDir, err := filepath.Abs(dir)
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

	keyFiles := map[string]string{
		"config": config.FileName,
		"gomod":  "go.mod",
	}
	entrypoint := "main.go"
	if spec.Topology == arch.TopologyMicroservices {
		entrypoint = "services/<module>/cmd/http/main.go"
	} else {
		keyFiles["main"] = "main.go"
		keyFiles["bootstrap"] = "app/bootstrap.go"
	}
	if spec.Topology == arch.TopologyMicrokernel {
		keyFiles["kernel"] = "kernel/Kernel.go"
	}
	if cfg.Swagger && spec.Topology != arch.TopologyMicroservices {
		keyFiles["swagger_json"] = "docs/swagger.json"
		keyFiles["swagger_go"] = "docs/docs.go"
	}

	mods := make([]ModuleSummary, 0, len(cfg.Modules))
	for _, m := range cfg.Modules {
		l := spec.Layout(cfg.Project, m.Name)
		mods = append(mods, ModuleSummary{
			Name:          m.Name,
			BaseDir:       filepath.ToSlash(l.BaseRel),
			Domains:       m.Domains,
			Repos:         m.Repos,
			Presentations: m.Presentations,
			Routes:        moduleRoutes(m, l),
		})
	}

	return &ProjectOverview{
		Project:     cfg.Project,
		Dir:         absDir,
		Arch:        cfg.Arch,
		Topology:    string(spec.Topology),
		Style:       string(spec.Style),
		CQRS:        spec.CQRS,
		DDD:         spec.DDD,
		EventDriven: spec.EventDriven,
		HTTP:        cfg.HTTPFramework(),
		Swagger:     cfg.Swagger,
		CommonDir:   filepath.ToSlash(spec.CommonRel()),
		Entrypoint:  entrypoint,
		KeyFiles:    keyFiles,
		Modules:     mods,
	}, nil
}

// BuildModuleMap computes exact file paths for one module from .vitru.json + layout rules
// and checks SHA-256 CRUD integrity without scanning unrelated project directories.
func BuildModuleMap(dir, rawModule string) (*ModuleFileMap, error) {
	absDir, err := filepath.Abs(dir)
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

	modName := generator.ToPkgName(rawModule)
	if modName == "" {
		if len(cfg.Modules) == 1 {
			modName = cfg.Modules[0].Name
		} else {
			return nil, fmt.Errorf("module name is required")
		}
	}
	mod := cfg.FindModule(modName)
	if mod == nil {
		return nil, fmt.Errorf("module %q not found in %s", modName, config.FileName)
	}

	l := spec.Layout(cfg.Project, mod.Name)
	layers := map[string]string{
		"domain":      filepath.ToSlash(l.DomainRel),
		"port":        filepath.ToSlash(l.PortRel),
		"application": filepath.ToSlash(l.AppRel),
		"infra":       filepath.ToSlash(l.InfraRel),
		"http":        filepath.ToSlash(l.HttpRel),
		"cmd":         filepath.ToSlash(l.CmdRel),
		"domaintest":  filepath.ToSlash(l.DomainTestRel),
		"apptest":     filepath.ToSlash(l.AppTestRel),
	}
	if spec.HasEvents() {
		layers["event"] = filepath.ToSlash(l.EventRel)
	}
	if spec.Topology == arch.TopologyMicroservices {
		layers["service_cmd"] = filepath.ToSlash(l.ServiceCmdRel)
	}

	files := map[string][]string{}
	add := func(cat, rel string) {
		files[cat] = append(files[cat], filepath.ToSlash(rel))
	}

	for _, d := range mod.Domains {
		add("domain", filepath.Join(l.DomainRel, d.Name+".go"))
		add("domain", filepath.Join(l.DomainRel, d.Name+"Errors.go"))
		add("domaintest", filepath.Join(l.DomainTestRel, d.Name+"_test.go"))
		if spec.HasEvents() {
			add("event", filepath.Join(l.EventRel, d.Name+"CreatedEvent.go"))
			add("event", filepath.Join(l.EventRel, d.Name+"UpdatedEvent.go"))
			if spec.EventDriven {
				add("event", filepath.Join(l.EventRel, d.Name+"DeletedEvent.go"))
				add("event", filepath.Join(l.EventRel, d.Name+"Subscriber.go"))
			}
		}
	}

	for _, r := range mod.Repos {
		add("port", filepath.Join(l.PortRel, "I"+r.Name+"Repository.go"))
		add("infra", filepath.Join(l.InfraRel, r.Name+"Repository.go"))
		if r.Init == "crud" {
			dom := r.Domain
			if dom == "" {
				dom = r.Name
			}
			plural := generator.Plural(dom)
			if spec.CQRS {
				add("application", filepath.Join(l.AppRel, "Create"+dom, "Create"+dom+"Command.go"))
				add("application", filepath.Join(l.AppRel, "Create"+dom, "Create"+dom+"CommandHandler.go"))
				add("application", filepath.Join(l.AppRel, "Create"+dom, "Create"+dom+"CommandValidation.go"))
				add("application", filepath.Join(l.AppRel, "Update"+dom, "Update"+dom+"Command.go"))
				add("application", filepath.Join(l.AppRel, "Update"+dom, "Update"+dom+"CommandHandler.go"))
				add("application", filepath.Join(l.AppRel, "Update"+dom, "Update"+dom+"CommandValidation.go"))
				add("application", filepath.Join(l.AppRel, "Delete"+dom, "Delete"+dom+"Command.go"))
				add("application", filepath.Join(l.AppRel, "Delete"+dom, "Delete"+dom+"CommandHandler.go"))
				add("application", filepath.Join(l.AppRel, "Delete"+dom, "Delete"+dom+"CommandValidation.go"))
				add("application", filepath.Join(l.AppRel, "Get"+dom, "Get"+dom+"ByUuidQuery.go"))
				add("application", filepath.Join(l.AppRel, "Get"+dom, "Get"+dom+"ByUuidQueryHandler.go"))
				add("application", filepath.Join(l.AppRel, "GetAll"+plural, "GetAll"+plural+"Query.go"))
				add("application", filepath.Join(l.AppRel, "GetAll"+plural, "GetAll"+plural+"QueryHandler.go"))
				add("infra", filepath.Join(l.InfraRel, dom+"Mediator.go"))
				add("apptest", filepath.Join(l.AppTestRel, dom+"Application_test.go"))
			} else {
				add("application", filepath.Join(l.AppRel, dom+"Service.go"))
				add("apptest", filepath.Join(l.AppTestRel, dom+"Service_test.go"))
			}
		}
	}

	for _, p := range mod.Presentations {
		switch p {
		case "http":
			add("http", filepath.Join(l.HttpRel, "Http.go"))
			if len(mod.Repos) > 0 && mod.Repos[0].Init == "crud" {
				add("http", filepath.Join(l.HttpRel, "Http_test.go"))
			}
			if spec.Topology == arch.TopologyMicroservices {
				add("entrypoint", filepath.Join(l.ServiceCmdRel, "http", "main.go"))
				if cfg.Swagger {
					add("swagger", filepath.Join("services", mod.Name, "docs", "swagger.json"))
					add("swagger", filepath.Join("services", mod.Name, "docs", "docs.go"))
				}
			}
			if spec.Topology == arch.TopologyMicrokernel {
				add("plugin", filepath.Join(l.BaseRel, "Plugin.go"))
			}
		case "cmd":
			add("cmd", filepath.Join(l.CmdRel, "Cmd.go"))
			if spec.Topology == arch.TopologyMicroservices {
				add("entrypoint", filepath.Join(l.ServiceCmdRel, "cli", "main.go"))
			} else {
				add("entrypoint", filepath.Join("cmd", mod.Name, "main.go"))
			}
		}
	}

	integrity := checkCRUDIntegrity(absDir, mod.CRUDChecksums)

	return &ModuleFileMap{
		Module:        mod.Name,
		BaseDir:       filepath.ToSlash(l.BaseRel),
		Layers:        layers,
		Files:         files,
		Domains:       mod.Domains,
		Repos:         mod.Repos,
		Presentations: mod.Presentations,
		Routes:        moduleRoutes(*mod, l),
		CRUDIntegrity: integrity,
	}, nil
}

func ListAllRoutes(dir, onlyModule string) ([]RouteInfo, error) {
	ov, err := BuildProjectOverview(dir)
	if err != nil {
		return nil, err
	}
	filter := generator.ToPkgName(onlyModule)
	var out []RouteInfo
	for _, m := range ov.Modules {
		if filter != "" && m.Name != filter {
			continue
		}
		out = append(out, m.Routes...)
	}
	if ov.Swagger {
		docFile := "docs/docs.go"
		if ov.Topology == string(arch.TopologyMicroservices) && filter != "" {
			docFile = fmt.Sprintf("services/%s/docs/docs.go", filter)
		}
		out = append(out,
			RouteInfo{Module: "swagger", Method: "GET", Path: "/swagger", Summary: "Swagger UI", HandlerFile: docFile},
			RouteInfo{Module: "swagger", Method: "GET", Path: "/swagger/doc.json", Summary: "OpenAPI 3.0 JSON spec", HandlerFile: docFile},
		)
	}
	return out, nil
}

func ReadSwaggerSpec(dir string) (string, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if raw, err := os.ReadFile(filepath.Join(absDir, "docs", "swagger.json")); err == nil {
		return string(raw), nil
	}
	// If docs/swagger.json hasn't been written yet, synthesize directly from .vitru.json.
	cfg, err := config.Load(absDir)
	if err != nil {
		return "", err
	}
	doc := generator.BuildOpenAPISpec(cfg.Project, cfg.Modules)
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func moduleRoutes(m config.ModuleSpec, l arch.ModuleLayout) []RouteInfo {
	hasHTTP := false
	for _, p := range m.Presentations {
		if p == "http" {
			hasHTTP = true
			break
		}
	}
	if !hasHTTP {
		return nil
	}

	httpFile := filepath.ToSlash(filepath.Join(l.HttpRel, "Http.go"))
	domainName := generator.ToPascal(m.Name)
	if len(m.Domains) > 0 {
		domainName = m.Domains[0].Name
	}

	hasCRUD := false
	for _, r := range m.Repos {
		if r.Init == "crud" && len(m.Domains) > 0 {
			hasCRUD = true
			if r.Domain != "" {
				domainName = r.Domain
			}
			break
		}
	}

	route := strings.ToLower(domainName)
	routePlural := strings.ToLower(generator.Plural(domainName))
	if !hasCRUD {
		return []RouteInfo{
			{Module: m.Name, Method: "GET", Path: "/" + route + "/health", Summary: "Health check", HandlerFile: httpFile},
		}
	}
	return []RouteInfo{
		{Module: m.Name, Method: "POST", Path: "/" + route, Summary: "Create " + domainName, HandlerFile: httpFile},
		{Module: m.Name, Method: "GET", Path: "/" + route + "/{uuid}", Summary: "Get " + domainName + " by UUID", HandlerFile: httpFile},
		{Module: m.Name, Method: "PUT", Path: "/" + route + "/{uuid}", Summary: "Update " + domainName, HandlerFile: httpFile},
		{Module: m.Name, Method: "DELETE", Path: "/" + route + "/{uuid}", Summary: "Delete " + domainName, HandlerFile: httpFile},
		{Module: m.Name, Method: "GET", Path: "/" + routePlural, Summary: "List " + generator.Plural(domainName), HandlerFile: httpFile},
	}
}

func checkCRUDIntegrity(absDir string, checksums map[string]string) CRUDIntegrity {
	res := CRUDIntegrity{
		TrackedCount: len(checksums),
		Clean:        true,
	}
	if len(checksums) == 0 {
		return res
	}
	keys := make([]string, 0, len(checksums))
	for k := range checksums {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, rel := range keys {
		expected := checksums[rel]
		full := filepath.Join(absDir, filepath.FromSlash(rel))
		data, err := os.ReadFile(full)
		if err != nil {
			res.Clean = false
			res.ModifiedFiles = append(res.ModifiedFiles, rel+" (missing)")
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != expected {
			res.Clean = false
			res.ModifiedFiles = append(res.ModifiedFiles, rel)
		}
	}
	return res
}
