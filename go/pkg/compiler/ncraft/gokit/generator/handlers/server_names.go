package handlers

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"

	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core/strcase"
)

// UpgradeServerNames edits only the declarations emitted by the old handler
// templates. Keep RPC bodies, comments, import aliases and custom middleware
// intact, even if they use the same identifiers as the old scaffold.
func UpgradeServerNames(ds *data.Service, name string, source []byte) ([]byte, error) {
	iface := ds.Interface
	if iface.Name == iface.BaredName {
		return source, nil
	}
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, name, source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	if file.Name.Name != "handlers" {
		return source, nil
	}

	// Walk the declarations in source order, copying the untouched spans.
	var out bytes.Buffer
	offset := 0
	replace := func(node ast.Node, text string) {
		out.Write(source[offset:set.Position(node.Pos()).Offset])
		out.WriteString(text)
		offset = set.Position(node.End()).Offset
	}
	middleware := path.Base(name) == "middlewares.go"
	if middleware {
		svcPath := func(stem string) string {
			return path.Join(ds.Go.RepositoryPath, "pkg", strcase.ToKebab(stem)+"-service", "svc")
		}
		for _, spec := range file.Imports {
			if imported, _ := strconv.Unquote(spec.Path.Value); imported == svcPath(iface.Name) {
				replace(spec.Path, strconv.Quote(svcPath(iface.BaredName)))
			}
		}
	}

	imports := importNames(file)
	legacy := iface.ServerName
	if !middleware {
		legacy = strcase.ToCamel(legacy)
	}
	update := func(expr ast.Expr, prefix string) {
		sel, ok := expr.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != prefix+legacy {
			return
		}
		if id, ok := sel.X.(*ast.Ident); ok && imports[id.Name] == ds.Go.ApiImportPath && ds.Go.ApiImportPath != "" {
			replace(sel.Sel, prefix+iface.GRPCServerName())
		}
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if middleware || d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				t := spec.(*ast.TypeSpec)
				st, ok := t.Type.(*ast.StructType)
				if !ok || t.Name.Name != strcase.ToLowerCamel(iface.ServerName) {
					continue
				}
				for _, field := range st.Fields.List {
					if len(field.Names) == 0 {
						update(field.Type, "Unimplemented")
					}
				}
			}
		case *ast.FuncDecl:
			if d.Recv != nil || d.Type.Results.NumFields() != 1 {
				continue
			}
			if middleware && d.Name.Name == "WrapService" && d.Type.Params.NumFields() == 2 {
				update(d.Type.Params.List[0].Type, "")
			} else if middleware || d.Name.Name != "NewService" || d.Type.Params.NumFields() != 0 {
				continue
			}
			update(d.Type.Results.List[0].Type, "")
		}
	}
	if offset == 0 {
		return source, nil
	}
	out.Write(source[offset:])
	return out.Bytes(), nil
}
