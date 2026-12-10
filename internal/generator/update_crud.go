package generator

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adamf0/vitru/internal/config"
)

type UpdateCRUDOptions struct {
	Dir       string
	Module    string
	Domain    string
	Attribute string // optional explicit attribute override; if empty, reads struct fields from <Domain>.go
}

// UpdateCRUD regenerates CRUD files (repository, service/CQRS, presentation, tests)
// after domain changes, ONLY IF none of the previously generated CRUD files were
// modified manually (verified via SHA-256 checksums stored in .vitru.json).
func UpdateCRUD(opts UpdateCRUDOptions) (*Report, error) {
	cfg, _, spec, modName, err := loadModuleContext(opts.Dir, opts.Module)
	if err != nil {
		return nil, err
	}

	mod := cfg.FindModule(modName)
	if mod == nil {
		return nil, fmt.Errorf("module %q not found in %s", modName, config.FileName)
	}

	var repoSpec *config.RepoSpec
	for i := range mod.Repos {
		if mod.Repos[i].Init != "crud" {
			continue
		}
		if opts.Domain == "" || strings.EqualFold(mod.Repos[i].Domain, ToPascal(opts.Domain)) {
			repoSpec = &mod.Repos[i]
			break
		}
	}
	if repoSpec == nil {
		return nil, fmt.Errorf("module %q has no CRUD repository to update; run: vitru --module=%s --init=crud", modName, modName)
	}

	domainName := repoSpec.Domain
	if domainName == "" {
		domainName = ToPascal(modName)
	}
	domSpec := mod.FindDomain(domainName)
	if domSpec == nil {
		return nil, fmt.Errorf("domain %q not found in module %q", domainName, modName)
	}

	// Strictly refuse if no checksums exist or if ANY tracked CRUD file was modified/deleted.
	if len(mod.CRUDChecksums) == 0 {
		return nil, fmt.Errorf("cannot update CRUD for module %q: no recorded CRUD checksums in %s", modName, config.FileName)
	}

	w, err := NewWriter(opts.Dir, true)
	if err != nil {
		return nil, err
	}

	var dirty []string
	tracked := make([]string, 0, len(mod.CRUDChecksums))
	for rel := range mod.CRUDChecksums {
		tracked = append(tracked, rel)
	}
	sort.Strings(tracked)

	for _, rel := range tracked {
		expected := mod.CRUDChecksums[rel]
		actual, err := w.Checksum(rel)
		if err != nil {
			if os.IsNotExist(err) {
				dirty = append(dirty, rel+" (missing)")
			} else {
				dirty = append(dirty, fmt.Sprintf("%s (%v)", rel, err))
			}
			continue
		}
		if actual != expected {
			dirty = append(dirty, rel)
		}
	}

	if len(dirty) > 0 {
		var b strings.Builder
		fmt.Fprintf(&b, "cannot update CRUD for module %q: CRUD files have been modified manually:\n", modName)
		for _, f := range dirty {
			fmt.Fprintf(&b, "  - %s\n", f)
		}
		fmt.Fprintf(&b, "Update CRUD cannot be run once generated CRUD files have been customized.")
		return nil, fmt.Errorf("%s", b.String())
	}

	l := spec.Layout(cfg.Project, modName)
	combined := &Report{}

	// Sync domain attributes either from explicit attribute=... or by parsing <Domain>.go AST.
	var newAttrs []config.Attribute
	regenDomain := false
	if strings.TrimSpace(opts.Attribute) != "" {
		parsed, err := ParseAttributes(opts.Attribute)
		if err != nil {
			return nil, err
		}
		newAttrs = parsed
		regenDomain = true
	} else {
		domainPath, err := w.resolveSafe(filepath.Join(l.DomainRel, domainName+".go"))
		if err != nil {
			return nil, err
		}
		parsed, ctorsMatch, err := parseDomainFileAST(domainPath, domainName)
		if err != nil {
			return nil, err
		}
		newAttrs = parsed
		regenDomain = !ctorsMatch
	}

	if regenDomain {
		domRep, err := CreateDomain(DomainOptions{
			Dir:       opts.Dir,
			Module:    modName,
			Name:      domainName,
			Attribute: formatAttributes(newAttrs),
			Force:     true,
		})
		if err != nil {
			return nil, err
		}
		combined.Merge(domRep)
	} else {
		domSpec.Attributes = newAttrs
		if err := cfg.Save(opts.Dir); err != nil {
			return nil, err
		}
	}

	// Reload config after domain sync and reset checksums before regenerating CRUD.
	cfg, err = config.Load(opts.Dir)
	if err != nil {
		return nil, err
	}
	mod = cfg.FindModule(modName)
	mod.CRUDChecksums = map[string]string{}
	presentations := append([]string(nil), mod.Presentations...)
	if err := cfg.Save(opts.Dir); err != nil {
		return nil, err
	}

	repoRep, err := CreateRepo(RepoOptions{
		Dir:    opts.Dir,
		Module: modName,
		Name:   repoSpec.Name,
		Domain: domainName,
		Init:   "crud",
		Force:  true,
	})
	if err != nil {
		return nil, err
	}
	combined.Merge(repoRep)

	if len(presentations) > 0 {
		presRep, err := CreatePresentation(PresentationOptions{
			Dir:    opts.Dir,
			Module: modName,
			Kinds:  strings.Join(presentations, ","),
			Domain: domainName,
			Force:  true,
		})
		if err != nil {
			return nil, err
		}
		combined.Merge(presRep)
	}

	return combined, nil
}

// parseDomainFileAST reads exported non-reserved fields from `type <domainName> struct`
// and reports whether `New<domainName>` and `Update<domainName>` already match those field types.
func parseDomainFileAST(filePath, domainName string) ([]config.Attribute, bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, nil, 0)
	if err != nil {
		return nil, false, fmt.Errorf("parse domain file %s: %w", filepath.Base(filePath), err)
	}

	var structType *ast.StructType
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, s := range gd.Specs {
			ts, ok := s.(*ast.TypeSpec)
			if !ok || ts.Name.Name != domainName {
				continue
			}
			if st, ok := ts.Type.(*ast.StructType); ok {
				structType = st
				break
			}
		}
	}
	if structType == nil {
		return nil, false, fmt.Errorf("struct %q not found in %s", domainName, filepath.Base(filePath))
	}

	var attrs []config.Attribute
	for _, field := range structType.Fields.List {
		// Skip embedded fields like common.Entity.
		if len(field.Names) == 0 {
			continue
		}
		typeStr, err := astTypeString(field.Type)
		if err != nil {
			return nil, false, fmt.Errorf("field %s in %s: %w", field.Names[0].Name, domainName, err)
		}
		for _, ident := range field.Names {
			if !ident.IsExported() {
				continue
			}
			if reservedAttrNames[strings.ToLower(ident.Name)] {
				continue
			}
			goType, ok := allowedTypes[strings.ToLower(typeStr)]
			if !ok {
				return nil, false, fmt.Errorf("unsupported type %q on field %s.%s (supported: string, int, int64, uint, float64, bool, time.Time)", typeStr, domainName, ident.Name)
			}
			attrs = append(attrs, config.Attribute{
				Name: ident.Name,
				Type: goType,
			})
		}
	}

	ctorsMatch := domainConstructorsMatch(file, domainName, attrs)
	return attrs, ctorsMatch, nil
}

func astTypeString(expr ast.Expr) (string, error) {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name, nil
	case *ast.SelectorExpr:
		if pkg, ok := t.X.(*ast.Ident); ok {
			return pkg.Name + "." + t.Sel.Name, nil
		}
	case *ast.StarExpr:
		inner, err := astTypeString(t.X)
		if err != nil {
			return "", err
		}
		return "*" + inner, nil
	}
	return "", fmt.Errorf("unsupported Go type expression %T", expr)
}

func domainConstructorsMatch(file *ast.File, domainName string, attrs []config.Attribute) bool {
	var newParams, updParams []string
	foundNew, foundUpd := false, false

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		switch fn.Name.Name {
		case "New" + domainName:
			foundNew = true
			newParams = flattenParamTypes(fn.Type.Params)
		case "Update" + domainName:
			foundUpd = true
			updParams = flattenParamTypes(fn.Type.Params)
		}
	}

	if !foundNew || !foundUpd {
		return false
	}
	if len(newParams) != len(attrs) || len(updParams) != len(attrs)+2 {
		return false
	}
	if updParams[0] != "*"+domainName || updParams[1] != "string" {
		return false
	}
	for i, a := range attrs {
		if newParams[i] != a.Type || updParams[i+2] != a.Type {
			return false
		}
	}
	return true
}

func flattenParamTypes(fl *ast.FieldList) []string {
	if fl == nil {
		return nil
	}
	var out []string
	for _, f := range fl.List {
		ts, err := astTypeString(f.Type)
		if err != nil {
			ts = ""
		}
		count := len(f.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			out = append(out, ts)
		}
	}
	return out
}
