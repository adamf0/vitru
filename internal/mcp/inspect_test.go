package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adamf0/vitru/internal/generator"
)

func TestInspect_OverviewModuleMapAndIntegrity(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "insp")
	if _, err := generator.InitProject(generator.InitOptions{
		Dir:     dir,
		Arch:    "modular,cqrs,ddd",
		HTTP:    "fiber",
		Project: "example.com/insp",
		Swagger: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := generator.InitModule(generator.ModuleOptions{
		Dir:       dir,
		Module:    "product",
		Domain:    "Product",
		Attribute: "nama:string,ukuran:int",
		Init:      "crud",
	}); err != nil {
		t.Fatal(err)
	}

	ov, err := BuildProjectOverview(dir)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Project != "example.com/insp" || ov.HTTP != "fiber" || !ov.Swagger || !ov.CQRS || len(ov.Modules) != 1 {
		t.Fatalf("unexpected overview: %+v", ov)
	}

	mm, err := BuildModuleMap(dir, "product")
	if err != nil {
		t.Fatal(err)
	}
	if !mm.CRUDIntegrity.Clean || mm.CRUDIntegrity.TrackedCount == 0 {
		t.Fatalf("expected clean CRUD integrity, got %+v", mm.CRUDIntegrity)
	}
	if len(mm.Files["application"]) != 13 {
		t.Fatalf("expected 13 CQRS application files, got %d", len(mm.Files["application"]))
	}

	// Modify one CRUD file -> CRUDIntegrity MUST report modified immediately
	httpPath := filepath.Join(dir, "modules/product/presentation/Http.go")
	raw, _ := os.ReadFile(httpPath)
	if err := os.WriteFile(httpPath, append(raw, []byte("\n// edited\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	mm2, err := BuildModuleMap(dir, "product")
	if err != nil {
		t.Fatal(err)
	}
	if mm2.CRUDIntegrity.Clean || len(mm2.CRUDIntegrity.ModifiedFiles) != 1 || !strings.Contains(mm2.CRUDIntegrity.ModifiedFiles[0], "Http.go") {
		t.Fatalf("expected modified Http.go, got %+v", mm2.CRUDIntegrity)
	}

	routes, err := ListAllRoutes(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	// 5 CRUD routes + 2 Swagger routes
	if len(routes) != 7 {
		t.Fatalf("expected 7 routes, got %d: %+v", len(routes), routes)
	}
}
