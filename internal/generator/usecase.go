package generator

import (
	"fmt"
	"path/filepath"
	"strings"
)

type UsecaseOptions struct {
	Dir    string
	Module string
	Name   string
	Domain string
	Type   string // "command" or "query" (used when CQRS)
	Force  bool
}

func CreateUsecase(opts UsecaseOptions) (*Report, error) {
	cfg, _, spec, modName, err := loadModuleContext(opts.Dir, opts.Module)
	if err != nil {
		return nil, err
	}

	ucName := ToPascal(opts.Name)
	if err := ValidateIdent(ucName); err != nil {
		return nil, fmt.Errorf("invalid usecase name %q: %w", opts.Name, err)
	}

	kind := strings.ToLower(strings.TrimSpace(opts.Type))
	if kind == "" {
		kind = "command"
	}
	if kind != "command" && kind != "query" {
		return nil, fmt.Errorf("invalid --type %q (supported: command, query)", opts.Type)
	}

	w, err := NewWriter(opts.Dir, opts.Force)
	if err != nil {
		return nil, err
	}
	l := spec.Layout(cfg.Project, modName)

	var repoBase string
	if mod := cfg.FindModule(modName); mod != nil && len(mod.Repos) > 0 {
		repoBase = mod.Repos[0].Name
	}

	data := struct {
		Name           string
		Kind           string
		KindTitle      string
		AppPkg         string
		PortImport     string
		DomainImport   string
		SamePortApp    bool
		SameDomainPort bool
		HasRepo        bool
		RepoBase       string
	}{
		Name:           ucName,
		Kind:           kind,
		KindTitle:      ToPascal(kind),
		AppPkg:         l.AppPkg,
		PortImport:     l.PortImport,
		DomainImport:   l.DomainImport,
		SamePortApp:    l.PortImport == l.AppImport,
		SameDomainPort: l.PortImport == l.DomainImport,
		HasRepo:        repoBase != "",
		RepoBase:       repoBase,
	}

	if spec.CQRS {
		dir := filepath.Join(l.AppRel, ucName)
		reqSrc, err := Render("usecase/req", tmplCustomCQRSReq, data)
		if err != nil {
			return nil, err
		}
		if err := w.WriteFile(filepath.Join(dir, ucName+data.KindTitle+".go"), reqSrc, false); err != nil {
			return nil, err
		}

		handlerSrc, err := Render("usecase/handler", tmplCustomCQRSHandler, data)
		if err != nil {
			return nil, err
		}
		if err := w.WriteFile(filepath.Join(dir, ucName+data.KindTitle+"Handler.go"), handlerSrc, false); err != nil {
			return nil, err
		}

		if kind == "command" {
			valSrc, err := Render("usecase/val", tmplCustomCQRSValidation, data)
			if err != nil {
				return nil, err
			}
			if err := w.WriteFile(filepath.Join(dir, ucName+"CommandValidation.go"), valSrc, false); err != nil {
				return nil, err
			}
		}
		return &w.Report, nil
	}

	ucSrc, err := Render("usecase/plain", tmplCustomUsecase, data)
	if err != nil {
		return nil, err
	}
	if err := w.WriteFile(filepath.Join(l.AppRel, ucName+"UseCase.go"), ucSrc, false); err != nil {
		return nil, err
	}
	return &w.Report, nil
}

const tmplCustomCQRSReq = `package application

type {{.Name}}{{.KindTitle}} struct {
	Uuid string
}
`

const tmplCustomCQRSHandler = `package application

import (
	"context"
{{- if .HasRepo}}

	port "{{.PortImport}}"
{{- end}}
)

type {{.Name}}{{.KindTitle}}Handler struct {
{{- if .HasRepo}}
	Repo port.I{{.RepoBase}}Repository
{{- end}}
}

func (h *{{.Name}}{{.KindTitle}}Handler) Handle(
	ctx context.Context,
	req {{.Name}}{{.KindTitle}},
) (string, error) {
	return req.Uuid, nil
}
`

const tmplCustomCQRSValidation = `package application

import (
	"errors"
	"strings"
)

func {{.Name}}CommandValidation(cmd {{.Name}}Command) error {
	if strings.TrimSpace(cmd.Uuid) == "" {
		return errors.New("Uuid cannot be blank")
	}
	return nil
}
`

const tmplCustomUsecase = `package {{.AppPkg}}

import (
	"context"
{{- if and .HasRepo (not .SamePortApp)}}

	port "{{.PortImport}}"
{{- end}}
)

type {{.Name}}UseCase struct {
{{- if .HasRepo}}
{{- if .SamePortApp}}
	Repo I{{.RepoBase}}Repository
{{- else}}
	Repo port.I{{.RepoBase}}Repository
{{- end}}
{{- end}}
}

func (u *{{.Name}}UseCase) Execute(ctx context.Context) error {
	return nil
}
`
