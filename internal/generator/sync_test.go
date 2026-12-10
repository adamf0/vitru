package generator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adamf0/vitru/internal/config"
)

func TestSyncProject_ManualFlatMVCAndNamedModule(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mvcapp")
	if _, err := InitProject(InitOptions{
		Dir:     dir,
		Arch:    "mvc",
		Project: "example.com/mvcapp",
		Swagger: true,
	}); err != nil {
		t.Fatalf("InitProject: %v", err)
	}

	// Idempotent on freshly initialized project.
	res0, err := SyncProject(SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("SyncProject initial: %v", err)
	}
	if res0.Changed {
		t.Fatalf("expected no changes on clean init, got %+v", res0)
	}

	// Manually create a root-level MVC domain, repository, and HTTP controller (like in a flat MVC project).
	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	mustWrite("internal/models/Order.go", `package models

type Order struct {
	ID     uint
	UUID   string
	Code   string
	Total  float64
	Tags   []string
	Note   *string
	secret string
}
`)
	mustWrite("internal/repositories/OrderRepository.go", `package repositories

type OrderRepository struct{}
`)
	mustWrite("internal/controllers/http/Http.go", `package httpcontroller

func Register() {}
`)
	// Also create a manually added flat named module internal/billing/models/Invoice.go
	// and a stray non-layer helper dir internal/utils/helper.go (should be ignored).
	mustWrite("internal/billing/models/Invoice.go", `package models

type Invoice struct {
	Number string
	Paid   bool
}
`)
	mustWrite("internal/utils/helper.go", `package utils

type Helper struct{ X int }
`)

	// Record app/bootstrap.go content to verify SyncProject never overwrites user/bootstrap code.
	bootstrapPath := filepath.Join(dir, "app", "bootstrap.go")
	customBootstrap := "// manual marker\n"
	origBootstrap, err := os.ReadFile(bootstrapPath)
	if err != nil {
		t.Fatalf("read bootstrap: %v", err)
	}
	if err := os.WriteFile(bootstrapPath, append([]byte(customBootstrap), origBootstrap...), 0o644); err != nil {
		t.Fatalf("write bootstrap marker: %v", err)
	}

	res, err := SyncProject(SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("SyncProject: %v", err)
	}
	if !res.Changed {
		t.Fatalf("expected Changed=true")
	}
	if !res.SwaggerRefreshed {
		t.Fatalf("expected SwaggerRefreshed=true when swagger is enabled")
	}

	// Verify bootstrap.go was NOT overwritten by SyncProject.
	afterBootstrap, err := os.ReadFile(bootstrapPath)
	if err != nil || !strings.HasPrefix(string(afterBootstrap), customBootstrap) {
		t.Fatalf("SyncProject must not overwrite app/bootstrap.go")
	}

	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.FindModule("utils") != nil {
		t.Fatalf("non-layer helper dir internal/utils should not be added as a module")
	}

	appMod := cfg.FindModule("app")
	if appMod == nil {
		t.Fatalf("expected root flat module 'app' in .vitru.json, got %+v", cfg.Modules)
	}
	order := appMod.FindDomain("Order")
	if order == nil {
		t.Fatalf("expected domain Order in module app, got %+v", appMod.Domains)
	}
	if len(order.Attributes) != 4 || order.Attributes[0].Name != "Code" || order.Attributes[2].Type != "[]string" || order.Attributes[3].Type != "*string" {
		t.Fatalf("unexpected Order attributes: %+v", order.Attributes)
	}
	if len(appMod.Repos) != 1 || appMod.Repos[0].Name != "Order" {
		t.Fatalf("expected Order repo, got %+v", appMod.Repos)
	}
	if len(appMod.Presentations) != 1 || appMod.Presentations[0] != "http" {
		t.Fatalf("expected http presentation, got %+v", appMod.Presentations)
	}

	billing := cfg.FindModule("billing")
	if billing == nil || billing.FindDomain("Invoice") == nil {
		t.Fatalf("expected manually added billing module with Invoice domain, got %+v", cfg.Modules)
	}

	// Verify Swagger docs/swagger.json picked up the new Order route.
	swagRaw, err := os.ReadFile(filepath.Join(dir, "docs", "swagger.json"))
	if err != nil || !strings.Contains(string(swagRaw), "/order/health") {
		t.Fatalf("expected refreshed swagger.json to mention /order/health, got err=%v", err)
	}

	// Second sync with no file edits must be idempotent.
	res2, err := SyncProject(SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("SyncProject second run: %v", err)
	}
	if res2.Changed || res2.SwaggerRefreshed {
		t.Fatalf("expected idempotent second sync, got %+v", res2)
	}
}

func TestSyncProject_PreservesCRUDChecksumsAndDetectsManualEdits(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "modapp")
	if _, err := InitProject(InitOptions{
		Dir:     dir,
		Arch:    "modular,cqrs,ddd",
		Project: "example.com/modapp",
	}); err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	if _, err := InitModule(ModuleOptions{
		Dir:       dir,
		Module:    "account",
		Init:      "crud",
		Attribute: "nama:string",
	}); err != nil {
		t.Fatalf("InitModule: %v", err)
	}

	// Sync right after Vitru generation should be a complete no-op.
	res0, err := SyncProject(SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("SyncProject no-op: %v", err)
	}
	if res0.Changed {
		t.Fatalf("expected no change right after InitModule, got %+v", res0)
	}

	cfgBefore, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	origChecksums := len(cfgBefore.FindModule("account").CRUDChecksums)
	if origChecksums == 0 {
		t.Fatalf("expected non-empty CRUDChecksums")
	}

	// Manually edit Account.go to add Email field, AND manually modify Http.go.
	accPath := filepath.Join(dir, "modules", "account", "domain", "Account.go")
	rawAcc, err := os.ReadFile(accPath)
	if err != nil {
		t.Fatalf("read Account.go: %v", err)
	}
	editedAcc := strings.Replace(string(rawAcc), "Nama string", "Nama  string\n\tEmail string", 1)
	if err := os.WriteFile(accPath, []byte(editedAcc), 0o644); err != nil {
		t.Fatalf("write Account.go: %v", err)
	}

	httpPath := filepath.Join(dir, "modules", "account", "presentation", "Http.go")
	rawHTTP, err := os.ReadFile(httpPath)
	if err != nil {
		t.Fatalf("read Http.go: %v", err)
	}
	if err := os.WriteFile(httpPath, append(rawHTTP, []byte("\n// custom route edit\n")...), 0o644); err != nil {
		t.Fatalf("write Http.go: %v", err)
	}

	// Run SyncProject: should update Account attributes in .vitru.json while PRESERVING CRUDChecksums.
	res, err := SyncProject(SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("SyncProject after edit: %v", err)
	}
	if !res.Changed || len(res.DomainsUpdated) != 1 || res.DomainsUpdated[0] != "account.Account" {
		t.Fatalf("expected account.Account in DomainsUpdated, got %+v", res)
	}

	cfgAfter, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load after: %v", err)
	}
	accMod := cfgAfter.FindModule("account")
	if len(accMod.CRUDChecksums) != origChecksums {
		t.Fatalf("CRUDChecksums count changed: %d -> %d", origChecksums, len(accMod.CRUDChecksums))
	}
	if len(accMod.Domains) != 1 || len(accMod.Domains[0].Attributes) != 2 || accMod.Domains[0].Attributes[1].Name != "Email" {
		t.Fatalf("expected Email attribute synced, got %+v", accMod.Domains)
	}

	// Verify --update-crud STILL refuses because Http.go was tampered with!
	if _, err := UpdateCRUD(UpdateCRUDOptions{Dir: dir, Module: "account"}); err == nil || !strings.Contains(err.Error(), "modified manually") {
		t.Fatalf("expected UpdateCRUD to still reject tampered Http.go after sync, got err=%v", err)
	}
}
