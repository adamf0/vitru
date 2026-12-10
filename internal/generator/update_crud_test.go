package generator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateCRUD_SyncsEditedDomainAndBlocksModifiedCRUD(t *testing.T) {
	t.Run("mvc manual domain struct edit syncs CRUD then blocks after CRUD edit", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "mvcupdate")
		if _, err := InitProject(InitOptions{Dir: dir, Arch: "mvc", Project: "example.com/mvcupdate"}); err != nil {
			t.Fatal(err)
		}
		if _, err := InitModule(ModuleOptions{Dir: dir, Module: "account", Init: "crud", Attribute: "nama:string"}); err != nil {
			t.Fatal(err)
		}

		// User manually edits Account.go struct to add Email string and Age int
		domPath := filepath.Join(dir, "internal/account/models/Account.go")
		raw, err := os.ReadFile(domPath)
		if err != nil {
			t.Fatal(err)
		}
		edited := strings.Replace(
			string(raw),
			"Nama string `json:\"nama\"`",
			"Nama string `json:\"nama\"`\n\tEmail string `json:\"email\"`\n\tAge int `json:\"age\"`",
			1,
		)
		if err := os.WriteFile(domPath, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}

		// UpdateCRUD succeeds because CRUD files were untouched
		if _, err := UpdateCRUD(UpdateCRUDOptions{Dir: dir, Module: "account"}); err != nil {
			t.Fatalf("UpdateCRUD failed: %v", err)
		}

		// Verify new fields propagated to Service & HTTP handler
		svcRaw, _ := os.ReadFile(filepath.Join(dir, "internal/account/services/AccountService.go"))
		if !strings.Contains(string(svcRaw), "email string") || !strings.Contains(string(svcRaw), "age int") {
			t.Fatalf("expected updated attributes in AccountService.go:\n%s", string(svcRaw))
		}
		httpRaw, _ := os.ReadFile(filepath.Join(dir, "internal/account/controllers/http/Http.go"))
		if !strings.Contains(string(httpRaw), `json:"email"`) || !strings.Contains(string(httpRaw), `json:"age"`) {
			t.Fatalf("expected updated attributes in Http.go:\n%s", string(httpRaw))
		}

		runGo(t, dir, "build", "./...")
		runGo(t, dir, "vet", "./...")
		runGo(t, dir, "test", "-v", "./...")

		// Now user manually modifies a CRUD file (AccountService.go)
		svcPath := filepath.Join(dir, "internal/account/services/AccountService.go")
		if err := os.WriteFile(svcPath, append(svcRaw, []byte("\n// custom business edit\n")...), 0o644); err != nil {
			t.Fatal(err)
		}

		// UpdateCRUD MUST refuse and report the modified file!
		_, err = UpdateCRUD(UpdateCRUDOptions{Dir: dir, Module: "account"})
		if err == nil {
			t.Fatal("expected UpdateCRUD to fail when CRUD file was modified")
		}
		if !strings.Contains(err.Error(), "internal/account/services/AccountService.go") {
			t.Fatalf("expected modified file path in error, got: %v", err)
		}
	})

	t.Run("modular cqrs ddd preserves custom domain logic when constructors match", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "modupdate")
		if _, err := InitProject(InitOptions{Dir: dir, Arch: "modular,cqrs,ddd", Project: "example.com/myapp"}); err != nil {
			t.Fatal(err)
		}
		if _, err := InitModule(ModuleOptions{Dir: dir, Module: "jenisfile", Domain: "JenisFile", Init: "crud", Attribute: "nama:string"}); err != nil {
			t.Fatal(err)
		}

		// User updates domain with --create-domain --force AND adds a custom comment/rule inside JenisFile.go
		if _, err := CreateDomain(DomainOptions{
			Dir:       dir,
			Module:    "jenisfile",
			Name:      "JenisFile",
			Attribute: "nama:string,ukuran:int",
			Force:     true,
		}); err != nil {
			t.Fatal(err)
		}
		domPath := filepath.Join(dir, "modules/jenisfile/domain/JenisFile.go")
		domRaw, _ := os.ReadFile(domPath)
		marker := "// custom domain invariant preserved"
		if err := os.WriteFile(domPath, append(domRaw, []byte("\n"+marker+"\n")...), 0o644); err != nil {
			t.Fatal(err)
		}

		if _, err := UpdateCRUD(UpdateCRUDOptions{Dir: dir, Module: "jenisfile"}); err != nil {
			t.Fatalf("UpdateCRUD failed: %v", err)
		}

		// Custom domain file was preserved because constructors already matched struct fields
		afterDom, _ := os.ReadFile(domPath)
		if !strings.Contains(string(afterDom), marker) {
			t.Fatalf("expected custom domain file to be preserved")
		}

		// CQRS command & HTTP now include Ukuran int
		cmdRaw, _ := os.ReadFile(filepath.Join(dir, "modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommand.go"))
		if !strings.Contains(string(cmdRaw), "Ukuran int") {
			t.Fatalf("expected Ukuran int in CreateJenisFileCommand.go:\n%s", string(cmdRaw))
		}

		runGo(t, dir, "build", "./...")
		runGo(t, dir, "vet", "./...")
		runGo(t, dir, "test", "-v", "./...")

		// Modifying a CQRS handler blocks subsequent UpdateCRUD
		hPath := filepath.Join(dir, "modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommandHandler.go")
		hRaw, _ := os.ReadFile(hPath)
		if err := os.WriteFile(hPath, append(hRaw, []byte("\n// edited handler\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := UpdateCRUD(UpdateCRUDOptions{Dir: dir, Module: "jenisfile"}); err == nil || !strings.Contains(err.Error(), "CreateJenisFileCommandHandler.go") {
			t.Fatalf("expected refusal naming edited handler, got: %v", err)
		}
	})
}
