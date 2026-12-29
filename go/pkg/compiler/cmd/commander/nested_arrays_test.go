package commander

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	jsoniter "github.com/json-iterator/go"
	"github.com/stretchr/testify/require"
)

func TestBuildNestedArrays(t *testing.T) {
	for _, tool := range []string{"protoc", "protoc-gen-go", "protoc-gen-go-grpc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("integration test requires %s", tool)
		}
	}
	root := t.TempDir()
	write := func(name string, content []byte) {
		t.Helper()
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.WriteFile(path, content, 0644))
	}
	read := func(name string) []byte {
		t.Helper()
		content, err := os.ReadFile(name)
		require.NoError(t, err)
		return content
	}
	write("package.mojo", []byte(`package sample {
    repository: 'example.com/test/arrays'
    authors: [{organization: 'example.com'}]
}`))
	for _, name := range []string{"arrays.mojo", "log.mojo", "deeper.mojo"} {
		write("mojo/sample/"+name, read("testdata/arrays/"+name))
	}
	_, source, _, _ := runtime.Caller(0)
	goRoot := filepath.Clean(filepath.Join(filepath.Dir(source), "../../../.."))
	write("go/go.mod", []byte(fmt.Sprintf("module example.com/test/arrays/go\n\ngo 1.26.0\nrequire github.com/mojo-lang/mojo/go v0.0.0\nreplace github.com/mojo-lang/mojo/go => %q\n", filepath.ToSlash(goRoot))))
	write("go/go.sum", read(filepath.Join(goRoot, "go.sum")))
	t.Setenv("GOWORK", "off")
	build := Builder{Path: root, Targets: "api"}
	require.NoError(t, build.Execute())

	schema := jsoniter.Get(read(filepath.Join(root, "openapi/sample/grid.schema.json")), "properties", "blocks")
	for i := 0; i < 4; i++ {
		require.Equal(t, "array", schema.Get("type").ToString())
		schema = schema.Get("items")
	}
	require.Equal(t, "#/components/schemas/sample.Point", schema.Get("$ref").ToString())
	pb := string(read(filepath.Join(root, "protobuf/sample/arrays.proto")))
	require.Contains(t, pb, "repeated mojo.core.Int32Values rows = 7;")
	require.Contains(t, pb, "repeated int32 flat = 8;")
	require.Contains(t, pb, "repeated Points more_points = 4;")
	require.Contains(t, pb, "repeated Points2 values = 2;")
	require.Contains(t, pb, "repeated mojo.core.Int32Values other = 11;")
	codecs := read(filepath.Join(root, "go/pkg/sample/mojo_nested_arrays.json.go"))
	// Rerun the generators against the same AST. In-place lowering would
	// otherwise silently change the rank or the field number on the next run.
	require.NoError(t, build.buildOutputs())
	require.Equal(t, codecs, read(filepath.Join(root, "go/pkg/sample/mojo_nested_arrays.json.go")))
	require.Equal(t, pb, string(read(filepath.Join(root, "protobuf/sample/arrays.proto"))))
	// A new build must also be able to resolve core types after the previous
	// compilation populated and transformed the embedded dependency graph.
	fresh := Builder{Path: root, Targets: "api"}
	require.NoError(t, fresh.Execute())
	require.Equal(t, codecs, read(filepath.Join(root, "go/pkg/sample/mojo_nested_arrays.json.go")))
	require.Equal(t, pb, string(read(filepath.Join(root, "protobuf/sample/arrays.proto"))))
	write("go/pkg/sample/arrays_test.go", read("testdata/arrays/arrays_test.go.txt"))
	cmd := exec.Command("go", "test", "-count=1", "./pkg/sample")
	cmd.Dir = filepath.Join(root, "go")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}
