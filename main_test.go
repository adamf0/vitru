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
	runCLI("--module=product")
	runCLI("--module=product", "--create-domain", "Product", "attribute=nama:string,deskripsi:string")
	runCLI("--module=product", "--create-repo=Product", "--domain=Product", "--init=crud")
	runCLI("--module=product", "--create-presentation=http,cmd")

	// Second module in the same modular project
	runCLI("--module=user")
	runCLI("--module=user", "--create-domain=User", "--attribute=email:string,aktif:bool")
	runCLI("--module=user", "--create-repo=User", "--domain=User", "--init=crud")
	runCLI("--module=user", "--create-presentation=http")

	// Third module with skeleton presentation (no repo/crud)
	runCLI("--module=health", "--create-presentation=http,cmd")

	statusOut := runCLI("status")
	for _, want := range []string{"example.com/myapp", "modular,cqrs,ddd", "product", "user", "health"} {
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
		"modules/product/domain/Product.go",
		"modules/product/domain/ProductErrors.go",
		"modules/product/domain/IProductRepository.go",
		"modules/product/event/ProductCreatedEvent.go",
		"modules/product/event/ProductUpdatedEvent.go",
		"modules/product/application/CreateProduct/CreateProductCommand.go",
		"modules/product/application/CreateProduct/CreateProductCommandHandler.go",
		"modules/product/application/CreateProduct/CreateProductCommandValidation.go",
		"modules/product/application/UpdateProduct/UpdateProductCommand.go",
		"modules/product/application/UpdateProduct/UpdateProductCommandHandler.go",
		"modules/product/application/UpdateProduct/UpdateProductCommandValidation.go",
		"modules/product/application/DeleteProduct/DeleteProductCommand.go",
		"modules/product/application/DeleteProduct/DeleteProductCommandHandler.go",
		"modules/product/application/DeleteProduct/DeleteProductCommandValidation.go",
		"modules/product/application/GetProduct/GetProductByUuidQuery.go",
		"modules/product/application/GetProduct/GetProductByUuidQueryHandler.go",
		"modules/product/application/GetAllProducts/GetAllProductsQuery.go",
		"modules/product/application/GetAllProducts/GetAllProductsQueryHandler.go",
		"modules/product/infrastructure/ProductRepository.go",
		"modules/product/infrastructure/ProductMediator.go",
		"modules/product/presentation/Http.go",
		"modules/product/presentation/Cmd.go",
		"modules/product/domaintest/Product_test.go",
		"modules/product/applicationtest/ProductApplication_test.go",
		"cmd/product/main.go",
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

	cliCmd := exec.Command("go", "run", "./cmd/product", "create", "--nama=PDF", "--deskripsi=Dokumen")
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
	cmd := exec.Command(binPath, "--module=product", "--arch=modular")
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
	// Verify `vitru init` already ran `go mod tidy` automatically so `go.sum` exists and builds immediately!
	if _, err := os.Stat(filepath.Join(projDir, "go.sum")); err != nil {
		t.Fatalf("expected go.sum created automatically by `vitru init`: %v", err)
	}
	initBuild := exec.Command("go", "build", "./...")
	initBuild.Dir = projDir
	if bOut, err := initBuild.CombinedOutput(); err != nil {
		t.Fatalf("expected immediate `go build ./...` after `vitru init` (fiber) to succeed without manual tidy: %v\n%s", err, string(bOut))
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

	// Generate CRUD module and verify Fiber compiles and passes tests without manual `go mod tidy`
	gen := exec.Command(binPath, "--module=account", "--init=crud", "attribute=nama:string")
	gen.Dir = projDir
	if gOut, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("generate CRUD failed: %v\n%s", err, string(gOut))
	}
	for _, goArgs := range [][]string{{"build", "./..."}, {"vet", "./..."}, {"test", "-v", "./..."}} {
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

func TestCLI_EndToEnd_MCPStdio(t *testing.T) {
	binPath := buildTestBinary(t)
	projDir := filepath.Join(t.TempDir(), "mcpcli")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Verify --print-config outputs valid JSON snippet
	cfgCmd := exec.Command(binPath, "mcp", "--print-config", "--dir="+projDir)
	cfgOut, err := cfgCmd.CombinedOutput()
	if err != nil || !strings.Contains(string(cfgOut), `"mcpServers"`) || !strings.Contains(string(cfgOut), `"vitru"`) {
		t.Fatalf("`vitru mcp --print-config` failed: err=%v out=%s", err, string(cfgOut))
	}

	// Pipe live MCP initialize + vitru_init + vitru_create_module + vitru_project_overview over stdio
	payload := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"vitru_init","arguments":{"arch":"mvc","project":"example.com/mcpcli"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"vitru_create_module","arguments":{"module":"account","init":"crud","attribute":"nama:string"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"vitru_project_overview","arguments":{}}}`,
	}, "\n") + "\n"

	mcpCmd := exec.Command(binPath, "mcp", "--dir="+projDir)
	mcpCmd.Stdin = strings.NewReader(payload)
	out, err := mcpCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("`vitru mcp` stdio failed: %v\n%s", err, string(out))
	}
	outStr := string(out)
	for _, want := range []string{`"serverInfo":{"name":"vitru"`, `example.com/mcpcli`, `account`, `/accounts`} {
		if !strings.Contains(outStr, want) {
			t.Fatalf("MCP stdio output missing %q:\n%s", want, outStr)
		}
	}
}

func TestCLI_EndToEnd_StartAutoSyncAndSyncCLI(t *testing.T) {
	binPath := buildTestBinary(t)
	projDir := filepath.Join(t.TempDir(), "startsync")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"init", "--arch=mvc", "--project=example.com/startsync", "--swagger"},
		{"--module=account", "--init=crud", "attribute=nama:string"},
	} {
		c := exec.Command(binPath, args...)
		c.Dir = projDir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("vitru %v failed: %v\n%s", args, err, string(out))
		}
	}

	// 1. Manually add a field to Account.go and create a brand-new root domain internal/models/Order.go
	accPath := filepath.Join(projDir, "internal/account/models/Account.go")
	accRaw, err := os.ReadFile(accPath)
	if err != nil {
		t.Fatal(err)
	}
	editedAcc := strings.Replace(string(accRaw), "Nama string `json:\"nama\"`", "Nama  string `json:\"nama\"`\n\tEmail string `json:\"email\"`", 1)
	if err := os.WriteFile(accPath, []byte(editedAcc), 0o644); err != nil {
		t.Fatal(err)
	}
	orderPath := filepath.Join(projDir, "internal/models/Order.go")
	if err := os.MkdirAll(filepath.Dir(orderPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(orderPath, []byte("package models\n\ntype Order struct {\n\tCode string\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Run `vitru start` -> must auto-sync .vitru.json + refresh docs/swagger.json before serving!
	port := freeLocalPort(t)
	srv := exec.Command(binPath, "start", "--addr=127.0.0.1", fmt.Sprintf("--port=%d", port))
	srv.Dir = projDir
	var logs bytes.Buffer
	srv.Stdout = &logs
	srv.Stderr = &logs
	if err := srv.Start(); err != nil {
		t.Fatalf("start `vitru start` failed: %v", err)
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
	var docBody []byte
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(baseURL + "/swagger/doc.json")
		if err == nil {
			docBody, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !strings.Contains(string(docBody), `"email"`) {
		t.Fatalf("expected live /swagger/doc.json from `vitru start` to include synced 'email' field; got:\n%s\nlogs:\n%s", string(docBody), logs.String())
	}

	// Verify .vitru.json now contains both Order and Account.Email.
	cfgRaw, err := os.ReadFile(filepath.Join(projDir, ".vitru.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"Order"`, `"Email"`, `"Synced .vitru.json"`} {
		haystack := string(cfgRaw)
		if want == `"Synced .vitru.json"` {
			haystack = logs.String()
			want = "Synced .vitru.json"
		}
		if !strings.Contains(haystack, want) {
			t.Fatalf("expected %q after `vitru start`; .vitru.json:\n%s\nlogs:\n%s", want, string(cfgRaw), logs.String())
		}
	}

	// 3. Running `vitru sync` afterwards should report already in sync.
	syncCmd := exec.Command(binPath, "sync")
	syncCmd.Dir = projDir
	syncOut, err := syncCmd.CombinedOutput()
	if err != nil || !strings.Contains(string(syncOut), "already in sync") {
		t.Fatalf("expected idempotent `vitru sync`, err=%v out=%s", err, string(syncOut))
	}
}
