package generator

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adamf0/vitru/internal/config"
)

func runGo(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
}

func TestInitProject_BuildsCleanly(t *testing.T) {
	arches := []string{
		"modular,cqrs,ddd",
		"hexagonal",
		"onion",
		"clean",
		"microservices,cqrs,ddd",
	}

	for _, a := range arches {
		t.Run(a, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "sample")
			rep, err := InitProject(InitOptions{
				Dir:     dir,
				Arch:    a,
				Project: "example.com/sample",
			})
			if err != nil {
				t.Fatalf("InitProject(%q): %v", a, err)
			}
			if len(rep.Created) == 0 {
				t.Fatalf("expected created files")
			}

			cfg, err := config.Load(dir)
			if err != nil {
				t.Fatalf("config.Load: %v", err)
			}
			if cfg.Project != "example.com/sample" {
				t.Fatalf("project = %q", cfg.Project)
			}

			runGo(t, dir, "build", "./...")
		})
	}
}

func TestInitProject_AppendsFrameworkRequireToExistingGoMod(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "preexisting")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module OWK\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InitProject(InitOptions{
		Dir:     dir,
		Arch:    "mvc",
		HTTP:    "fiber",
		Project: "OWK",
	}); err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "github.com/gofiber/fiber/v2") {
		t.Fatalf("expected fiber require appended to existing go.mod, got:\n%s", string(raw))
	}
}
