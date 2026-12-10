package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const FileName = ".vitru.json"

const (
	HTTPStdlib = "stdlib"
	HTTPFiber  = "fiber"
	HTTPGin    = "gin"
	HTTPEcho   = "echo"
)

func NormalizeHTTPFramework(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "1", "stdlib", "net/http", "none", "no", "n", "tidak":
		return HTTPStdlib, nil
	case "2", "fiber", "gofiber":
		return HTTPFiber, nil
	case "3", "gin":
		return HTTPGin, nil
	case "4", "echo":
		return HTTPEcho, nil
	default:
		return "", fmt.Errorf("unsupported HTTP framework %q (supported: stdlib, fiber, gin, echo)", raw)
	}
}

type Attribute struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type DomainSpec struct {
	Name       string      `json:"name"`
	Attributes []Attribute `json:"attributes"`
}

type RepoSpec struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
	Init   string `json:"init,omitempty"`
}

type ModuleSpec struct {
	Name          string            `json:"name"`
	Domains       []DomainSpec      `json:"domains,omitempty"`
	Repos         []RepoSpec        `json:"repos,omitempty"`
	Presentations []string          `json:"presentations,omitempty"`
	CRUDChecksums map[string]string `json:"crud_checksums,omitempty"`
}

type ProjectConfig struct {
	Project string       `json:"project"`
	Arch    []string     `json:"arch"`
	HTTP    string       `json:"http,omitempty"`
	Swagger bool         `json:"swagger,omitempty"`
	Modules []ModuleSpec `json:"modules,omitempty"`
}

func (c *ProjectConfig) HTTPFramework() string {
	if c.HTTP == "" {
		return HTTPStdlib
	}
	return c.HTTP
}

func Load(dir string) (*ProjectConfig, error) {
	p := filepath.Join(dir, FileName)
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("project not initialized (%s not found); run: vitru init --arch=modular,cqrs,ddd", FileName)
		}
		return nil, fmt.Errorf("read %s: %w", FileName, err)
	}
	var cfg ProjectConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", FileName, err)
	}
	if cfg.Project == "" {
		return nil, fmt.Errorf("%s is missing project", FileName)
	}
	return &cfg, nil
}

func (c *ProjectConfig) Save(dir string) error {
	p := filepath.Join(dir, FileName)
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", FileName, err)
	}
	data = append(data, '\n')
	return os.WriteFile(p, data, 0o644)
}

func (c *ProjectConfig) UpsertModule(name string) *ModuleSpec {
	for i := range c.Modules {
		if c.Modules[i].Name == name {
			return &c.Modules[i]
		}
	}
	c.Modules = append(c.Modules, ModuleSpec{Name: name})
	return &c.Modules[len(c.Modules)-1]
}

func (c *ProjectConfig) FindModule(name string) *ModuleSpec {
	for i := range c.Modules {
		if c.Modules[i].Name == name {
			return &c.Modules[i]
		}
	}
	return nil
}

func (m *ModuleSpec) UpsertDomain(spec DomainSpec) {
	for i := range m.Domains {
		if m.Domains[i].Name == spec.Name {
			m.Domains[i] = spec
			return
		}
	}
	m.Domains = append(m.Domains, spec)
}

func (m *ModuleSpec) FindDomain(name string) *DomainSpec {
	for i := range m.Domains {
		if m.Domains[i].Name == name {
			return &m.Domains[i]
		}
	}
	return nil
}

func (m *ModuleSpec) UpsertRepo(spec RepoSpec) {
	for i := range m.Repos {
		if m.Repos[i].Name == spec.Name {
			m.Repos[i] = spec
			return
		}
	}
	m.Repos = append(m.Repos, spec)
}

func (m *ModuleSpec) AddPresentation(kind string) {
	if !slices.Contains(m.Presentations, kind) {
		m.Presentations = append(m.Presentations, kind)
	}
}

func (m *ModuleSpec) SetCRUDChecksum(rel, sum string) {
	if m.CRUDChecksums == nil {
		m.CRUDChecksums = map[string]string{}
	}
	m.CRUDChecksums[rel] = sum
}
