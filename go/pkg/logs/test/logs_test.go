package test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mojo-lang/mojo/go/pkg/logs"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
)

// to avoid cyclic core package reference, move the test to separate folder

func TestLogJSON(t *testing.T) {
	logFileName := filepath.Join(t.TempDir(), "test.log")
	l := logs.New(&logs.Config{
		Output: "file",
		File: logs.FileSinkConfig{
			Path: logFileName,
		},
	})

	value := core.NewStringValue("foo")
	values := core.NewStringArrayValue("foo", "bar", "baz")
	mapVals := core.NewMapValue(map[string]*core.Value{"foo": core.NewBoolValue(true), "bar": core.NewInt32Value(100)})
	l.Infow("info", "value", value, "values", values, "map", mapVals)
	require.NoError(t, l.Sync())

	content, err := os.ReadFile(logFileName)
	require.NoError(t, err)
	// The console encoder appends structured fields after the log prefix.
	start := bytes.IndexByte(content, '{')
	require.GreaterOrEqual(t, start, 0, "missing structured log fields in %q", content)
	require.JSONEq(t, `{"value":"foo","values":["foo","bar","baz"],"map":{"foo":true,"bar":100}}`, string(content[start:]))
}
