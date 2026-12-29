package gokit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/compiler/cmd/build/builder"
	mojoc "github.com/mojo-lang/mojo/go/pkg/compiler/cmd/build/mojo"
	"github.com/stretchr/testify/require"
)

func TestUnsupportedBuildType(t *testing.T) {
	for _, buildType := range []string{"sidecar", "ncraft.sidecar", "unknown"} {
		t.Run(buildType, func(t *testing.T) {
			// Reject removed or unknown types before reading the package or
			// falling through to service generation.
			b := Builder{Type: buildType}
			require.ErrorContains(t, b.Build(), "unsupported ncraft build type")
		})
	}
}

func TestEntityOnlyServiceOutput(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.mojo"), []byte("package sample { repository: 'example.com/acme/store' }"), 0644))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "mojo/sample"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "mojo/sample/record.mojo"), []byte("@entity\ntype Record { name: String @1 }"), 0644))
	pkg, err := (mojoc.Builder{Builder: builder.Builder{Path: root}}).Build()
	require.NoError(t, err)
	for _, withAPI := range []bool{false, true} {
		t.Run(fmt.Sprint(withAPI), func(t *testing.T) {
			// Module resolution is outside this routing test; real generated code is
			// compiled and exercised against SQLite by the model integration test.
			bin := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n[ \"$1 $2\" = 'mod tidy' ] || exit 1\npwd > tidy-directory.txt\n"), 0755))
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			b := Builder{Builder: builder.Builder{Path: root, Package: pkg, APIEnabled: withAPI}, Type: "service"}
			require.NoError(t, b.Build())
			output := filepath.Join(root, "service-go")
			require.FileExists(t, filepath.Join(output, "pkg/model/record_model.go"))
			require.FileExists(t, filepath.Join(output, "pkg/model/db.go"))
			require.FileExists(t, filepath.Join(output, "go.mod"))
			cwd, err := os.ReadFile(filepath.Join(output, "tidy-directory.txt"))
			require.NoError(t, err)
			require.Equal(t, output, strings.TrimSpace(string(cwd)))
			require.NoDirExists(t, filepath.Join(output, "internal/model"))
		})
	}
}

func TestIAMPrivateManifests(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0644))
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(root, name))
		require.NoError(t, err)
		return b
	}
	write("package.mojo", `package sample { repository: 'example.com/acme/store' }`)
	write("mojo/sample/catalog.mojo", `type Record {
    label: String @1 @alias("display_label") @iam.field("resource.label")
    classified: String @2 @http.sensitive
}
@iam.protected
interface Catalog {
    @http.post("/sample/v1/records:inspect")
    @iam.access("self")
    @iam.credential("pat")
    @iam.requirement("auth.inspect")
    inspect(input: Record @1 @http.body) -> Record
}`)
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n[ \"$1 $2\" = 'mod tidy' ] || exit 1\n"), 0755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	build := func(target string) error {
		pkg, err := (mojoc.Builder{Builder: builder.Builder{Path: root}}).Build()
		if err != nil {
			return err
		}
		return (Builder{Builder: builder.Builder{Path: root, Package: pkg, APIEnabled: true}, Type: target}).Build()
	}
	const fields = "service-go/iam/fields/sample.Catalog.json"
	const methods = "service-go/iam/sample.Catalog.json"
	require.NoError(t, build("iam"))
	require.NoFileExists(t, filepath.Join(root, "service-go/go.mod"))
	require.NoDirExists(t, filepath.Join(root, "service-go/pkg"))
	m, f := read(methods), read(fields)
	require.Contains(t, string(f), `"key": "resource.label"`)
	require.Contains(t, string(f), `"jsonPath": "input.displayLabel"`)
	require.Contains(t, string(f), `"sensitive": true`)
	require.Contains(t, string(m), `"credential": "pat"`)
	require.NoError(t, build("service"))
	require.Equal(t, m, read(methods))
	require.Equal(t, f, read(fields))
	require.FileExists(t, filepath.Join(root, "service-go/pkg/catalog-service/svc/iam.go"))
	// A policy reference supplied by the application must not silently bind
	// a newly introduced field or a field with another type.
	write("service-go/iam/references/sample.Catalog.json", `{"version":1,"service":"sample.Catalog","references":[{"rpc":"/sample.Catalog/inspect","direction":"response","key":"resource.missing","type":"mojo.core.String"}]}`)
	require.ErrorContains(t, build("iam"), "field reference")
	require.Equal(t, f, read(fields))
}
