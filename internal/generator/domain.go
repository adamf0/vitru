package generator

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type DomainOptions struct {
	Dir       string
	Module    string
	Name      string
	Attribute string
	Force     bool
}

type EventOptions struct {
	Dir    string
	Module string
	Name   string
	Domain string
	Force  bool
}

func resolveModuleName(spec arch.Spec, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if spec.RequiresModule() {
			return "", fmt.Errorf("--module is required for %s architecture", spec.Topology)
		}
		return "app", nil
	}
	if err := ValidateModuleName(raw); err != nil {
		return "", err
	}
	return ToPkgName(raw), nil
}

func CreateDomain(opts DomainOptions) (*Report, error) {
	cfg, _, spec, modName, err := loadModuleContext(opts.Dir, opts.Module)
	if err != nil {
		return nil, err
	}

	domainName := ToPascal(opts.Name)
	if err := ValidateIdent(domainName); err != nil {
		return nil, fmt.Errorf("invalid domain name %q: %w", opts.Name, err)
	}

	attrs, err := ParseAttributes(opts.Attribute)
	if err != nil {
		return nil, err
	}
	attrViews := BuildAttrViews(attrs)

	w, err := NewWriter(opts.Dir, opts.Force)
	if err != nil {
		return nil, err
	}
	l := spec.Layout(cfg.Project, modName)

	data := struct {
		Domain       string
		DomainCamel  string
		DomainSnake  string
		DomainPkg    string
		DomainImport string
		EventPkg     string
		EventImport  string
		CommonImport string
		DDD          bool
		Attrs        []AttrView
		NeedsTime    bool
	}{
		Domain:       domainName,
		DomainCamel:  ToCamel(domainName),
		DomainSnake:  ToSnake(domainName),
		DomainPkg:    l.DomainPkg,
		DomainImport: l.DomainImport,
		EventPkg:     l.EventPkg,
		EventImport:  l.EventImport,
		CommonImport: l.CommonImport,
		DDD:          spec.DDD,
		Attrs:        attrViews,
		NeedsTime:    AttrsNeedTime(attrViews),
	}

	entitySrc, err := Render("domain/entity", tmplDomainEntity, data)
	if err != nil {
		return nil, err
	}
	if err := w.WriteFile(filepath.Join(l.DomainRel, domainName+".go"), entitySrc, false); err != nil {
		return nil, err
	}

	errorsSrc, err := Render("domain/errors", tmplDomainErrors, data)
	if err != nil {
		return nil, err
	}
	if err := w.WriteFile(filepath.Join(l.DomainRel, domainName+"Errors.go"), errorsSrc, false); err != nil {
		return nil, err
	}

	if spec.HasEvents() {
		suffixes := []string{"Created", "Updated"}
		if spec.EventDriven {
			suffixes = append(suffixes, "Deleted")
		}
		for _, suffix := range suffixes {
			evName := domainName + suffix + "Event"
			evSrc, err := Render("event/"+evName, tmplDomainEvent, struct {
				EventPkg  string
				EventName string
				Domain    string
			}{
				EventPkg:  l.EventPkg,
				EventName: evName,
				Domain:    domainName,
			})
			if err != nil {
				return nil, err
			}
			if err := w.WriteFile(filepath.Join(l.EventRel, evName+".go"), evSrc, false); err != nil {
				return nil, err
			}
		}
		if spec.EventDriven {
			subSrc, err := Render("event/subscriber", tmplEventSubscriber, struct {
				EventPkg     string
				Domain       string
				CommonImport string
			}{
				EventPkg:     l.EventPkg,
				Domain:       domainName,
				CommonImport: l.CommonImport,
			})
			if err != nil {
				return nil, err
			}
			if err := w.WriteFile(filepath.Join(l.EventRel, domainName+"Subscriber.go"), subSrc, false); err != nil {
				return nil, err
			}
		}
	}

	testSrc, err := Render("domaintest", tmplDomainTest, data)
	if err != nil {
		return nil, err
	}
	if err := w.WriteFile(filepath.Join(l.DomainTestRel, domainName+"_test.go"), testSrc, false); err != nil {
		return nil, err
	}

	mod := cfg.UpsertModule(modName)
	mod.UpsertDomain(config.DomainSpec{
		Name:       domainName,
		Attributes: attrs,
	})
	if err := cfg.Save(opts.Dir); err != nil {
		return nil, err
	}

	return &w.Report, nil
}

func CreateEvent(opts EventOptions) (*Report, error) {
	cfg, _, spec, modName, err := loadModuleContext(opts.Dir, opts.Module)
	if err != nil {
		return nil, err
	}

	evName := ToPascal(opts.Name)
	if err := ValidateIdent(evName); err != nil {
		return nil, fmt.Errorf("invalid event name %q: %w", opts.Name, err)
	}
	if !strings.HasSuffix(evName, "Event") {
		evName += "Event"
	}

	domainName := ToPascal(opts.Domain)
	if domainName == "" {
		if mod := cfg.FindModule(modName); mod != nil && len(mod.Domains) > 0 {
			domainName = mod.Domains[0].Name
		} else {
			domainName = ToPascal(modName)
		}
	}

	w, err := NewWriter(opts.Dir, opts.Force)
	if err != nil {
		return nil, err
	}
	l := spec.Layout(cfg.Project, modName)

	evSrc, err := Render("event/"+evName, tmplDomainEvent, struct {
		EventPkg  string
		EventName string
		Domain    string
	}{
		EventPkg:  l.EventPkg,
		EventName: evName,
		Domain:    domainName,
	})
	if err != nil {
		return nil, err
	}
	if err := w.WriteFile(filepath.Join(l.EventRel, evName+".go"), evSrc, false); err != nil {
		return nil, err
	}

	return &w.Report, nil
}

const tmplDomainEntity = `package {{.DomainPkg}}

import (
{{- if or .DDD .NeedsTime}}
	"time"
{{- end}}

	common "{{.CommonImport}}/domain"
{{- if .DDD}}
	event "{{.EventImport}}"
{{- end}}
)

type {{.Domain}} struct {
{{- if .DDD}}
	common.Entity
{{- end}}

	ID   uint   ` + "`json:\"id\"`" + `
	UUID string ` + "`json:\"uuid\"`" + `
{{- range .Attrs}}
	{{.Pascal}} {{.Type}} ` + "`json:\"{{.Snake}}\"`" + `
{{- end}}
}

func ({{.Domain}}) TableName() string {
	return "{{.DomainSnake}}"
}

func New{{.Domain}}(
{{- range .Attrs}}
	{{.Camel}} {{.Type}},
{{- end}}
) common.ResultValue[*{{.Domain}}] {
	item := &{{.Domain}}{
		UUID: common.NewUUID(),
{{- range .Attrs}}
		{{.Pascal}}: {{.Camel}},
{{- end}}
	}
{{- if .DDD}}

	item.Raise(event.{{.Domain}}CreatedEvent{
		EventID:    common.NewUUID(),
		OccurredOn: time.Now().UTC(),
		{{.Domain}}UUID: item.UUID,
	})
{{- end}}

	return common.SuccessValue(item)
}

func Update{{.Domain}}(
	prev *{{.Domain}},
	uid string,
{{- range .Attrs}}
	{{.Camel}} {{.Type}},
{{- end}}
) common.ResultValue[*{{.Domain}}] {
	if prev == nil {
		return common.FailureValue[*{{.Domain}}](EmptyData())
	}
	if prev.UUID != uid {
		return common.FailureValue[*{{.Domain}}](InvalidData())
	}
{{- range .Attrs}}
	prev.{{.Pascal}} = {{.Camel}}
{{- end}}
{{- if .DDD}}

	prev.Raise(event.{{.Domain}}UpdatedEvent{
		EventID:    common.NewUUID(),
		OccurredOn: time.Now().UTC(),
		{{.Domain}}UUID: prev.UUID,
	})
{{- end}}

	return common.SuccessValue(prev)
}
`

const tmplDomainErrors = `package {{.DomainPkg}}

import (
	"fmt"

	commondomain "{{.CommonImport}}/domain"
)

func EmptyData() commondomain.Error {
	return commondomain.NotFoundError("{{.Domain}}.EmptyData", "data is not found")
}

func InvalidUuid() commondomain.Error {
	return commondomain.ValidationError("{{.Domain}}.InvalidUuid", "uuid is invalid")
}

func InvalidData() commondomain.Error {
	return commondomain.ValidationError("{{.Domain}}.InvalidData", "data is invalid")
}

func NotFound(id string) commondomain.Error {
	return commondomain.NotFoundError("{{.Domain}}.NotFound", fmt.Sprintf("{{.Domain}} with identifier %s not found", id))
}
`

const tmplDomainEvent = `package {{.EventPkg}}

import "time"

type {{.EventName}} struct {
	EventID    string
	{{.Domain}}UUID string
	OccurredOn time.Time
}

func ({{.EventName}}) EventName() string {
	return "{{.EventName}}"
}

func (e {{.EventName}}) ID() string {
	return e.EventID
}

func (e {{.EventName}}) OccurredOnUTC() time.Time {
	return e.OccurredOn
}
`

const tmplEventSubscriber = `package {{.EventPkg}}

import (
	"context"
	"log"

	commonbus "{{.CommonImport}}/eventbus"
)

func Register{{.Domain}}Subscribers() {
	for _, name := range []string{
		"{{.Domain}}CreatedEvent",
		"{{.Domain}}UpdatedEvent",
		"{{.Domain}}DeletedEvent",
	} {
		topic := name
		commonbus.Subscribe(topic, func(_ context.Context, ev commonbus.Event) error {
			log.Printf("[eventbus] handled %s id=%s", topic, ev.ID())
			return nil
		})
	}
}
`

const tmplDomainTest = `package domaintest

import (
	"testing"
{{- if .NeedsTime}}
	"time"
{{- end}}

	dom "{{.DomainImport}}"
)

func TestNewAndUpdate{{.Domain}}(t *testing.T) {
	created := dom.New{{.Domain}}(
{{- range .Attrs}}
		{{.SampleExpr}},
{{- end}}
	)
	if !created.IsSuccess || created.Value == nil {
		t.Fatalf("expected success, got error: %v", created.Error)
	}
	if created.Value.UUID == "" {
		t.Fatal("expected generated UUID")
	}
{{- if .DDD}}
	if len(created.Value.DomainEvents()) != 1 {
		t.Fatalf("expected 1 created domain event, got %d", len(created.Value.DomainEvents()))
	}
{{- end}}

	updated := dom.Update{{.Domain}}(
		created.Value,
		created.Value.UUID,
{{- range .Attrs}}
		{{.UpdateExpr}},
{{- end}}
	)
	if !updated.IsSuccess {
		t.Fatalf("expected update success, got error: %v", updated.Error)
	}
{{- if .DDD}}
	if len(updated.Value.DomainEvents()) != 2 {
		t.Fatalf("expected 2 domain events after update, got %d", len(updated.Value.DomainEvents()))
	}
{{- end}}

	bad := dom.Update{{.Domain}}(
		nil,
		"invalid",
{{- range .Attrs}}
		{{.SampleExpr}},
{{- end}}
	)
	if bad.IsSuccess {
		t.Fatal("expected failure when prev is nil")
	}
}
`
