package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/cli"
	"github.com/adamf0/vitru/internal/config"
	"github.com/adamf0/vitru/internal/generator"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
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

	if opts.Command != "" && opts.Command != "init" && opts.Command != "migrate" {
		return fmt.Errorf("unknown command %q; run `vitru --help` for usage", opts.Command)
	}

	if opts.Command == "init" {
		if opts.Arch == "" {
			return fmt.Errorf("usage: vitru init --arch=<arch> (valid: %s)", strings.Join(arch.ValidNames(), ", "))
		}
		rep, err := generator.InitProject(generator.InitOptions{
			Dir:     opts.Dir,
			Arch:    opts.Arch,
			Project: opts.Project,
			Force:   opts.Force,
		})
		if err != nil {
			return err
		}
		printReport(rep)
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
		rep, err = generator.InitProject(generator.InitOptions{
			Dir:     opts.Dir,
			Arch:    opts.Arch,
			Project: opts.Project,
			Force:   opts.Force,
		})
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
	default:
		return fmt.Errorf("no action specified; run `vitru --help` for usage")
	}
	if err != nil {
		return err
	}

	printReport(rep)
	return nil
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

func printMigrateResult(res *generator.MigrateResult) {
	fromStr := strings.Join(res.FromArch, ",")
	toStr := strings.Join(res.ToArch, ",")
	if res.Applied {
		fmt.Printf("Migrated architecture: %s -> %s\n", fromStr, toStr)
		fmt.Printf("  Added: %d | Removed: %d | Regenerated: %d | Preserved: %d\n",
			len(res.Added), len(res.Removed), len(res.Regenerated), len(res.Preserved))
		fmt.Printf("  Report saved: %s\n", res.PreviewFile)
		return
	}
	fmt.Printf("Migration preview generated: %s (%s -> %s)\n", res.PreviewFile, fromStr, toStr)
	fmt.Printf("  Added: %d | Removed: %d | Regenerated: %d | Preserved: %d\n",
		len(res.Added), len(res.Removed), len(res.Regenerated), len(res.Preserved))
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

USAGE:
  1. Initialize project & save architecture to .vitru.json:
     vitru init --arch=modular,cqrs,ddd [--project=github.com/me/myapp] [--dir=./myapp]
     (shorthand: vitru --arch=modular,cqrs,ddd)

  2. Scaffold module (empty skeleton, or full CRUD in one shot with --init=crud):
     vitru --module=jenisfile
     vitru --module=account --init=crud [attribute=nama:string,email:string]

  3. Create domain (+ events & domain test):
     vitru --module=jenisfile --create-domain JenisFile attribute=nama:string,ukuran:int

  4. Create repository (+ CRUD / CQRS handlers when --init=crud):
     vitru --module=jenisfile --create-repo=JenisFile --domain=JenisFile --init=crud

  5. Create presentation (http, cmd, or http,cmd):
     vitru --module=jenisfile --create-presentation=http,cmd [--domain=JenisFile]

  6. Create custom domain event or usecase:
     vitru --module=jenisfile --create-event=JenisFileArchived
     vitru --module=jenisfile --create-usecase=ApproveJenisFile --type=command

  7. Migrate whole project to another architecture (with before/after .md tree preview):
     vitru migrate --arch=modular,cqrs,ddd --preview [--out=migration-preview.md]
     vitru migrate --arch=modular,cqrs,ddd --apply

  8. Inspect project state:
     vitru status

FLAGS:
  --dir=<path>    Target project directory (default: .)
  --out=<file>    Preview markdown output path for migrate (default: migration-preview.md)
  --preview       Generate migration preview .md without changing project files
  --apply         Execute architecture migration after generating preview .md
  --force         Overwrite existing files
  --help, -h      Show this help
`)
}
