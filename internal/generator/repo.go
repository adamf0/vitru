package generator

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type repoTemplateData struct {
	RepoBase       string
	Domain         string
	DomainPlural   string
	DomainCamel    string
	PortPkg        string
	PortImport     string
	DomainImport   string
	EventImport    string
	InfraPkg       string
	InfraImport    string
	AppPkg         string
	AppImport      string
	CommonImport   string
	SameDomainPort bool
	SamePortApp    bool
	DomainType     string
	CRUD           bool
	CQRS           bool
	EventDriven    bool
	Attrs          []AttrView
	HasString      bool
	NeedsTime      bool
}

type RepoOptions struct {
	Dir    string
	Module string
	Name   string
	Domain string
	Init   string
	Force  bool
}

func HasStringAttr(attrs []AttrView) bool {
	for _, a := range attrs {
		if a.IsString {
			return true
		}
	}
	return false
}

func CreateRepo(opts RepoOptions) (*Report, error) {
	cfg, projSpec, spec, modName, err := loadModuleContext(opts.Dir, opts.Module)
	if err != nil {
		return nil, err
	}

	repoBase := stripRepoSuffix(ToPascal(opts.Name))
	if err := ValidateIdent(repoBase); err != nil {
		return nil, fmt.Errorf("invalid repository name %q: %w", opts.Name, err)
	}

	initMode := strings.ToLower(strings.TrimSpace(opts.Init))
	if initMode != "" && initMode != "crud" {
		return nil, fmt.Errorf("unsupported --init value %q (supported: crud)", opts.Init)
	}

	mod := cfg.FindModule(modName)
	if mod == nil {
		return nil, fmt.Errorf("module %q not found in %s; create a domain first with --module=%s --create-domain=<Name>", modName, config.FileName, modName)
	}

	domainName := ToPascal(opts.Domain)
	if domainName == "" {
		if len(mod.Domains) == 1 {
			domainName = mod.Domains[0].Name
		} else {
			domainName = repoBase
		}
	}
	domSpec := mod.FindDomain(domainName)
	if domSpec == nil {
		return nil, fmt.Errorf("domain %q not found in module %q; run: vitru --module=%s --create-domain=%s", domainName, modName, modName, domainName)
	}

	w, err := NewWriter(opts.Dir, opts.Force)
	if err != nil {
		return nil, err
	}
	l := spec.Layout(cfg.Project, modName)
	attrs := BuildAttrViews(domSpec.Attributes)
	pluralDomain := Plural(domainName)
	sameDomainPort := l.PortImport == l.DomainImport

	domType := domainName
	if !sameDomainPort {
		domType = "dom." + domainName
	}

	repoData := repoTemplateData{
		RepoBase:       repoBase,
		Domain:         domainName,
		DomainPlural:   pluralDomain,
		DomainCamel:    ToCamel(domainName),
		PortPkg:        l.PortPkg,
		PortImport:     l.PortImport,
		DomainImport:   l.DomainImport,
		EventImport:    l.EventImport,
		InfraPkg:       l.InfraPkg,
		InfraImport:    l.InfraImport,
		AppPkg:         l.AppPkg,
		AppImport:      l.AppImport,
		CommonImport:   l.CommonImport,
		SameDomainPort: sameDomainPort,
		SamePortApp:    l.PortImport == l.AppImport,
		DomainType:     domType,
		CRUD:           initMode == "crud",
		CQRS:           spec.CQRS,
		EventDriven:    spec.EventDriven,
		Attrs:          attrs,
		HasString:      HasStringAttr(attrs),
		NeedsTime:      AttrsNeedTime(attrs),
	}

	ifaceSrc, err := Render("repo/interface", tmplRepoInterface, repoData)
	if err != nil {
		return nil, err
	}
	if err := w.WriteFile(filepath.Join(l.PortRel, "I"+repoBase+"Repository.go"), ifaceSrc, false); err != nil {
		return nil, err
	}

	implSrc, err := Render("repo/impl", tmplRepoImpl, repoData)
	if err != nil {
		return nil, err
	}
	if err := w.WriteFile(filepath.Join(l.InfraRel, repoBase+"Repository.go"), implSrc, false); err != nil {
		return nil, err
	}

	if initMode == "crud" {
		if spec.CQRS {
			if err := generateCQRSCRUD(w, l, repoData); err != nil {
				return nil, err
			}
		} else {
			if err := generateServiceCRUD(w, l, repoData); err != nil {
				return nil, err
			}
		}
	}

	mod.UpsertRepo(config.RepoSpec{
		Name:   repoBase,
		Domain: domainName,
		Init:   initMode,
	})
	if initMode == "crud" {
		for _, rel := range append(append([]string(nil), w.Report.Created...), w.Report.Updated...) {
			if sum, err := w.Checksum(rel); err == nil {
				mod.SetCRUDChecksum(rel, sum)
			}
		}
	}
	if err := cfg.Save(opts.Dir); err != nil {
		return nil, err
	}
	if err := generateBootstrap(w, cfg, projSpec); err != nil {
		return nil, err
	}

	return &w.Report, nil
}

func generateCQRSCRUD(w *Writer, l arch.ModuleLayout, d repoTemplateData) error {
	createDir := filepath.Join(l.AppRel, "Create"+d.Domain)
	updateDir := filepath.Join(l.AppRel, "Update"+d.Domain)
	deleteDir := filepath.Join(l.AppRel, "Delete"+d.Domain)
	getDir := filepath.Join(l.AppRel, "Get"+d.Domain)
	getAllDir := filepath.Join(l.AppRel, "GetAll"+d.DomainPlural)

	files := []struct {
		rel  string
		tmpl string
	}{
		{filepath.Join(createDir, "Create"+d.Domain+"Command.go"), tmplCQRSCreateCmd},
		{filepath.Join(createDir, "Create"+d.Domain+"CommandHandler.go"), tmplCQRSCreateHandler},
		{filepath.Join(createDir, "Create"+d.Domain+"CommandValidation.go"), tmplCQRSCreateValidation},

		{filepath.Join(updateDir, "Update"+d.Domain+"Command.go"), tmplCQRSUpdateCmd},
		{filepath.Join(updateDir, "Update"+d.Domain+"CommandHandler.go"), tmplCQRSUpdateHandler},
		{filepath.Join(updateDir, "Update"+d.Domain+"CommandValidation.go"), tmplCQRSUpdateValidation},

		{filepath.Join(deleteDir, "Delete"+d.Domain+"Command.go"), tmplCQRSDeleteCmd},
		{filepath.Join(deleteDir, "Delete"+d.Domain+"CommandHandler.go"), tmplCQRSDeleteHandler},
		{filepath.Join(deleteDir, "Delete"+d.Domain+"CommandValidation.go"), tmplCQRSDeleteValidation},

		{filepath.Join(getDir, "Get"+d.Domain+"ByUuidQuery.go"), tmplCQRSGetQuery},
		{filepath.Join(getDir, "Get"+d.Domain+"ByUuidQueryHandler.go"), tmplCQRSGetHandler},

		{filepath.Join(getAllDir, "GetAll"+d.DomainPlural+"Query.go"), tmplCQRSGetAllQuery},
		{filepath.Join(getAllDir, "GetAll"+d.DomainPlural+"QueryHandler.go"), tmplCQRSGetAllHandler},

		{filepath.Join(l.InfraRel, d.Domain+"Mediator.go"), tmplCQRSMediator},
		{filepath.Join(l.AppTestRel, d.Domain+"Application_test.go"), tmplCQRSAppTest},
	}

	for _, f := range files {
		src, err := Render(f.rel, f.tmpl, d)
		if err != nil {
			return err
		}
		if err := w.WriteFile(f.rel, src, false); err != nil {
			return err
		}
	}
	return nil
}

func generateServiceCRUD(w *Writer, l arch.ModuleLayout, d repoTemplateData) error {
	svcSrc, err := Render("service/crud", tmplServiceCRUD, d)
	if err != nil {
		return err
	}
	if err := w.WriteFile(filepath.Join(l.AppRel, d.Domain+"Service.go"), svcSrc, false); err != nil {
		return err
	}

	testSrc, err := Render("service/test", tmplServiceCRUDTest, d)
	if err != nil {
		return err
	}
	if err := w.WriteFile(filepath.Join(l.AppTestRel, d.Domain+"Service_test.go"), testSrc, false); err != nil {
		return err
	}
	return nil
}

const tmplRepoInterface = `package {{.PortPkg}}

{{- if .CRUD}}
import (
	"context"

	commondomain "{{.CommonImport}}/domain"
{{- if not .SameDomainPort}}
	dom "{{.DomainImport}}"
{{- end}}
)
{{- end}}

type I{{.RepoBase}}Repository interface {
{{- if .CRUD}}
	GetByUuid(ctx context.Context, uid string) (*{{.DomainType}}, error)
	GetAll(ctx context.Context, search string, searchFilters []commondomain.SearchFilter, page, limit *int) ([]{{.DomainType}}, int64, error)
	Create(ctx context.Context, item *{{.DomainType}}) error
	Update(ctx context.Context, item *{{.DomainType}}) error
	Delete(ctx context.Context, uid string) error
{{- end}}
}
`

const tmplRepoImpl = `package {{.InfraPkg}}

{{- if .CRUD}}
import (
	"context"
{{- if .Attrs}}
	"fmt"
{{- end}}
	"strings"
	"sync"

	commondomain "{{.CommonImport}}/domain"
	dom "{{.DomainImport}}"
{{- if not .SameDomainPort}}
	port "{{.PortImport}}"
{{- end}}
)
{{- else}}
import (
{{- if .SameDomainPort}}
	port "{{.DomainImport}}"
{{- else}}
	port "{{.PortImport}}"
{{- end}}
)
{{- end}}

// shortcut: thread-safe in-memory store so generated code builds and runs without DB setup; swap to GORM/SQL when connecting a database.
type {{.RepoBase}}Repository struct {
{{- if .CRUD}}
	mu     sync.RWMutex
	nextID uint
	items  []*dom.{{.Domain}}
{{- end}}
}

{{- if .CRUD}}
{{- if .SameDomainPort}}
func New{{.RepoBase}}Repository() dom.I{{.RepoBase}}Repository {
{{- else}}
func New{{.RepoBase}}Repository() port.I{{.RepoBase}}Repository {
{{- end}}
	return &{{.RepoBase}}Repository{
		items: make([]*dom.{{.Domain}}, 0),
	}
}
{{- else}}
func New{{.RepoBase}}Repository() port.I{{.RepoBase}}Repository {
	return &{{.RepoBase}}Repository{}
}
{{- end}}

{{- if .CRUD}}

func (r *{{.RepoBase}}Repository) GetByUuid(_ context.Context, uid string) (*dom.{{.Domain}}, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, item := range r.items {
		if item.UUID == uid {
			cp := *item
			return &cp, nil
		}
	}
	return nil, dom.NotFound(uid)
}

func (r *{{.RepoBase}}Repository) GetAll(
	_ context.Context,
	search string,
	searchFilters []commondomain.SearchFilter,
	page, limit *int,
) ([]dom.{{.Domain}}, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	search = strings.ToLower(strings.TrimSpace(search))
	filtered := make([]dom.{{.Domain}}, 0, len(r.items))

	for _, item := range r.items {
		if !matches{{.RepoBase}}Search(item, search) {
			continue
		}
		if !matches{{.RepoBase}}Filters(item, searchFilters) {
			continue
		}
		filtered = append(filtered, *item)
	}

	total := int64(len(filtered))
	if page != nil && limit != nil && *limit > 0 {
		p := *page
		if p < 1 {
			p = 1
		}
		start := (p - 1) * (*limit)
		if start >= len(filtered) {
			return []dom.{{.Domain}}{}, total, nil
		}
		end := start + (*limit)
		if end > len(filtered) {
			end = len(filtered)
		}
		filtered = filtered[start:end]
	}

	return filtered, total, nil
}

func (r *{{.RepoBase}}Repository) Create(_ context.Context, item *dom.{{.Domain}}) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.nextID++
	cp := *item
	cp.ID = r.nextID
	item.ID = r.nextID
	r.items = append(r.items, &cp)
	return nil
}

func (r *{{.RepoBase}}Repository) Update(_ context.Context, item *dom.{{.Domain}}) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, existing := range r.items {
		if existing.UUID == item.UUID {
			cp := *item
			cp.ID = existing.ID
			r.items[i] = &cp
			return nil
		}
	}
	return dom.NotFound(item.UUID)
}

func (r *{{.RepoBase}}Repository) Delete(_ context.Context, uid string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, existing := range r.items {
		if existing.UUID == uid {
			r.items = append(r.items[:i], r.items[i+1:]...)
			return nil
		}
	}
	return dom.NotFound(uid)
}

func matches{{.RepoBase}}Search(item *dom.{{.Domain}}, search string) bool {
	if search == "" {
		return true
	}
	if strings.Contains(strings.ToLower(item.UUID), search) {
		return true
	}
{{- range .Attrs}}
	if strings.Contains(strings.ToLower(fmt.Sprint(item.{{.Pascal}})), search) {
		return true
	}
{{- end}}
	return false
}

func matches{{.RepoBase}}Filters(item *dom.{{.Domain}}, filters []commondomain.SearchFilter) bool {
	for _, f := range filters {
		field := strings.ToLower(strings.TrimSpace(f.Field))
		op := strings.ToLower(strings.TrimSpace(f.Operator))
		val := ""
		if f.Value != nil {
			val = strings.TrimSpace(*f.Value)
		}
		var actual string
		switch field {
		case "uuid":
			actual = item.UUID
{{- range .Attrs}}
		case "{{.Snake}}":
			actual = fmt.Sprint(item.{{.Pascal}})
{{- end}}
		default:
			continue
		}
		switch op {
		case "eq":
			if actual != val {
				return false
			}
		case "neq":
			if actual == val {
				return false
			}
		case "like":
			if !strings.Contains(strings.ToLower(actual), strings.ToLower(val)) {
				return false
			}
		}
	}
	return true
}
{{- end}}
`

const tmplCQRSCreateCmd = `package application
{{- if .NeedsTime}}

import "time"
{{- end}}

type Create{{.Domain}}Command struct {
{{- range .Attrs}}
	{{.Pascal}} {{.Type}}
{{- end}}
}
`

const tmplCQRSCreateHandler = `package application

import (
	"context"
	"time"

{{- if .EventDriven}}
	commondomain "{{.CommonImport}}/domain"
	commonbus "{{.CommonImport}}/eventbus"
	ev "{{.EventImport}}"
{{- end}}
	dom "{{.DomainImport}}"
{{- if not .SameDomainPort}}
	port "{{.PortImport}}"
{{- end}}
)

type Create{{.Domain}}CommandHandler struct {
{{- if .SameDomainPort}}
	Repo dom.I{{.RepoBase}}Repository
{{- else}}
	Repo port.I{{.RepoBase}}Repository
{{- end}}
}

func (h *Create{{.Domain}}CommandHandler) Handle(
	ctx context.Context,
	cmd Create{{.Domain}}Command,
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	result := dom.New{{.Domain}}(
{{- range .Attrs}}
		cmd.{{.Pascal}},
{{- end}}
	)
	if !result.IsSuccess {
		return "", result.Error
	}

	if err := h.Repo.Create(ctx, result.Value); err != nil {
		return "", err
	}
{{- if .EventDriven}}
	if err := commonbus.Publish(ctx, ev.{{.Domain}}CreatedEvent{
		EventID:    commondomain.NewUUID(),
		{{.Domain}}UUID: result.Value.UUID,
		OccurredOn: time.Now().UTC(),
	}); err != nil {
		return "", err
	}
{{- end}}
	return result.Value.UUID, nil
}
`

const tmplCQRSCreateValidation = `package application
{{- if .HasString}}

import (
	"errors"
	"strings"
)
{{- end}}

func Create{{.Domain}}CommandValidation(cmd Create{{.Domain}}Command) error {
{{- range .Attrs}}
{{- if .IsString}}
	if strings.TrimSpace(cmd.{{.Pascal}}) == "" {
		return errors.New("{{.Pascal}} cannot be blank")
	}
{{- end}}
{{- end}}
	return nil
}
`

const tmplCQRSUpdateCmd = `package application
{{- if .NeedsTime}}

import "time"
{{- end}}

type Update{{.Domain}}Command struct {
	Uuid string
{{- range .Attrs}}
	{{.Pascal}} {{.Type}}
{{- end}}
}
`

const tmplCQRSUpdateHandler = `package application

import (
	"context"
	"time"

	commondomain "{{.CommonImport}}/domain"
{{- if .EventDriven}}
	commonbus "{{.CommonImport}}/eventbus"
	ev "{{.EventImport}}"
{{- end}}
	dom "{{.DomainImport}}"
{{- if not .SameDomainPort}}
	port "{{.PortImport}}"
{{- end}}
)

type Update{{.Domain}}CommandHandler struct {
{{- if .SameDomainPort}}
	Repo dom.I{{.RepoBase}}Repository
{{- else}}
	Repo port.I{{.RepoBase}}Repository
{{- end}}
}

func (h *Update{{.Domain}}CommandHandler) Handle(
	ctx context.Context,
	cmd Update{{.Domain}}Command,
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	uid, err := commondomain.ParseUUID(cmd.Uuid)
	if err != nil {
		return "", dom.InvalidUuid()
	}

	existing, err := h.Repo.GetByUuid(ctx, uid)
	if err != nil {
		return "", err
	}

	result := dom.Update{{.Domain}}(
		existing,
		uid,
{{- range .Attrs}}
		cmd.{{.Pascal}},
{{- end}}
	)
	if !result.IsSuccess {
		return "", result.Error
	}

	if err := h.Repo.Update(ctx, result.Value); err != nil {
		return "", err
	}
{{- if .EventDriven}}
	if err := commonbus.Publish(ctx, ev.{{.Domain}}UpdatedEvent{
		EventID:    commondomain.NewUUID(),
		{{.Domain}}UUID: result.Value.UUID,
		OccurredOn: time.Now().UTC(),
	}); err != nil {
		return "", err
	}
{{- end}}
	return result.Value.UUID, nil
}
`

const tmplCQRSUpdateValidation = `package application

import (
	"errors"
	"strings"
)

func Update{{.Domain}}CommandValidation(cmd Update{{.Domain}}Command) error {
	if strings.TrimSpace(cmd.Uuid) == "" {
		return errors.New("Uuid cannot be blank")
	}
{{- range .Attrs}}
{{- if .IsString}}
	if strings.TrimSpace(cmd.{{.Pascal}}) == "" {
		return errors.New("{{.Pascal}} cannot be blank")
	}
{{- end}}
{{- end}}
	return nil
}
`

const tmplCQRSDeleteCmd = `package application

type Delete{{.Domain}}Command struct {
	Uuid string
}
`

const tmplCQRSDeleteHandler = `package application

import (
	"context"
	"time"

	commondomain "{{.CommonImport}}/domain"
{{- if .EventDriven}}
	commonbus "{{.CommonImport}}/eventbus"
	ev "{{.EventImport}}"
{{- end}}
	dom "{{.DomainImport}}"
{{- if not .SameDomainPort}}
	port "{{.PortImport}}"
{{- end}}
)

type Delete{{.Domain}}CommandHandler struct {
{{- if .SameDomainPort}}
	Repo dom.I{{.RepoBase}}Repository
{{- else}}
	Repo port.I{{.RepoBase}}Repository
{{- end}}
}

func (h *Delete{{.Domain}}CommandHandler) Handle(
	ctx context.Context,
	cmd Delete{{.Domain}}Command,
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	uid, err := commondomain.ParseUUID(cmd.Uuid)
	if err != nil {
		return "", dom.InvalidUuid()
	}
	if err := h.Repo.Delete(ctx, uid); err != nil {
		return "", err
	}
{{- if .EventDriven}}
	if err := commonbus.Publish(ctx, ev.{{.Domain}}DeletedEvent{
		EventID:    commondomain.NewUUID(),
		{{.Domain}}UUID: uid,
		OccurredOn: time.Now().UTC(),
	}); err != nil {
		return "", err
	}
{{- end}}
	return uid, nil
}
`

const tmplCQRSDeleteValidation = `package application

import (
	"errors"
	"strings"
)

func Delete{{.Domain}}CommandValidation(cmd Delete{{.Domain}}Command) error {
	if strings.TrimSpace(cmd.Uuid) == "" {
		return errors.New("Uuid cannot be blank")
	}
	return nil
}
`

const tmplCQRSGetQuery = `package application

type Get{{.Domain}}ByUuidQuery struct {
	Uuid string
}
`

const tmplCQRSGetHandler = `package application

import (
	"context"
	"time"

	commondomain "{{.CommonImport}}/domain"
	dom "{{.DomainImport}}"
{{- if not .SameDomainPort}}
	port "{{.PortImport}}"
{{- end}}
)

type Get{{.Domain}}ByUuidQueryHandler struct {
{{- if .SameDomainPort}}
	Repo dom.I{{.RepoBase}}Repository
{{- else}}
	Repo port.I{{.RepoBase}}Repository
{{- end}}
}

func (h *Get{{.Domain}}ByUuidQueryHandler) Handle(
	ctx context.Context,
	q Get{{.Domain}}ByUuidQuery,
) (*dom.{{.Domain}}, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	uid, err := commondomain.ParseUUID(q.Uuid)
	if err != nil {
		return nil, dom.NotFound(q.Uuid)
	}
	return h.Repo.GetByUuid(ctx, uid)
}
`

const tmplCQRSGetAllQuery = `package application

import commondomain "{{.CommonImport}}/domain"

type GetAll{{.DomainPlural}}Query struct {
	Search        string
	SearchFilters []commondomain.SearchFilter
	Page          *int
	Limit         *int
}
`

const tmplCQRSGetAllHandler = `package application

import (
	"context"
	"time"

	commondomain "{{.CommonImport}}/domain"
	dom "{{.DomainImport}}"
{{- if not .SameDomainPort}}
	port "{{.PortImport}}"
{{- end}}
)

type GetAll{{.DomainPlural}}QueryHandler struct {
{{- if .SameDomainPort}}
	Repo dom.I{{.RepoBase}}Repository
{{- else}}
	Repo port.I{{.RepoBase}}Repository
{{- end}}
}

func (h *GetAll{{.DomainPlural}}QueryHandler) Handle(
	ctx context.Context,
	q GetAll{{.DomainPlural}}Query,
) (commondomain.Paged[dom.{{.Domain}}], error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	items, total, err := h.Repo.GetAll(ctx, q.Search, q.SearchFilters, q.Page, q.Limit)
	if err != nil {
		return commondomain.Paged[dom.{{.Domain}}]{}, err
	}

	currentPage := 1
	totalPages := 1
	if q.Page != nil {
		currentPage = *q.Page
	}
	if q.Limit != nil && *q.Limit > 0 {
		totalPages = int((total + int64(*q.Limit) - 1) / int64(*q.Limit))
		if totalPages < 1 {
			totalPages = 1
		}
	}

	return commondomain.Paged[dom.{{.Domain}}]{
		Data:        items,
		Total:       total,
		CurrentPage: currentPage,
		TotalPages:  totalPages,
	}, nil
}
`

const tmplCQRSMediator = `package {{.InfraPkg}}

import (
	commondomain "{{.CommonImport}}/domain"
	commonmediator "{{.CommonImport}}/mediator"
	dom "{{.DomainImport}}"
{{- if .EventDriven}}
	ev "{{.EventImport}}"
{{- end}}

	create "{{.AppImport}}/Create{{.Domain}}"
	del "{{.AppImport}}/Delete{{.Domain}}"
	getAll "{{.AppImport}}/GetAll{{.DomainPlural}}"
	get "{{.AppImport}}/Get{{.Domain}}"
	update "{{.AppImport}}/Update{{.Domain}}"
)

func RegisterModule{{.Domain}}() error {
	repo := New{{.RepoBase}}Repository()
{{- if .EventDriven}}
	ev.Register{{.Domain}}Subscribers()
{{- end}}

	commonmediator.RegisterRequestHandler[
		create.Create{{.Domain}}Command,
		string,
	](&create.Create{{.Domain}}CommandHandler{Repo: repo})

	commonmediator.RegisterRequestHandler[
		update.Update{{.Domain}}Command,
		string,
	](&update.Update{{.Domain}}CommandHandler{Repo: repo})

	commonmediator.RegisterRequestHandler[
		del.Delete{{.Domain}}Command,
		string,
	](&del.Delete{{.Domain}}CommandHandler{Repo: repo})

	commonmediator.RegisterRequestHandler[
		get.Get{{.Domain}}ByUuidQuery,
		*dom.{{.Domain}},
	](&get.Get{{.Domain}}ByUuidQueryHandler{Repo: repo})

	commonmediator.RegisterRequestHandler[
		getAll.GetAll{{.DomainPlural}}Query,
		commondomain.Paged[dom.{{.Domain}}],
	](&getAll.GetAll{{.DomainPlural}}QueryHandler{Repo: repo})

	commonmediator.RegisterValidation(create.Create{{.Domain}}CommandValidation, "{{.Domain}}Create.Validation")
	commonmediator.RegisterValidation(update.Update{{.Domain}}CommandValidation, "{{.Domain}}Update.Validation")
	commonmediator.RegisterValidation(del.Delete{{.Domain}}CommandValidation, "{{.Domain}}Delete.Validation")

	return nil
}
`

const tmplCQRSAppTest = `package applicationtest

import (
	"context"
	"testing"
{{- if .NeedsTime}}
	"time"
{{- end}}

	commondomain "{{.CommonImport}}/domain"
{{- if .EventDriven}}
	commonbus "{{.CommonImport}}/eventbus"
{{- end}}
	commonmediator "{{.CommonImport}}/mediator"
	dom "{{.DomainImport}}"
	infra "{{.InfraImport}}"

	create "{{.AppImport}}/Create{{.Domain}}"
	del "{{.AppImport}}/Delete{{.Domain}}"
	getAll "{{.AppImport}}/GetAll{{.DomainPlural}}"
	get "{{.AppImport}}/Get{{.Domain}}"
	update "{{.AppImport}}/Update{{.Domain}}"
)

func Test{{.Domain}}CQRSCRUD(t *testing.T) {
	commonmediator.Reset()
{{- if .EventDriven}}
	commonbus.Reset()
	received := 0
	for _, topic := range []string{"{{.Domain}}CreatedEvent", "{{.Domain}}UpdatedEvent", "{{.Domain}}DeletedEvent"} {
		commonbus.Subscribe(topic, func(_ context.Context, _ commonbus.Event) error {
			received++
			return nil
		})
	}
{{- end}}
	if err := infra.RegisterModule{{.Domain}}(); err != nil {
		t.Fatalf("register module: %v", err)
	}

	ctx := context.Background()

	id, err := commonmediator.Send[create.Create{{.Domain}}Command, string](ctx, create.Create{{.Domain}}Command{
{{- range .Attrs}}
		{{.Pascal}}: {{.SampleExpr}},
{{- end}}
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	got, err := commonmediator.Send[get.Get{{.Domain}}ByUuidQuery, *dom.{{.Domain}}](ctx, get.Get{{.Domain}}ByUuidQuery{Uuid: id})
	if err != nil || got.UUID != id {
		t.Fatalf("get failed: got=%+v err=%v", got, err)
	}

	if _, err := commonmediator.Send[update.Update{{.Domain}}Command, string](ctx, update.Update{{.Domain}}Command{
		Uuid: id,
{{- range .Attrs}}
		{{.Pascal}}: {{.UpdateExpr}},
{{- end}}
	}); err != nil {
		t.Fatalf("update failed: %v", err)
	}

	page, limit := 1, 10
	paged, err := commonmediator.Send[getAll.GetAll{{.DomainPlural}}Query, commondomain.Paged[dom.{{.Domain}}]](ctx, getAll.GetAll{{.DomainPlural}}Query{
		Page:  &page,
		Limit: &limit,
	})
	if err != nil || paged.Total != 1 {
		t.Fatalf("getAll failed: total=%d err=%v", paged.Total, err)
	}

	if _, err := commonmediator.Send[del.Delete{{.Domain}}Command, string](ctx, del.Delete{{.Domain}}Command{Uuid: id}); err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	if _, err := commonmediator.Send[get.Get{{.Domain}}ByUuidQuery, *dom.{{.Domain}}](ctx, get.Get{{.Domain}}ByUuidQuery{Uuid: id}); err == nil {
		t.Fatal("expected not found after delete")
	}
{{- if .EventDriven}}
	if received != 3 {
		t.Fatalf("expected 3 published domain events, got %d", received)
	}
{{- end}}
}
`

const tmplServiceCRUD = `package {{.AppPkg}}

import (
	"context"
{{- if .HasString}}
	"strings"
{{- end}}
	"time"

	commondomain "{{.CommonImport}}/domain"
{{- if .EventDriven}}
	commonbus "{{.CommonImport}}/eventbus"
	ev "{{.EventImport}}"
{{- end}}
	dom "{{.DomainImport}}"
{{- if and (not .SamePortApp) (not .SameDomainPort)}}
	port "{{.PortImport}}"
{{- end}}
)

type {{.Domain}}Service struct {
{{- if .SamePortApp}}
	Repo I{{.RepoBase}}Repository
{{- else if .SameDomainPort}}
	Repo dom.I{{.RepoBase}}Repository
{{- else}}
	Repo port.I{{.RepoBase}}Repository
{{- end}}
}

{{- if .SamePortApp}}
func New{{.Domain}}Service(repo I{{.RepoBase}}Repository) *{{.Domain}}Service {
{{- else if .SameDomainPort}}
func New{{.Domain}}Service(repo dom.I{{.RepoBase}}Repository) *{{.Domain}}Service {
{{- else}}
func New{{.Domain}}Service(repo port.I{{.RepoBase}}Repository) *{{.Domain}}Service {
{{- end}}
	return &{{.Domain}}Service{Repo: repo}
}

func (s *{{.Domain}}Service) Create(
	ctx context.Context,
{{- range .Attrs}}
	{{.Camel}} {{.Type}},
{{- end}}
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
{{- range .Attrs}}
{{- if .IsString}}
	if strings.TrimSpace({{.Camel}}) == "" {
		return "", commondomain.ValidationError("{{$.Domain}}Create.Validation", "{{.Pascal}} cannot be blank")
	}
{{- end}}
{{- end}}

	res := dom.New{{.Domain}}(
{{- range .Attrs}}
		{{.Camel}},
{{- end}}
	)
	if !res.IsSuccess {
		return "", res.Error
	}
	if err := s.Repo.Create(ctx, res.Value); err != nil {
		return "", err
	}
{{- if .EventDriven}}
	if err := commonbus.Publish(ctx, ev.{{.Domain}}CreatedEvent{
		EventID:    commondomain.NewUUID(),
		{{.Domain}}UUID: res.Value.UUID,
		OccurredOn: time.Now().UTC(),
	}); err != nil {
		return "", err
	}
{{- end}}
	return res.Value.UUID, nil
}

func (s *{{.Domain}}Service) Update(
	ctx context.Context,
	rawUUID string,
{{- range .Attrs}}
	{{.Camel}} {{.Type}},
{{- end}}
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	uid, err := commondomain.ParseUUID(rawUUID)
	if err != nil {
		return "", dom.InvalidUuid()
	}
{{- range .Attrs}}
{{- if .IsString}}
	if strings.TrimSpace({{.Camel}}) == "" {
		return "", commondomain.ValidationError("{{$.Domain}}Update.Validation", "{{.Pascal}} cannot be blank")
	}
{{- end}}
{{- end}}

	existing, err := s.Repo.GetByUuid(ctx, uid)
	if err != nil {
		return "", err
	}
	res := dom.Update{{.Domain}}(
		existing,
		uid,
{{- range .Attrs}}
		{{.Camel}},
{{- end}}
	)
	if !res.IsSuccess {
		return "", res.Error
	}
	if err := s.Repo.Update(ctx, res.Value); err != nil {
		return "", err
	}
{{- if .EventDriven}}
	if err := commonbus.Publish(ctx, ev.{{.Domain}}UpdatedEvent{
		EventID:    commondomain.NewUUID(),
		{{.Domain}}UUID: res.Value.UUID,
		OccurredOn: time.Now().UTC(),
	}); err != nil {
		return "", err
	}
{{- end}}
	return res.Value.UUID, nil
}

func (s *{{.Domain}}Service) Delete(ctx context.Context, rawUUID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	uid, err := commondomain.ParseUUID(rawUUID)
	if err != nil {
		return "", dom.InvalidUuid()
	}
	if err := s.Repo.Delete(ctx, uid); err != nil {
		return "", err
	}
{{- if .EventDriven}}
	if err := commonbus.Publish(ctx, ev.{{.Domain}}DeletedEvent{
		EventID:    commondomain.NewUUID(),
		{{.Domain}}UUID: uid,
		OccurredOn: time.Now().UTC(),
	}); err != nil {
		return "", err
	}
{{- end}}
	return uid, nil
}

func (s *{{.Domain}}Service) GetByUuid(ctx context.Context, rawUUID string) (*dom.{{.Domain}}, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	uid, err := commondomain.ParseUUID(rawUUID)
	if err != nil {
		return nil, dom.NotFound(rawUUID)
	}
	return s.Repo.GetByUuid(ctx, uid)
}

func (s *{{.Domain}}Service) GetAll(
	ctx context.Context,
	search string,
	filters []commondomain.SearchFilter,
	page, limit *int,
) (commondomain.Paged[dom.{{.Domain}}], error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	items, total, err := s.Repo.GetAll(ctx, search, filters, page, limit)
	if err != nil {
		return commondomain.Paged[dom.{{.Domain}}]{}, err
	}

	currentPage := 1
	totalPages := 1
	if page != nil {
		currentPage = *page
	}
	if limit != nil && *limit > 0 {
		totalPages = int((total + int64(*limit) - 1) / int64(*limit))
		if totalPages < 1 {
			totalPages = 1
		}
	}
	return commondomain.Paged[dom.{{.Domain}}]{
		Data:        items,
		Total:       total,
		CurrentPage: currentPage,
		TotalPages:  totalPages,
	}, nil
}
`

const tmplServiceCRUDTest = `package servicetest

import (
	"context"
	"testing"
{{- if .NeedsTime}}
	"time"
{{- end}}

{{- if .EventDriven}}
	commonbus "{{.CommonImport}}/eventbus"
{{- end}}
	app "{{.AppImport}}"
	infra "{{.InfraImport}}"
)

func Test{{.Domain}}ServiceCRUD(t *testing.T) {
{{- if .EventDriven}}
	commonbus.Reset()
	received := 0
	for _, topic := range []string{"{{.Domain}}CreatedEvent", "{{.Domain}}UpdatedEvent", "{{.Domain}}DeletedEvent"} {
		commonbus.Subscribe(topic, func(_ context.Context, _ commonbus.Event) error {
			received++
			return nil
		})
	}
{{- end}}
	repo := infra.New{{.RepoBase}}Repository()
	svc := app.New{{.Domain}}Service(repo)
	ctx := context.Background()

	id, err := svc.Create(ctx{{range .Attrs}}, {{.SampleExpr}}{{end}})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	got, err := svc.GetByUuid(ctx, id)
	if err != nil || got.UUID != id {
		t.Fatalf("get failed: got=%+v err=%v", got, err)
	}

	if _, err := svc.Update(ctx, id{{range .Attrs}}, {{.UpdateExpr}}{{end}}); err != nil {
		t.Fatalf("update failed: %v", err)
	}

	page, limit := 1, 10
	paged, err := svc.GetAll(ctx, "", nil, &page, &limit)
	if err != nil || paged.Total != 1 {
		t.Fatalf("getAll failed: total=%d err=%v", paged.Total, err)
	}

	if _, err := svc.Delete(ctx, id); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, err := svc.GetByUuid(ctx, id); err == nil {
		t.Fatal("expected not found after delete")
	}
{{- if .EventDriven}}
	if received != 3 {
		t.Fatalf("expected 3 published domain events, got %d", received)
	}
{{- end}}
}
`
