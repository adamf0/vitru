package generator

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateRepo_AllStylesAndCQRS(t *testing.T) {
	cases := []struct {
		name      string
		arch      string
		module    string
		domain    string
		attrs     string
		initMode  string
		wantFiles []string
	}{
		{
			name:     "modular_cqrs_ddd_crud",
			arch:     "modular,cqrs,ddd",
			module:   "jenisfile",
			domain:   "JenisFile",
			attrs:    "nama:string,ukuran:int",
			initMode: "crud",
			wantFiles: []string{
				"modules/jenisfile/domain/IJenisFileRepository.go",
				"modules/jenisfile/infrastructure/JenisFileRepository.go",
				"modules/jenisfile/infrastructure/JenisFileMediator.go",
				"modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommand.go",
				"modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommandHandler.go",
				"modules/jenisfile/application/CreateJenisFile/CreateJenisFileCommandValidation.go",
				"modules/jenisfile/application/UpdateJenisFile/UpdateJenisFileCommandHandler.go",
				"modules/jenisfile/application/DeleteJenisFile/DeleteJenisFileCommandHandler.go",
				"modules/jenisfile/application/GetJenisFile/GetJenisFileByUuidQueryHandler.go",
				"modules/jenisfile/application/GetAllJenisFiles/GetAllJenisFilesQueryHandler.go",
				"modules/jenisfile/applicationtest/JenisFileApplication_test.go",
			},
		},
		{
			name:     "hexagonal_crud",
			arch:     "hexagonal",
			module:   "",
			domain:   "Invoice",
			attrs:    "code:string,amount:float64",
			initMode: "crud",
			wantFiles: []string{
				"internal/core/ports/IInvoiceRepository.go",
				"internal/core/services/InvoiceService.go",
				"internal/adapters/secondary/repository/InvoiceRepository.go",
			},
		},
		{
			name:     "onion_crud_no_attrs",
			arch:     "union",
			module:   "",
			domain:   "AuditLog",
			attrs:    "",
			initMode: "crud",
			wantFiles: []string{
				"internal/core/domain/IAuditLogRepository.go",
				"internal/application/AuditLogService.go",
				"internal/infrastructure/persistence/AuditLogRepository.go",
			},
		},
		{
			name:     "clean_cqrs_crud",
			arch:     "clean,cqrs",
			module:   "",
			domain:   "Order",
			attrs:    "title:string",
			initMode: "crud",
			wantFiles: []string{
				"internal/entity/Order.go",
				"internal/usecase/IOrderRepository.go",
				"internal/usecase/CreateOrder/CreateOrderCommandHandler.go",
				"internal/repository/OrderRepository.go",
				"internal/repository/OrderMediator.go",
			},
		},
		{
			name:     "skeleton_repo_without_crud",
			arch:     "modular,ddd",
			module:   "billing",
			domain:   "Payment",
			attrs:    "ref:string",
			initMode: "",
			wantFiles: []string{
				"modules/billing/domain/IPaymentRepository.go",
				"modules/billing/infrastructure/PaymentRepository.go",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), tc.name)
			if _, err := InitProject(InitOptions{Dir: dir, Arch: tc.arch, Project: "example.com/" + tc.name}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateDomain(DomainOptions{Dir: dir, Module: tc.module, Name: tc.domain, Attribute: tc.attrs}); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateRepo(RepoOptions{Dir: dir, Module: tc.module, Name: tc.domain, Domain: tc.domain, Init: tc.initMode}); err != nil {
				t.Fatal(err)
			}
			for _, f := range tc.wantFiles {
				if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
					t.Fatalf("expected file %s: %v", f, err)
				}
			}
			if _, err := CreateUsecase(UsecaseOptions{Dir: dir, Module: tc.module, Name: "Approve" + tc.domain, Type: "command"}); err != nil {
				t.Fatal(err)
			}

			runGo(t, dir, "test", "-v", "./...")
		})
	}
}
