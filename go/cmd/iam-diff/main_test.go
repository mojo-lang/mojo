package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
	"github.com/stretchr/testify/require"
)

func TestReadIAMFields(t *testing.T) {
	const name = "test.Library"
	const methods = `{"version":1,"service":"test.Library","methods":[{"rpc":"/test.Library/read","access":"self","credential":"session","requirement":"book/read"}]}`
	const fields = `{"version":1,"service":"test.Library","methods":[{"rpc":"/test.Library/read","requirement":"book/read","capabilities":["fields"],"fields":[
		{"direction":"response","path":"title","numbers":[1],"jsonPath":"title","key":"resource.title","type":"mojo.core.String","registered":true},
		{"direction":"response","path":"other","numbers":[2],"jsonPath":"extra","type":"mojo.core.String","registered":false}
	]}]}`
	const refs = `{"version":1,"service":"test.Library","references":[{"rpc":"/test.Library/read","direction":"response","key":"resource.title","type":"mojo.core.String","many":false}]}`
	root := t.TempDir()
	write := func(file, body string) {
		file = filepath.Join(root, file+".json")
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
		require.NoError(t, os.WriteFile(file, []byte(body), 0644))
	}
	write(name, methods)
	manifests, err := read(root)
	require.NoError(t, err)
	before, err := readFields(root, manifests)
	require.NoError(t, err)
	require.Empty(t, before)
	write("references/"+name, refs)
	_, err = readFields(root, manifests)
	require.ErrorContains(t, err, "without a catalog")
	write("fields/"+name, fields)
	before, err = readFields(root, manifests)
	require.NoError(t, err)
	write("fields/"+name, strings.Replace(fields, "extra", "Title", 1))
	_, err = readFields(root, manifests)
	require.ErrorContains(t, err, "conflicting IAM field")
	write("fields/"+name, strings.Replace(fields, "book/read", "book/write", 1))
	_, err = readFields(root, manifests)
	require.ErrorContains(t, err, "method reference")
	write("fields/"+name, strings.Replace(fields, "extra", "addition", 1))
	after, err := readFields(root, manifests)
	require.NoError(t, err)
	changes, conflicts := data.CompareIAMFields(before[name], after[name])
	require.Len(t, changes, 1)
	require.Empty(t, conflicts)
	write("references/"+name, strings.Replace(refs, "resource.title", "resource.stale", 1))
	_, err = readFields(root, manifests)
	require.ErrorContains(t, err, "field reference")
	write("references/"+name, refs)
	write("references/test.Retired", refs)
	_, err = readFields(root, manifests)
	require.ErrorContains(t, err, "unknown field reference owner")
}
