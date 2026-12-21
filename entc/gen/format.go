// Copyright 2019-present Facebook Inc. All rights reserved.
// This source code is licensed under the Apache 2.0 license found
// in the LICENSE file in the root directory of this source tree.

package gen

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/imports"
)

var formatOnly = &imports.Options{Comments: true, TabIndent: true, TabWidth: 8, FormatOnly: true}

// FormatSource formats a generated file the way goimports does. goimports
// resolves packages for every file that qualifies a name with no import, and
// each resolution spawns `go env` and walks the module cache. A file whose
// qualifiers are all imports or package-level names of its own package only
// needs its unused imports dropped and its import block sorted, so that case
// skips the resolution. packageNames holds, per package clause, the names the
// other files of that package declare; see PackageLevelNames.
func FormatSource(filename string, src []byte, packageNames map[string]map[string]bool) ([]byte, error) {
	pruned, err := pruneUnusedImports(filename, src, packageNames)
	if err != nil {
		fallbacks.Lock()
		fallbacks.files = append(fallbacks.files, fmt.Sprintf("%s: %v", filename, err))
		fallbacks.Unlock()
		return imports.Process(filename, src, nil)
	}
	return imports.Process(filename, pruned, formatOnly)
}

var fallbacks struct {
	sync.Mutex
	files []string
}

// GoimportsFallbacks returns, sorted, each file FormatSource passed to
// goimports' package resolution in this process, with the reason.
func GoimportsFallbacks() []string {
	fallbacks.Lock()
	defer fallbacks.Unlock()
	files := slices.Clone(fallbacks.files)
	slices.Sort(files)
	return files
}

// PackageLevelNames returns a file's package clause and the names it declares
// at package level. A package name can be spelled unlike its import path, so a
// qualifier that is neither an import nor one of these names needs goimports
// to resolve it.
func PackageLevelNames(filename string, src []byte) (string, []string) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.SkipObjectResolution)
	if err != nil {
		return "", nil
	}
	var names []string
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				names = append(names, d.Name.Name)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.ValueSpec:
					for _, n := range s.Names {
						names = append(names, n.Name)
					}
				case *ast.TypeSpec:
					names = append(names, s.Name.Name)
				}
			}
		}
	}
	return f.Name.Name, names
}

// pruneUnusedImports drops the imports no selector in the file qualifies with.
// It returns an error when a selector qualifies a name that neither an import nor
// the file's package declares. The "C" import stays whether or not the file
// qualifies with it, since a cgo preamble or //export needs it.
func pruneUnusedImports(filename string, src []byte, packageNames map[string]map[string]bool) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
				used[id.Name] = true
			}
		}
		return true
	})
	declared := map[string]bool{}
	for _, imp := range f.Imports {
		declared[importName(imp)] = true
	}
	siblings := packageNames[f.Name.Name]
	var missing []string
	for name := range used {
		if !declared[name] && !siblings[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, fmt.Errorf("no import for %s", strings.Join(missing, ", "))
	}
	for _, imp := range append([]*ast.ImportSpec(nil), f.Imports...) {
		name := importName(imp)
		p, _ := strconv.Unquote(imp.Path.Value)
		if name == "_" || name == "." || p == "C" || used[name] {
			continue
		}
		if imp.Name != nil {
			astutil.DeleteNamedImport(fset, f, name, p)
		} else {
			astutil.DeleteImport(fset, f, p)
		}
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func importName(imp *ast.ImportSpec) string {
	if imp.Name != nil {
		return imp.Name.Name
	}
	p, _ := strconv.Unquote(imp.Path.Value)
	return assumedPackageName(p)
}

// assumedPackageName mirrors goimports' guess of a package name from its path.
func assumedPackageName(importPath string) string {
	base := path.Base(importPath)
	if strings.HasPrefix(base, "v") {
		if _, err := strconv.Atoi(base[1:]); err == nil {
			if dir := path.Dir(importPath); dir != "." {
				base = path.Base(dir)
			}
		}
	}
	base = strings.TrimPrefix(base, "go-")
	if i := strings.IndexFunc(base, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' }); i >= 0 {
		base = base[:i]
	}
	return base
}
