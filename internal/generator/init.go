package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type InitOptions struct {
	Dir     string
	Arch    string
	HTTP    string
	Project string
	Force   bool
}

func InitProject(opts InitOptions) (*Report, error) {
	spec, err := arch.Parse(opts.Arch)
	if err != nil {
		return nil, err
	}
	httpFW, err := config.NormalizeHTTPFramework(opts.HTTP)
	if err != nil {
		return nil, err
	}
	hs := resolveHTTPSpec(httpFW)

	targetDir := opts.Dir
	if targetDir == "" {
		targetDir = "."
	}

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return nil, err
	}

	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, err
	}

	if existing, err := config.Load(absDir); err == nil && !opts.Force {
		if !sameArchList(existing.Arch, spec.Raw) {
			return nil, archMismatchError("project already initialized", existing.Arch, spec.Raw)
		}
	}

	project := opts.Project
	if project == "" {
		project = detectGoModule(absDir)
	}
	if project == "" {
		project = ToPkgName(filepath.Base(absDir))
		if project == "" {
			project = "app"
		}
	}

	w, err := NewWriter(absDir, opts.Force)
	if err != nil {
		return nil, err
	}

	goModContent := fmt.Sprintf("module %s\n\ngo 1.25\n", project)
	if hs.GoModRequire != "" {
		goModContent += fmt.Sprintf("\nrequire %s\n", hs.GoModRequire)
	}
	if err := w.WriteFile("go.mod", goModContent, true); err != nil {
		return nil, err
	}

	if err := generateCommon(w, spec, project, httpFW); err != nil {
		return nil, err
	}

	cfg := &config.ProjectConfig{
		Project: project,
		Arch:    spec.Raw,
		HTTP:    httpFW,
	}

	// Preserve existing modules if re-initializing with --force
	if existing, err := config.Load(absDir); err == nil {
		cfg.Modules = existing.Modules
	}

	if err := cfg.Save(absDir); err != nil {
		return nil, err
	}

	if spec.Topology != arch.TopologyMicroservices {
		if err := generateBootstrap(w, cfg, spec); err != nil {
			return nil, err
		}
		mainSrc, err := Render("main.go", tmplRootMain, struct {
			Project string
			httpSpec
		}{
			Project:  project,
			httpSpec: hs,
		})
		if err != nil {
			return nil, err
		}
		if err := w.WriteFile("main.go", mainSrc, true); err != nil {
			return nil, err
		}
	} else {
		if err := os.MkdirAll(filepath.Join(absDir, "services"), 0o755); err != nil {
			return nil, err
		}
	}

	return &w.Report, nil
}

func detectGoModule(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

const tmplRootMain = `package main

import (
	"log"
	"os"

	"{{.RouterImport}}"

	"{{.Project}}/app"
)

func main() {
	router := {{.RouterInit}}
	if err := app.RegisterHTTP(router); err != nil {
		log.Fatalf("bootstrap failed: %v", err)
	}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("server listening on %s", addr)
{{- if eq .Framework "fiber"}}
	if err := router.Listen(addr); err != nil {
		log.Fatal(err)
	}
{{- else if eq .Framework "gin"}}
	if err := router.Run(addr); err != nil {
		log.Fatal(err)
	}
{{- else if eq .Framework "echo"}}
	if err := router.Start(addr); err != nil {
		log.Fatal(err)
	}
{{- else}}
	if err := http.ListenAndServe(addr, router); err != nil {
		log.Fatal(err)
	}
{{- end}}
}
`
