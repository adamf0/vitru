package generator

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type SwaggerOptions struct {
	Dir    string
	Module string // optional filter for microservices
}

// GenerateSwagger enables Swagger in .vitru.json, generates OpenAPI 3.0.3
// docs/swagger.json + embedded docs/docs.go, and wires GET /swagger & /swagger/doc.json.
func GenerateSwagger(opts SwaggerOptions) (*Report, error) {
	cfg, err := config.Load(opts.Dir)
	if err != nil {
		return nil, err
	}
	spec, err := arch.Parse(strings.Join(cfg.Arch, ","))
	if err != nil {
		return nil, err
	}

	cfg.Swagger = true
	if err := cfg.Save(opts.Dir); err != nil {
		return nil, err
	}

	w, err := NewWriter(opts.Dir, true)
	if err != nil {
		return nil, err
	}

	if err := writeSwaggerArtifacts(w, cfg, spec, opts.Module); err != nil {
		return nil, err
	}

	if spec.Topology != arch.TopologyMicroservices {
		if err := generateBootstrap(w, cfg, spec); err != nil {
			return nil, err
		}
	} else {
		// Refresh only microservice cmd/http/main.go so Swagger routes are mounted
		// without overwriting user-edited presentation/Http.go files.
		for _, m := range cfg.Modules {
			if opts.Module != "" && m.Name != ToPkgName(opts.Module) {
				continue
			}
			if !containsStr(m.Presentations, "http") {
				continue
			}
			if err := writeMicroserviceHTTPMain(w, cfg, spec, m); err != nil {
				return nil, err
			}
		}
	}

	return &w.Report, nil
}

func writeMicroserviceHTTPMain(w *Writer, cfg *config.ProjectConfig, spec arch.Spec, m config.ModuleSpec) error {
	l := spec.Layout(cfg.Project, m.Name)
	hs := resolveHTTPSpec(cfg.HTTPFramework())

	domainName := ToPascal(m.Name)
	if len(m.Domains) > 0 {
		domainName = m.Domains[0].Name
	}
	repoBase := domainName
	hasCRUD := false
	for _, r := range m.Repos {
		if r.Init == "crud" && len(m.Domains) > 0 {
			hasCRUD = true
			repoBase = r.Name
			if r.Domain != "" {
				domainName = r.Domain
			}
			break
		}
	}

	svcMain, err := Render("service/http/main", tmplMicroserviceHTTPMain, struct {
		httpSpec
		Module      string
		Domain      string
		RepoBase    string
		InfraImport string
		EventImport string
		HttpImport  string
		DocsImport  string
		Swagger     bool
		CQRS        bool
		EventDriven bool
		HasCRUD     bool
	}{
		httpSpec:    hs,
		Module:      m.Name,
		Domain:      domainName,
		RepoBase:    repoBase,
		InfraImport: l.InfraImport,
		EventImport: l.EventImport,
		HttpImport:  l.HttpImport,
		DocsImport:  cfg.Project + "/services/" + m.Name + "/docs",
		Swagger:     cfg.Swagger,
		CQRS:        spec.CQRS,
		EventDriven: spec.EventDriven,
		HasCRUD:     hasCRUD,
	})
	if err != nil {
		return err
	}
	return w.WriteGenerated(filepath.Join(l.ServiceCmdRel, "http", "main.go"), svcMain)
}

func writeSwaggerArtifacts(w *Writer, cfg *config.ProjectConfig, spec arch.Spec, onlyModule string) error {
	hs := resolveHTTPSpec(cfg.HTTPFramework())

	if spec.Topology == arch.TopologyMicroservices {
		filter := ToPkgName(onlyModule)
		for _, m := range cfg.Modules {
			if filter != "" && m.Name != filter {
				continue
			}
			if !containsStr(m.Presentations, "http") {
				continue
			}
			docsRel := filepath.Join("services", m.Name, "docs")
			if err := emitSwaggerDir(w, docsRel, cfg.Project+" ("+m.Name+")", []config.ModuleSpec{m}, hs); err != nil {
				return err
			}
		}
		return nil
	}

	return emitSwaggerDir(w, "docs", cfg.Project, cfg.Modules, hs)
}

func emitSwaggerDir(w *Writer, docsRel, title string, modules []config.ModuleSpec, hs httpSpec) error {
	doc := buildOpenAPISpec(title, modules)
	rawJSON, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal swagger.json: %w", err)
	}
	rawJSON = append(rawJSON, '\n')

	if err := w.WriteGenerated(filepath.Join(docsRel, "swagger.json"), string(rawJSON)); err != nil {
		return err
	}

	docsGo, err := Render("docs/docs.go", tmplSwaggerDocsGo, struct {
		Title string
		httpSpec
	}{
		Title:    title,
		httpSpec: hs,
	})
	if err != nil {
		return err
	}
	return w.WriteGenerated(filepath.Join(docsRel, "docs.go"), docsGo)
}

func buildOpenAPISpec(title string, modules []config.ModuleSpec) map[string]any {
	paths := map[string]any{}
	schemas := map[string]any{
		"UUIDResponse": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"uuid": map[string]any{"type": "string", "format": "uuid"},
			},
		},
		"ErrorResponse": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"code":        map[string]any{"type": "string"},
				"description": map[string]any{"type": "string"},
			},
		},
	}

	jsonRef := func(name string) map[string]any {
		return map[string]any{
			"application/json": map[string]any{
				"schema": map[string]any{"$ref": "#/components/schemas/" + name},
			},
		}
	}
	errResp := func(desc string) map[string]any {
		return map[string]any{
			"description": desc,
			"content":     jsonRef("ErrorResponse"),
		}
	}

	for _, m := range modules {
		if !containsStr(m.Presentations, "http") {
			continue
		}

		domainName := ToPascal(m.Name)
		var attrs []config.Attribute
		if len(m.Domains) > 0 {
			domainName = m.Domains[0].Name
			attrs = m.Domains[0].Attributes
		}

		hasCRUD := false
		for _, r := range m.Repos {
			if r.Init == "crud" && len(m.Domains) > 0 {
				hasCRUD = true
				if r.Domain != "" {
					if ds := m.FindDomain(r.Domain); ds != nil {
						domainName = ds.Name
						attrs = ds.Attributes
					}
				}
				break
			}
		}

		route := strings.ToLower(domainName)
		routePlural := strings.ToLower(Plural(domainName))

		if !hasCRUD {
			paths["/"+route+"/health"] = map[string]any{
				"get": map[string]any{
					"tags":    []string{domainName},
					"summary": "Health check for " + m.Name,
					"responses": map[string]any{
						"200": map[string]any{
							"description": "OK",
							"content": map[string]any{
								"application/json": map[string]any{
									"schema": map[string]any{
										"type": "object",
										"properties": map[string]any{
											"module": map[string]any{"type": "string"},
											"status": map[string]any{"type": "string"},
										},
									},
								},
							},
						},
					},
				},
			}
			continue
		}

		entityProps := map[string]any{
			"id":   map[string]any{"type": "integer", "minimum": 0},
			"uuid": map[string]any{"type": "string", "format": "uuid"},
		}
		payloadProps := map[string]any{}
		var required []string
		for _, a := range attrs {
			snake := ToSnake(a.Name)
			prop := openAPIProperty(a.Type)
			entityProps[snake] = prop
			payloadProps[snake] = prop
			if a.Type == "string" {
				required = append(required, snake)
			}
		}

		schemas[domainName] = map[string]any{
			"type":       "object",
			"properties": entityProps,
		}
		payloadSchema := map[string]any{
			"type":       "object",
			"properties": payloadProps,
		}
		if len(required) > 0 {
			payloadSchema["required"] = required
		}
		schemas[domainName+"Payload"] = payloadSchema
		schemas[domainName+"Paged"] = map[string]any{
			"type": "object",
			"properties": map[string]any{
				"data": map[string]any{
					"type":  "array",
					"items": map[string]any{"$ref": "#/components/schemas/" + domainName},
				},
				"total":        map[string]any{"type": "integer", "format": "int64"},
				"current_page": map[string]any{"type": "integer"},
				"total_pages":  map[string]any{"type": "integer"},
			},
		}

		uuidParam := []map[string]any{{
			"name":     "uuid",
			"in":       "path",
			"required": true,
			"schema":   map[string]any{"type": "string", "format": "uuid"},
		}}

		paths["/"+route] = map[string]any{
			"post": map[string]any{
				"tags":    []string{domainName},
				"summary": "Create new " + domainName,
				"requestBody": map[string]any{
					"required": true,
					"content":  jsonRef(domainName + "Payload"),
				},
				"responses": map[string]any{
					"200": map[string]any{
						"description": "Created UUID",
						"content":     jsonRef("UUIDResponse"),
					},
					"400": errResp("Validation error"),
				},
			},
		}

		paths["/"+route+"/{uuid}"] = map[string]any{
			"get": map[string]any{
				"tags":       []string{domainName},
				"summary":    "Get " + domainName + " by UUID",
				"parameters": uuidParam,
				"responses": map[string]any{
					"200": map[string]any{
						"description": domainName + " detail",
						"content":     jsonRef(domainName),
					},
					"404": errResp("Not found"),
				},
			},
			"put": map[string]any{
				"tags":       []string{domainName},
				"summary":    "Update " + domainName,
				"parameters": uuidParam,
				"requestBody": map[string]any{
					"required": true,
					"content":  jsonRef(domainName + "Payload"),
				},
				"responses": map[string]any{
					"200": map[string]any{
						"description": "Updated UUID",
						"content":     jsonRef("UUIDResponse"),
					},
					"400": errResp("Validation error"),
					"404": errResp("Not found"),
				},
			},
			"delete": map[string]any{
				"tags":       []string{domainName},
				"summary":    "Delete " + domainName,
				"parameters": uuidParam,
				"responses": map[string]any{
					"200": map[string]any{
						"description": "Deleted UUID",
						"content":     jsonRef("UUIDResponse"),
					},
					"404": errResp("Not found"),
				},
			},
		}

		paths["/"+routePlural] = map[string]any{
			"get": map[string]any{
				"tags":    []string{domainName},
				"summary": "List " + Plural(domainName),
				"parameters": []map[string]any{
					{"name": "page", "in": "query", "schema": map[string]any{"type": "integer", "default": 1}},
					{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "default": 10}},
					{"name": "search", "in": "query", "schema": map[string]any{"type": "string"}},
					{"name": "filters", "in": "query", "description": "field:op:value;... (op: eq, neq, like)", "schema": map[string]any{"type": "string"}},
				},
				"responses": map[string]any{
					"200": map[string]any{
						"description": "Paginated list",
						"content":     jsonRef(domainName + "Paged"),
					},
				},
			},
		}
	}

	return map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       title + " API",
			"version":     "1.0.0",
			"description": "OpenAPI 3.0 specification generated by Vitru.",
		},
		"paths": paths,
		"components": map[string]any{
			"schemas": schemas,
		},
	}
}

func openAPIProperty(goType string) map[string]any {
	switch goType {
	case "int":
		return map[string]any{"type": "integer", "format": "int32"}
	case "int64":
		return map[string]any{"type": "integer", "format": "int64"}
	case "uint":
		return map[string]any{"type": "integer", "minimum": 0}
	case "float64":
		return map[string]any{"type": "number", "format": "double"}
	case "bool":
		return map[string]any{"type": "boolean"}
	case "time.Time":
		return map[string]any{"type": "string", "format": "date-time"}
	default:
		return map[string]any{"type": "string"}
	}
}

const tmplSwaggerDocsGo = `// Code generated by vitru; DO NOT EDIT.
package docs

import (
	_ "embed"
{{- if or (eq .Framework "gin") (eq .Framework "echo")}}
	"net/http"
{{- end}}

	"{{.RouterImport}}"
)

//go:embed swagger.json
var SwaggerJSON []byte

const SwaggerUIHTML = ` + "`" + `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>{{.Title}} - Swagger UI</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function () {
      window.ui = SwaggerUIBundle({
        url: "/swagger/doc.json",
        dom_id: "#swagger-ui"
      });
    };
  </script>
</body>
</html>
` + "`" + `

func RegisterSwagger(router {{.RouterType}}) {
{{- if eq .Framework "fiber"}}
	router.Get("/swagger/doc.json", func(c *fiber.Ctx) error {
		c.Type("json")
		return c.Send(SwaggerJSON)
	})
	router.Get("/swagger", func(c *fiber.Ctx) error {
		c.Type("html", "utf-8")
		return c.SendString(SwaggerUIHTML)
	})
	router.Get("/swagger/", func(c *fiber.Ctx) error {
		c.Type("html", "utf-8")
		return c.SendString(SwaggerUIHTML)
	})
{{- else if eq .Framework "gin"}}
	router.GET("/swagger/doc.json", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", SwaggerJSON)
	})
	router.GET("/swagger", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(SwaggerUIHTML))
	})
	router.GET("/swagger/", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(SwaggerUIHTML))
	})
{{- else if eq .Framework "echo"}}
	router.GET("/swagger/doc.json", func(c echo.Context) error {
		return c.Blob(http.StatusOK, "application/json", SwaggerJSON)
	})
	router.GET("/swagger", func(c echo.Context) error {
		return c.HTML(http.StatusOK, SwaggerUIHTML)
	})
	router.GET("/swagger/", func(c echo.Context) error {
		return c.HTML(http.StatusOK, SwaggerUIHTML)
	})
{{- else}}
	router.HandleFunc("GET /swagger/doc.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(SwaggerJSON)
	})
	router.HandleFunc("GET /swagger", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(SwaggerUIHTML))
	})
	router.HandleFunc("GET /swagger/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(SwaggerUIHTML))
	})
{{- end}}
}
`
