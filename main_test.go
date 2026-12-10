package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildTestBinary(t *testing.T) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "vitru")
	build := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build vitru binary failed: %v\n%s", err, string(out))
	}
	return binPath
}

func TestCLI_EndToEnd_UserWorkflow(t *testing.T) {
	binPath := buildTestBinary(t)

	projDir := filepath.Join(t.TempDir(), "myapp")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	runCLI := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(binPath, args...)
		cmd.Dir = projDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("vitru %v failed: %v\n%s", args, err, string(out))
		}
		return string(out)
	}

	// Exact workflow using explicit `init` + standalone `--module=...` skeleton
	runCLI("init", "--arch=modular,cqrs,ddd", "--project=example.com/myapp")
	runCLI("--module=jenisfile")
	runCLI("--module=jenisfile", "--create-domain", "JenisFile", "attribute=nama:string,deskripsi:string")
	runCLI("--module=jenisfile", "--create-repo=JenisFile", "--domain=JenisFile", "--init=crud")
	runCLI("--module=jenisfile", "--create-presentation=http,cmd")

	// Second module in the same modular project
	runCLI("--module=user")
	runCLI("--module=user", "--create-domain=User", "--attribute=email:string,aktif:bool")
	runCLI("--module=user", "--create-repo=User", "--domain=User", "--init=crud")
	runCLI("--module=user", "--create-presentation=http")

	// Third module with skeleton presentation (no repo/crud)
	runCLI("--module=health", "--create-presentation=http,cmd")

	statusOut := runCLI("status")
	for _, want := range []string{"example.com/myapp", "modular,cqrs,ddd", "jenisfile", "user", "health"} {
		if !strings.Contains(statusOut, want) {
			t.Fatalf("status output missing %q:\n%s", want, statusOut)
		}
	}

	expectedPaths := []string{
		"common/domain/Entity.go",
		"common/domain/Error.go",
		"common/domain/Result.go",
		"common/domain/Paged.go",
		"common/domain/SearchFilter.go",
		"common/domain/IDomainEvent.go",
		"common/mediator/Mediator.go",
		"modules/jenisfile/domain/JenisFile.go",
		"modules/jenisfile/domain/JenisFileErrors.go",
		"modules/jenisfile/domain/IJenisFileRepository.go",
		"modules/jenisfile/event/JenisFileCreatedEvent.go",
		"modules/jenisfile/event/JenisFileUpdatedEvent.go",
		"modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommand.go",
		"modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommandHandler.go",
		"modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommandValidation.go",
		"modules/jenisfile/application/UpdateJenisFile/UpdateJenisFileCommand.go",
		"modules/jenisfile/application/UpdateJenisFile/UpdateJenisFileCommandHandler.go",
		"modules/jenisfile/application/UpdateJenisFile/UpdateJenisFileCommandValidation.go",
		"modules/jenisfile/application/DeleteJenisFile/DeleteJenisFileCommand.go",
		"modules/jenisfile/application/DeleteJenisFile/DeleteJenisFileCommandHandler.go",
		"modules/jenisfile/application/DeleteJenisFile/DeleteJenisFileCommandValidation.go",
		"modules/jenisfile/application/GetJenisFile/GetJenisFileByUuidQuery.go",
		"modules/jenisfile/application/GetJenisFile/GetJenisFileByUuidQueryHandler.go",
		"modules/jenisfile/application/GetAllJenisFiles/GetAllJenisFilesQuery.go",
		"modules/jenisfile/application/GetAllJenisFiles/GetAllJenisFilesQueryHandler.go",
		"modules/jenisfile/infrastructure/JenisFileRepository.go",
		"modules/jenisfile/infrastructure/JenisFileMediator.go",
		"modules/jenisfile/presentation/Http.go",
		"modules/jenisfile/presentation/Cmd.go",
		"modules/jenisfile/domaintest/JenisFile_test.go",
		"modules/jenisfile/applicationtest/JenisFileApplication_test.go",
		"cmd/jenisfile/main.go",
		"app/bootstrap.go",
		"main.go",
	}
	for _, p := range expectedPaths {
		if _, err := os.Stat(filepath.Join(projDir, p)); err != nil {
			t.Fatalf("missing expected generated path %s: %v", p, err)
		}
	}

	for _, goArgs := range [][]string{{"build", "./..."}, {"vet", "./..."}, {"test", "-v", "./..."}} {
		cmd := exec.Command("go", goArgs...)
		cmd.Dir = projDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated project `go %v` failed: %v\n%s", goArgs, err, string(out))
		}
	}

	cliCmd := exec.Command("go", "run", "./cmd/jenisfile", "create", "--nama=PDF", "--deskripsi=Dokumen")
	cliCmd.Dir = projDir
	out, err := cliCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated cmd create failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), `"uuid"`) {
		t.Fatalf("expected uuid json output, got: %s", string(out))
	}
}

func TestCLI_EndToEnd_ArchMismatchAndMigratePreviewApply(t *testing.T) {
	binPath := buildTestBinary(t)
	projDir := filepath.Join(t.TempDir(), "shop")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	runOK := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(binPath, args...)
		cmd.Dir = projDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("vitru %v failed: %v\n%s", args, err, string(out))
		}
		return string(out)
	}

	// 1. Init with mvc and scaffold a full CRUD module in one command (`--module=account --init=crud`)
	runOK("init", "--arch=mvc", "--project=example.com/shop")
	runOK("--module=account", "--init=crud")
	for _, rel := range []string{
		"internal/account/models/Account.go",
		"internal/account/services/AccountService.go",
		"internal/account/repositories/AccountRepository.go",
		"internal/account/controllers/http/Http.go",
		"internal/account/controllers/cmd/Cmd.go",
		"cmd/account/main.go",
	} {
		if _, err := os.Stat(filepath.Join(projDir, rel)); err != nil {
			t.Fatalf("expected %s from `--module=account --init=crud`: %v", rel, err)
		}
	}

	// 2. Attempting to create a module with a different --arch=modular MUST fail with migrate guidance
	cmd := exec.Command(binPath, "--module=jenisfile", "--arch=modular")
	cmd.Dir = projDir
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected failure for mismatched --arch=modular on mvc project, got:\n%s", string(out))
	}
	errOut := string(out)
	for _, want := range []string{"vitru migrate --arch=modular --preview", "vitru migrate --arch=modular --apply"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("expected guidance %q in error output:\n%s", want, errOut)
		}
	}

	// 3. Preview migration -> writes migration-preview.md with Before & After trees without mutating project
	prevOut := runOK("migrate", "--arch=modular", "--preview")
	if !strings.Contains(prevOut, "migration-preview.md") {
		t.Fatalf("expected preview output to mention migration-preview.md:\n%s", prevOut)
	}
	mdRaw, err := os.ReadFile(filepath.Join(projDir, "migration-preview.md"))
	if err != nil {
		t.Fatalf("missing migration-preview.md: %v", err)
	}
	md := string(mdRaw)
	for _, want := range []string{"## Sebelum (`mvc`)", "## Sesudah (`modular`)", "internal/", "modules/", "Account.go"} {
		if !strings.Contains(md, want) {
			t.Fatalf("migration-preview.md missing %q:\n%s", want, md)
		}
	}
	if _, err := os.Stat(filepath.Join(projDir, "internal/account/models/Account.go")); err != nil {
		t.Fatalf("preview mode should not modify existing files: %v", err)
	}

	// 4. Apply migration -> migrates whole project to modular and builds/tests cleanly
	runOK("migrate", "--arch=modular", "--apply")
	if _, err := os.Stat(filepath.Join(projDir, "modules/account/domain/Account.go")); err != nil {
		t.Fatalf("expected migrated modular domain file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projDir, "internal/account/models/Account.go")); !os.IsNotExist(err) {
		t.Fatalf("expected old mvc file to be removed")
	}

	for _, goArgs := range [][]string{{"build", "./..."}, {"vet", "./..."}, {"test", "-v", "./..."}} {
		c := exec.Command("go", goArgs...)
		c.Dir = projDir
		if o, err := c.CombinedOutput(); err != nil {
			t.Fatalf("migrated project `go %v` failed: %v\n%s", goArgs, err, string(o))
		}
	}
}

func TestCLI_EndToEnd_InteractiveInitWizard(t *testing.T) {
	binPath := buildTestBinary(t)
	projDir := filepath.Join(t.TempDir(), "interactiveapp")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate running `vitru init` and answering: project, arch=mvc, framework=2 (fiber)
	cmd := exec.Command(binPath, "init")
	cmd.Dir = projDir
	cmd.Stdin = strings.NewReader("example.com/interactiveapp\nmvc\n2\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("interactive `vitru init` failed: %v\n%s", err, string(out))
	}
	outStr := string(out)
	for _, want := range []string{"Pilih arsitektur", "Perlu pakai HTTP framework?", "go mod tidy"} {
		if !strings.Contains(outStr, want) {
			t.Fatalf("interactive init output missing %q:\n%s", want, outStr)
		}
	}

	// Verify status reports mvc + fiber
	st := exec.Command(binPath, "status")
	st.Dir = projDir
	stOut, err := st.CombinedOutput()
	if err != nil {
		t.Fatalf("status failed: %v\n%s", err, string(stOut))
	}
	if !strings.Contains(string(stOut), "HTTP      : fiber") || !strings.Contains(string(stOut), "Arch      : mvc") {
		t.Fatalf("unexpected status output:\n%s", string(stOut))
	}

	// Generate CRUD module and verify Fiber compiles and passes tests
	gen := exec.Command(binPath, "--module=account", "--init=crud", "attribute=nama:string")
	gen.Dir = projDir
	if gOut, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("generate CRUD failed: %v\n%s", err, string(gOut))
	}
	for _, goArgs := range [][]string{{"mod", "tidy"}, {"build", "./..."}, {"vet", "./..."}, {"test", "-v", "./..."}} {
		c := exec.Command("go", goArgs...)
		c.Dir = projDir
		if o, err := c.CombinedOutput(); err != nil {
			t.Fatalf("fiber project `go %v` failed: %v\n%s", goArgs, err, string(o))
		}
	}

	// Edit domain struct manually (add Email string), run `vitru --module=account --update-crud`
	domPath := filepath.Join(projDir, "internal/account/models/Account.go")
	domRaw, err := os.ReadFile(domPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(domRaw), "Nama string `json:\"nama\"`", "Nama string `json:\"nama\"`\n\tEmail string `json:\"email\"`", 1)
	if err := os.WriteFile(domPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	upd := exec.Command(binPath, "--module=account", "--update-crud")
	upd.Dir = projDir
	if uOut, err := upd.CombinedOutput(); err != nil {
		t.Fatalf("`vitru --module=account --update-crud` failed: %v\n%s", err, string(uOut))
	}
	for _, goArgs := range [][]string{{"build", "./..."}, {"test", "-v", "./..."}} {
		c := exec.Command("go", goArgs...)
		c.Dir = projDir
		if o, err := c.CombinedOutput(); err != nil {
			t.Fatalf("updated fiber project `go %v` failed: %v\n%s", goArgs, err, string(o))
		}
	}

	// Modify CRUD HTTP file -> `vitru update-crud --module=account` MUST be rejected
	httpPath := filepath.Join(projDir, "internal/account/controllers/http/Http.go")
	httpRaw, _ := os.ReadFile(httpPath)
	if err := os.WriteFile(httpPath, append(httpRaw, []byte("\n// manual edit\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	blocked := exec.Command(binPath, "update-crud", "--module=account")
	blocked.Dir = projDir
	if bOut, err := blocked.CombinedOutput(); err == nil || !strings.Contains(string(bOut), "Http.go") {
		t.Fatalf("expected update-crud to be rejected naming Http.go; err=%v out=%s", err, string(bOut))
	}
}

func freeLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestCLI_EndToEnd_Serve(t *testing.T) {
	binPath := buildTestBinary(t)

	cases := []struct {
		name      string
		initArgs  []string
		modArgs   []string
		serveArgs []string
		listPath  string
		postPath  string
		postBody  string
	}{
		{
			name:      "stdlib_mvc",
			initArgs:  []string{"init", "--arch=mvc", "--project=example.com/servestdlib"},
			modArgs:   []string{"--module=account", "--init=crud", "attribute=nama:string"},
			serveArgs: nil,
			listPath:  "/accounts",
			postPath:  "/account",
			postBody:  `{"nama":"Budi"}`,
		},
		{
			name:      "fiber_microservices_auto_tidy",
			initArgs:  []string{"init", "--arch=microservices", "--http=fiber", "--project=example.com/servefiber"},
			modArgs:   []string{"--module=order", "--init=crud", "attribute=ref:string"},
			serveArgs: []string{"--module=order"},
			listPath:  "/orders",
			postPath:  "/order",
			postBody:  `{"ref":"ORD-1"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			projDir := filepath.Join(t.TempDir(), tc.name)
			if err := os.MkdirAll(projDir, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{tc.initArgs, tc.modArgs, {"swagger"}} {
				c := exec.Command(binPath, args...)
				c.Dir = projDir
				if out, err := c.CombinedOutput(); err != nil {
					t.Fatalf("vitru %v failed: %v\n%s", args, err, string(out))
				}
			}

			port := freeLocalPort(t)
			args := append([]string{"serve", "--addr=127.0.0.1", fmt.Sprintf("--port=%d", port)}, tc.serveArgs...)
			srv := exec.Command(binPath, args...)
			srv.Dir = projDir
			var logs bytes.Buffer
			srv.Stdout = &logs
			srv.Stderr = &logs
			if err := srv.Start(); err != nil {
				t.Fatalf("start vitru serve failed: %v", err)
			}
			defer func() {
				_ = srv.Process.Signal(os.Interrupt)
				done := make(chan error, 1)
				go func() { done <- srv.Wait() }()
				select {
				case <-done:
				case <-time.After(3 * time.Second):
					_ = srv.Process.Kill()
					<-done
				}
			}()

			baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
			client := &http.Client{Timeout: 2 * time.Second}
			var ready bool
			deadline := time.Now().Add(30 * time.Second)
			for time.Now().Before(deadline) {
				resp, err := client.Get(baseURL + tc.listPath)
				if err == nil {
					body, _ := io.ReadAll(resp.Body)
					resp.Body.Close()
					if resp.StatusCode == http.StatusOK && strings.Contains(string(body), `"total":0`) {
						ready = true
						break
					}
				}
				time.Sleep(150 * time.Millisecond)
			}
			if !ready {
				t.Fatalf("vitru serve did not become ready on %s; logs:\n%s", baseURL, logs.String())
			}

			resp, err := client.Post(baseURL+tc.postPath, "application/json", strings.NewReader(tc.postBody))
			if err != nil {
				t.Fatalf("POST %s failed: %v", tc.postPath, err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"uuid"`) {
				t.Fatalf("POST %s status=%d body=%s", tc.postPath, resp.StatusCode, string(body))
			}

			// Verify live Swagger OpenAPI JSON and Swagger UI endpoints
			docResp, err := client.Get(baseURL + "/swagger/doc.json")
			if err != nil {
				t.Fatalf("GET /swagger/doc.json failed: %v", err)
			}
			docBody, _ := io.ReadAll(docResp.Body)
			docResp.Body.Close()
			if docResp.StatusCode != http.StatusOK || !strings.Contains(string(docBody), `"openapi": "3.0.3"`) || !strings.Contains(string(docBody), tc.postPath) {
				t.Fatalf("unexpected /swagger/doc.json status=%d body=%s", docResp.StatusCode, string(docBody))
			}

			uiResp, err := client.Get(baseURL + "/swagger")
			if err != nil {
				t.Fatalf("GET /swagger failed: %v", err)
			}
			uiBody, _ := io.ReadAll(uiResp.Body)
			uiResp.Body.Close()
			if uiResp.StatusCode != http.StatusOK || !strings.Contains(string(uiBody), "swagger-ui") {
				t.Fatalf("unexpected /swagger UI status=%d body=%s", uiResp.StatusCode, string(uiBody))
			}
		})
	}
}
