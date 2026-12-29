package compiler

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mojo-lang/mojo/go/pkg/compiler/context"
	"github.com/mojo-lang/mojo/go/pkg/compiler/mojo/parser/syntax"
	"github.com/mojo-lang/mojo/go/pkg/compiler/plugin"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
)

func TestArrayInitializers(t *testing.T) {
	for _, test := range []struct{ input, path string }{
		{"[]", ""}, {"[[],[0,1],[1]]", ""}, {"[[-2147483648,2147483647]]", ""},
		{"[[0],1]", "rows[1]"}, {"[[0,\"x\"]]", "rows[0][1]"},
		{"[null]", "rows[0]"}, {"[[null]]", "rows[0][0]"},
		{"[[2147483648]]", "rows[0][0]"}, {"[[-2147483649]]", "rows[0][0]"},
		{"[[[1]]]", "rows[0][0]"},
	} {
		t.Run(test.input, func(t *testing.T) {
			file, err := syntax.New(nil).ParseString(context.Empty(), "type Grid { rows: [[Int32]] @1 = "+test.input+" }")
			require.NoError(t, err)
			decl := file.Statements[0].GetDeclaration().GetStructDecl()
			field := decl.Type.Fields[0]
			require.NotNil(t, field.GetInitialValue())
			field.Type = lang.NewArrayNominalType(lang.NewArrayNominalType(&lang.NominalType{PackageName: "mojo.core", Name: "Int32"}))
			err = plugin.CompileSourceFile(newArrayLiteralCompiler(nil), context.Empty(), file)
			if test.path == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "Grid."+test.path)
			}
		})
	}
}
