package generator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateProject_PreviewAndApply_MultiplePaths(t *testing.T) {
	cases := []struct {
		name       string
		fromArch   string
		toArch     string
		module     string
		domain     string
		attrs      string
		wantOldRel string
		wantNewRel string
	}{
		{
			name:       "mvc_to_modular",
			fromArch:   "mvc",
			toArch:     "modular",
			module:     "",
			domain:     "Product",
			attrs:      "nama:string,harga:int",
			wantOldRel: "internal/models/Product.go",
			wantNewRel: "modules/product/domain/Product.go",
		},
		{
			name:       "mvc_to_modular_cqrs_ddd",
			fromArch:   "mvc",
			toArch:     "modular,cqrs,ddd",
			module:     "product",
			domain:     "Product",
			attrs:      "nama:string",
			wantOldRel: "internal/product/controllers/http/Http.go",
			wantNewRel: "modules/product/application/CreateProduct/CreateProductCommandHandler.go",
		},
		{
			name:       "modular_cqrs_ddd_to_hexagonal",
			fromArch:   "modular,cqrs,ddd",
			toArch:     "hexagonal",
			module:     "product",
			domain:     "Product",
			attrs:      "nama:string",
			wantOldRel: "modules/product/domain/Product.go",
			wantNewRel: "internal/core/domain/Product.go",
		},
		{
			name:       "clean_to_microservices_cqrs_eda",
			fromArch:   "clean",
			toArch:     "microservices,cqrs,event-driven",
			module:     "",
			domain:     "Order",
			attrs:      "code:string",
			wantOldRel: "internal/entity/Order.go",
			wantNewRel: "services/order/cmd/http/main.go",
		},
		{
			name:       "vertical_to_microkernel",
			fromArch:   "vertical",
			toArch:     "microkernel",
			module:     "",
			domain:     "Catalog",
			attrs:      "title:string",
			wantOldRel: "features/model/Catalog.go",
			wantNewRel: "plugins/catalog/Plugin.go",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), tc.name)
			if _, err := InitProject(InitOptions{Dir: dir, Arch: tc.fromArch, Project: "example.com/" + tc.name}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateDomain(DomainOptions{Dir: dir, Module: tc.module, Name: tc.domain, Attribute: tc.attrs}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateRepo(RepoOptions{Dir: dir, Module: tc.module, Name: tc.domain, Domain: tc.domain, Init: "crud"}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreatePresentation(PresentationOptions{Dir: dir, Module: tc.module, Kinds: "http,cmd"}); err != nil {
				t.Fatal(err)
			}

			// Add a custom non-managed user file that MUST be preserved across migration
			customPath := filepath.Join(dir, "NOTES.txt")
			if err := os.WriteFile(customPath, []byte("keep me"), 0o644); err != nil {
				t.Fatal(err)
			}

			// 1. Preview only (Apply: false)
			prevRes, err := MigrateProject(MigrateOptions{
				Dir:        dir,
				TargetArch: tc.toArch,
				Apply:      false,
			})
			if err != nil {
				t.Fatalf("MigrateProject preview failed: %v", err)
			}
			if prevRes.Applied {
				t.Fatal("expected Applied=false in preview mode")
			}

			// Verify preview markdown file exists with Before & After trees
			mdBytes, err := os.ReadFile(filepath.Join(dir, DefaultMigrationPreviewFile))
			if err != nil {
				t.Fatalf("read preview md: %v", err)
			}
			md := string(mdBytes)
			for _, want := range []string{"# Architecture Migration Preview", "## Sebelum", "## Sesudah", "NOTES.txt", "--apply"} {
				if !strings.Contains(md, want) {
					t.Fatalf("preview markdown missing %q:\n%s", want, md)
				}
			}

			// Preview MUST NOT mutate existing project files
			if _, err := os.Stat(filepath.Join(dir, tc.wantOldRel)); err != nil {
				t.Fatalf("preview unexpectedly deleted old file %s", tc.wantOldRel)
			}
			if _, err := os.Stat(filepath.Join(dir, tc.wantNewRel)); err == nil {
				t.Fatalf("preview unexpectedly created target file %s", tc.wantNewRel)
			}

			// 2. Apply migration
			applyRes, err := MigrateProject(MigrateOptions{
				Dir:        dir,
				TargetArch: tc.toArch,
				Apply:      true,
			})
			if err != nil {
				t.Fatalf("MigrateProject apply failed: %v", err)
			}
			if !applyRes.Applied {
				t.Fatal("expected Applied=true")
			}

			// Old file gone, new file created, custom file preserved
			if _, err := os.Stat(filepath.Join(dir, tc.wantOldRel)); !os.IsNotExist(err) {
				t.Fatalf("expected old file %s to be removed", tc.wantOldRel)
			}
			if _, err := os.Stat(filepath.Join(dir, tc.wantNewRel)); err != nil {
				t.Fatalf("expected new file %s to exist: %v", tc.wantNewRel, err)
			}
			if raw, err := os.ReadFile(customPath); err != nil || string(raw) != "keep me" {
				t.Fatalf("custom user file was not preserved: err=%v raw=%q", err, string(raw))
			}

			// Migrated project MUST compile, vet, and pass all generated tests!
			runGo(t, dir, "build", "./...")
			runGo(t, dir, "vet", "./...")
			runGo(t, dir, "test", "-v", "./...")
		})
	}
}

func TestMigrateProject_ValidationErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "val")
	if _, err := InitProject(InitOptions{Dir: dir, Arch: "mvc", Project: "example.com/val"}); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateProject(MigrateOptions{Dir: dir, TargetArch: "mvc"}); err == nil {
		t.Fatal("expected error migrating to identical arch")
	}
	if _, err := MigrateProject(MigrateOptions{Dir: dir, TargetArch: "modular", OutFile: "../escape.md"}); err == nil {
		t.Fatal("expected error for escaping preview output path")
	}
}

func TestMigrateProject_PreservesCustomUserCode_MVCToModularCQRSDDD(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "custommvc")
	if _, err := InitProject(InitOptions{Dir: dir, Arch: "mvc", Project: "example.com/custommvc", Swagger: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := InitModule(ModuleOptions{Dir: dir, Module: "product", Init: "crud", Attribute: "nama:string,harga:int"}); err != nil {
		t.Fatal(err)
	}

	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustRead := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(raw)
	}

	// 1. Customize Product.go (add []string field, custom method, comment)
	prodSrc := mustRead("internal/product/models/Product.go")
	prodSrc = strings.Replace(prodSrc, "Harga int    `json:\"harga\"`", "Harga int      `json:\"harga\"`\n\tTags  []string `json:\"tags,omitempty\"`", 1)
	if !strings.Contains(prodSrc, "Tags") {
		t.Fatalf("failed to inject Tags into Product.go:\n%s", prodSrc)
	}
	prodSrc += "\n// custom pricing rule\nfunc (p *Product) DiscountedPrice(pct int) int {\n\treturn p.Harga - (p.Harga * pct / 100)\n}\n"
	mustWrite("internal/product/models/Product.go", prodSrc)

	// 2. Add brand-new manual domain file Category.go + custom domain test
	mustWrite("internal/product/models/Category.go", `package models

type Category struct {
	Label string
}
`)
	mustWrite("internal/product/modelstest/Custom_test.go", `package modelstest

import (
	"testing"

	"example.com/custommvc/internal/product/models"
)

func TestCustomDiscount(t *testing.T) {
	p := &models.Product{Nama: "Kopi", Harga: 20000}
	if got := p.DiscountedPrice(50); got != 10000 {
		t.Fatalf("got %d, want 10000", got)
	}
}
`)

	// 3. Customize IProductRepository.go + ProductRepository.go + add RepoHelper.go
	ifaceSrc := mustRead("internal/product/services/IProductRepository.go")
	ifaceSrc = strings.Replace(ifaceSrc, "Delete(ctx context.Context, uid string) error", "Delete(ctx context.Context, uid string) error\n\tFindByNama(ctx context.Context, nama string) (*dom.Product, error)", 1)
	if !strings.Contains(ifaceSrc, "FindByNama") {
		t.Fatalf("failed to inject FindByNama into IProductRepository.go:\n%s", ifaceSrc)
	}
	mustWrite("internal/product/services/IProductRepository.go", ifaceSrc)

	repoSrc := mustRead("internal/product/repositories/ProductRepository.go")
	repoSrc += "\nfunc (r *ProductRepository) FindByNama(ctx context.Context, nama string) (*dom.Product, error) {\n\t_ = formatRepoKey(nama)\n\treturn nil, nil\n}\n"
	mustWrite("internal/product/repositories/ProductRepository.go", repoSrc)
	mustWrite("internal/product/repositories/RepoHelper.go", `package repositories

func formatRepoKey(s string) string { return "key:" + s }
`)

	// 4. Customize ProductService.go
	svcSrc := mustRead("internal/product/services/ProductService.go")
	svcSrc += "\nfunc (s *ProductService) LookupByNama(ctx context.Context, nama string) (*dom.Product, error) {\n\treturn s.Repo.FindByNama(ctx, nama)\n}\n"
	mustWrite("internal/product/services/ProductService.go", svcSrc)

	// 5. Customize Http.go (add custom route)
	httpSrc := mustRead("internal/product/controllers/http/Http.go")
	httpSrc = strings.Replace(httpSrc, `mux.HandleFunc("GET /products",`, `mux.HandleFunc("GET /product/custom-ping", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("custom-pong")) })`+"\n\t"+`mux.HandleFunc("GET /products",`, 1)
	mustWrite("internal/product/controllers/http/Http.go", httpSrc)

	// 6. Add custom non-Vitru package under internal/database importing moved models package!
	mustWrite("internal/database/db.go", `package database

import "example.com/custommvc/internal/product/models"

func DescribeProduct(p *models.Product) string {
	return p.Nama
}
`)

	// Preview must show Migrated files without modifying disk
	prevRes, err := MigrateProject(MigrateOptions{Dir: dir, TargetArch: "modular,cqrs,ddd", Apply: false})
	if err != nil {
		t.Fatalf("preview failed: %v", err)
	}
	if len(prevRes.Migrated) < 6 {
		t.Fatalf("expected >=6 migrated user files in preview, got %+v", prevRes.Migrated)
	}
	mdRaw := mustRead(DefaultMigrationPreviewFile)
	if !strings.Contains(mdRaw, "internal/product/models/Product.go` -> `modules/product/domain/Product.go") {
		t.Fatalf("preview missing migrated Product.go mapping:\n%s", mdRaw)
	}

	// Apply migration -> MUST preserve and reformat ALL user code and compile + pass all tests!
	applyRes, err := MigrateProject(MigrateOptions{Dir: dir, TargetArch: "modular,cqrs,ddd", Apply: true})
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if !applyRes.Applied || len(applyRes.Migrated) < 6 {
		t.Fatalf("unexpected apply result: %+v", applyRes)
	}

	// Verify user code preserved & reformatted at target paths
	checks := map[string][]string{
		"modules/product/domain/Product.go":                   {"package domain", "Tags", "[]string", "DiscountedPrice", "custom pricing rule"},
		"modules/product/domain/Category.go":                  {"package domain", "type Category struct"},
		"modules/product/domain/IProductRepository.go":        {"package domain", "FindByNama", "(*Product, error)"},
		"modules/product/infrastructure/ProductRepository.go": {"package infrastructure", "FindByNama", "formatRepoKey"},
		"modules/product/infrastructure/RepoHelper.go":        {"package infrastructure", "formatRepoKey"},
		"modules/product/application/ProductService.go":       {"package application", "LookupByNama"},
		"modules/product/presentation/Http.go":                {"package presentation", "/product/custom-ping"},
		"modules/product/domaintest/Custom_test.go":           {"package domaintest", "modules/product/domain", "DiscountedPrice"},
		"internal/database/db.go":                             {"package database", "example.com/custommvc/modules/product/domain", "*domain.Product"},
	}
	for rel, wants := range checks {
		content := mustRead(rel)
		for _, want := range wants {
			if !strings.Contains(content, want) {
				t.Fatalf("%s missing %q after migration:\n%s", rel, want, content)
			}
		}
	}

	runGo(t, dir, "build", "./...")
	runGo(t, dir, "vet", "./...")
	runGo(t, dir, "test", "-v", "./...")
}

func TestMigrateProject_PreservesCustomUserCode_ModularCQRSDDDToHexagonal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "customddd")
	if _, err := InitProject(InitOptions{Dir: dir, Arch: "modular,cqrs,ddd", Project: "example.com/customddd"}); err != nil {
		t.Fatal(err)
	}
	if _, err := InitModule(ModuleOptions{Dir: dir, Module: "product", Init: "crud", Attribute: "nama:string"}); err != nil {
		t.Fatal(err)
	}

	readF := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	writeF := func(rel, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Customize domain, repo interface (in domain/), repo impl, and CQRS Http.go
	writeF("modules/product/domain/Product.go", readF("modules/product/domain/Product.go")+"\nfunc (p *Product) TagLabel() string { return \"P:\" + p.Nama }\n")
	ifaceDDD := strings.Replace(readF("modules/product/domain/IProductRepository.go"), "Delete(ctx context.Context, uid string) error", "Delete(ctx context.Context, uid string) error\n\tCountAll(ctx context.Context) int", 1)
	if !strings.Contains(ifaceDDD, "CountAll") {
		t.Fatalf("failed to inject CountAll into IProductRepository.go:\n%s", ifaceDDD)
	}
	writeF("modules/product/domain/IProductRepository.go", ifaceDDD)
	writeF("modules/product/infrastructure/ProductRepository.go",
		readF("modules/product/infrastructure/ProductRepository.go")+"\nfunc (r *ProductRepository) CountAll(ctx context.Context) int { return len(r.items) }\n")
	writeF("modules/product/presentation/Http.go",
		strings.Replace(readF("modules/product/presentation/Http.go"), `mux.HandleFunc("GET /products"`, `mux.HandleFunc("GET /product/custom-cqrs", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })`+"\n\t"+`mux.HandleFunc("GET /products"`, 1))

	if _, err := MigrateProject(MigrateOptions{Dir: dir, TargetArch: "hexagonal", Apply: true}); err != nil {
		t.Fatalf("migrate ddd->hexagonal failed: %v", err)
	}

	// Verify split domain -> core/domain + core/ports, repo impl, and preserved CQRS Http.go all compile & pass tests!
	for rel, wants := range map[string][]string{
		"internal/core/domain/Product.go":                             {"package domain", "TagLabel"},
		"internal/core/ports/IProductRepository.go":                   {"package ports", "example.com/customddd/internal/core/domain", "*domain.Product", "CountAll"},
		"internal/adapters/secondary/repository/ProductRepository.go": {"package repository", "internal/core/ports", "CountAll"},
		"internal/adapters/primary/http/Http.go":                      {"package httpadapter", "/product/custom-cqrs"},
	} {
		content := readF(rel)
		for _, want := range wants {
			if !strings.Contains(content, want) {
				t.Fatalf("%s missing %q:\n%s", rel, want, content)
			}
		}
	}

	runGo(t, dir, "build", "./...")
	runGo(t, dir, "vet", "./...")
	runGo(t, dir, "test", "-v", "./...")
}

func TestMigrateProject_PreservesPureManualFlatMVCCode(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "manualmvc")
	if _, err := InitProject(InitOptions{Dir: dir, Arch: "mvc", Project: "example.com/manualmvc"}); err != nil {
		t.Fatal(err)
	}
	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Purely hand-written MVC code (no vitru --module ever run, no NewOrder/UpdateOrder constructors)
	mustWrite("internal/models/Order.go", `package models

type Order struct {
	ID    uint
	Code  string
	Items []string
}

func (o Order) Summary() string { return o.Code }
`)
	mustWrite("internal/services/OrderService.go", `package services

import "example.com/manualmvc/internal/models"

type OrderService struct{}

func (s *OrderService) Format(o *models.Order) string { return o.Summary() }
`)
	mustWrite("internal/controllers/http/Http.go", `package httpcontroller

import (
	"net/http"

	"example.com/manualmvc/internal/models"
	"example.com/manualmvc/internal/services"
)

func RegisterOrderRoutes(mux *http.ServeMux) {
	svc := &services.OrderService{}
	mux.HandleFunc("GET /manual-order", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(svc.Format(&models.Order{Code: "ORD-9"})))
	})
}
`)
	mustWrite("internal/database/db.go", `package database

import "example.com/manualmvc/internal/models"

func SaveOrder(o *models.Order) string { return o.Code }
`)

	if _, err := MigrateProject(MigrateOptions{Dir: dir, TargetArch: "modular,cqrs,ddd", Apply: true}); err != nil {
		t.Fatalf("migrate pure manual mvc -> modular,cqrs,ddd failed: %v", err)
	}

	for rel, want := range map[string]string{
		"modules/order/domain/Order.go":             "func (o Order) Summary() string",
		"modules/order/application/OrderService.go": "example.com/manualmvc/modules/order/domain",
		"modules/order/presentation/Http.go":        "example.com/manualmvc/modules/order/application",
		"internal/database/db.go":                   "example.com/manualmvc/modules/order/domain",
	} {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing migrated manual file %s: %v", rel, err)
		}
		if !strings.Contains(string(raw), want) {
			t.Fatalf("%s missing %q:\n%s", rel, want, string(raw))
		}
	}

	runGo(t, dir, "build", "./...")
	runGo(t, dir, "vet", "./...")
}

func TestMigrateProject_RoundTrip_MVCToModularCQRSDDDAndBackToMVC(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "roundtrip")
	if _, err := InitProject(InitOptions{Dir: dir, Arch: "mvc", Project: "OWK"}); err != nil {
		t.Fatal(err)
	}
	// Empty skeleton module `app` + real CRUD module `account` (reproduces UjiCoba layout).
	if _, err := InitModule(ModuleOptions{Dir: dir, Module: "app"}); err != nil {
		t.Fatal(err)
	}
	if _, err := InitModule(ModuleOptions{Dir: dir, Module: "account", Init: "crud"}); err != nil {
		t.Fatal(err)
	}

	// Simulate stale generated app/bootstrap.go & stale cmd/app/main.go from an earlier state.
	staleBootstrap := `// Code generated by vitru; DO NOT EDIT.
package app

import (
	"net/http"
	appHttp "OWK/internal/controllers/http"
	appInfra "OWK/internal/repositories"
	accountHttp "OWK/internal/account/controllers/http"
	accountInfra "OWK/internal/account/repositories"
)

func RegisterHTTP(router *http.ServeMux) error {
	appRepo := appInfra.NewAccountRepository()
	appHttp.ModuleAccount(router, appRepo)
	accountRepo := accountInfra.NewAccountRepository()
	accountHttp.ModuleAccount(router, accountRepo)
	return nil
}
`
	if err := os.WriteFile(filepath.Join(dir, "app/bootstrap.go"), []byte(staleBootstrap), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "cmd/app"), 0o755); err != nil {
		t.Fatal(err)
	}
	staleCmd := `package main

import (
	"context"
	"log"
	"os"

	cmdpres "OWK/internal/controllers/cmd"
	infra "OWK/internal/repositories"
)

func main() {
	repo := infra.NewAccountRepository()
	if err := cmdpres.RunAccountCLI(context.Background(), repo, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "cmd/app/main.go"), []byte(staleCmd), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Migrate mvc -> modular,cqrs,ddd
	if _, err := MigrateProject(MigrateOptions{Dir: dir, TargetArch: "modular,cqrs,ddd", Apply: true}); err != nil {
		t.Fatalf("migrate mvc -> modular,cqrs,ddd failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "internal")); !os.IsNotExist(err) {
		t.Fatalf("expected old empty internal/ directory to be completely pruned")
	}
	if _, err := os.Stat(filepath.Join(dir, "cmd/app/main.go")); !os.IsNotExist(err) {
		t.Fatalf("expected stale cmd/app/main.go to be removed")
	}
	runGo(t, dir, "build", "./...")
	runGo(t, dir, "test", "-v", "./...")

	// 2. Migrate back modular,cqrs,ddd -> mvc
	if _, err := MigrateProject(MigrateOptions{Dir: dir, TargetArch: "mvc", Apply: true}); err != nil {
		t.Fatalf("migrate modular,cqrs,ddd -> mvc failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "modules")); !os.IsNotExist(err) {
		t.Fatalf("expected old empty modules/ directory to be completely pruned")
	}
	if _, err := os.Stat(filepath.Join(dir, "common/mediator")); !os.IsNotExist(err) {
		t.Fatalf("expected old empty common/mediator/ directory to be completely pruned")
	}
	bs, err := os.ReadFile(filepath.Join(dir, "app/bootstrap.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(bs), "OWK/internal/controllers/http") || strings.Contains(string(bs), "OWK/internal/repositories") {
		t.Fatalf("app/bootstrap.go must not reference empty app packages:\n%s", string(bs))
	}
	runGo(t, dir, "build", "./...")
	runGo(t, dir, "vet", "./...")
	runGo(t, dir, "test", "-v", "./...")
}
