package data

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core/strcase"
	"github.com/mojo-lang/mojo/go/pkg/mojo/http"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
)

// IAMFieldManifest is the private execution contract. It is deliberately
// separate from the public OpenAPI schema and the method classification file.
type IAMFieldManifest struct {
	Version int               `json:"version"`
	Service string            `json:"service"`
	Methods []IAMMethodFields `json:"methods"`
}

type IAMMethodFields struct {
	RPC          string     `json:"rpc"`
	Requirement  string     `json:"requirement"`
	Capabilities []string   `json:"capabilities"`
	Dynamic      string     `json:"dynamic,omitempty"`
	Fields       []IAMField `json:"fields"`
}

type IAMField struct {
	Direction  string  `json:"direction"`
	Path       string  `json:"path"`
	Numbers    []int64 `json:"numbers"`
	JSONPath   string  `json:"jsonPath"`
	Type       string  `json:"type"`
	Many       bool    `json:"many"`
	Sensitive  bool    `json:"sensitive"`
	Key        string  `json:"key,omitempty"`
	Registered bool    `json:"registered"`
	Recursive  bool    `json:"recursive,omitempty"`
}

var fieldKey = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
var dynamicVersion = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*\.v[1-9][0-9]*$`)

func iamString(name string, attrs ...[]*lang.Attribute) (string, error) {
	var value string
	for _, list := range attrs {
		for _, a := range list {
			if !a.IsSameName(name) {
				continue
			}
			if value != "" {
				return "", fmt.Errorf("duplicate %s", name)
			}
			v, err := a.GetString()
			if err != nil || strings.TrimSpace(v) == "" {
				return "", fmt.Errorf("invalid %s", name)
			}
			value = strings.TrimSpace(v)
		}
	}
	return value, nil
}

func dataCapabilities(text string) ([]string, error) {
	result := []string{}
	if text != "" {
		for _, part := range strings.Split(text, ",") {
			name := strings.TrimSpace(part)
			switch name {
			case "rows", "fields", "mask", "filter", "sort", "count",
				"create", "update", "delete", "export", "aggregate", "query", "relation", "task", "file", "preview", "download":
			default:
				return nil, fmt.Errorf("unsupported IAM capability %q", name)
			}
			if slices.Contains(result, name) {
				return nil, fmt.Errorf("duplicate IAM capability %q", name)
			}
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result, nil
}

func (s *Service) CompileIAMFields(manifest *IAMManifest) (*IAMFieldManifest, error) {
	if manifest == nil {
		return nil, nil
	}
	table := &IAMFieldManifest{Version: 1, Service: manifest.Service}
	byRPC := make(map[string]*Method)
	for _, m := range s.Interface.Methods {
		byRPC["/"+manifest.Service+"/"+m.Name] = m
	}
	for _, method := range manifest.Methods {
		if method.Access == "unmapped" {
			return nil, fmt.Errorf("%s: unclassified method on protected service", method.RPC)
		}
		m := byRPC[method.RPC]
		if m == nil || m.Decl == nil {
			return nil, fmt.Errorf("unknown method %s", method.RPC)
		}
		item, err := compileMethodFields(m, method)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", method.RPC, err)
		}
		table.Methods = append(table.Methods, item)
	}
	if err := table.Validate(manifest); err != nil {
		return nil, err
	}
	return table, nil
}

func compileMethodFields(m *Method, method IAMMethod) (IAMMethodFields, error) {
	item := IAMMethodFields{RPC: method.RPC, Requirement: method.Requirement, Fields: []IAMField{}}
	attrs := m.Decl.Attributes
	text, err := iamString("iam.capabilities", attrs)
	if err != nil {
		return item, err
	}
	if item.Capabilities, err = dataCapabilities(text); err != nil {
		return item, err
	}
	if item.Dynamic, err = iamString("iam.dynamic", attrs); err != nil {
		return item, err
	}
	for _, side := range []struct {
		name string
		msg  *Message
	}{{"request", m.Request}, {"response", m.Response}} {
		if side.msg == nil || side.msg.Decl == nil {
			continue
		}
		root := IAMField{Direction: side.name, Numbers: []int64{}}
		if side.msg.Decl.GetFullName() == core.ObjectTypeFullName {
			root.Type = core.ObjectTypeFullName
			root.Path, root.JSONPath = "$", "$"
			item.Fields = append(item.Fields, root)
		} else if err := item.appendFields(side.msg.Decl, root, map[string]bool{}); err != nil {
			return item, err
		}
	}
	return item, nil
}

func joinPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "." + name
}

// Walk each use of a type independently. At a recursive edge report the
// reference itself, never infer authorization for any of its descendants.
func (item *IAMMethodFields) appendFields(decl *lang.StructDecl, parent IAMField, stack map[string]bool) error {
	owner := decl.GetFullName()
	stack[owner] = true
	defer delete(stack, owner)
	return decl.EachField(func(f *lang.ValueDecl) error {
		if len(item.Fields) >= 65536 || len(parent.Numbers) >= 64 {
			return fmt.Errorf("IAM field expansion limit exceeded")
		}
		number, err := f.GetIntegerAttribute(core.NumberAttributeName)
		if err != nil || number <= 0 || f.Type == nil {
			return fmt.Errorf("field %s.%s has no wire number or type", owner, f.Name)
		}
		alias, _ := f.GetStringAttribute(core.AliasAttributeName)
		if alias == "" {
			alias = f.Name
		}
		key, err := iamString("iam.field", f.Attributes, f.Type.Attributes)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", owner, f.Name, err)
		}
		node := IAMField{
			Direction: parent.Direction, Path: joinPath(parent.Path, f.Name), JSONPath: joinPath(parent.JSONPath, strcase.ToLowerCamel(alias)),
			Numbers: append(slices.Clone(parent.Numbers), number), Type: f.Type.GetGenericFullName(),
			Many: parent.Many, Sensitive: parent.Sensitive || f.HasAttribute(http.SensitiveAttributeFullName),
			Key: key, Registered: key != "",
		}
		t := f.Type
		for t.GetFullName() == core.ArrayTypeFullName || t.GetFullName() == core.MapTypeFullName {
			node.Many = true
			args := t.GetGenericArguments()
			if len(args) == 0 {
				return fmt.Errorf("%s: missing element type", node.Path)
			}
			t = args[len(args)-1]
		}
		nested := t.GetTypeDeclaration().GetStructDecl()
		if t.GetFullName() == core.ObjectTypeFullName {
			// A dynamic object has no static column description. Its mapping is
			// checked by the application's versioned resolver, never via a wildcard.
			if key != "" {
				return fmt.Errorf("dynamic Object %s cannot have a static field key", node.Path)
			}
		} else if nested != nil && !strings.HasPrefix(t.GetFullName(), "mojo.core.") {
			node.Recursive = stack[nested.GetFullName()]
			if key != "" {
				return fmt.Errorf("field key must identify a leaf: %s", node.Path)
			}
			item.Fields = append(item.Fields, node)
			if !node.Recursive {
				return item.appendFields(nested, node, stack)
			}
			return nil
		}
		item.Fields = append(item.Fields, node)
		return nil
	})
}

// Validate also runs when reviewing a saved snapshot. Reject stale method
// references, conflicting aliases and ambiguous keys before publication.
func (t *IAMFieldManifest) Validate(m *IAMManifest) error {
	if t.Version != 1 || m == nil || m.Service != t.Service || len(t.Methods) != len(m.Methods) {
		return fmt.Errorf("mismatched IAM field catalog for %s", t.Service)
	}
	requirements := map[string]string{}
	for _, method := range m.Methods {
		requirements[method.RPC] = method.Requirement
	}
	for _, entry := range t.Methods {
		if entry.Requirement == "" || requirements[entry.RPC] != entry.Requirement {
			return fmt.Errorf("invalid IAM method reference %s", entry.RPC)
		}
		delete(requirements, entry.RPC)
		caps, err := dataCapabilities(strings.Join(entry.Capabilities, ","))
		if err != nil || !slices.Equal(caps, entry.Capabilities) {
			return fmt.Errorf("invalid capabilities on %s", entry.RPC)
		}
		seen := map[string]bool{}
		dynamic := false
		for _, f := range entry.Fields {
			if err := f.validate(); err != nil {
				return fmt.Errorf("%s: %w", entry.RPC, err)
			}
			if f.isObject() {
				dynamic = true
			}
			for _, key := range []string{"path:" + f.Path, "alias:" + strings.ToLower(f.JSONPath), "numbers:" + fmt.Sprint(f.Numbers), "key:" + f.Key} {
				if key == "key:" {
					continue
				}
				id := f.Direction + "/" + key
				if seen[id] {
					return fmt.Errorf("conflicting IAM field in %s %s", entry.RPC, id)
				}
				seen[id] = true
			}
		}
		if entry.Dynamic != "" && (!dynamicVersion.MatchString(entry.Dynamic) || !dynamic || !slices.Contains(caps, "fields")) {
			return fmt.Errorf("invalid dynamic Object mapping on %s", entry.RPC)
		}
		if dynamic && len(caps) > 0 && entry.Dynamic == "" {
			return fmt.Errorf("missing or invalid dynamic Object mapping on %s", entry.RPC)
		}
	}
	return nil
}

func (f IAMField) isObject() bool {
	return f.Type == core.ObjectTypeFullName || strings.Contains(f.Type, "<"+core.ObjectTypeFullName+">") ||
		strings.Contains(f.Type, ","+core.ObjectTypeFullName+">")
}

func (f IAMField) validate() error {
	if f.Direction != "request" && f.Direction != "response" || f.Path == "" || f.JSONPath == "" || f.Type == "" {
		return fmt.Errorf("incomplete field %s", f.Path)
	}
	if f.Registered != (f.Key != "") || f.Registered && (!fieldKey.MatchString(f.Key) || f.Recursive || f.isObject()) {
		return fmt.Errorf("invalid field registration %s", f.Path)
	}
	if f.Path == "$" && f.JSONPath == "$" && len(f.Numbers) == 0 && f.Type == core.ObjectTypeFullName {
		return nil
	}
	depth := len(f.Numbers)
	if depth != 1+strings.Count(f.Path, ".") || depth != 1+strings.Count(f.JSONPath, ".") {
		return fmt.Errorf("incompatible field paths %s and %s", f.Path, f.JSONPath)
	}
	for _, number := range f.Numbers {
		if number < 1 || number > 536870911 || number >= 19000 && number <= 19999 {
			return fmt.Errorf("invalid wire number on %s", f.Path)
		}
	}
	return nil
}
