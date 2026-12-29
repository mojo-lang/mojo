package compiler

import (
	"slices"
	"testing"
)

func TestWireOrder(t *testing.T) {
	for _, tc := range []struct{ decl, wire, want []string }{
		{[]string{"header", "rows"}, []string{"name", "id"}, []string{"id", "name"}},
		{[]string{"name", "table_id"}, []string{"tableId", "name"}, []string{"name", "tableId"}},
		{nil, []string{"URL", "X-Key", "@type"}, []string{"@type", "URL", "X-Key"}},
		{[]string{"other", "name"}, []string{"name", "id"}, []string{"id", "name"}},
	} {
		if got := wireOrder(tc.decl, tc.wire); !slices.Equal(got, tc.want) {
			t.Fatal(got, tc.want)
		}
	}
}
