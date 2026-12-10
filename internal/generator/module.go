package generator

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/adamf0/vitru/internal/arch"
	"github.com/adamf0/vitru/internal/config"
)

type ModuleOptions struct {
	Dir       string
	Module    string
	Arch      string // if provided and different from project arch, rejected with migrate command guidance
	Domain    string // optional domain name when Init == "crud" (defaults to PascalCase module name)
	Attribute string // optional attributes when Init == "crud"
	Init      string // "" (empty folder skeleton) or "crud" (full domain + repo + service/cqrs + http/cmd)
	Force     bool
}

func archMismatchError(context string, currentArch, targetArch []string) error {
	cur := strings.Join(currentArch, ",")
	tgt := strings.Join(targetArch, ",")
	return fmt.Errorf(
		"%s: project architecture is %q (cannot mix with %q).\n"+
			"To migrate the entire project architecture:\n"+
			"  1. Preview before/after tree (.md): vitru migrate --arch=%s --preview\n"+
			"  2. Apply full migration          : vitru migrate --arch=%s --apply",
		context, cur, tgt, tgt, tgt,
	)
}

func sameArchList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	ac := append([]string(nil), a...)
	bc := append([]string(nil), b...)
	slices.Sort(ac)
	slices.Sort(bc)
	return slices.Equal(ac, bc)
}

func loadModuleContext(dir, rawModule string) (*config.ProjectConfig, arch.Spec, arch.Spec, string, error) {
	cfg, err := config.Load(dir)
	if err != nil {
		return nil, arch.Spec{}, arch.Spec{}, "", err
	}
	spec, err := arch.Parse(strings.Join(cfg.Arch, ","))
	if err != nil {
		return nil, arch.Spec{}, arch.Spec{}, "", err
	}
	modName, err := resolveModuleName(spec, rawModule)
	if err != nil {
		return nil, arch.Spec{}, arch.Spec{}, "", err
	}
	return cfg, spec, spec, modName, nil
}

// InitModule scaffolds the empty layer directory skeleton for a module using the
// project architecture persisted in .vitru.json.
func InitModule(opts ModuleOptions) (*Report, error) {
	cfg, err := config.Load(opts.Dir)
	if err != nil {
		return nil, err
	}
	spec, err := arch.Parse(strings.Join(cfg.Arch, ","))
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(opts.Arch) != "" {
		reqSpec, err := arch.Parse(opts.Arch)
		if err != nil {
			return nil, err
		}
		if !sameArchList(spec.Raw, reqSpec.Raw) {
			return nil, archMismatchError(
				fmt.Sprintf("cannot create module %q with --arch=%s", opts.Module, opts.Arch),
				spec.Raw,
				reqSpec.Raw,
			)
		}
	}

	modName, err := resolveModuleName(spec, opts.Module)
	if err != nil {
		return nil, err
	}

	initMode := strings.ToLower(strings.TrimSpace(opts.Init))
	if initMode != "" && initMode != "crud" {
		return nil, fmt.Errorf("unsupported --init value %q (supported: crud)", opts.Init)
	}

	if initMode == "crud" {
		domainName := ToPascal(opts.Domain)
		if domainName == "" {
			domainName = ToPascal(modName)
		}
		combined := &Report{}

		r1, err := CreateDomain(DomainOptions{
			Dir:       opts.Dir,
			Module:    modName,
			Name:      domainName,
			Attribute: opts.Attribute,
			Force:     opts.Force,
		})
		if err != nil {
			return nil, err
		}
		combined.Merge(r1)

		r2, err := CreateRepo(RepoOptions{
			Dir:    opts.Dir,
			Module: modName,
			Name:   domainName,
			Domain: domainName,
			Init:   "crud",
			Force:  opts.Force,
		})
		if err != nil {
			return nil, err
		}
		combined.Merge(r2)

		r3, err := CreatePresentation(PresentationOptions{
			Dir:    opts.Dir,
			Module: modName,
			Kinds:  "http,cmd",
			Domain: domainName,
			Force:  opts.Force,
		})
		if err != nil {
			return nil, err
		}
		combined.Merge(r3)

		return combined, nil
	}

	w, err := NewWriter(opts.Dir, opts.Force)
	if err != nil {
		return nil, err
	}

	l := spec.Layout(cfg.Project, modName)
	dirs := []string{
		l.DomainRel,
		l.PortRel,
		l.AppRel,
		l.InfraRel,
		l.HttpRel,
		l.CmdRel,
		l.DomainTestRel,
		l.AppTestRel,
	}
	if spec.HasEvents() {
		dirs = append(dirs, l.EventRel)
	}
	if spec.Topology == arch.TopologyMicroservices {
		dirs = append(dirs,
			filepath.Join(l.ServiceCmdRel, "http"),
			filepath.Join(l.ServiceCmdRel, "cli"),
		)
	}

	seen := []string{}
	for _, d := range dirs {
		if d == "" || slices.Contains(seen, d) {
			continue
		}
		seen = append(seen, d)
		if err := w.WriteFile(filepath.Join(d, ".gitkeep"), "", true); err != nil {
			return nil, err
		}
	}

	cfg.UpsertModule(modName)
	if err := cfg.Save(opts.Dir); err != nil {
		return nil, err
	}

	return &w.Report, nil
}
