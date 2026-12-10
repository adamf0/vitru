package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const FileName = ".vitru.json"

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
	Name          string       `json:"name"`
	Domains       []DomainSpec `json:"domains,omitempty"`
	Repos         []RepoSpec   `json:"repos,omitempty"`
	Presentations []string     `json:"presentations,omitempty"`
}

type ProjectConfig struct {
	Project string       `json:"project"`
	Arch    []string     `json:"arch"`
	Modules []ModuleSpec `json:"modules,omitempty"`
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
