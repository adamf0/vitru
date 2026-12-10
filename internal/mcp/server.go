package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/adamf0/vitru/internal/config"
	"github.com/adamf0/vitru/internal/generator"
)

const (
	serverName    = "vitru"
	serverVersion = "1.0.0"
)

type Server struct {
	DefaultDir string
}

func NewServer(defaultDir string) *Server {
	if strings.TrimSpace(defaultDir) == "" {
		defaultDir = "."
	}
	return &Server{DefaultDir: defaultDir}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type resourceDef struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MimeType    string `json:"mimeType"`
}

// Serve runs the MCP stdio JSON-RPC 2.0 loop until EOF on in.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}

		// JSON-RPC notifications have no ID and expect no response.
		if len(req.ID) == 0 || string(req.ID) == "null" && strings.HasPrefix(req.Method, "notifications/") {
			continue
		}

		resp := s.handleRequest(req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *Server) handleRequest(req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		proto := "2024-11-05"
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if err := json.Unmarshal(req.Params, &p); err == nil {
			if p.ProtocolVersion == "2025-03-26" || p.ProtocolVersion == "2024-11-05" {
				proto = p.ProtocolVersion
			}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": proto,
				"capabilities": map[string]any{
					"tools":     map[string]any{},
					"resources": map[string]any{},
				},
				"serverInfo": map[string]string{
					"name":    serverName,
					"version": serverVersion,
				},
			},
		}

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": toolDefinitions()}}

	case "tools/call":
		return s.handleToolCall(req)

	case "resources/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resources": resourceDefinitions()}}

	case "resources/read":
		return s.handleResourceRead(req)

	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

func (s *Server) resolveDir(argDir string) string {
	if strings.TrimSpace(argDir) != "" {
		return argDir
	}
	return s.DefaultDir
}

func (s *Server) handleResourceRead(req rpcRequest) rpcResponse {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: err.Error()}}
	}

	var text string
	switch p.URI {
	case "vitru://project":
		ov, err := BuildProjectOverview(s.DefaultDir)
		if err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32000, Message: err.Error()}}
		}
		raw, _ := json.MarshalIndent(ov, "", "  ")
		text = string(raw)

	case "vitru://swagger":
		raw, err := ReadSwaggerSpec(s.DefaultDir)
		if err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32000, Message: err.Error()}}
		}
		text = raw

	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: fmt.Sprintf("unknown resource URI: %s", p.URI)}}
	}

	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": "application/json",
				"text":     text,
			}},
		},
	}
}

func (s *Server) handleToolCall(req rpcRequest) rpcResponse {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: err.Error()}}
	}
	if len(p.Arguments) == 0 {
		p.Arguments = json.RawMessage("{}")
	}

	okResult := func(payload any) rpcResponse {
		raw, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"content": []map[string]any{{"type": "text", "text": err.Error()}},
					"isError": true,
				},
			}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(raw)}},
			},
		}
	}
	errResult := func(err error) rpcResponse {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
				"isError": true,
			},
		}
	}

	switch p.Name {
	case "vitru_project_overview":
		var a struct {
			Dir string `json:"dir"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		ov, err := BuildProjectOverview(s.resolveDir(a.Dir))
		if err != nil {
			return errResult(err)
		}
		return okResult(ov)

	case "vitru_module_map":
		var a struct {
			Dir    string `json:"dir"`
			Module string `json:"module"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		mm, err := BuildModuleMap(s.resolveDir(a.Dir), a.Module)
		if err != nil {
			return errResult(err)
		}
		return okResult(mm)

	case "vitru_list_routes":
		var a struct {
			Dir    string `json:"dir"`
			Module string `json:"module"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		routes, err := ListAllRoutes(s.resolveDir(a.Dir), a.Module)
		if err != nil {
			return errResult(err)
		}
		return okResult(map[string]any{"routes": routes})

	case "vitru_init":
		var a struct {
			Dir     string `json:"dir"`
			Arch    string `json:"arch"`
			HTTP    string `json:"http"`
			Project string `json:"project"`
			Swagger bool   `json:"swagger"`
			Force   bool   `json:"force"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		targetDir := s.resolveDir(a.Dir)
		rep, err := generator.InitProject(generator.InitOptions{
			Dir:     targetDir,
			Arch:    a.Arch,
			HTTP:    a.HTTP,
			Project: a.Project,
			Swagger: a.Swagger,
			Force:   a.Force,
		})
		if err != nil {
			return errResult(err)
		}
		if fw, ferr := config.NormalizeHTTPFramework(a.HTTP); ferr == nil && fw != config.HTTPStdlib {
			_ = generator.TidyGoMod(targetDir)
		}
		return okResult(rep)

	case "vitru_create_module":
		var a struct {
			Dir       string `json:"dir"`
			Module    string `json:"module"`
			Domain    string `json:"domain"`
			Attribute string `json:"attribute"`
			Init      string `json:"init"`
			Force     bool   `json:"force"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		rep, err := generator.InitModule(generator.ModuleOptions{
			Dir:       s.resolveDir(a.Dir),
			Module:    a.Module,
			Domain:    a.Domain,
			Attribute: a.Attribute,
			Init:      a.Init,
			Force:     a.Force,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(rep)

	case "vitru_create_domain":
		var a struct {
			Dir       string `json:"dir"`
			Module    string `json:"module"`
			Name      string `json:"name"`
			Attribute string `json:"attribute"`
			Force     bool   `json:"force"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		rep, err := generator.CreateDomain(generator.DomainOptions{
			Dir:       s.resolveDir(a.Dir),
			Module:    a.Module,
			Name:      a.Name,
			Attribute: a.Attribute,
			Force:     a.Force,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(rep)

	case "vitru_create_repo":
		var a struct {
			Dir    string `json:"dir"`
			Module string `json:"module"`
			Name   string `json:"name"`
			Domain string `json:"domain"`
			Init   string `json:"init"`
			Force  bool   `json:"force"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		rep, err := generator.CreateRepo(generator.RepoOptions{
			Dir:    s.resolveDir(a.Dir),
			Module: a.Module,
			Name:   a.Name,
			Domain: a.Domain,
			Init:   a.Init,
			Force:  a.Force,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(rep)

	case "vitru_create_presentation":
		var a struct {
			Dir    string `json:"dir"`
			Module string `json:"module"`
			Kinds  string `json:"kinds"`
			Domain string `json:"domain"`
			Force  bool   `json:"force"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		rep, err := generator.CreatePresentation(generator.PresentationOptions{
			Dir:    s.resolveDir(a.Dir),
			Module: a.Module,
			Kinds:  a.Kinds,
			Domain: a.Domain,
			Force:  a.Force,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(rep)

	case "vitru_update_crud":
		var a struct {
			Dir       string `json:"dir"`
			Module    string `json:"module"`
			Domain    string `json:"domain"`
			Attribute string `json:"attribute"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		rep, err := generator.UpdateCRUD(generator.UpdateCRUDOptions{
			Dir:       s.resolveDir(a.Dir),
			Module:    a.Module,
			Domain:    a.Domain,
			Attribute: a.Attribute,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(rep)

	case "vitru_generate_swagger":
		var a struct {
			Dir    string `json:"dir"`
			Module string `json:"module"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		rep, err := generator.GenerateSwagger(generator.SwaggerOptions{
			Dir:    s.resolveDir(a.Dir),
			Module: a.Module,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(rep)

	case "vitru_sync":
		var a struct {
			Dir    string `json:"dir"`
			Module string `json:"module"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		res, err := generator.SyncProject(generator.SyncOptions{
			Dir:    s.resolveDir(a.Dir),
			Module: a.Module,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(res)

	case "vitru_migrate":
		var a struct {
			Dir   string `json:"dir"`
			Arch  string `json:"arch"`
			Apply bool   `json:"apply"`
			Out   string `json:"out"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return errResult(err)
		}
		res, err := generator.MigrateProject(generator.MigrateOptions{
			Dir:        s.resolveDir(a.Dir),
			TargetArch: a.Arch,
			OutFile:    a.Out,
			Apply:      a.Apply,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(res)

	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32602, Message: fmt.Sprintf("unknown tool: %s", p.Name)},
		}
	}
}

func resourceDefinitions() []resourceDef {
	return []resourceDef{
		{
			URI:         "vitru://project",
			Name:        "Vitru Project Overview",
			Description: "Instant structured project architecture, HTTP framework, modules, domains, attributes, and routes from .vitru.json (zero filesystem scan).",
			MimeType:    "application/json",
		},
		{
			URI:         "vitru://swagger",
			Name:        "Vitru OpenAPI 3.0 Spec",
			Description: "Current OpenAPI 3.0.3 JSON specification for this Vitru project.",
			MimeType:    "application/json",
		},
	}
}

func toolDefinitions() []toolDef {
	strProp := func(desc string) map[string]any {
		return map[string]any{"type": "string", "description": desc}
	}
	boolProp := func(desc string) map[string]any {
		return map[string]any{"type": "boolean", "description": desc}
	}
	schema := func(props map[string]any, req ...string) map[string]any {
		s := map[string]any{"type": "object", "properties": props}
		if len(req) > 0 {
			s["required"] = req
		}
		return s
	}

	return []toolDef{
		{
			Name:        "vitru_project_overview",
			Description: "Return instant project architecture, HTTP framework, Swagger state, modules, domains, attributes, and HTTP routes directly from .vitru.json without scanning files.",
			InputSchema: schema(map[string]any{
				"dir": strProp("Optional project directory (defaults to MCP server --dir)."),
			}),
		},
		{
			Name:        "vitru_module_map",
			Description: "Return exact layer directories, file paths, routes, and SHA-256 CRUD tamper status for a single module without scanning the workspace.",
			InputSchema: schema(map[string]any{
				"module": strProp("Module name (optional if project only has 1 module)."),
				"dir":    strProp("Optional project directory."),
			}),
		},
		{
			Name:        "vitru_list_routes",
			Description: "List all HTTP endpoints and their exact handler file paths directly from .vitru.json.",
			InputSchema: schema(map[string]any{
				"module": strProp("Optional module name filter."),
				"dir":    strProp("Optional project directory."),
			}),
		},
		{
			Name:        "vitru_init",
			Description: "Initialize a new Vitru Go project with chosen architecture and optional HTTP framework.",
			InputSchema: schema(map[string]any{
				"arch":    strProp("Architecture(s), e.g. 'mvc', 'hexagonal', 'modular,cqrs,ddd', 'microservices,event-driven'."),
				"http":    strProp("HTTP framework: stdlib (default), fiber, gin, or echo."),
				"project": strProp("Go module path (e.g. example.com/myapp)."),
				"swagger": boolProp("Enable OpenAPI 3.0 Swagger generation immediately."),
				"force":   boolProp("Overwrite existing files."),
				"dir":     strProp("Optional project directory."),
			}, "arch"),
		},
		{
			Name:        "vitru_create_module",
			Description: "Scaffold a module skeleton or one-shot full CRUD module (init='crud').",
			InputSchema: schema(map[string]any{
				"module":    strProp("Module name (e.g. account, product)."),
				"init":      strProp("Pass 'crud' for one-shot full CRUD generation, or omit for empty skeleton."),
				"domain":    strProp("Optional domain name (defaults to PascalCase of module)."),
				"attribute": strProp("Optional comma-separated attributes, e.g. 'nama:string,ukuran:int'."),
				"force":     boolProp("Overwrite existing files."),
				"dir":       strProp("Optional project directory."),
			}, "module"),
		},
		{
			Name:        "vitru_create_domain",
			Description: "Create a domain entity, domain errors, events (if DDD/event-driven), and domain tests.",
			InputSchema: schema(map[string]any{
				"module":    strProp("Module name (required for modular/microservices/microkernel)."),
				"name":      strProp("Domain name (e.g. Product, Order)."),
				"attribute": strProp("Comma-separated attributes, e.g. 'nama:string,harga:int'."),
				"force":     boolProp("Overwrite existing files."),
				"dir":       strProp("Optional project directory."),
			}, "name"),
		},
		{
			Name:        "vitru_create_repo",
			Description: "Create repository interface and implementation (plus CRUD/CQRS handlers when init='crud').",
			InputSchema: schema(map[string]any{
				"module": strProp("Module name."),
				"name":   strProp("Repository base name."),
				"domain": strProp("Domain name."),
				"init":   strProp("Pass 'crud' for full CRUD/CQRS generation."),
				"force":  boolProp("Overwrite existing files."),
				"dir":    strProp("Optional project directory."),
			}, "name"),
		},
		{
			Name:        "vitru_create_presentation",
			Description: "Create http and/or cmd presentation layers and auto-wire bootstrap/entrypoints.",
			InputSchema: schema(map[string]any{
				"module": strProp("Module name."),
				"kinds":  strProp("Comma-separated kinds: 'http', 'cmd', or 'http,cmd'."),
				"domain": strProp("Optional domain name."),
				"force":  boolProp("Overwrite existing files."),
				"dir":    strProp("Optional project directory."),
			}, "kinds"),
		},
		{
			Name:        "vitru_update_crud",
			Description: "Sync CRUD files from updated domain struct (AST) ONLY if generated CRUD files have not been modified manually.",
			InputSchema: schema(map[string]any{
				"module":    strProp("Module name."),
				"domain":    strProp("Optional domain name."),
				"attribute": strProp("Optional explicit attribute list to update domain + CRUD together."),
				"dir":       strProp("Optional project directory."),
			}),
		},
		{
			Name:        "vitru_generate_swagger",
			Description: "Generate OpenAPI 3.0.3 docs/swagger.json + embedded Swagger UI (GET /swagger & /swagger/doc.json).",
			InputSchema: schema(map[string]any{
				"module": strProp("Optional service filter for microservices."),
				"dir":    strProp("Optional project directory."),
			}),
		},
		{
			Name:        "vitru_sync",
			Description: "Scan architecture layer folders via Go AST (read-only on user code) and sync manual domain, repo, and presentation edits into .vitru.json (plus refresh Swagger JSON if enabled).",
			InputSchema: schema(map[string]any{
				"module": strProp("Optional service filter for microservices Swagger refresh."),
				"dir":    strProp("Optional project directory."),
			}),
		},
		{
			Name:        "vitru_migrate",
			Description: "Preview (apply=false, writes before/after .md tree) or apply (apply=true) a full project architecture migration.",
			InputSchema: schema(map[string]any{
				"arch":  strProp("Target architecture, e.g. 'modular,cqrs,ddd' or 'hexagonal'."),
				"apply": boolProp("Set true to apply migration; false (default) generates preview .md only."),
				"out":   strProp("Optional markdown preview file path (default: migration-preview.md)."),
				"dir":   strProp("Optional project directory."),
			}, "arch"),
		},
	}
}

// ConfigSnippetJSON returns a ready-to-paste mcpServers JSON config for MCP clients.
func ConfigSnippetJSON(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"vitru": map[string]any{
				"command": "vitru",
				"args":    []string{"mcp", "--dir", abs},
			},
		},
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw) + "\n", nil
}
