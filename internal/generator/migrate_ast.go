package generator

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"
)

type pkgTarget struct {
	Import string
	Pkg    string
}

// astRewritePlan maps old internal package import paths and exported symbols
// to their new import paths and package names in the target architecture.
type astRewritePlan struct {
	// DirMap maps an old import path (e.g. "app/internal/models") to its default new target.
	DirMap map[string]pkgTarget
	// CmdFallback maps a shared old presentation import (where HttpImport == CmdImport)
	// to the new cmd package target for Run*CLI symbols even if Cmd.go was absent.
	CmdFallback map[string]pkgTarget
	// SymbolHome maps oldImportPath -> exportedSymbolName -> exact new target.
	// Needed when a single old package splits into two packages (e.g. ddd domain -> hexagonal domain + ports,
	// or mvc services -> modular domain + application).
	SymbolHome map[string]map[string]pkgTarget
	// OldPkgName maps oldImportPath -> actual package name declared in its .go files.
	OldPkgName map[string]string
}

func newASTRewritePlan() *astRewritePlan {
	return &astRewritePlan{
		DirMap:      map[string]pkgTarget{},
		CmdFallback: map[string]pkgTarget{},
		SymbolHome:  map[string]map[string]pkgTarget{},
		OldPkgName:  map[string]string{},
	}
}

func (p *astRewritePlan) registerFileSymbols(oldImport string, src []byte, dst pkgTarget) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return
	}
	if file.Name != nil && !strings.HasSuffix(file.Name.Name, "_test") {
		p.OldPkgName[oldImport] = file.Name.Name
	}
	syms := p.SymbolHome[oldImport]
	if syms == nil {
		syms = map[string]pkgTarget{}
		p.SymbolHome[oldImport] = syms
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name != nil && d.Name.IsExported() {
				syms[d.Name.Name] = dst
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if s.Name != nil && s.Name.IsExported() {
						syms[s.Name.Name] = dst
					}
				case *ast.ValueSpec:
					for _, name := range s.Names {
						if name != nil && name.IsExported() {
							syms[name.Name] = dst
						}
					}
				}
			}
		}
	}
}

func (p *astRewritePlan) resolveSymbol(oldImport, sym string) (pkgTarget, bool) {
	if syms, ok := p.SymbolHome[oldImport]; ok {
		if dst, ok := syms[sym]; ok {
			return dst, true
		}
	}
	if strings.HasPrefix(sym, "Run") && strings.HasSuffix(sym, "CLI") {
		if dst, ok := p.CmdFallback[oldImport]; ok {
			return dst, true
		}
	}
	if dst, ok := p.DirMap[oldImport]; ok {
		return dst, true
	}
	return pkgTarget{}, false
}

// hasSplitDestination reports whether any symbol in oldImport moved to a different package than targetImport.
func (p *astRewritePlan) hasSplitDestination(oldImport, targetImport string) bool {
	syms, ok := p.SymbolHome[oldImport]
	if !ok {
		return false
	}
	for _, dst := range syms {
		if dst.Import != targetImport {
			return true
		}
	}
	return false
}

// rewriteGoFileAST updates package name, import paths, and package qualifier selectors
// in a Go source file so user code compiles cleanly in the target architecture.
// Preserves all user comments, structs, methods, and business logic.
func (p *astRewritePlan) rewriteGoFileAST(src []byte, oldImport, targetImport, targetPkg string) ([]byte, bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, false, err
	}

	changed := false

	// 1. Update package declaration (preserving _test suffix for external test packages).
	origPkg := file.Name.Name
	wantPkg := targetPkg
	if wantPkg != "" {
		if strings.HasSuffix(origPkg, "_test") && !strings.HasSuffix(wantPkg, "_test") {
			wantPkg += "_test"
		}
		if file.Name.Name != wantPkg {
			file.Name.Name = wantPkg
			changed = true
		}
	}

	// 2. Analyze existing imports.
	type origImport struct {
		path      string
		localName string // "", "_", ".", or identifier
		explicit  bool
		moved     bool
	}
	var keptImports []origImport
	localToOldImp := map[string]string{}
	oldImpPreferredAlias := map[string]string{}
	usedLocalNames := map[string]bool{}

	for _, imp := range file.Imports {
		impPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		_, inDir := p.DirMap[impPath]
		_, inSym := p.SymbolHome[impPath]
		isMoved := inDir || inSym

		var local string
		explicit := imp.Name != nil
		if explicit {
			local = imp.Name.Name
		} else if known, ok := p.OldPkgName[impPath]; ok && known != "" {
			local = known
		} else {
			local = path.Base(impPath)
		}

		if local == "_" {
			if isMoved {
				if dst, ok := p.DirMap[impPath]; ok && dst.Import != targetImport {
					keptImports = append(keptImports, origImport{path: dst.Import, localName: "_", explicit: true})
					if dst.Import != impPath {
						changed = true
					}
				} else {
					changed = true
				}
			} else {
				keptImports = append(keptImports, origImport{path: impPath, localName: "_", explicit: true})
			}
			continue
		}

		if local == "." {
			if isMoved {
				if dst, ok := p.DirMap[impPath]; ok && dst.Import != targetImport {
					keptImports = append(keptImports, origImport{path: dst.Import, localName: ".", explicit: true})
					if dst.Import != impPath {
						changed = true
					}
				} else {
					changed = true
				}
			} else {
				keptImports = append(keptImports, origImport{path: impPath, localName: ".", explicit: true})
			}
			continue
		}

		if isMoved {
			localToOldImp[local] = impPath
			if explicit {
				oldImpPreferredAlias[impPath] = local
			}
		} else {
			keptImports = append(keptImports, origImport{path: impPath, localName: local, explicit: explicit})
			usedLocalNames[local] = true
		}
	}

	// Track newly required moved imports: dst.Import -> assigned local alias.
	newImpAlias := map[string]string{}
	newImpPkg := map[string]string{}
	// Also keep already-kept imports indexed by path so we never duplicate an import.
	keptByPath := map[string]string{}
	for _, k := range keptImports {
		if k.localName != "_" && k.localName != "." {
			keptByPath[k.path] = k.localName
		}
	}

	// Collect file-level declarations and local var/param names so any newly synthesized
	// import alias never collides with a file symbol or local variable.
	fileDecls := collectFileTopLevelNames(file)
	localVarNames := collectLocalDeclNames(file)

	ensureImport := func(dst pkgTarget, preferredAlias string) string {
		if existing, ok := keptByPath[dst.Import]; ok {
			return existing
		}
		if alias, ok := newImpAlias[dst.Import]; ok {
			return alias
		}
		cand := preferredAlias
		if cand == "" {
			cand = dst.Pkg
		}
		if cand == "" {
			cand = path.Base(dst.Import)
		}
		alias := cand
		for i := 2; usedLocalNames[alias] || fileDecls[alias] || (preferredAlias == "" && localVarNames[alias]); i++ {
			alias = fmt.Sprintf("%s%d", cand, i)
		}
		usedLocalNames[alias] = true
		newImpAlias[dst.Import] = alias
		newImpPkg[dst.Import] = dst.Pkg
		return alias
	}

	// 3. Walk AST to rewrite qualified selectors (and qualify split unqualified symbols).
	splitCheck := oldImport != "" && oldImport != targetImport && !strings.HasSuffix(origPkg, "_test") && p.hasSplitDestination(oldImport, targetImport)

	rw := &astNodeRewriter{
		plan:                 p,
		oldImport:            oldImport,
		targetImport:         targetImport,
		splitCheck:           splitCheck,
		localToOldImp:        localToOldImp,
		oldImpPreferredAlias: oldImpPreferredAlias,
		fileDecls:            fileDecls,
		ensureImport:         ensureImport,
	}
	rw.rewriteFile(file)
	if rw.changed {
		changed = true
	}

	// Check if any moved import was dropped (self-import collapse) or path changed.
	if len(localToOldImp) > 0 {
		oldSet := map[string]string{}
		for local, impPath := range localToOldImp {
			oldSet[impPath] = local
		}
		if len(oldSet) != len(newImpAlias) {
			changed = true
		} else {
			for impPath, local := range oldSet {
				if newAlias, ok := newImpAlias[impPath]; !ok || newAlias != local {
					changed = true
					break
				}
			}
		}
	}

	if !changed {
		return src, false, nil
	}

	// 4. Rebuild import declarations cleanly.
	type finalImp struct {
		alias string // "" if unaliased
		path  string
	}
	var stdImps, extImps []finalImp
	addFinal := func(alias, impPath string) {
		fi := finalImp{alias: alias, path: impPath}
		firstSeg := strings.Split(impPath, "/")[0]
		if !strings.Contains(firstSeg, ".") {
			stdImps = append(stdImps, fi)
		} else {
			extImps = append(extImps, fi)
		}
	}

	for _, k := range keptImports {
		alias := ""
		if k.explicit {
			alias = k.localName
		}
		addFinal(alias, k.path)
	}
	newPaths := make([]string, 0, len(newImpAlias))
	for impPath := range newImpAlias {
		newPaths = append(newPaths, impPath)
	}
	sort.Strings(newPaths)
	for _, impPath := range newPaths {
		alias := newImpAlias[impPath]
		pkgName := newImpPkg[impPath]
		if alias == pkgName {
			alias = ""
		}
		addFinal(alias, impPath)
	}

	sort.Slice(stdImps, func(i, j int) bool { return stdImps[i].path < stdImps[j].path })
	sort.Slice(extImps, func(i, j int) bool { return extImps[i].path < extImps[j].path })

	var specs []ast.Spec
	for _, fi := range append(stdImps, extImps...) {
		sp := &ast.ImportSpec{
			Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(fi.path)},
		}
		if fi.alias != "" {
			sp.Name = ast.NewIdent(fi.alias)
		}
		specs = append(specs, sp)
	}

	replaceImports(file, specs)

	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		return nil, false, fmt.Errorf("format rewritten Go AST: %w", err)
	}
	// Run format.Source once more to normalize import spacing cleanly.
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return buf.Bytes(), true, nil
	}
	return formatted, true, nil
}

func replaceImports(file *ast.File, specs []ast.Spec) {
	var firstImp *ast.GenDecl
	var newDecls []ast.Decl

	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if ok && gd.Tok == token.IMPORT {
			if firstImp == nil {
				firstImp = gd
				if len(specs) > 0 {
					gd.Specs = specs
					if len(specs) > 1 {
						gd.Lparen = gd.TokPos + token.Pos(len("import"))
					} else {
						gd.Lparen = token.NoPos
						gd.Rparen = token.NoPos
					}
					newDecls = append(newDecls, gd)
				}
			}
			continue
		}
		newDecls = append(newDecls, decl)
	}

	if firstImp == nil && len(specs) > 0 {
		gd := &ast.GenDecl{
			Tok:   token.IMPORT,
			Specs: specs,
		}
		if len(specs) > 1 {
			gd.Lparen = 1
		}
		newDecls = append([]ast.Decl{gd}, newDecls...)
	}

	file.Decls = newDecls
}

func collectFileTopLevelNames(file *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name != nil {
				names[d.Name.Name] = true
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if s.Name != nil {
						names[s.Name.Name] = true
					}
				case *ast.ValueSpec:
					for _, id := range s.Names {
						if id != nil {
							names[id.Name] = true
						}
					}
				}
			}
		}
	}
	return names
}

func collectLocalDeclNames(file *ast.File) map[string]bool {
	names := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			for _, fl := range []*ast.FieldList{x.Recv, x.Type.Params, x.Type.Results} {
				if fl == nil {
					continue
				}
				for _, f := range fl.List {
					for _, id := range f.Names {
						names[id.Name] = true
					}
				}
			}
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, lhs := range x.Lhs {
					if id, ok := lhs.(*ast.Ident); ok {
						names[id.Name] = true
					}
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				if id, ok := x.Key.(*ast.Ident); ok {
					names[id.Name] = true
				}
				if id, ok := x.Value.(*ast.Ident); ok {
					names[id.Name] = true
				}
			}
		}
		return true
	})
	return names
}

type astNodeRewriter struct {
	plan                 *astRewritePlan
	oldImport            string
	targetImport         string
	splitCheck           bool
	localToOldImp        map[string]string
	oldImpPreferredAlias map[string]string
	fileDecls            map[string]bool
	ensureImport         func(dst pkgTarget, preferredAlias string) string
	scopes               []map[string]bool
	changed              bool
}

func (r *astNodeRewriter) pushScope() {
	r.scopes = append(r.scopes, map[string]bool{})
}

func (r *astNodeRewriter) popScope() {
	if len(r.scopes) > 0 {
		r.scopes = r.scopes[:len(r.scopes)-1]
	}
}

func (r *astNodeRewriter) declareLocal(name string) {
	if name == "" || name == "_" || len(r.scopes) == 0 {
		return
	}
	r.scopes[len(r.scopes)-1][name] = true
}

func (r *astNodeRewriter) isLocalShadowed(name string) bool {
	for i := len(r.scopes) - 1; i >= 0; i-- {
		if r.scopes[i][name] {
			return true
		}
	}
	return false
}

func (r *astNodeRewriter) rewriteFile(file *ast.File) {
	for _, decl := range file.Decls {
		r.rewriteDecl(decl)
	}
}

func (r *astNodeRewriter) rewriteDecl(decl ast.Decl) {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		r.pushScope()
		r.rewriteFieldList(d.Recv, true)
		r.rewriteFieldList(d.Type.TypeParams, true)
		r.rewriteFieldList(d.Type.Params, true)
		r.rewriteFieldList(d.Type.Results, true)
		if d.Body != nil {
			r.rewriteBlock(d.Body)
		}
		r.popScope()
	case *ast.GenDecl:
		if d.Tok == token.IMPORT {
			return
		}
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				r.pushScope()
				r.rewriteFieldList(s.TypeParams, true)
				s.Type = r.rewriteExpr(s.Type)
				r.popScope()
			case *ast.ValueSpec:
				s.Type = r.rewriteExpr(s.Type)
				for i, v := range s.Values {
					s.Values[i] = r.rewriteExpr(v)
				}
				for _, id := range s.Names {
					r.declareLocal(id.Name)
				}
			}
		}
	}
}

func (r *astNodeRewriter) rewriteFieldList(fl *ast.FieldList, declareNames bool) {
	if fl == nil {
		return
	}
	for _, f := range fl.List {
		f.Type = r.rewriteExpr(f.Type)
		if declareNames {
			for _, id := range f.Names {
				r.declareLocal(id.Name)
			}
		}
	}
}

func (r *astNodeRewriter) rewriteBlock(b *ast.BlockStmt) {
	if b == nil {
		return
	}
	r.pushScope()
	for _, stmt := range b.List {
		r.rewriteStmt(stmt)
	}
	r.popScope()
}

func (r *astNodeRewriter) rewriteStmt(stmt ast.Stmt) {
	if stmt == nil {
		return
	}
	switch s := stmt.(type) {
	case *ast.BlockStmt:
		r.rewriteBlock(s)
	case *ast.DeclStmt:
		r.rewriteDecl(s.Decl)
	case *ast.ExprStmt:
		s.X = r.rewriteExpr(s.X)
	case *ast.SendStmt:
		s.Chan = r.rewriteExpr(s.Chan)
		s.Value = r.rewriteExpr(s.Value)
	case *ast.IncDecStmt:
		s.X = r.rewriteExpr(s.X)
	case *ast.AssignStmt:
		for i, rhs := range s.Rhs {
			s.Rhs[i] = r.rewriteExpr(rhs)
		}
		if s.Tok == token.DEFINE {
			for _, lhs := range s.Lhs {
				if id, ok := lhs.(*ast.Ident); ok {
					r.declareLocal(id.Name)
				}
			}
		} else {
			for i, lhs := range s.Lhs {
				s.Lhs[i] = r.rewriteExpr(lhs)
			}
		}
	case *ast.GoStmt:
		if call, ok := r.rewriteExpr(s.Call).(*ast.CallExpr); ok {
			s.Call = call
		}
	case *ast.DeferStmt:
		if call, ok := r.rewriteExpr(s.Call).(*ast.CallExpr); ok {
			s.Call = call
		}
	case *ast.ReturnStmt:
		for i, res := range s.Results {
			s.Results[i] = r.rewriteExpr(res)
		}
	case *ast.IfStmt:
		r.pushScope()
		r.rewriteStmt(s.Init)
		s.Cond = r.rewriteExpr(s.Cond)
		r.rewriteBlock(s.Body)
		r.rewriteStmt(s.Else)
		r.popScope()
	case *ast.SwitchStmt:
		r.pushScope()
		r.rewriteStmt(s.Init)
		s.Tag = r.rewriteExpr(s.Tag)
		r.rewriteBlock(s.Body)
		r.popScope()
	case *ast.TypeSwitchStmt:
		r.pushScope()
		r.rewriteStmt(s.Init)
		r.rewriteStmt(s.Assign)
		r.rewriteBlock(s.Body)
		r.popScope()
	case *ast.CaseClause:
		for i, e := range s.List {
			s.List[i] = r.rewriteExpr(e)
		}
		r.pushScope()
		for _, st := range s.Body {
			r.rewriteStmt(st)
		}
		r.popScope()
	case *ast.SelectStmt:
		r.rewriteBlock(s.Body)
	case *ast.CommClause:
		r.pushScope()
		r.rewriteStmt(s.Comm)
		for _, st := range s.Body {
			r.rewriteStmt(st)
		}
		r.popScope()
	case *ast.ForStmt:
		r.pushScope()
		r.rewriteStmt(s.Init)
		s.Cond = r.rewriteExpr(s.Cond)
		r.rewriteStmt(s.Post)
		r.rewriteBlock(s.Body)
		r.popScope()
	case *ast.RangeStmt:
		r.pushScope()
		s.X = r.rewriteExpr(s.X)
		if s.Tok == token.DEFINE {
			if id, ok := s.Key.(*ast.Ident); ok {
				r.declareLocal(id.Name)
			}
			if id, ok := s.Value.(*ast.Ident); ok {
				r.declareLocal(id.Name)
			}
		} else {
			s.Key = r.rewriteExpr(s.Key)
			s.Value = r.rewriteExpr(s.Value)
		}
		r.rewriteBlock(s.Body)
		r.popScope()
	case *ast.LabeledStmt:
		r.rewriteStmt(s.Stmt)
	}
}

func (r *astNodeRewriter) rewriteExpr(expr ast.Expr) ast.Expr {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *ast.Ident:
		// If the file moved out of a split package, qualify references to symbols
		// that ended up in another destination package.
		if r.splitCheck && e.IsExported() && !r.isLocalShadowed(e.Name) && !r.fileDecls[e.Name] {
			if dst, ok := r.plan.SymbolHome[r.oldImport][e.Name]; ok && dst.Import != r.targetImport {
				alias := r.ensureImport(dst, "")
				r.changed = true
				return &ast.SelectorExpr{
					X:   ast.NewIdent(alias),
					Sel: e,
				}
			}
		}
		return e

	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok && !r.isLocalShadowed(id.Name) {
			if oldImp, isMovedImp := r.localToOldImp[id.Name]; isMovedImp {
				if dst, ok := r.plan.resolveSymbol(oldImp, e.Sel.Name); ok {
					if dst.Import == r.targetImport {
						// Self-import collapse: pkg.Sym -> Sym
						r.changed = true
						return e.Sel
					}
					preferred := ""
					if defDst, ok := r.plan.DirMap[oldImp]; ok && defDst.Import == dst.Import {
						preferred = r.oldImpPreferredAlias[oldImp]
					}
					alias := r.ensureImport(dst, preferred)
					if id.Name != alias || oldImp != dst.Import {
						id.Name = alias
						r.changed = true
					}
					return e
				}
			}
		}
		e.X = r.rewriteExpr(e.X)
		return e

	case *ast.StarExpr:
		e.X = r.rewriteExpr(e.X)
	case *ast.UnaryExpr:
		e.X = r.rewriteExpr(e.X)
	case *ast.BinaryExpr:
		e.X = r.rewriteExpr(e.X)
		e.Y = r.rewriteExpr(e.Y)
	case *ast.ParenExpr:
		e.X = r.rewriteExpr(e.X)
	case *ast.CallExpr:
		e.Fun = r.rewriteExpr(e.Fun)
		for i, arg := range e.Args {
			e.Args[i] = r.rewriteExpr(arg)
		}
	case *ast.IndexExpr:
		e.X = r.rewriteExpr(e.X)
		e.Index = r.rewriteExpr(e.Index)
	case *ast.IndexListExpr:
		e.X = r.rewriteExpr(e.X)
		for i, idx := range e.Indices {
			e.Indices[i] = r.rewriteExpr(idx)
		}
	case *ast.SliceExpr:
		e.X = r.rewriteExpr(e.X)
		e.Low = r.rewriteExpr(e.Low)
		e.High = r.rewriteExpr(e.High)
		e.Max = r.rewriteExpr(e.Max)
	case *ast.TypeAssertExpr:
		e.X = r.rewriteExpr(e.X)
		e.Type = r.rewriteExpr(e.Type)
	case *ast.Ellipsis:
		e.Elt = r.rewriteExpr(e.Elt)
	case *ast.ArrayType:
		e.Len = r.rewriteExpr(e.Len)
		e.Elt = r.rewriteExpr(e.Elt)
	case *ast.MapType:
		e.Key = r.rewriteExpr(e.Key)
		e.Value = r.rewriteExpr(e.Value)
	case *ast.ChanType:
		e.Value = r.rewriteExpr(e.Value)
	case *ast.StructType:
		r.rewriteFieldList(e.Fields, false)
	case *ast.InterfaceType:
		r.rewriteFieldList(e.Methods, false)
	case *ast.FuncType:
		r.rewriteFieldList(e.TypeParams, false)
		r.rewriteFieldList(e.Params, false)
		r.rewriteFieldList(e.Results, false)
	case *ast.FuncLit:
		r.pushScope()
		r.rewriteFieldList(e.Type.Params, true)
		r.rewriteFieldList(e.Type.Results, true)
		r.rewriteBlock(e.Body)
		r.popScope()
	case *ast.CompositeLit:
		isMapOrSeq := false
		if e.Type != nil {
			e.Type = r.rewriteExpr(e.Type)
			switch e.Type.(type) {
			case *ast.MapType, *ast.ArrayType:
				isMapOrSeq = true
			}
		}
		for i, elt := range e.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if isMapOrSeq {
					kv.Key = r.rewriteExpr(kv.Key)
				}
				kv.Value = r.rewriteExpr(kv.Value)
			} else {
				e.Elts[i] = r.rewriteExpr(elt)
			}
		}
	case *ast.KeyValueExpr:
		e.Key = r.rewriteExpr(e.Key)
		e.Value = r.rewriteExpr(e.Value)
	}
	return expr
}
