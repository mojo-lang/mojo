package generator

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
)

// In-memory snapshots take precedence, just as for handwritten handlers.
// Read without consuming a snapshot reused across generation passes.
func (o *Options) iamSnapshot(name string, dest any) (bool, error) {
	var body []byte
	var err error
	if reader := o.PreviousFiles[name]; reader != nil {
		body, err = io.ReadAll(reader)
		if err == nil {
			o.PreviousFiles[name] = bytes.NewReader(body)
		}
	} else if o.Output != "" {
		body, err = os.ReadFile(filepath.Join(o.Output, filepath.FromSlash(name)))
		if os.IsNotExist(err) {
			return false, nil
		}
	} else {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = jsoniter.Unmarshal(body, dest); err != nil {
		return false, fmt.Errorf("invalid IAM snapshot %s: %w", name, err)
	}
	return true, nil
}
func (o *Options) checkIAMFields(next *data.IAMFieldManifest) error {
	filename := next.Service + ".json"
	var old data.IAMFieldManifest
	if found, err := o.iamSnapshot("iam/fields/"+filename, &old); err != nil {
		return err
	} else if found {
		_, conflicts := data.CompareIAMFields(&old, next)
		if len(conflicts) > 0 {
			return fmt.Errorf("incompatible IAM fields: %s", conflicts[0])
		}
	}
	var refs data.IAMReferences
	if found, err := o.iamSnapshot("iam/references/"+filename, &refs); err != nil {
		return err
	} else if found {
		return next.CheckReferences(&refs)
	}
	return nil
}
