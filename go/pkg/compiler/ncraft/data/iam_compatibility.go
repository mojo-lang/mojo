package data

import (
	"fmt"
	"slices"
	"sort"
)

// IAMReferences is an optional, application-owned snapshot under
// iam/references/<service>.json. Keep only field references used by active
// policies, to catch removed keys and incompatible schemas on a fresh build.
type IAMReferences struct {
	Version    int            `json:"version"`
	Service    string         `json:"service"`
	References []IAMReference `json:"references"`
}
type IAMReference struct {
	RPC       string `json:"rpc"`
	Direction string `json:"direction"`
	Key       string `json:"key"`
	Type      string `json:"type"`
	Many      bool   `json:"many"`
}

func (t *IAMFieldManifest) CheckReferences(catalog *IAMReferences) error {
	if catalog.Version != 1 || catalog.Service != t.Service || catalog.References == nil {
		return fmt.Errorf("incompatible IAM references for %s", t.Service)
	}
	fields := map[IAMReference]bool{}
	for _, method := range t.Methods {
		for _, field := range method.Fields {
			if field.Registered {
				fields[IAMReference{RPC: method.RPC, Direction: field.Direction, Key: field.Key, Type: field.Type, Many: field.Many}] = true
			}
		}
	}
	for _, ref := range catalog.References {
		if !fields[ref] {
			return fmt.Errorf("%s: unresolved or incompatible %s field reference %q", ref.RPC, ref.Direction, ref.Key)
		}
	}
	return nil
}

func (f IAMField) wireID() string { return f.Direction + fmt.Sprint(f.Numbers) }

// CompareIAMFields uses wire numbers as identity. A renamed or newly added
// field remains visible to review; an incompatible type, lost sensitive bit,
// weakened resource requirements or withdrawn trusted key blocks publication.
func CompareIAMFields(old, current *IAMFieldManifest) (changed []string, conflicts []string) {
	if old == nil {
		return nil, nil
	}
	if current == nil || current.Service != old.Service || current.Version != old.Version {
		return nil, []string{"missing or incompatible IAM fields for " + old.Service}
	}
	prior := map[string]IAMMethodFields{}
	for _, item := range old.Methods {
		prior[item.RPC] = item
	}
	for _, item := range current.Methods {
		prev, found := prior[item.RPC]
		if !found {
			continue
		} // New RPCs are already reported by CompareIAM.
		delete(prior, item.RPC)
		if prev.Dynamic != item.Dynamic || !slices.Equal(prev.Capabilities, item.Capabilities) {
			changed = append(changed, item.RPC+" capabilities")
			if prev.Dynamic != "" && item.Dynamic == "" || slices.ContainsFunc(prev.Capabilities, func(c string) bool { return !slices.Contains(item.Capabilities, c) }) {
				conflicts = append(conflicts, item.RPC+" required execution capability removed")
			}
		}
		fields := map[string]IAMField{}
		for _, f := range prev.Fields {
			fields[f.wireID()] = f
		}
		for _, f := range item.Fields {
			key := f.wireID()
			was, exists := fields[key]
			delete(fields, key)
			label := item.RPC + " " + key + " " + f.Path
			if !exists {
				changed = append(changed, "added "+label)
				continue
			}
			if was.Type != f.Type || was.Many != f.Many || was.Recursive != f.Recursive {
				conflicts = append(conflicts, label+" incompatible type")
			}
			if was.Sensitive && !f.Sensitive {
				conflicts = append(conflicts, label+" sensitive protection removed")
			}
			if was.Registered && was.Key != f.Key {
				conflicts = append(conflicts, label+" trusted key removed or rebound")
			}
			if was.JSONPath != f.JSONPath || was.Path != f.Path || was.Key != f.Key || was.Sensitive != f.Sensitive {
				changed = append(changed, "changed "+label)
			}
		}
		for key, f := range fields {
			label := item.RPC + " " + key + " " + f.Path
			changed = append(changed, "removed "+label)
			if f.Registered {
				conflicts = append(conflicts, label+" referenced field removed")
			}
		}
	}
	for _, item := range prior {
		if item.Dynamic != "" || slices.ContainsFunc(item.Fields, func(f IAMField) bool { return f.Registered }) {
			conflicts = append(conflicts, item.RPC+" registered field owner removed")
		}
	}
	sort.Strings(changed)
	sort.Strings(conflicts)
	return changed, conflicts
}
