package generator

import (
	"strings"
	"testing"
)

func TestASTRewrite_SelfImportCollapseAndSplitQualification(t *testing.T) {
	// Scenario 1: MVC -> Modular/DDD
	// MVC: internal/models (Product) + internal/services (IProductRepository, ProductService)
	// DDD: modules/product/domain (Product, IProductRepository) + modules/product/application (ProductService)
	plan := newASTRewritePlan()
	oldModels := "example.com/shop/internal/models"
	oldServices := "example.com/shop/internal/services"
	newDomain := pkgTarget{Import: "example.com/shop/modules/product/domain", Pkg: "domain"}
	newApp := pkgTarget{Import: "example.com/shop/modules/product/application", Pkg: "application"}

	plan.DirMap[oldModels] = newDomain
	plan.DirMap[oldServices] = newApp

	prodSrc := []byte(`package models
type Product struct { Nama string }
`)
	repoIfaceSrc := []byte(`package services

import (
	"context"

	dom "example.com/shop/internal/models"
)

// Custom repository comment preserved
type IProductRepository interface {
	FindBySKU(ctx context.Context, sku string) (*dom.Product, error)
}
`)
	svcSrc := []byte(`package services

import (
	"context"

	dom "example.com/shop/internal/models"
)

type ProductService struct {
	repo IProductRepository
}

func (s *ProductService) Lookup(ctx context.Context, sku string) (*dom.Product, error) {
	return s.repo.FindBySKU(ctx, sku)
}
`)

	plan.registerFileSymbols(oldModels, prodSrc, newDomain)
	plan.registerFileSymbols(oldServices, repoIfaceSrc, newDomain)
	plan.registerFileSymbols(oldServices, svcSrc, newApp)

	// 1a. IProductRepository moves from services -> domain: self-import `dom` MUST collapse to `*Product`!
	rewrittenIface, changed, err := plan.rewriteGoFileAST(repoIfaceSrc, oldServices, newDomain.Import, newDomain.Pkg)
	if err != nil {
		t.Fatalf("rewrite IProductRepository: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true")
	}
	ifaceStr := string(rewrittenIface)
	if !strings.Contains(ifaceStr, "package domain") {
		t.Fatalf("expected package domain:\n%s", ifaceStr)
	}
	if strings.Contains(ifaceStr, "modules/product/domain") || strings.Contains(ifaceStr, "dom.Product") {
		t.Fatalf("self-import should have collapsed:\n%s", ifaceStr)
	}
	if !strings.Contains(ifaceStr, "(*Product, error)") || !strings.Contains(ifaceStr, "Custom repository comment preserved") {
		t.Fatalf("expected collapsed *Product and preserved comment:\n%s", ifaceStr)
	}

	// 1b. ProductService moves from services -> application: unqualified `IProductRepository` MUST become `dom.IProductRepository` (or `domain.IProductRepository`)!
	rewrittenSvc, changed, err := plan.rewriteGoFileAST(svcSrc, oldServices, newApp.Import, newApp.Pkg)
	if err != nil {
		t.Fatalf("rewrite ProductService: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true for service")
	}
	svcStr := string(rewrittenSvc)
	if !strings.Contains(svcStr, "package application") ||
		!strings.Contains(svcStr, `"example.com/shop/modules/product/domain"`) ||
		!strings.Contains(svcStr, "repo domain.IProductRepository") ||
		!strings.Contains(svcStr, "(*domain.Product, error)") {
		t.Fatalf("unexpected rewritten ProductService:\n%s", svcStr)
	}
}

func TestASTRewrite_DDDSplitToHexagonalPortsAndRespectsLocalShadow(t *testing.T) {
	// Scenario 2: DDD -> Hexagonal
	// DDD: modules/product/domain has BOTH Product and IProductRepository
	// Hexagonal: internal/core/domain (Product) + internal/core/ports (IProductRepository)
	plan := newASTRewritePlan()
	oldDomain := "example.com/shop/modules/product/domain"
	newDomain := pkgTarget{Import: "example.com/shop/internal/core/domain", Pkg: "domain"}
	newPorts := pkgTarget{Import: "example.com/shop/internal/core/ports", Pkg: "ports"}

	plan.DirMap[oldDomain] = newDomain

	prodSrc := []byte(`package domain
type Product struct { Nama string }
`)
	ifaceSrc := []byte(`package domain

import "context"

type IProductRepository interface {
	Get(ctx context.Context, uuid string) (*Product, error)
}
`)
	repoImplSrc := []byte(`package infrastructure

import (
	"context"

	dom "example.com/shop/modules/product/domain"
)

var _ dom.IProductRepository = (*ProductRepository)(nil)

type ProductRepository struct{}

func (r *ProductRepository) Get(ctx context.Context, uuid string) (*dom.Product, error) {
	dom := "local shadow must not be rewritten"
	_ = dom
	return nil, nil
}
`)

	plan.registerFileSymbols(oldDomain, prodSrc, newDomain)
	plan.registerFileSymbols(oldDomain, ifaceSrc, newPorts)

	// 2a. IProductRepository moves from domain -> ports: unqualified *Product MUST become *domain.Product!
	rewrittenIface, changed, err := plan.rewriteGoFileAST(ifaceSrc, oldDomain, newPorts.Import, newPorts.Pkg)
	if err != nil || !changed {
		t.Fatalf("rewrite iface: changed=%v err=%v", changed, err)
	}
	ifaceStr := string(rewrittenIface)
	if !strings.Contains(ifaceStr, "package ports") ||
		!strings.Contains(ifaceStr, `"example.com/shop/internal/core/domain"`) ||
		!strings.Contains(ifaceStr, "*domain.Product") {
		t.Fatalf("expected qualified *domain.Product in ports:\n%s", ifaceStr)
	}

	// 2b. ProductRepository moves to adapters/secondary/repository: dom.IProductRepository -> ports.IProductRepository,
	// dom.Product stays dom.Product, and local variable `dom := ...` is NOT broken!
	rewrittenImpl, changed, err := plan.rewriteGoFileAST(
		repoImplSrc,
		"example.com/shop/modules/product/infrastructure",
		"example.com/shop/internal/adapters/secondary/repository",
		"repository",
	)
	if err != nil || !changed {
		t.Fatalf("rewrite repo impl: changed=%v err=%v", changed, err)
	}
	implStr := string(rewrittenImpl)
	for _, want := range []string{
		"package repository",
		`dom "example.com/shop/internal/core/domain"`,
		`"example.com/shop/internal/core/ports"`,
		"var _ ports.IProductRepository",
		"(*dom.Product, error)",
		`dom := "local shadow must not be rewritten"`,
	} {
		if !strings.Contains(implStr, want) {
			t.Fatalf("rewritten repo impl missing %q:\n%s", want, implStr)
		}
	}
}
