package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

	projDir := filepath.Join(t.TempDir(), "UnpakSiamida")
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
	runCLI("init", "--arch=modular,cqrs,ddd", "--project=UnpakSiamida")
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
	for _, want := range []string{"UnpakSiamida", "modular,cqrs,ddd", "jenisfile", "user", "health"} {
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
