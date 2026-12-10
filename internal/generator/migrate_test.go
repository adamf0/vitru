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
			module:     "jenisfile",
			domain:     "JenisFile",
			attrs:      "nama:string",
			wantOldRel: "internal/jenisfile/controllers/http/Http.go",
			wantNewRel: "modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommandHandler.go",
		},
		{
			name:       "modular_cqrs_ddd_to_hexagonal",
			fromArch:   "modular,cqrs,ddd",
			toArch:     "hexagonal",
			module:     "jenisfile",
			domain:     "JenisFile",
			attrs:      "nama:string",
			wantOldRel: "modules/jenisfile/domain/JenisFile.go",
			wantNewRel: "internal/core/domain/JenisFile.go",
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
