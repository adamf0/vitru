package generator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitModule_RejectsArchMismatchWithMigrateGuidance(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mvcapp")
	if _, err := InitProject(InitOptions{
		Dir:     dir,
		Arch:    "mvc",
		Project: "example.com/mvcapp",
	}); err != nil {
		t.Fatal(err)
	}

	// Same arch (or omitted --arch) succeeds
	if _, err := InitModule(ModuleOptions{Dir: dir, Module: "jenisfile"}); err != nil {
		t.Fatalf("expected InitModule with saved project arch to succeed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "internal/jenisfile/models/.gitkeep")); err != nil {
		t.Fatalf("expected mvc skeleton dir: %v", err)
	}

	// Different --arch MUST fail and suggest `vitru migrate`
	_, err := InitModule(ModuleOptions{Dir: dir, Module: "billing", Arch: "modular"})
	if err == nil {
		t.Fatal("expected error when creating module with different --arch")
	}
	for _, want := range []string{"vitru migrate --arch=modular --preview", "vitru migrate --arch=modular --apply"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q:\n%v", want, err)
		}
	}

	// Re-running init with different --arch without --force also suggests migrate
	_, err = InitProject(InitOptions{Dir: dir, Arch: "modular", Project: "example.com/mvcapp"})
	if err == nil || !strings.Contains(err.Error(), "vitru migrate --arch=modular") {
		t.Fatalf("expected migrate guidance on re-init mismatch, got: %v", err)
	}
}
