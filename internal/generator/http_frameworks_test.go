package generator

import (
	"path/filepath"
	"testing"
)

func TestHTTPFrameworks_FiberGinEcho(t *testing.T) {
	cases := []struct {
		name      string
		arch      string
		httpFW    string
		module    string
		attrs     string
		migrateTo string
	}{
		{
			name:      "fiber_modular_cqrs_ddd",
			arch:      "modular,cqrs,ddd",
			httpFW:    "fiber",
			module:    "jenisfile",
			attrs:     "nama:string,ukuran:int",
			migrateTo: "hexagonal",
		},
		{
			name:   "gin_mvc_zero_attrs",
			arch:   "mvc",
			httpFW: "gin",
			module: "account",
			attrs:  "",
		},
		{
			name:   "echo_microkernel_event_driven",
			arch:   "microkernel,event-driven",
			httpFW: "echo",
			module: "billing",
			attrs:  "code:string,total:int",
		},
		{
			name:   "fiber_microservices",
			arch:   "microservices",
			httpFW: "fiber",
			module: "order",
			attrs:  "ref:string",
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

			runGo(t, dir, "mod", "tidy")
			runGo(t, dir, "build", "./...")
			runGo(t, dir, "vet", "./...")
			runGo(t, dir, "test", "-v", "./...")

			if tc.migrateTo != "" {
				if _, err := MigrateProject(MigrateOptions{
					Dir:        dir,
					TargetArch: tc.migrateTo,
					Apply:      true,
				}); err != nil {
					t.Fatalf("migrate %s -> %s failed: %v", tc.arch, tc.migrateTo, err)
				}
				runGo(t, dir, "mod", "tidy")
				runGo(t, dir, "build", "./...")
				runGo(t, dir, "vet", "./...")
				runGo(t, dir, "test", "-v", "./...")
			}
		})
	}
}
