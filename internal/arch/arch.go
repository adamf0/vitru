package arch

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type Topology string

const (
	TopologyFlat          Topology = "flat"
	TopologyModular       Topology = "modular"
	TopologyMicroservices Topology = "microservices"
	TopologyMicrokernel   Topology = "microkernel"
)

type Style string

const (
	StyleDDD       Style = "ddd"
	StyleHexagonal Style = "hexagonal"
	StyleOnion     Style = "onion"
	StyleClean     Style = "clean"
	StyleVertical  Style = "vertical"
	StyleNTier     Style = "n-tier"
	StyleMVC       Style = "mvc"
)

// Spec is the normalized architecture specification for a project.
type Spec struct {
	Raw         []string
	Topology    Topology
	Style       Style
	CQRS        bool
	DDD         bool
	EventDriven bool
}

var aliases = map[string]string{
	"modular":            "modular",
	"cqrs":               "cqrs",
	"microservices":      "microservices",
	"microservice":       "microservices",
	"microkernel":        "microkernel",
	"micro-kernel":       "microkernel",
	"micro_kernel":       "microkernel",
	"plugin":             "microkernel",
	"hexagonal":          "hexagonal",
	"haxagonal":          "hexagonal",
	"onion":              "onion",
	"union":              "onion",
	"clean":              "clean",
	"clean-architecture": "clean",
	"clean_architecture": "clean",
	"cleanarchitecture":  "clean",
	"ddd":                "ddd",
	"vertical":           "vertical",
	"vertical-slice":     "vertical",
	"vertical_slice":     "vertical",
	"vsa":                "vertical",
	"n-tier":             "n-tier",
	"ntier":              "n-tier",
	"n_tier":             "n-tier",
	"layered":            "n-tier",
	"mvc":                "mvc",
	"event-driven":       "event-driven",
	"eventdriven":        "event-driven",
	"event_driven":       "event-driven",
	"eda":                "event-driven",
}

func ValidNames() []string {
	return []string{
		"modular", "microservices", "microkernel",
		"ddd", "hexagonal", "onion", "clean", "vertical", "n-tier", "mvc",
		"cqrs", "event-driven",
	}
}

// Parse validates and normalizes a single or comma-separated list of architecture names.
func Parse(raw string) (Spec, error) {
	parts := strings.Split(raw, ",")
	var tokens []string
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		canon, ok := aliases[p]
		if !ok {
			return Spec{}, fmt.Errorf("unknown architecture %q (valid: %s)", p, strings.Join(ValidNames(), ", "))
		}
		if !slices.Contains(tokens, canon) {
			tokens = append(tokens, canon)
		}
	}
	if len(tokens) == 0 {
		return Spec{}, fmt.Errorf("at least one architecture is required (valid: %s)", strings.Join(ValidNames(), ", "))
	}

	spec := Spec{
		Raw:      tokens,
		Topology: TopologyFlat,
	}

	var styles []Style
	var topos []Topology

	for _, t := range tokens {
		switch t {
		case "modular":
			topos = append(topos, TopologyModular)
		case "microservices":
			topos = append(topos, TopologyMicroservices)
		case "microkernel":
			topos = append(topos, TopologyMicrokernel)
		case "hexagonal":
			styles = append(styles, StyleHexagonal)
		case "onion":
			styles = append(styles, StyleOnion)
		case "clean":
			styles = append(styles, StyleClean)
		case "vertical":
			styles = append(styles, StyleVertical)
		case "n-tier":
			styles = append(styles, StyleNTier)
		case "mvc":
			styles = append(styles, StyleMVC)
		case "ddd":
			spec.DDD = true
		case "cqrs":
			spec.CQRS = true
		case "event-driven":
			spec.EventDriven = true
		}
	}

	if len(topos) > 1 {
		return Spec{}, fmt.Errorf("cannot combine %q and %q topologies", topos[0], topos[1])
	}
	if len(topos) == 1 {
		spec.Topology = topos[0]
	}

	if len(styles) > 1 {
		return Spec{}, fmt.Errorf("cannot combine %q and %q layer styles", styles[0], styles[1])
	}
	if len(styles) == 1 {
		spec.Style = styles[0]
	} else {
		spec.Style = StyleDDD
	}

	return spec, nil
}

// HasEvents reports whether the architecture generates domain events.
func (s Spec) HasEvents() bool {
	return s.DDD || s.EventDriven
}

// RequiresModule reports whether --module is mandatory for this topology.
func (s Spec) RequiresModule() bool {
	return s.Topology == TopologyModular ||
		s.Topology == TopologyMicroservices ||
		s.Topology == TopologyMicrokernel
}

// ModuleLayout holds relative filesystem paths, Go import paths, and Go package names
// for every layer of a module (or the whole app when TopologyFlat).
type ModuleLayout struct {
	CommonRel     string // e.g. "common" or "pkg/common"
	CommonImport  string // e.g. "myapp/common"
	KernelRel     string // for microkernel: "kernel"
	KernelImport  string // for microkernel: "myapp/kernel"
	BaseRel       string // e.g. "modules/jenisfile", "services/jenisfile/internal", "plugins/jenisfile", "features", or "internal"
	BaseImport    string // Go import path of BaseRel (used for microkernel Plugin.go)
	DomainRel     string
	DomainPkg     string
	DomainImport  string
	EventRel      string
	EventPkg      string
	EventImport   string
	PortRel       string // where repository interface lives
	PortPkg       string
	PortImport    string
	AppRel        string // where CQRS commands/queries or services/usecases live
	AppPkg        string
	AppImport     string
	InfraRel      string // where repository impl & mediator live
	InfraPkg      string
	InfraImport   string
	HttpRel       string
	HttpPkg       string
	HttpImport    string
	CmdRel        string
	CmdPkg        string
	CmdImport     string
	DomainTestRel string
	AppTestRel    string
	ServiceCmdRel string // for microservices: services/<mod>/cmd
}

func (s Spec) CommonRel() string {
	if s.Topology == TopologyMicroservices {
		return filepath.Join("pkg", "common")
	}
	return "common"
}

func (s Spec) Layout(goModule, moduleName string) ModuleLayout {
	commonRel := s.CommonRel()
	commonImport := path.Join(goModule, filepath.ToSlash(commonRel))

	var baseRel string
	switch s.Topology {
	case TopologyModular:
		baseRel = filepath.Join("modules", moduleName)
	case TopologyMicroservices:
		baseRel = filepath.Join("services", moduleName, "internal")
	case TopologyMicrokernel:
		baseRel = filepath.Join("plugins", moduleName)
	default:
		root := "internal"
		if s.Style == StyleVertical {
			root = "features"
		}
		if moduleName != "" && moduleName != "app" {
			baseRel = filepath.Join(root, moduleName)
		} else {
			baseRel = root
		}
	}

	mk := func(parts ...string) (rel, imp string) {
		all := append([]string{baseRel}, parts...)
		rel = filepath.Join(all...)
		imp = path.Join(goModule, filepath.ToSlash(rel))
		return rel, imp
	}

	l := ModuleLayout{
		CommonRel:    commonRel,
		CommonImport: commonImport,
		BaseRel:      baseRel,
		BaseImport:   path.Join(goModule, filepath.ToSlash(baseRel)),
	}

	if s.Topology == TopologyMicroservices {
		l.ServiceCmdRel = filepath.Join("services", moduleName, "cmd")
	}
	if s.Topology == TopologyMicrokernel {
		l.KernelRel = "kernel"
		l.KernelImport = path.Join(goModule, "kernel")
	}

	switch s.Style {
	case StyleHexagonal:
		l.DomainRel, l.DomainImport = mk("core", "domain")
		l.DomainPkg = "domain"
		l.EventRel, l.EventImport = mk("core", "event")
		l.EventPkg = "event"
		l.PortRel, l.PortImport = mk("core", "ports")
		l.PortPkg = "ports"
		if s.CQRS {
			l.AppRel, l.AppImport = mk("core", "application")
			l.AppPkg = "application"
		} else {
			l.AppRel, l.AppImport = mk("core", "services")
			l.AppPkg = "services"
		}
		l.InfraRel, l.InfraImport = mk("adapters", "secondary", "repository")
		l.InfraPkg = "repository"
		l.HttpRel, l.HttpImport = mk("adapters", "primary", "http")
		l.HttpPkg = "httpadapter"
		l.CmdRel, l.CmdImport = mk("adapters", "primary", "cmd")
		l.CmdPkg = "cmdadapter"
		l.DomainTestRel = filepath.Join(baseRel, "core", "domaintest")
		l.AppTestRel = filepath.Join(baseRel, "core", "servicetest")

	case StyleOnion:
		l.DomainRel, l.DomainImport = mk("core", "domain")
		l.DomainPkg = "domain"
		l.EventRel, l.EventImport = mk("core", "event")
		l.EventPkg = "event"
		l.PortRel, l.PortImport = l.DomainRel, l.DomainImport
		l.PortPkg = "domain"
		l.AppRel, l.AppImport = mk("application")
		l.AppPkg = "application"
		l.InfraRel, l.InfraImport = mk("infrastructure", "persistence")
		l.InfraPkg = "persistence"
		l.HttpRel, l.HttpImport = mk("presentation", "http")
		l.HttpPkg = "httpdelivery"
		l.CmdRel, l.CmdImport = mk("presentation", "cmd")
		l.CmdPkg = "cmddelivery"
		l.DomainTestRel = filepath.Join(baseRel, "core", "domaintest")
		l.AppTestRel = filepath.Join(baseRel, "applicationtest")

	case StyleClean:
		l.DomainRel, l.DomainImport = mk("entity")
		l.DomainPkg = "entity"
		l.EventRel, l.EventImport = mk("event")
		l.EventPkg = "event"
		l.PortRel, l.PortImport = mk("usecase")
		l.PortPkg = "usecase"
		l.AppRel, l.AppImport = mk("usecase")
		l.AppPkg = "usecase"
		l.InfraRel, l.InfraImport = mk("repository")
		l.InfraPkg = "repository"
		l.HttpRel, l.HttpImport = mk("delivery", "http")
		l.HttpPkg = "httpdelivery"
		l.CmdRel, l.CmdImport = mk("delivery", "cmd")
		l.CmdPkg = "cmddelivery"
		l.DomainTestRel = filepath.Join(baseRel, "entitytest")
		l.AppTestRel = filepath.Join(baseRel, "usecasetest")

	case StyleVertical:
		l.DomainRel, l.DomainImport = mk("model")
		l.DomainPkg = "model"
		l.EventRel, l.EventImport = mk("event")
		l.EventPkg = "event"
		l.PortRel, l.PortImport = l.DomainRel, l.DomainImport
		l.PortPkg = "model"
		l.AppRel, l.AppImport = mk("slices")
		l.AppPkg = "slices"
		l.InfraRel, l.InfraImport = mk("store")
		l.InfraPkg = "store"
		l.HttpRel, l.HttpImport = mk("http")
		l.HttpPkg = "httpfeature"
		l.CmdRel, l.CmdImport = mk("cmd")
		l.CmdPkg = "cmdfeature"
		l.DomainTestRel = filepath.Join(baseRel, "modeltest")
		l.AppTestRel = filepath.Join(baseRel, "slicetest")

	case StyleNTier:
		l.DomainRel, l.DomainImport = mk("models")
		l.DomainPkg = "models"
		l.EventRel, l.EventImport = mk("events")
		l.EventPkg = "events"
		l.PortRel, l.PortImport = mk("bll")
		l.PortPkg = "bll"
		l.AppRel, l.AppImport = mk("bll")
		l.AppPkg = "bll"
		l.InfraRel, l.InfraImport = mk("dal")
		l.InfraPkg = "dal"
		l.HttpRel, l.HttpImport = mk("presentation", "http")
		l.HttpPkg = "httpdelivery"
		l.CmdRel, l.CmdImport = mk("presentation", "cmd")
		l.CmdPkg = "cmddelivery"
		l.DomainTestRel = filepath.Join(baseRel, "modelstest")
		l.AppTestRel = filepath.Join(baseRel, "blltest")

	case StyleMVC:
		l.DomainRel, l.DomainImport = mk("models")
		l.DomainPkg = "models"
		l.EventRel, l.EventImport = mk("events")
		l.EventPkg = "events"
		l.PortRel, l.PortImport = mk("services")
		l.PortPkg = "services"
		l.AppRel, l.AppImport = mk("services")
		l.AppPkg = "services"
		l.InfraRel, l.InfraImport = mk("repositories")
		l.InfraPkg = "repositories"
		l.HttpRel, l.HttpImport = mk("controllers", "http")
		l.HttpPkg = "httpcontroller"
		l.CmdRel, l.CmdImport = mk("controllers", "cmd")
		l.CmdPkg = "cmdcontroller"
		l.DomainTestRel = filepath.Join(baseRel, "modelstest")
		l.AppTestRel = filepath.Join(baseRel, "servicetest")

	default: // StyleDDD — matches UnpakSiamidaV2/modules/jenisfile exactly
		l.DomainRel, l.DomainImport = mk("domain")
		l.DomainPkg = "domain"
		l.EventRel, l.EventImport = mk("event")
		l.EventPkg = "event"
		l.PortRel, l.PortImport = l.DomainRel, l.DomainImport
		l.PortPkg = "domain"
		l.AppRel, l.AppImport = mk("application")
		l.AppPkg = "application"
		l.InfraRel, l.InfraImport = mk("infrastructure")
		l.InfraPkg = "infrastructure"
		l.HttpRel, l.HttpImport = mk("presentation")
		l.HttpPkg = "presentation"
		l.CmdRel, l.CmdImport = mk("presentation")
		l.CmdPkg = "presentation"
		l.DomainTestRel = filepath.Join(baseRel, "domaintest")
		l.AppTestRel = filepath.Join(baseRel, "applicationtest")
	}

	return l
}
