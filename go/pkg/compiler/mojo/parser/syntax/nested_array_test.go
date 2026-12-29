package syntax

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mojo-lang/mojo/go/pkg/compiler/context"
	"github.com/mojo-lang/mojo/go/pkg/compiler/mojo/printer"
)

func TestNestedArrayLiterals(t *testing.T) {
	for _, input := range []string{"[[true, false], []]", "[]", "[[]]", "[[], [1]]", "[[0, 1], [1]]", "[[[], [2]], []]"} {
		t.Run(input, func(t *testing.T) {
			expr, err := ParseExpression(input)
			require.NoError(t, err)
			array := expr.GetArrayLiteralExpr()
			require.NotNil(t, array)
			require.NotNil(t, array.StartPosition)
			require.NotNil(t, array.EndPosition)
			out := printer.New(&printer.Config{}).PrintExpression(context.Empty(), expr)
			require.NoError(t, out.GetError())
			require.Equal(t, input, out.Buffer.String())
		})
	}
	expr, err := ParseExpression("[[],[0,1],[1]]")
	require.NoError(t, err)
	rows, err := expr.EvalArrayLiteral()
	require.NoError(t, err)
	require.Len(t, rows, 3)
	for i, want := range [][]int64{nil, {0, 1}, {1}} {
		got, err := rows[i].EvalIntegerArrayLiteral()
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

func TestPrintNestedArrayInitializer(t *testing.T) {
	file, err := New(nil).ParseString(context.Empty(), "type Grid { rows: [[Int32]] @1 = [[],[0,1]] }")
	require.NoError(t, err)
	decl := file.Statements[0].GetDeclaration().GetStructDecl()
	require.NotNil(t, decl)
	out := printer.New(&printer.Config{}).PrintStructDecl(context.Empty(), decl)
	require.NoError(t, out.GetError())
	require.Contains(t, out.Buffer.String(), "rows: [[Int32]] @1 = [[], [0, 1]]")
}
