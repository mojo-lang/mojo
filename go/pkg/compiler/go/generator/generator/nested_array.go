package generator

import (
	_ "embed"
	"fmt"
	"go/format"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/compiler/util"
	"github.com/mojo-lang/mojo/go/pkg/mojo/protobuf/descriptor"
)

//go:embed template/go/NESTED_ARRAY.json.go.tmpl
var nestedArrayTemplate string

type nestedArrayField struct {
	Owner, Field string
	*descriptor.NestedArray
}

type nestedArrayPackage struct {
	Name   string
	Core   bool
	Fields []nestedArrayField
}

// protoc uppercases the start of each word, including after digits (Grid2d
// becomes Grid2D). An underscore before an uppercase letter is retained.
func protoGoMessageName(name string) string {
	var out strings.Builder
	for i := 0; i < len(name); i++ {
		b := name[i]
		if i == 0 && b == '_' {
			out.WriteByte('X')
		}
		if b == '_' && i > 0 && i+1 < len(name) && name[i+1] >= 'a' && name[i+1] <= 'z' {
			continue
		}
		if b >= 'a' && b <= 'z' && (i == 0 || name[i-1] == '_' || name[i-1] >= '0' && name[i-1] <= '9') {
			b -= 'a' - 'A'
		}
		out.WriteByte(b)
	}
	return out.String()
}

// Match by containing declaration and protobuf number, not by guessing the
// name protoc assigned to the row type or to a potentially reserved field.
func nestedArrayIndex(files []*descriptor.File) map[string]map[string]*descriptor.NestedArray {
	index := make(map[string]map[string]*descriptor.NestedArray)
	for _, file := range files {
		path := filepath.Join("pkg", strings.TrimSuffix(file.GetName(), ".proto")+".pb.go")
		var visit func(string, *descriptor.Message)
		visit = func(prefix string, msg *descriptor.Message) {
			owner := prefix + protoGoMessageName(msg.GetName())
			for _, field := range msg.Fields {
				if field.NestedArray != nil {
					if index[path] == nil {
						index[path] = make(map[string]*descriptor.NestedArray)
					}
					index[path][owner+"."+strconv.Itoa(int(field.GetNumber()))] = field.NestedArray
				}
			}
			for _, inner := range msg.Messages {
				visit(owner+"_", inner)
			}
		}
		for _, msg := range file.Messages {
			visit("", msg)
		}
	}
	return index
}

func generateNestedArrays(packages map[string]*nestedArrayPackage) (util.GeneratedFiles, error) {
	var dirs []string
	for dir := range packages {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	var files util.GeneratedFiles
	for _, dir := range dirs {
		pkg := packages[dir]
		pkg.Core = dir == filepath.Join("pkg", "mojo", "core")
		src, err := ApplyTemplate("nestedArrays", nestedArrayTemplate, pkg, FuncMap)
		if err != nil {
			return nil, err
		}
		code, err := format.Source([]byte(src))
		if err != nil {
			return nil, fmt.Errorf("generate nested array codecs for %s: %w", dir, err)
		}
		files = append(files, &util.GeneratedFile{
			Name: filepath.Join(dir, "mojo_nested_arrays.json.go"), Content: string(code),
		})
	}
	return files, nil
}
