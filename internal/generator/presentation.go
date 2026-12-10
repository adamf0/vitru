package generator

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type PresentationOptions struct {
	Dir    string
	Module string
	Kinds  string // comma-separated: http, cmd (alias: cli)
	Domain string
	Force  bool
}

func CreatePresentation(opts PresentationOptions) (*Report, error) {
	cfg, projSpec, spec, modName, err := loadModuleContext(opts.Dir, opts.Module)
	if err != nil {
		return nil, err
	}

	kinds, err := parsePresentationKinds(opts.Kinds)
	if err != nil {
		return nil, err
	}

	mod := cfg.UpsertModule(modName)

	var domSpec *config.DomainSpec
	if opts.Domain != "" {
		domName := ToPascal(opts.Domain)
		domSpec = mod.FindDomain(domName)
		if domSpec == nil {
			return nil, fmt.Errorf("domain %q not found in module %q", domName, modName)
		}
	} else if len(mod.Domains) > 0 {
		domSpec = &mod.Domains[0]
	}

	domainName := ToPascal(modName)
	var attrs []AttrView
	if domSpec != nil {
		domainName = domSpec.Name
		attrs = BuildAttrViews(domSpec.Attributes)
	}

	var repoSpec *config.RepoSpec
	for i := range mod.Repos {
		if mod.Repos[i].Domain == domainName {
			repoSpec = &mod.Repos[i]
			break
		}
	}
	if repoSpec == nil && len(mod.Repos) > 0 {
		repoSpec = &mod.Repos[0]
	}

	hasCRUD := repoSpec != nil && repoSpec.Init == "crud" && domSpec != nil
	repoBase := domainName
	if repoSpec != nil {
		repoBase = repoSpec.Name
	}

	w, err := NewWriter(opts.Dir, opts.Force)
	if err != nil {
		return nil, err
	}
	l := spec.Layout(cfg.Project, modName)
	hs := resolveHTTPSpec(cfg.HTTPFramework())

	data := struct {
		httpSpec
		Module         string
		Domain         string
		DomainPlural   string
		Route          string
		RoutePlural    string
		RepoBase       string
		HttpPkg        string
		CmdPkg         string
		HttpImport     string
		CmdImport      string
		DomainImport   string
		PortImport     string
		AppImport      string
		InfraImport    string
		EventImport    string
		CommonImport   string
		DocsImport     string
		Swagger        bool
		SameDomainPort bool
		SamePortApp    bool
		CQRS           bool
		EventDriven    bool
		HasCRUD        bool
		Attrs          []AttrView
		NeedsTime      bool
		NeedsStrconv   bool
	}{
		httpSpec:       hs,
		Module:         modName,
		Domain:         domainName,
		DomainPlural:   Plural(domainName),
		Route:          strings.ToLower(domainName),
		RoutePlural:    strings.ToLower(Plural(domainName)),
		RepoBase:       repoBase,
		HttpPkg:        l.HttpPkg,
		CmdPkg:         l.CmdPkg,
		HttpImport:     l.HttpImport,
		CmdImport:      l.CmdImport,
		DomainImport:   l.DomainImport,
		PortImport:     l.PortImport,
		AppImport:      l.AppImport,
		InfraImport:    l.InfraImport,
		EventImport:    l.EventImport,
		CommonImport:   l.CommonImport,
		DocsImport:     cfg.Project + "/services/" + modName + "/docs",
		Swagger:        cfg.Swagger,
		SameDomainPort: l.PortImport == l.DomainImport,
		SamePortApp:    l.PortImport == l.AppImport,
		CQRS:           spec.CQRS,
		EventDriven:    spec.EventDriven,
		HasCRUD:        hasCRUD,
		Attrs:          attrs,
		NeedsTime:      AttrsNeedTime(attrs),
		NeedsStrconv:   AttrsNeedStrconv(attrs),
	}

	var crudPresFiles []string
	for _, k := range kinds {
		switch k {
		case "http":
			httpTmpl, testTmpl := httpTemplatesFor(hs.Framework)
			httpSrc, err := Render("presentation/http", httpTmpl, data)
			if err != nil {
				return nil, err
			}
			httpRel := filepath.Join(l.HttpRel, "Http.go")
			if err := w.WriteFile(httpRel, httpSrc, false); err != nil {
				return nil, err
			}
			if hasCRUD {
				crudPresFiles = append(crudPresFiles, filepath.ToSlash(httpRel))
				testSrc, err := Render("presentation/httptest", testTmpl, data)
				if err != nil {
					return nil, err
				}
				testRel := filepath.Join(l.HttpRel, "Http_test.go")
				if err := w.WriteFile(testRel, testSrc, false); err != nil {
					return nil, err
				}
				crudPresFiles = append(crudPresFiles, filepath.ToSlash(testRel))
			}

			if spec.Topology == arch.TopologyMicroservices {
				svcMain, err := Render("service/http/main", tmplMicroserviceHTTPMain, data)
				if err != nil {
					return nil, err
				}
				if err := w.WriteFile(filepath.Join(l.ServiceCmdRel, "http", "main.go"), svcMain, true); err != nil {
					return nil, err
				}
			}
			mod.AddPresentation("http")

		case "cmd":
			cmdSrc, err := Render("presentation/cmd", tmplPresentationCMD, data)
			if err != nil {
				return nil, err
			}
			cmdRel := filepath.Join(l.CmdRel, "Cmd.go")
			if err := w.WriteFile(cmdRel, cmdSrc, false); err != nil {
				return nil, err
			}
			if hasCRUD {
				crudPresFiles = append(crudPresFiles, filepath.ToSlash(cmdRel))
			}

			entryMain, err := Render("cmd/main", tmplCMDEntryMain, data)
			if err != nil {
				return nil, err
			}
			var entryRel string
			if spec.Topology == arch.TopologyMicroservices {
				entryRel = filepath.Join(l.ServiceCmdRel, "cli", "main.go")
			} else {
				entryRel = filepath.Join("cmd", modName, "main.go")
			}
			if err := w.WriteFile(entryRel, entryMain, true); err != nil {
				return nil, err
			}
			mod.AddPresentation("cmd")
		}
	}

	for _, rel := range crudPresFiles {
		if sum, err := w.Checksum(rel); err == nil {
			mod.SetCRUDChecksum(rel, sum)
		}
	}

	if err := cfg.Save(opts.Dir); err != nil {
		return nil, err
	}
	if cfg.Swagger {
		if err := writeSwaggerArtifacts(w, cfg, projSpec, modName); err != nil {
			return nil, err
		}
	}
	if err := generateBootstrap(w, cfg, projSpec); err != nil {
		return nil, err
	}

	return &w.Report, nil
}

func parsePresentationKinds(raw string) ([]string, error) {
	var kinds []string
	seen := map[string]bool{}
	for _, p := range strings.Split(raw, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if p == "cli" {
			p = "cmd"
		}
		if p != "http" && p != "cmd" {
			return nil, fmt.Errorf("unsupported presentation %q (supported: http, cmd)", p)
		}
		if !seen[p] {
			seen[p] = true
			kinds = append(kinds, p)
		}
	}
	if len(kinds) == 0 {
		return nil, fmt.Errorf("presentation type is required (supported: http, cmd)")
	}
	return kinds, nil
}

const tmplPresentationHTTP = `package {{.HttpPkg}}

{{- if .HasCRUD}}
import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
{{- if .NeedsTime}}
	"time"
{{- end}}

	commondomain "{{.CommonImport}}/domain"
{{- if .CQRS}}
	commonmediator "{{.CommonImport}}/mediator"
{{- end}}
	commonpres "{{.CommonImport}}/presentation"
{{- if or .CQRS .SameDomainPort}}
	dom "{{.DomainImport}}"
{{- end}}
{{- if .CQRS}}
	create "{{.AppImport}}/Create{{.Domain}}"
	del "{{.AppImport}}/Delete{{.Domain}}"
	getAll "{{.AppImport}}/GetAll{{.DomainPlural}}"
	get "{{.AppImport}}/Get{{.Domain}}"
	update "{{.AppImport}}/Update{{.Domain}}"
{{- else}}
	app "{{.AppImport}}"
{{- if and (not .SameDomainPort) (not .SamePortApp)}}
	port "{{.PortImport}}"
{{- end}}
{{- end}}
)

type {{.Domain}}Payload struct {
{{- range .Attrs}}
	{{.Pascal}} {{.Type}} ` + "`json:\"{{.Snake}}\"`" + `
{{- end}}
}

func decode{{.Domain}}Payload(r *http.Request) ({{.Domain}}Payload, error) {
	var p {{.Domain}}Payload
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") || ct == "" {
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&p); err == nil {
				return p, nil
			}
		}
	}
	if err := r.ParseForm(); err != nil {
		return p, err
	}
{{- range .Attrs}}
	if raw := r.FormValue("{{.Snake}}"); raw != "" {
{{- if eq .Type "string"}}
		p.{{.Pascal}} = raw
{{- else if eq .Type "int"}}
		if v, err := strconv.Atoi(raw); err == nil {
			p.{{.Pascal}} = v
		}
{{- else if eq .Type "int64"}}
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
			p.{{.Pascal}} = v
		}
{{- else if eq .Type "uint"}}
		if v, err := strconv.ParseUint(raw, 10, 64); err == nil {
			p.{{.Pascal}} = uint(v)
		}
{{- else if eq .Type "float64"}}
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			p.{{.Pascal}} = v
		}
{{- else if eq .Type "bool"}}
		if v, err := strconv.ParseBool(raw); err == nil {
			p.{{.Pascal}} = v
		}
{{- else if eq .Type "time.Time"}}
		if v, err := time.Parse(time.RFC3339, raw); err == nil {
			p.{{.Pascal}} = v
		}
{{- end}}
	}
{{- end}}
	return p, nil
}

{{- if .CQRS}}
func Module{{.Domain}}(mux *http.ServeMux) {
	mux.HandleFunc("POST /{{.Route}}", Create{{.Domain}}HandlerFunc)
	mux.HandleFunc("PUT /{{.Route}}/{uuid}", Update{{.Domain}}HandlerFunc)
	mux.HandleFunc("DELETE /{{.Route}}/{uuid}", Delete{{.Domain}}HandlerFunc)
	mux.HandleFunc("GET /{{.Route}}/{uuid}", Get{{.Domain}}HandlerFunc)
	mux.HandleFunc("GET /{{.RoutePlural}}", GetAll{{.DomainPlural}}HandlerFunc)
}

// Create{{.Domain}}HandlerFunc godoc
// @Summary Create new {{.Domain}}
// @Tags {{.Domain}}
// @Accept json
// @Produce json
// @Success 200 {object} map[string]string
// @Failure 400 {object} commonpres.ErrorResponse
// @Router /{{.Route}} [post]
func Create{{.Domain}}HandlerFunc(w http.ResponseWriter, r *http.Request) {
	{{if .Attrs}}p{{else}}_{{end}}, err := decode{{.Domain}}Payload(r)
	if err != nil {
		commonpres.HandleError(w, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
		return
	}
	cmd := create.Create{{.Domain}}Command{
{{- range .Attrs}}
		{{.Pascal}}: p.{{.Pascal}},
{{- end}}
	}
	uid, err := commonmediator.Send[create.Create{{.Domain}}Command, string](r.Context(), cmd)
	if err != nil {
		commonpres.HandleError(w, err)
		return
	}
	commonpres.JsonUUID(w, uid)
}

// Update{{.Domain}}HandlerFunc godoc
// @Summary Update existing {{.Domain}}
// @Tags {{.Domain}}
// @Accept json
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} map[string]string
// @Failure 400 {object} commonpres.ErrorResponse
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [put]
func Update{{.Domain}}HandlerFunc(w http.ResponseWriter, r *http.Request) {
	{{if .Attrs}}p{{else}}_{{end}}, err := decode{{.Domain}}Payload(r)
	if err != nil {
		commonpres.HandleError(w, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
		return
	}
	cmd := update.Update{{.Domain}}Command{
		Uuid: r.PathValue("uuid"),
{{- range .Attrs}}
		{{.Pascal}}: p.{{.Pascal}},
{{- end}}
	}
	uid, err := commonmediator.Send[update.Update{{.Domain}}Command, string](r.Context(), cmd)
	if err != nil {
		commonpres.HandleError(w, err)
		return
	}
	commonpres.JsonUUID(w, uid)
}

// Delete{{.Domain}}HandlerFunc godoc
// @Summary Delete {{.Domain}}
// @Tags {{.Domain}}
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} map[string]string
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [delete]
func Delete{{.Domain}}HandlerFunc(w http.ResponseWriter, r *http.Request) {
	cmd := del.Delete{{.Domain}}Command{Uuid: r.PathValue("uuid")}
	uid, err := commonmediator.Send[del.Delete{{.Domain}}Command, string](r.Context(), cmd)
	if err != nil {
		commonpres.HandleError(w, err)
		return
	}
	commonpres.JsonUUID(w, uid)
}

// Get{{.Domain}}HandlerFunc godoc
// @Summary Get {{.Domain}} by UUID
// @Tags {{.Domain}}
// @Produce json
// @Param uuid path string true "{{.Domain}} UUID"
// @Success 200 {object} dom.{{.Domain}}
// @Failure 404 {object} commonpres.ErrorResponse
// @Router /{{.Route}}/{uuid} [get]
func Get{{.Domain}}HandlerFunc(w http.ResponseWriter, r *http.Request) {
	q := get.Get{{.Domain}}ByUuidQuery{Uuid: r.PathValue("uuid")}
	item, err := commonmediator.Send[get.Get{{.Domain}}ByUuidQuery, *dom.{{.Domain}}](r.Context(), q)
	if err != nil {
		commonpres.HandleError(w, err)
		return
	}
	commonpres.WriteJSON(w, http.StatusOK, item)
}

// GetAll{{.DomainPlural}}HandlerFunc godoc
// @Summary List {{.DomainPlural}}
// @Tags {{.Domain}}
// @Produce json
// @Param page query int false "Page number"
// @Param limit query int false "Items per page"
// @Param search query string false "Search keyword"
// @Param filters query string false "Filters (field:op:value;...)"
// @Success 200 {object} commondomain.Paged[dom.{{.Domain}}]
// @Router /{{.RoutePlural}} [get]
func GetAll{{.DomainPlural}}HandlerFunc(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 {
		limit = 10
	}
	query := getAll.GetAll{{.DomainPlural}}Query{
		Search:        q.Get("search"),
		SearchFilters: commonpres.ParseSearchFilters(q.Get("filters")),
		Page:          &page,
		Limit:         &limit,
	}
	res, err := commonmediator.Send[getAll.GetAll{{.DomainPlural}}Query, commondomain.Paged[dom.{{.Domain}}]](r.Context(), query)
	if err != nil {
		commonpres.HandleError(w, err)
		return
	}
	commonpres.WriteJSON(w, http.StatusOK, res)
}
{{- else}}
{{- if .SamePortApp}}
func Module{{.Domain}}(mux *http.ServeMux, repo app.I{{.RepoBase}}Repository) {
{{- else if .SameDomainPort}}
func Module{{.Domain}}(mux *http.ServeMux, repo dom.I{{.RepoBase}}Repository) {
{{- else}}
func Module{{.Domain}}(mux *http.ServeMux, repo port.I{{.RepoBase}}Repository) {
{{- end}}
	svc := app.New{{.Domain}}Service(repo)

	mux.HandleFunc("POST /{{.Route}}", func(w http.ResponseWriter, r *http.Request) {
		{{if .Attrs}}p{{else}}_{{end}}, err := decode{{.Domain}}Payload(r)
		if err != nil {
			commonpres.HandleError(w, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
			return
		}
		uid, err := svc.Create(r.Context(){{range .Attrs}}, p.{{.Pascal}}{{end}})
		if err != nil {
			commonpres.HandleError(w, err)
			return
		}
		commonpres.JsonUUID(w, uid)
	})

	mux.HandleFunc("PUT /{{.Route}}/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		{{if .Attrs}}p{{else}}_{{end}}, err := decode{{.Domain}}Payload(r)
		if err != nil {
			commonpres.HandleError(w, commondomain.ValidationError("{{.Domain}}.Payload", err.Error()))
			return
		}
		uid, err := svc.Update(r.Context(), r.PathValue("uuid"){{range .Attrs}}, p.{{.Pascal}}{{end}})
		if err != nil {
			commonpres.HandleError(w, err)
			return
		}
		commonpres.JsonUUID(w, uid)
	})

	mux.HandleFunc("DELETE /{{.Route}}/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		uid, err := svc.Delete(r.Context(), r.PathValue("uuid"))
		if err != nil {
			commonpres.HandleError(w, err)
			return
		}
		commonpres.JsonUUID(w, uid)
	})

	mux.HandleFunc("GET /{{.Route}}/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		item, err := svc.GetByUuid(r.Context(), r.PathValue("uuid"))
		if err != nil {
			commonpres.HandleError(w, err)
			return
		}
		commonpres.WriteJSON(w, http.StatusOK, item)
	})

	mux.HandleFunc("GET /{{.RoutePlural}}", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		if page < 1 {
			page = 1
		}
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit < 1 {
			limit = 10
		}
		res, err := svc.GetAll(r.Context(), q.Get("search"), commonpres.ParseSearchFilters(q.Get("filters")), &page, &limit)
		if err != nil {
			commonpres.HandleError(w, err)
			return
		}
		commonpres.WriteJSON(w, http.StatusOK, res)
	})
}
{{- end}}
{{- else}}
import (
	"net/http"

	commonpres "{{.CommonImport}}/presentation"
)

func Module{{.Domain}}(mux *http.ServeMux) {
	mux.HandleFunc("GET /{{.Route}}/health", func(w http.ResponseWriter, _ *http.Request) {
		commonpres.WriteJSON(w, http.StatusOK, map[string]string{"module": "{{.Module}}", "status": "ok"})
	})
}
{{- end}}
`

const tmplPresentationCMD = `package {{.CmdPkg}}

{{- if .HasCRUD}}
import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
{{- if .NeedsTime}}
	"time"
{{- end}}

{{- if .CQRS}}
	commondomain "{{.CommonImport}}/domain"
	commonmediator "{{.CommonImport}}/mediator"
	dom "{{.DomainImport}}"
	create "{{.AppImport}}/Create{{.Domain}}"
	del "{{.AppImport}}/Delete{{.Domain}}"
	getAll "{{.AppImport}}/GetAll{{.DomainPlural}}"
	get "{{.AppImport}}/Get{{.Domain}}"
	update "{{.AppImport}}/Update{{.Domain}}"
{{- else}}
	app "{{.AppImport}}"
{{- if .SameDomainPort}}
	dom "{{.DomainImport}}"
{{- else if not .SamePortApp}}
	port "{{.PortImport}}"
{{- end}}
{{- end}}
)

{{- if .CQRS}}
func Run{{.Domain}}CLI(ctx context.Context, args []string) error {
{{- else if .SamePortApp}}
func Run{{.Domain}}CLI(ctx context.Context, repo app.I{{.RepoBase}}Repository, args []string) error {
	svc := app.New{{.Domain}}Service(repo)
{{- else if .SameDomainPort}}
func Run{{.Domain}}CLI(ctx context.Context, repo dom.I{{.RepoBase}}Repository, args []string) error {
	svc := app.New{{.Domain}}Service(repo)
{{- else}}
func Run{{.Domain}}CLI(ctx context.Context, repo port.I{{.RepoBase}}Repository, args []string) error {
	svc := app.New{{.Domain}}Service(repo)
{{- end}}
	if len(args) == 0 {
		fmt.Println("Usage: {{.Route}} <create|list|get|update|delete> [flags]")
		return nil
	}

	action := args[0]
	rest := args[1:]

	switch action {
	case "create":
		fs := flag.NewFlagSet("create", flag.ContinueOnError)
{{- range .Attrs}}
{{- if eq .Type "string"}}
		f{{.Pascal}} := fs.String("{{.Snake}}", "", "{{.Pascal}}")
{{- else if eq .Type "int"}}
		f{{.Pascal}} := fs.Int("{{.Snake}}", 0, "{{.Pascal}}")
{{- else if eq .Type "int64"}}
		f{{.Pascal}} := fs.Int64("{{.Snake}}", 0, "{{.Pascal}}")
{{- else if eq .Type "uint"}}
		f{{.Pascal}} := fs.Uint("{{.Snake}}", 0, "{{.Pascal}}")
{{- else if eq .Type "float64"}}
		f{{.Pascal}} := fs.Float64("{{.Snake}}", 0, "{{.Pascal}}")
{{- else if eq .Type "bool"}}
		f{{.Pascal}} := fs.Bool("{{.Snake}}", false, "{{.Pascal}}")
{{- else if eq .Type "time.Time"}}
		f{{.Pascal}}Raw := fs.String("{{.Snake}}", "", "{{.Pascal}} (RFC3339)")
{{- end}}
{{- end}}
		if err := fs.Parse(rest); err != nil {
			return err
		}
{{- range .Attrs}}
{{- if eq .Type "time.Time"}}
		var f{{.Pascal}}Val time.Time
		if *f{{.Pascal}}Raw != "" {
			parsed, err := time.Parse(time.RFC3339, *f{{.Pascal}}Raw)
			if err != nil {
				return err
			}
			f{{.Pascal}}Val = parsed
		}
{{- end}}
{{- end}}
{{- if .CQRS}}
		uid, err := commonmediator.Send[create.Create{{.Domain}}Command, string](ctx, create.Create{{.Domain}}Command{
{{- range .Attrs}}
{{- if eq .Type "time.Time"}}
			{{.Pascal}}: f{{.Pascal}}Val,
{{- else}}
			{{.Pascal}}: *f{{.Pascal}},
{{- end}}
{{- end}}
		})
{{- else}}
		uid, err := svc.Create(ctx{{range .Attrs}}{{if eq .Type "time.Time"}}, f{{.Pascal}}Val{{else}}, *f{{.Pascal}}{{end}}{{end}})
{{- end}}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]string{"uuid": uid})

	case "update":
		fs := flag.NewFlagSet("update", flag.ContinueOnError)
		fUUID := fs.String("uuid", "", "UUID")
{{- range .Attrs}}
{{- if eq .Type "string"}}
		f{{.Pascal}} := fs.String("{{.Snake}}", "", "{{.Pascal}}")
{{- else if eq .Type "int"}}
		f{{.Pascal}} := fs.Int("{{.Snake}}", 0, "{{.Pascal}}")
{{- else if eq .Type "int64"}}
		f{{.Pascal}} := fs.Int64("{{.Snake}}", 0, "{{.Pascal}}")
{{- else if eq .Type "uint"}}
		f{{.Pascal}} := fs.Uint("{{.Snake}}", 0, "{{.Pascal}}")
{{- else if eq .Type "float64"}}
		f{{.Pascal}} := fs.Float64("{{.Snake}}", 0, "{{.Pascal}}")
{{- else if eq .Type "bool"}}
		f{{.Pascal}} := fs.Bool("{{.Snake}}", false, "{{.Pascal}}")
{{- else if eq .Type "time.Time"}}
		f{{.Pascal}}Raw := fs.String("{{.Snake}}", "", "{{.Pascal}} (RFC3339)")
{{- end}}
{{- end}}
		if err := fs.Parse(rest); err != nil {
			return err
		}
{{- range .Attrs}}
{{- if eq .Type "time.Time"}}
		var f{{.Pascal}}Val time.Time
		if *f{{.Pascal}}Raw != "" {
			parsed, err := time.Parse(time.RFC3339, *f{{.Pascal}}Raw)
			if err != nil {
				return err
			}
			f{{.Pascal}}Val = parsed
		}
{{- end}}
{{- end}}
{{- if .CQRS}}
		uid, err := commonmediator.Send[update.Update{{.Domain}}Command, string](ctx, update.Update{{.Domain}}Command{
			Uuid: *fUUID,
{{- range .Attrs}}
{{- if eq .Type "time.Time"}}
			{{.Pascal}}: f{{.Pascal}}Val,
{{- else}}
			{{.Pascal}}: *f{{.Pascal}},
{{- end}}
{{- end}}
		})
{{- else}}
		uid, err := svc.Update(ctx, *fUUID{{range .Attrs}}{{if eq .Type "time.Time"}}, f{{.Pascal}}Val{{else}}, *f{{.Pascal}}{{end}}{{end}})
{{- end}}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]string{"uuid": uid})

	case "delete":
		fs := flag.NewFlagSet("delete", flag.ContinueOnError)
		fUUID := fs.String("uuid", "", "UUID")
		if err := fs.Parse(rest); err != nil {
			return err
		}
{{- if .CQRS}}
		uid, err := commonmediator.Send[del.Delete{{.Domain}}Command, string](ctx, del.Delete{{.Domain}}Command{Uuid: *fUUID})
{{- else}}
		uid, err := svc.Delete(ctx, *fUUID)
{{- end}}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]string{"uuid": uid})

	case "get":
		fs := flag.NewFlagSet("get", flag.ContinueOnError)
		fUUID := fs.String("uuid", "", "UUID")
		if err := fs.Parse(rest); err != nil {
			return err
		}
{{- if .CQRS}}
		item, err := commonmediator.Send[get.Get{{.Domain}}ByUuidQuery, *dom.{{.Domain}}](ctx, get.Get{{.Domain}}ByUuidQuery{Uuid: *fUUID})
{{- else}}
		item, err := svc.GetByUuid(ctx, *fUUID)
{{- end}}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(item)

	case "list":
		fs := flag.NewFlagSet("list", flag.ContinueOnError)
		fSearch := fs.String("search", "", "search query")
		fPage := fs.Int("page", 1, "page number")
		fLimit := fs.Int("limit", 10, "page size")
		if err := fs.Parse(rest); err != nil {
			return err
		}
{{- if .CQRS}}
		res, err := commonmediator.Send[getAll.GetAll{{.DomainPlural}}Query, commondomain.Paged[dom.{{.Domain}}]](ctx, getAll.GetAll{{.DomainPlural}}Query{
			Search: *fSearch,
			Page:   fPage,
			Limit:  fLimit,
		})
{{- else}}
		res, err := svc.GetAll(ctx, *fSearch, nil, fPage, fLimit)
{{- end}}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(res)

	default:
		return fmt.Errorf("unknown action %q (use: create, list, get, update, delete)", action)
	}
}
{{- else}}
import (
	"context"
	"fmt"
)

func Run{{.Domain}}CLI(_ context.Context, args []string) error {
	fmt.Printf("{{.Module}} cli invoked with args: %v\n", args)
	return nil
}
{{- end}}
`

const tmplCMDEntryMain = `package main

import (
	"context"
	"log"
	"os"

{{- if .HasCRUD}}
	infra "{{.InfraImport}}"
{{- end}}
	cmdpres "{{.CmdImport}}"
)

func main() {
{{- if and .HasCRUD .CQRS}}
	if err := infra.RegisterModule{{.Domain}}(); err != nil {
		log.Fatal(err)
	}
	if err := cmdpres.Run{{.Domain}}CLI(context.Background(), os.Args[1:]); err != nil {
		log.Fatal(err)
	}
{{- else if .HasCRUD}}
	repo := infra.New{{.RepoBase}}Repository()
	if err := cmdpres.Run{{.Domain}}CLI(context.Background(), repo, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
{{- else}}
	if err := cmdpres.Run{{.Domain}}CLI(context.Background(), os.Args[1:]); err != nil {
		log.Fatal(err)
	}
{{- end}}
}
`

const tmplMicroserviceHTTPMain = `package main

import (
	"log"
	"os"

	"{{.RouterImport}}"

{{- if .Swagger}}
	"{{.DocsImport}}"
{{- end}}
{{- if .HasCRUD}}
	infra "{{.InfraImport}}"
{{- end}}
{{- if and .EventDriven (not .CQRS) .HasCRUD}}
	ev "{{.EventImport}}"
{{- end}}
	httppres "{{.HttpImport}}"
)

// @title {{.Module}} Service API
// @version 1.0
// @description API documentation generated by Vitru.
// @BasePath /
func main() {
	router := {{.RouterInit}}
{{- if .Swagger}}
	docs.RegisterSwagger(router)
{{- end}}
{{- if and .HasCRUD .CQRS}}
	if err := infra.RegisterModule{{.Domain}}(); err != nil {
		log.Fatal(err)
	}
	httppres.Module{{.Domain}}(router)
{{- else if .HasCRUD}}
{{- if .EventDriven}}
	ev.Register{{.Domain}}Subscribers()
{{- end}}
	repo := infra.New{{.RepoBase}}Repository()
	httppres.Module{{.Domain}}(router, repo)
{{- else}}
	httppres.Module{{.Domain}}(router)
{{- end}}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("{{.Module}} service listening on %s", addr)
{{- if eq .Framework "fiber"}}
	if err := router.Listen(addr); err != nil {
		log.Fatal(err)
	}
{{- else if eq .Framework "gin"}}
	if err := router.Run(addr); err != nil {
		log.Fatal(err)
	}
{{- else if eq .Framework "echo"}}
	if err := router.Start(addr); err != nil {
		log.Fatal(err)
	}
{{- else}}
	if err := http.ListenAndServe(addr, router); err != nil {
		log.Fatal(err)
	}
{{- end}}
}
`
