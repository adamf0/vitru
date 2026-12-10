package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/cli"
	"github.com/adamf0/vitru/internal/config"
	"github.com/adamf0/vitru/internal/generator"
	"github.com/adamf0/vitru/internal/mcp"
	"github.com/adamf0/vitru/internal/serve"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func isInteractiveStdin() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) != 0
}

func defaultProjectName(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "app"
	}
	base := generator.ToPkgName(filepath.Base(abs))
	if base == "" {
		return "app"
	}
	return base
}

func run(args []string) error {
	if len(args) == 0 {
		printHelp()
		return nil
	}

	opts, err := cli.ParseArgs(args)
	if err != nil {
		return err
	}
	if opts.Help {
		printHelp()
		return nil
	}
	if opts.Status {
		return printStatus(opts.Dir)
	}

	if opts.Command != "" && opts.Command != "init" && opts.Command != "migrate" && opts.Command != "update-crud" && opts.Command != "serve" && opts.Command != "start" && opts.Command != "sync" && opts.Command != "swagger" && opts.Command != "docs" && opts.Command != "mcp" {
		return fmt.Errorf("unknown command %q; run `vitru --help` for usage", opts.Command)
	}

	if opts.Command == "init" {
		needWizard := opts.Arch == "" || (opts.HTTP == "" && isInteractiveStdin())
		if needWizard {
			wRes, err := cli.RunInitWizard(os.Stdin, os.Stdout, cli.WizardInput{
				Project:        opts.Project,
				DefaultProject: defaultProjectName(opts.Dir),
				Arch:           opts.Arch,
				HTTP:           opts.HTTP,
			})
			if err != nil {
				return err
			}
			opts.Project = wRes.Project
			opts.Arch = wRes.Arch
			opts.HTTP = wRes.HTTP
		}
		httpFW, err := config.NormalizeHTTPFramework(opts.HTTP)
		if err != nil {
			return err
		}
		rep, err := generator.InitProject(generator.InitOptions{
			Dir:     opts.Dir,
			Arch:    opts.Arch,
			HTTP:    httpFW,
			Project: opts.Project,
			Swagger: opts.Swagger,
			Force:   opts.Force,
		})
		if err != nil {
			return err
		}
		printReport(rep)
		if httpFW != config.HTTPStdlib {
			installHTTPDeps(opts.Dir, httpFW)
		}
		return nil
	}

	if opts.Command == "migrate" {
		if opts.Arch == "" {
			return fmt.Errorf("usage: vitru migrate --arch=<target-arch> [--preview | --apply] [--out=%s]", generator.DefaultMigrationPreviewFile)
		}
		if opts.Preview && opts.Apply {
			return fmt.Errorf("cannot use --preview and --apply together")
		}
		res, err := generator.MigrateProject(generator.MigrateOptions{
			Dir:        opts.Dir,
			TargetArch: opts.Arch,
			OutFile:    opts.Out,
			Apply:      opts.Apply,
		})
		if err != nil {
			return err
		}
		printMigrateResult(res)
		return nil
	}

	if opts.Command == "mcp" {
		if opts.PrintConfig {
			snippet, err := mcp.ConfigSnippetJSON(opts.Dir)
			if err != nil {
				return err
			}
			fmt.Print(snippet)
			return nil
		}
		return mcp.NewServer(opts.Dir).Serve(os.Stdin, os.Stdout)
	}

	if opts.Command == "swagger" || opts.Command == "docs" {
		rep, err := generator.GenerateSwagger(generator.SwaggerOptions{
			Dir:    opts.Dir,
			Module: opts.Module,
		})
		if err != nil {
			return err
		}
		printReport(rep)
		fmt.Println("\nSwagger endpoints ready: GET /swagger (UI) and GET /swagger/doc.json (OpenAPI 3.0)")
		return nil
	}

	if opts.Command == "sync" {
		res, err := generator.SyncProject(generator.SyncOptions{
			Dir:    opts.Dir,
			Module: opts.Module,
		})
		if err != nil {
			return err
		}
		printSyncResult(res)
		return nil
	}

	if opts.Command == "serve" || opts.Command == "start" {
		return serve.Run(serve.Options{
			Dir:    opts.Dir,
			Module: opts.Module,
			Addr:   opts.Addr,
			Port:   opts.Port,
		})
	}

	if opts.Command == "update-crud" {
		rep, err := generator.UpdateCRUD(generator.UpdateCRUDOptions{
			Dir:       opts.Dir,
			Module:    opts.Module,
			Domain:    opts.Domain,
			Attribute: opts.Attribute,
		})
		if err != nil {
			return err
		}
		printReport(rep)
		return nil
	}

	createActions := 0
	if opts.CreateDomain != "" {
		createActions++
	}
	if opts.CreateRepo != "" {
		createActions++
	}
	if opts.CreatePresentation != "" {
		createActions++
	}
	if opts.CreateEvent != "" {
		createActions++
	}
	if opts.CreateUsecase != "" {
		createActions++
	}
	if opts.UpdateCRUD {
		createActions++
	}
	if opts.Swagger && opts.Arch == "" {
		createActions++
	}

	if createActions > 1 {
		return fmt.Errorf("specify one action per command (e.g. --create-domain, --create-repo, --create-presentation, --create-event, or --create-usecase)")
	}
	if createActions > 0 && opts.Arch != "" {
		return fmt.Errorf("cannot combine --arch with --create-*; to change project architecture run: vitru migrate --arch=%s --preview", opts.Arch)
	}

	var rep *generator.Report
	switch {
	case createActions == 0 && opts.Module != "":
		rep, err = generator.InitModule(generator.ModuleOptions{
			Dir:       opts.Dir,
			Module:    opts.Module,
			Arch:      opts.Arch,
			Domain:    opts.Domain,
			Attribute: opts.Attribute,
			Init:      opts.Init,
			Force:     opts.Force,
		})
	case createActions == 0 && opts.Arch != "":
		httpFW, nerr := config.NormalizeHTTPFramework(opts.HTTP)
		if nerr != nil {
			return nerr
		}
		rep, err = generator.InitProject(generator.InitOptions{
			Dir:     opts.Dir,
			Arch:    opts.Arch,
			HTTP:    httpFW,
			Project: opts.Project,
			Swagger: opts.Swagger,
			Force:   opts.Force,
		})
		if err == nil && httpFW != config.HTTPStdlib {
			printReport(rep)
			installHTTPDeps(opts.Dir, httpFW)
			return nil
		}
	case opts.CreateDomain != "":
		rep, err = generator.CreateDomain(generator.DomainOptions{
			Dir:       opts.Dir,
			Module:    opts.Module,
			Name:      opts.CreateDomain,
			Attribute: opts.Attribute,
			Force:     opts.Force,
		})
	case opts.CreateRepo != "":
		rep, err = generator.CreateRepo(generator.RepoOptions{
			Dir:    opts.Dir,
			Module: opts.Module,
			Name:   opts.CreateRepo,
			Domain: opts.Domain,
			Init:   opts.Init,
			Force:  opts.Force,
		})
	case opts.CreatePresentation != "":
		rep, err = generator.CreatePresentation(generator.PresentationOptions{
			Dir:    opts.Dir,
			Module: opts.Module,
			Kinds:  opts.CreatePresentation,
			Domain: opts.Domain,
			Force:  opts.Force,
		})
	case opts.CreateEvent != "":
		rep, err = generator.CreateEvent(generator.EventOptions{
			Dir:    opts.Dir,
			Module: opts.Module,
			Name:   opts.CreateEvent,
			Domain: opts.Domain,
			Force:  opts.Force,
		})
	case opts.CreateUsecase != "":
		rep, err = generator.CreateUsecase(generator.UsecaseOptions{
			Dir:    opts.Dir,
			Module: opts.Module,
			Name:   opts.CreateUsecase,
			Domain: opts.Domain,
			Type:   opts.UsecaseType,
			Force:  opts.Force,
		})
	case opts.UpdateCRUD:
		rep, err = generator.UpdateCRUD(generator.UpdateCRUDOptions{
			Dir:       opts.Dir,
			Module:    opts.Module,
			Domain:    opts.Domain,
			Attribute: opts.Attribute,
		})
	case opts.Swagger:
		rep, err = generator.GenerateSwagger(generator.SwaggerOptions{
			Dir:    opts.Dir,
			Module: opts.Module,
		})
		if err == nil {
			printReport(rep)
			fmt.Println("\nSwagger endpoints ready: GET /swagger (UI) and GET /swagger/doc.json (OpenAPI 3.0)")
			return nil
		}
	default:
		return fmt.Errorf("no action specified; run `vitru --help` for usage")
	}
	if err != nil {
		return err
	}

	printReport(rep)
	return nil
}

func installHTTPDeps(dir, httpFW string) {
	fmt.Printf("\nInstalling %s dependencies (go mod tidy)...\n", httpFW)
	if err := generator.TidyGoMod(dir); err != nil {
		fmt.Fprintf(os.Stderr, "warning: go mod tidy failed (%v); run `go mod tidy` manually.\n", err)
	}
}

func printReport(rep *generator.Report) {
	if rep == nil {
		return
	}
	for _, f := range rep.Created {
		fmt.Printf("  CREATE  %s\n", f)
	}
	for _, f := range rep.Updated {
		fmt.Printf("  UPDATE  %s\n", f)
	}
	for _, f := range rep.Skipped {
		fmt.Printf("  SKIP    %s\n", f)
	}
}

func printSyncResult(res *generator.SyncResult) {
	if res == nil {
		return
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(os.Stderr, "  WARN    %s\n", w)
	}
	if !res.Changed && !res.SwaggerRefreshed {
		fmt.Printf("%s is already in sync.\n", config.FileName)
		return
	}
	fmt.Printf("Synced %s (%s)\n", config.FileName, res.Summary())
	for _, m := range res.ModulesAdded {
		fmt.Printf("  + module  %s\n", m)
	}
	for _, m := range res.ModulesRemoved {
		fmt.Printf("  - module  %s\n", m)
	}
	for _, d := range res.DomainsAdded {
		fmt.Printf("  + domain  %s\n", d)
	}
	for _, d := range res.DomainsUpdated {
		fmt.Printf("  ~ domain  %s\n", d)
	}
	for _, d := range res.DomainsRemoved {
		fmt.Printf("  - domain  %s\n", d)
	}
	for _, r := range res.ReposAdded {
		fmt.Printf("  + repo    %s\n", r)
	}
	for _, r := range res.ReposRemoved {
		fmt.Printf("  - repo    %s\n", r)
	}
	for _, p := range res.PresentationsChanged {
		fmt.Printf("  ~ pres    %s\n", p)
	}
	if res.SwaggerRefreshed {
		fmt.Println("  ~ swagger docs/swagger.json")
	}
}

func printMigrateResult(res *generator.MigrateResult) {
	fromStr := strings.Join(res.FromArch, ",")
	toStr := strings.Join(res.ToArch, ",")
	for _, w := range res.Warnings {
		fmt.Fprintf(os.Stderr, "  WARN    %s\n", w)
	}
	if res.Applied {
		fmt.Printf("Migrated architecture: %s -> %s\n", fromStr, toStr)
		fmt.Printf("  Migrated: %d | Added: %d | Removed: %d | Regenerated: %d | Preserved: %d\n",
			len(res.Migrated), len(res.Added), len(res.Removed), len(res.Regenerated), len(res.Preserved))
		fmt.Printf("  Report saved: %s\n", res.PreviewFile)
		return
	}
	fmt.Printf("Migration preview generated: %s (%s -> %s)\n", res.PreviewFile, fromStr, toStr)
	fmt.Printf("  Migrated: %d | Added: %d | Removed: %d | Regenerated: %d | Preserved: %d\n",
		len(res.Migrated), len(res.Added), len(res.Removed), len(res.Regenerated), len(res.Preserved))
	fmt.Printf("  Review %s, then run:\n    vitru migrate --arch=%s --apply\n", res.PreviewFile, toStr)
}

func printStatus(dir string) error {
	cfg, err := config.Load(dir)
	if err != nil {
		return err
	}
	spec, err := arch.Parse(strings.Join(cfg.Arch, ","))
	if err != nil {
		return err
	}
	fmt.Printf("Project   : %s\n", cfg.Project)
	fmt.Printf("Arch      : %s (topology=%s, style=%s, cqrs=%v, ddd=%v, event-driven=%v)\n",
		strings.Join(cfg.Arch, ","), spec.Topology, spec.Style, spec.CQRS, spec.DDD, spec.EventDriven)
	fmt.Printf("HTTP      : %s\n", cfg.HTTPFramework())
	if cfg.Swagger {
		fmt.Println("Swagger   : enabled (GET /swagger, GET /swagger/doc.json)")
	}
	if len(cfg.Modules) == 0 {
		fmt.Println("Modules   : (none)")
		return nil
	}
	fmt.Println("Modules   :")
	for _, m := range cfg.Modules {
		var doms []string
		for _, d := range m.Domains {
			doms = append(doms, d.Name)
		}
		var repos []string
		for _, r := range m.Repos {
			if r.Init != "" {
				repos = append(repos, r.Name+"("+r.Init+")")
			} else {
				repos = append(repos, r.Name)
			}
		}
		fmt.Printf("  - %s | domains=[%s] repos=[%s] presentations=[%s]\n",
			m.Name,
			strings.Join(doms, ","),
			strings.Join(repos, ","),
			strings.Join(m.Presentations, ","),
		)
	}
	return nil
}

func printHelp() {
	fmt.Print(`vitru - Composable architecture for Go, built on proportion.

SUPPORTED ARCHITECTURES (--arch=<single> or --arch=a,b,c):
  Topologies : modular, microservices, microkernel (alias: plugin) [default: flat internal/ or features/]
  Styles     : ddd, hexagonal (haxagonal), onion (union), clean (clean-architecture),
               vertical (vertical-slice, vsa), n-tier (ntier, layered), mvc
  Modifiers  : cqrs, ddd, event-driven (eda)

SUPPORTED HTTP FRAMEWORKS (--http=<framework>):
  stdlib (default, net/http) | fiber | gin | echo

USAGE:
  1. Initialize project interactively (asks project, arch, and HTTP framework):
     vitru init

     Or non-interactively with flags:
     vitru init --arch=modular,cqrs,ddd --http=fiber [--project=github.com/me/myapp] [--dir=./myapp]

  2. Scaffold module (empty skeleton, or full CRUD in one shot with --init=crud):
     vitru --module=product
     vitru --module=account --init=crud [attribute=nama:string,email:string]

  3. Create domain (+ events & domain test):
     vitru --module=product --create-domain Product attribute=nama:string,ukuran:int

  4. Create repository (+ CRUD / CQRS handlers when --init=crud):
     vitru --module=product --create-repo=Product --domain=Product --init=crud

  5. Create presentation (http, cmd, or http,cmd):
     vitru --module=product --create-presentation=http,cmd [--domain=Product]

  6. Sync/update CRUD after editing domain (blocked automatically if CRUD files were modified):
     vitru --module=product --update-crud
     vitru update-crud --module=product

  7. Create custom domain event or usecase:
     vitru --module=product --create-event=ProductArchived
     vitru --module=product --create-usecase=ApproveProduct --type=command

  8. Migrate whole project to another architecture (with before/after .md tree preview):
     vitru migrate --arch=modular,cqrs,ddd --preview [--out=migration-preview.md]
     vitru migrate --arch=modular,cqrs,ddd --apply

  9. Generate OpenAPI 3.0 / Swagger docs (GET /swagger & GET /swagger/doc.json):
     vitru swagger [--module=<service>]

  10. Sync .vitru.json from manual Go code edits (read-only on your code; also runs automatically on serve/start):
     vitru sync

  11. Run HTTP server (Laravel-style serve; auto-syncs .vitru.json before build):
     vitru serve [--port=3000] [--addr=127.0.0.1] [--module=<service>]
     vitru start [--port=3000] [--addr=127.0.0.1] [--module=<service>]

  12. Run MCP stdio server for AI coding agents (zero full-file scanning):
     vitru mcp [--dir=.]
     vitru mcp --print-config

  13. Inspect project state:
     vitru status

FLAGS:
  --http=<fw>     HTTP framework: stdlib, fiber, gin, echo (alias: --framework)
  --swagger       Enable/generate OpenAPI 3.0 Swagger docs (also: vitru swagger)
  --print-config  Print ready-to-paste mcpServers JSON for vitru mcp
  --port=<num>    Server port for vitru serve (default: 8080)
  --addr=<host>   Bind address/host for vitru serve (alias: --host, e.g. 127.0.0.1)
  --update-crud   Regenerate CRUD from updated domain (only if CRUD files are untouched)
  --dir=<path>    Target project directory (default: .)
  --out=<file>    Preview markdown output path for migrate (default: migration-preview.md)
  --preview       Generate migration preview .md without changing project files
  --apply         Execute architecture migration after generating preview .md
  --force         Overwrite existing files
  --help, -h      Show this help
`)
}
