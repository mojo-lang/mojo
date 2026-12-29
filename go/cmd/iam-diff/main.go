// Command iam-diff compares two generated service-go/iam directories.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
)

func read(dir string) ([]*data.IAMManifest, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("no manifests in %s", dir)
	}
	var results []*data.IAMManifest
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var m data.IAMManifest
		if err := jsoniter.Unmarshal(b, &m); err != nil {
			return nil, err
		}
		if m.Version != 1 || m.Service == "" || filepath.Base(file) != m.Service+".json" {
			return nil, fmt.Errorf("invalid IAM manifest %s", file)
		}
		for _, method := range m.Methods {
			if !strings.HasPrefix(method.RPC, "/"+m.Service+"/") {
				return nil, fmt.Errorf("invalid RPC in %s", file)
			}
		}
		results = append(results, &m)
	}
	return results, nil
}

// Legacy snapshots have no fields directory. Once enabled, require a
// complete one-to-one set of field manifests and validate both versions.
func readFields(dir string, methods []*data.IAMManifest) (map[string]*data.IAMFieldManifest, error) {
	out := map[string]*data.IAMFieldManifest{}
	refs, err := filepath.Glob(filepath.Join(dir, "references", "*.json"))
	if err != nil {
		return nil, err
	}
	root := filepath.Join(dir, "fields")
	if _, err := os.Stat(root); os.IsNotExist(err) {
		if len(refs) != 0 {
			return nil, fmt.Errorf("field references without a catalog in %s", dir)
		}
		return out, nil
	} else if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(root, "*.json"))
	if err != nil || len(files) != len(methods) {
		return nil, fmt.Errorf("incomplete field catalog in %s", dir)
	}
	for _, m := range methods {
		filename := m.Service + ".json"
		b, err := os.ReadFile(filepath.Join(root, filename))
		if err != nil {
			return nil, err
		}
		var fields data.IAMFieldManifest
		if err = jsoniter.Unmarshal(b, &fields); err != nil {
			return nil, err
		}
		if err = fields.Validate(m); err != nil {
			return nil, err
		}
		out[m.Service] = &fields
	}
	for _, file := range refs {
		fields := out[strings.TrimSuffix(filepath.Base(file), ".json")]
		if fields == nil {
			return nil, fmt.Errorf("unknown field reference owner %s", file)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var catalog data.IAMReferences
		if err = jsoniter.Unmarshal(b, &catalog); err != nil {
			return nil, err
		}
		if err = fields.CheckReferences(&catalog); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: iam-diff previous-directory current-directory")
		os.Exit(2)
	}
	old, err := read(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	current, err := read(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	result := data.CompareIAM(old, current)
	previousFields, err := readFields(os.Args[1], old)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	currentFields, err := readFields(os.Args[2], current)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for name, before := range previousFields {
		changed, conflicts := data.CompareIAMFields(before, currentFields[name])
		result.ChangedFields = append(result.ChangedFields, changed...)
		result.Conflicts = append(result.Conflicts, conflicts...)
	}
	sort.Strings(result.ChangedFields)
	sort.Strings(result.Conflicts)
	b, err := jsoniter.MarshalIndent(result, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Println(string(b))
	if len(result.Conflicts)+len(result.Unmapped) > 0 {
		os.Exit(1)
	}
}
