package generator

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type modWire struct {
	Module         string
	Alias          string
	BaseRel        string
	BaseImport     string
	InfraImport    string
	HttpImport     string
	EventImport    string
	Domain         string
	RepoBase       string
	HasHTTP        bool
	HasCRUD        bool
	HTTPNeedsRepo  bool
	HasMediatorReg bool
	NeedsInfra     bool
	CQRS           bool
	EventDriven    bool
}

func generateBootstrap(w *Writer, cfg *config.ProjectConfig, projSpec arch.Spec) error {
	if projSpec.Topology == arch.TopologyMicroservices {
		return nil
	}
	hs := resolveHTTPSpec(cfg.HTTPFramework())

	var wires []modWire
	for _, m := range cfg.Modules {
		modSpec := projSpec
		l := modSpec.Layout(cfg.Project, m.Name)
		hasHTTP := containsStr(m.Presentations, "http")

		domainName := ToPascal(m.Name)
		if len(m.Domains) > 0 {
			domainName = m.Domains[0].Name
		}

		var repoBase string
		var hasCRUD bool
		if len(m.Repos) > 0 {
			repoBase = m.Repos[0].Name
			if m.Repos[0].Domain != "" {
				domainName = m.Repos[0].Domain
			}
			hasCRUD = m.Repos[0].Init == "crud" && len(m.Domains) > 0
		}

		repoClean := stripRepoSuffix(ToPascal(repoBase))
		hasMediatorReg := modSpec.CQRS && hasCRUD
		httpNeedsRepo := hasHTTP && hasCRUD && !modSpec.CQRS

		// Inspect actual Go files on disk when present so preserved customized Http.go
		// or migrated CQRS/service handlers wire with their real function signatures.
		httpDir := filepath.Join(w.Root, l.HttpRel)
		if hasHTTP && dirHasGoFiles(httpDir) {
			if paramCount, ok := inspectFuncParamCount(httpDir, "Module"+domainName); ok {
				httpNeedsRepo = paramCount >= 2
			} else {
				hasHTTP = false
				httpNeedsRepo = false
			}
		}
		infraDir := filepath.Join(w.Root, l.InfraRel)
		if dirHasGoFiles(infraDir) {
			hasMediatorReg = funcExistsInDir(infraDir, "RegisterModule"+domainName)
			if httpNeedsRepo && (repoClean == "" || !funcExistsInDir(infraDir, "New"+repoClean+"Repository")) {
				hasHTTP = false
				httpNeedsRepo = false
			}
		}

		if !hasHTTP && !hasMediatorReg {
			continue
		}

		wires = append(wires, modWire{
			Module:         m.Name,
			Alias:          ToPkgName(m.Name),
			BaseRel:        l.BaseRel,
			BaseImport:     l.BaseImport,
			InfraImport:    l.InfraImport,
			HttpImport:     l.HttpImport,
			EventImport:    l.EventImport,
			Domain:         domainName,
			RepoBase:       repoClean,
			HasHTTP:        hasHTTP,
			HasCRUD:        hasCRUD,
			HTTPNeedsRepo:  httpNeedsRepo,
			HasMediatorReg: hasMediatorReg,
			NeedsInfra:     hasMediatorReg || (hasHTTP && httpNeedsRepo),
			CQRS:           modSpec.CQRS,
			EventDriven:    modSpec.EventDriven,
		})
	}

	if projSpec.Topology == arch.TopologyMicrokernel {
		kernelImport := cfg.Project + "/kernel"
		for _, mw := range wires {
			pSrc, err := Render("plugin/Plugin.go", tmplMicrokernelPlugin, struct {
				modWire
				httpSpec
				KernelImport string
			}{
				modWire:      mw,
				httpSpec:     hs,
				KernelImport: kernelImport,
			})
			if err != nil {
				return err
			}
			if err := w.WriteGenerated(filepath.Join(mw.BaseRel, "Plugin.go"), pSrc); err != nil {
				return err
			}
		}

		src, err := Render("app/bootstrap.go", tmplMicrokernelBootstrap, struct {
			httpSpec
			KernelImport string
			Swagger      bool
			DocsImport   string
			Wires        []modWire
		}{
			httpSpec:     hs,
			KernelImport: kernelImport,
			Swagger:      cfg.Swagger,
			DocsImport:   cfg.Project + "/docs",
			Wires:        wires,
		})
		if err != nil {
			return err
		}
		return w.WriteGenerated(filepath.Join("app", "bootstrap.go"), src)
	}

	src, err := Render("app/bootstrap.go", tmplBootstrap, struct {
		httpSpec
		Swagger    bool
		DocsImport string
		Wires      []modWire
	}{
		httpSpec:   hs,
		Swagger:    cfg.Swagger,
		DocsImport: cfg.Project + "/docs",
		Wires:      wires,
	})
	if err != nil {
		return err
	}
	return w.WriteGenerated(filepath.Join("app", "bootstrap.go"), src)
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func stripRepoSuffix(name string) string {
	for _, suf := range []string{"Repository", "Repo"} {
		if len(name) > len(suf) && name[len(name)-len(suf):] == suf {
			return name[:len(name)-len(suf)]
		}
	}
	return name
}

func inspectFuncParamCount(dir, funcName string) (int, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, false
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != funcName {
				continue
			}
			count := 0
			if fn.Type.Params != nil {
				for _, field := range fn.Type.Params.List {
					if len(field.Names) == 0 {
						count++
					} else {
						count += len(field.Names)
					}
				}
			}
			return count, true
		}
	}
	return 0, false
}

func funcExistsInDir(dir, funcName string) bool {
	_, ok := inspectFuncParamCount(dir, funcName)
	return ok
}

const tmplBootstrap = `// Code generated by vitru; DO NOT EDIT.
package app

import (
	"{{.RouterImport}}"
{{- if .Swagger}}
	"{{.DocsImport}}"
{{- end}}
{{- range .Wires}}
{{- if .NeedsInfra}}
	{{.Alias}}Infra "{{.InfraImport}}"
{{- end}}
{{- if and .EventDriven (not .CQRS) .HasCRUD .HasHTTP}}
	{{.Alias}}Ev "{{.EventImport}}"
{{- end}}
{{- if .HasHTTP}}
	{{.Alias}}Http "{{.HttpImport}}"
{{- end}}
{{- end}}
)

func RegisterHTTP(router {{.RouterType}}) error {
{{- if .Swagger}}
	docs.RegisterSwagger(router)
{{- end}}
{{- range .Wires}}
{{- if .HasMediatorReg}}
	if err := {{.Alias}}Infra.RegisterModule{{.Domain}}(); err != nil {
		return err
	}
{{- end}}
{{- if and .EventDriven (not .CQRS) .HasCRUD .HasHTTP}}
	{{.Alias}}Ev.Register{{.Domain}}Subscribers()
{{- end}}
{{- if and .HasHTTP .HTTPNeedsRepo}}
	{{.Alias}}Repo := {{.Alias}}Infra.New{{.RepoBase}}Repository()
	{{.Alias}}Http.Module{{.Domain}}(router, {{.Alias}}Repo)
{{- else if .HasHTTP}}
	{{.Alias}}Http.Module{{.Domain}}(router)
{{- end}}
{{- end}}
	return nil
}
`

const tmplMicrokernelPlugin = `// Code generated by vitru; DO NOT EDIT.
package {{.Alias}}

import (
	"{{.RouterImport}}"

	"{{.KernelImport}}"
{{- if .NeedsInfra}}
	infra "{{.InfraImport}}"
{{- end}}
{{- if and .EventDriven (not .CQRS) .HasCRUD .HasHTTP}}
	ev "{{.EventImport}}"
{{- end}}
{{- if .HasHTTP}}
	httppres "{{.HttpImport}}"
{{- end}}
)

type Plugin struct{}

func NewPlugin() kernel.Plugin {
	return &Plugin{}
}

func (*Plugin) Name() string {
	return "{{.Module}}"
}

func (*Plugin) Register(router {{.RouterType}}) error {
{{- if .HasMediatorReg}}
	if err := infra.RegisterModule{{.Domain}}(); err != nil {
		return err
	}
{{- end}}
{{- if and .EventDriven (not .CQRS) .HasCRUD .HasHTTP}}
	ev.Register{{.Domain}}Subscribers()
{{- end}}
{{- if and .HasHTTP .HTTPNeedsRepo}}
	repo := infra.New{{.RepoBase}}Repository()
	httppres.Module{{.Domain}}(router, repo)
{{- else if .HasHTTP}}
	httppres.Module{{.Domain}}(router)
{{- end}}
	return nil
}
`

const tmplMicrokernelBootstrap = `// Code generated by vitru; DO NOT EDIT.
package app

import (
	"{{.RouterImport}}"
{{- if .Swagger}}
	"{{.DocsImport}}"
{{- end}}

	"{{.KernelImport}}"
{{- range .Wires}}
	{{.Alias}}Plugin "{{.BaseImport}}"
{{- end}}
)

func RegisterHTTP(router {{.RouterType}}) error {
{{- if .Swagger}}
	docs.RegisterSwagger(router)
{{- end}}
	k := kernel.New()
{{- range .Wires}}
	k.Use({{.Alias}}Plugin.NewPlugin())
{{- end}}
	return k.Boot(router)
}
`
