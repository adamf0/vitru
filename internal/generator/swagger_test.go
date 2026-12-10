package generator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSwagger_AllFrameworksAndTopologies(t *testing.T) {
	cases := []struct {
		name     string
		arch     string
		httpFW   string
		module   string
		attrs    string
		specPath string
		needTidy bool
	}{
		{
			name:     "stdlib_modular_cqrs_ddd",
			arch:     "modular,cqrs,ddd",
			httpFW:   "stdlib",
			module:   "jenisfile",
			attrs:    "nama:string,ukuran:int,aktif:bool,tanggal:time",
			specPath: "docs/swagger.json",
		},
		{
			name:     "fiber_mvc",
			arch:     "mvc",
			httpFW:   "fiber",
			module:   "account",
			attrs:    "nama:string,email:string",
			specPath: "docs/swagger.json",
			needTidy: true,
		},
		{
			name:     "gin_microkernel",
			arch:     "microkernel",
			httpFW:   "gin",
			module:   "billing",
			attrs:    "code:string,total:float64",
			specPath: "docs/swagger.json",
			needTidy: true,
		},
		{
			name:     "echo_microservices",
			arch:     "microservices,cqrs",
			httpFW:   "echo",
			module:   "order",
			attrs:    "ref:string",
			specPath: "services/order/docs/swagger.json",
			needTidy: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), tc.name)
			if _, err := InitProject(InitOptions{
				Dir:     dir,
				Arch:    tc.arch,
				HTTP:    tc.httpFW,
				Project: "example.com/" + tc.name,
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := InitModule(ModuleOptions{
				Dir:       dir,
				Module:    tc.module,
				Attribute: tc.attrs,
				Init:      "crud",
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := GenerateSwagger(SwaggerOptions{Dir: dir}); err != nil {
				t.Fatalf("GenerateSwagger failed: %v", err)
			}

			raw, err := os.ReadFile(filepath.Join(dir, tc.specPath))
			if err != nil {
				t.Fatalf("read %s: %v", tc.specPath, err)
			}
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("invalid swagger.json: %v", err)
			}
			if doc["openapi"] != "3.0.3" {
				t.Fatalf("expected openapi 3.0.3, got %v", doc["openapi"])
			}
			paths, _ := doc["paths"].(map[string]any)
			if len(paths) < 3 {
				t.Fatalf("expected CRUD paths in swagger.json, got %+v", paths)
			}

			if tc.needTidy {
				runGo(t, dir, "mod", "tidy")
			}
			runGo(t, dir, "build", "./...")
			runGo(t, dir, "vet", "./...")
			runGo(t, dir, "test", "-v", "./...")
		})
	}
}
