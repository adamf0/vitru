package generator

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreatePresentation_HTTPAndCMD_AllArchitectures(t *testing.T) {
	cases := []struct {
		name   string
		arch   string
		module string
		domain string
		attrs  string
		cmdPkg string
	}{
		{
			name:   "modular_cqrs_ddd",
			arch:   "modular,cqrs,ddd",
			module: "jenisfile",
			domain: "JenisFile",
			attrs:  "nama:string,ukuran:int,aktif:bool,tanggal:time",
			cmdPkg: "./cmd/jenisfile",
		},
		{
			name:   "hexagonal",
			arch:   "hexagonal",
			module: "",
			domain: "Invoice",
			attrs:  "code:string,amount:float64",
			cmdPkg: "./cmd/app",
		},
		{
			name:   "onion",
			arch:   "union",
			module: "",
			domain: "Article",
			attrs:  "title:string",
			cmdPkg: "./cmd/app",
		},
		{
			name:   "clean",
			arch:   "clean",
			module: "",
			domain: "Customer",
			attrs:  "name:string,age:int",
			cmdPkg: "./cmd/app",
		},
		{
			name:   "microservices_cqrs_ddd",
			arch:   "microservices,cqrs,ddd",
			module: "catalog",
			domain: "Product",
			attrs:  "sku:string,stock:int",
			cmdPkg: "./services/catalog/cmd/cli",
		},
		{
			name:   "modular_hexagonal_cqrs",
			arch:   "modular,hexagonal,cqrs",
			module: "inventory",
			domain: "Warehouse",
			attrs:  "location:string",
			cmdPkg: "./cmd/inventory",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), tc.name)
			if _, err := InitProject(InitOptions{Dir: dir, Arch: tc.arch, Project: "example.com/" + tc.name}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateDomain(DomainOptions{Dir: dir, Module: tc.module, Name: tc.domain, Attribute: tc.attrs}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateRepo(RepoOptions{Dir: dir, Module: tc.module, Name: tc.domain, Domain: tc.domain, Init: "crud"}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreatePresentation(PresentationOptions{Dir: dir, Module: tc.module, Kinds: "http,cmd", Domain: tc.domain}); err != nil {
				t.Fatal(err)
			}

			runGo(t, dir, "build", "./...")
			runGo(t, dir, "test", "-v", "./...")

			// Smoke-test the generated CLI entrypoint itself!
			cmd := exec.Command("go", "run", tc.cmdPkg, "list")
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go run %s list failed: %v\n%s", tc.cmdPkg, err, string(out))
			}
			if !strings.Contains(string(out), `"total":0`) {
				t.Fatalf("unexpected CLI output: %s", string(out))
			}
		})
	}
}

func TestSingleAndNewArchitectures(t *testing.T) {
	cases := []struct {
		name   string
		arch   string
		module string
		domain string
		attrs  string
		cmdPkg string
	}{
		{"single_microservices", "microservices", "order", "Order", "code:string", "./services/order/cmd/cli"},
		{"single_cqrs", "cqrs", "", "Task", "title:string", "./cmd/app"},
		{"single_ddd", "ddd", "", "Account", "email:string", "./cmd/app"},
		{"single_vertical", "vertical", "", "Catalog", "name:string,price:int", "./cmd/app"},
		{"single_ntier", "n-tier", "", "Employee", "name:string", "./cmd/app"},
		{"single_mvc", "mvc", "", "Post", "title:string,published:bool", "./cmd/app"},
		{"single_event_driven", "event-driven", "", "Shipment", "tracking:string", "./cmd/app"},
		{"single_microkernel", "microkernel", "billing", "Invoice", "number:string,total:int", "./cmd/billing"},
		{"vertical_cqrs", "vertical,cqrs", "catalog", "Item", "sku:string", "./cmd/catalog"},
		{"microkernel_hexagonal_eda", "microkernel,hexagonal,event-driven", "notify", "Alert", "message:string", "./cmd/notify"},
		{"microservices_cqrs_eda", "microservices,cqrs,event-driven", "payment", "Payment", "ref:string", "./services/payment/cmd/cli"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), tc.name)
			if _, err := InitProject(InitOptions{Dir: dir, Arch: tc.arch, Project: "example.com/" + tc.name}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateDomain(DomainOptions{Dir: dir, Module: tc.module, Name: tc.domain, Attribute: tc.attrs}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateRepo(RepoOptions{Dir: dir, Module: tc.module, Name: tc.domain, Domain: tc.domain, Init: "crud"}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreatePresentation(PresentationOptions{Dir: dir, Module: tc.module, Kinds: "http,cmd", Domain: tc.domain}); err != nil {
				t.Fatal(err)
			}

			runGo(t, dir, "build", "./...")
			runGo(t, dir, "vet", "./...")
			runGo(t, dir, "test", "-v", "./...")

			cmd := exec.Command("go", "run", tc.cmdPkg, "list")
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go run %s list failed: %v\n%s", tc.cmdPkg, err, string(out))
			}
			if !strings.Contains(string(out), `"total":0`) {
				t.Fatalf("unexpected CLI output: %s", string(out))
			}
		})
	}
}
