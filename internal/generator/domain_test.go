package generator

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseAttributes(t *testing.T) {
	attrs, err := ParseAttributes("nama,ukuran:int,aktif:bool,created_at:time")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(attrs) != 4 || attrs[0].Name != "Nama" || attrs[0].Type != "string" || attrs[3].Type != "time.Time" {
		t.Fatalf("unexpected attrs: %+v", attrs)
	}

	if _, err := ParseAttributes("1,2,3"); err == nil {
		t.Fatal("expected error for numeric-only attribute names")
	}
	if _, err := ParseAttributes("uuid:string"); err == nil {
		t.Fatal("expected error for reserved attribute uuid")
	}
	if _, err := ParseAttributes("nama:string,nama:int"); err == nil {
		t.Fatal("expected error for duplicate attribute")
	}
}

func TestCreateDomain_ModularCQRSDDD_And_Clean(t *testing.T) {
	t.Run("modular,cqrs,ddd", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "app")
		if _, err := InitProject(InitOptions{Dir: dir, Arch: "modular,cqrs,ddd", Project: "example.com/myapp"}); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateDomain(DomainOptions{
			Dir:       dir,
			Module:    "jenisfile",
			Name:      "JenisFile",
			Attribute: "nama:string,ukuran:int,aktif:bool,tanggal:time",
		}); err != nil {
			t.Fatal(err)
		}

		expectedFiles := []string{
			"modules/jenisfile/domain/JenisFile.go",
			"modules/jenisfile/domain/JenisFileErrors.go",
			"modules/jenisfile/event/JenisFileCreatedEvent.go",
			"modules/jenisfile/event/JenisFileUpdatedEvent.go",
			"modules/jenisfile/domaintest/JenisFile_test.go",
		}
		for _, f := range expectedFiles {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Fatalf("expected file %s: %v", f, err)
			}
		}

		// Duplicate create without --force must fail
		if _, err := CreateDomain(DomainOptions{
			Dir:    dir,
			Module: "jenisfile",
			Name:   "JenisFile",
		}); err == nil {
			t.Fatal("expected overwrite protection error")
		}

		// Extra custom event
		if _, err := CreateEvent(EventOptions{
			Dir:    dir,
			Module: "jenisfile",
			Name:   "JenisFileArchived",
			Domain: "JenisFile",
		}); err != nil {
			t.Fatal(err)
		}

		runGo(t, dir, "test", "-v", "./...")
	})

	t.Run("clean without ddd", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "cleanapp")
		if _, err := InitProject(InitOptions{Dir: dir, Arch: "clean", Project: "example.com/cleanapp"}); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateDomain(DomainOptions{
			Dir:       dir,
			Name:      "Product",
			Attribute: "title,price:float64",
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "internal/entity/Product.go")); err != nil {
			t.Fatalf("expected clean entity file: %v", err)
		}
		runGo(t, dir, "test", "-v", "./...")
	})
}
