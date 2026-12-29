package data

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
)

var credentials = map[string]string{"public": "none", "flow": "activation", "self": "session", "admin": "session", "delegated": "session", "resource": "session", "resolver": "session"}
var routeParameter = regexp.MustCompile(`\{[^{}]+\}`)

type IAMManifest struct {
	Version int         `json:"version"`
	Service string      `json:"service"`
	Methods []IAMMethod `json:"methods"`
}
type IAMMethod struct {
	RPC         string   `json:"rpc"`
	HTTP        []string `json:"http"`
	Access      string   `json:"access"`
	Credential  string   `json:"credential"`
	Requirement string   `json:"requirement"`
	RenamedFrom string   `json:"renamedFrom,omitempty"`
}

func (i *Interface) ManagedIAM() bool {
	return i != nil && i.Decl != nil && lang.HasAttribute(i.Decl.Attributes, "iam.protected")
}

func (m IAMMethod) validCredential() bool {
	return (m.Access == "delegated" && m.Credential == "task") || (m.Access == "self" && m.Credential == "pat") || (m.Access == "flow" && m.Credential == "challenge") || credentials[m.Access] != "" && credentials[m.Access] == m.Credential
}

// CompileIAM evaluates each alias and reports unclassified RPCs explicitly.
// Unmanaged services retain their existing generation behaviour.
func (s *Service) CompileIAM() (*IAMManifest, error) {
	if !s.Interface.ManagedIAM() {
		return nil, nil
	}
	out := &IAMManifest{Version: 1, Service: s.PackageFullName + "." + s.Interface.Name}
	seen := map[string]string{}
	names := map[string]bool{}
	for _, m := range s.Interface.Methods {
		rpc := "/" + out.Service + "/" + m.Name
		if names[rpc] {
			return nil, fmt.Errorf("duplicate RPC %s", rpc)
		}
		names[rpc] = true
		attrs := m.Decl.Attributes
		get := func(key string) string {
			v, _ := lang.GetStringAttribute(attrs, "iam."+key)
			return strings.TrimSpace(v)
		}
		item := IAMMethod{RPC: rpc, HTTP: []string{}, Access: get("access"), Credential: get("credential"), Requirement: get("requirement"), RenamedFrom: get("renamed_from")}
		for _, k := range []string{"access", "credential", "requirement", "renamed_from"} {
			n := 0
			for _, a := range attrs {
				if a.IsSameName("iam." + k) {
					n++
				}
			}
			if n > 1 {
				return nil, fmt.Errorf("%s: duplicate iam.%s", rpc, k)
			}
		}

		if item.Access == "" && item.Credential == "" && item.Requirement == "" {
			item.Access = "unmapped"
		} else if !item.validCredential() || item.Requirement == "" {
			return nil, fmt.Errorf("%s: invalid IAM declaration", rpc)
		}
		if item.RenamedFrom != "" {
			if names[item.RenamedFrom] || !strings.HasPrefix(item.RenamedFrom, "/"+out.Service+"/") {
				return nil, fmt.Errorf("invalid or ambiguous IAM rename %s", item.RenamedFrom)
			}
			names[item.RenamedFrom] = true
		}
		for _, b := range m.Bindings {
			alias := strings.ToUpper(b.Verb) + " " + b.GetRoutePath()
			key := strings.ToUpper(b.Verb) + " " + routeParameter.ReplaceAllString(b.Path, "{}")
			if other, ok := seen[key]; ok {
				return nil, fmt.Errorf("conflicting HTTP binding %s for %s and %s", alias, rpc, other)
			}
			seen[key] = rpc
			item.HTTP = append(item.HTTP, alias)
		}
		sort.Strings(item.HTTP)
		out.Methods = append(out.Methods, item)
	}
	sort.Slice(out.Methods, func(i, j int) bool { return out.Methods[i].RPC < out.Methods[j].RPC })
	return out, nil
}

// IAMDiff classifies explicit renames separately from additions and removals.
// Empty declarations and duplicate ownership fail the release check.
type IAMDiff struct {
	ChangedFields []string `json:"changedFields,omitempty"`
	Added         []string `json:"added"`
	Removed       []string `json:"removed"`
	Renamed       []string `json:"renamed"`
	Changed       []string `json:"changed"`
	Conflicts     []string `json:"conflicts"`
	Unmapped      []string `json:"unmapped"`
}

func CompareIAM(previous, current []*IAMManifest) IAMDiff {
	var result IAMDiff
	old, now := map[string]IAMMethod{}, map[string]IAMMethod{}
	routes := map[string]string{}
	for _, manifest := range previous {
		for _, m := range manifest.Methods {
			old[m.RPC] = m
		}
	}
	for _, manifest := range current {
		for _, m := range manifest.Methods {
			if _, ok := now[m.RPC]; ok {
				result.Conflicts = append(result.Conflicts, m.RPC)
			}
			now[m.RPC] = m
			if m.Access == "unmapped" || !m.validCredential() || m.Requirement == "" {
				result.Unmapped = append(result.Unmapped, m.RPC)
			}
			for _, alias := range m.HTTP {
				key := routeParameter.ReplaceAllString(alias, "{}")
				if _, ok := routes[key]; ok {
					result.Conflicts = append(result.Conflicts, key)
				}
				routes[key] = m.RPC
			}
		}
	}
	claimed := map[string]bool{}
	for rpc, m := range now {
		source := rpc
		if _, ok := old[rpc]; !ok && m.RenamedFrom != "" {
			if _, exists := old[m.RenamedFrom]; exists {
				source = m.RenamedFrom
				if _, present := now[source]; present || claimed[source] {
					result.Conflicts = append(result.Conflicts, source)
				}
				result.Renamed = append(result.Renamed, source+" -> "+rpc)
			}
		}
		claimed[source] = true
		if prior, ok := old[source]; !ok {
			result.Added = append(result.Added, rpc)
		} else if !slices.Equal(prior.HTTP, m.HTTP) || prior.Access != m.Access || prior.Credential != m.Credential || prior.Requirement != m.Requirement {
			result.Changed = append(result.Changed, rpc)
		}
	}
	for rpc := range old {
		if !claimed[rpc] {
			result.Removed = append(result.Removed, rpc)
		}
	}
	for _, list := range [][]string{result.Added, result.Removed, result.Renamed, result.Changed, result.Conflicts, result.Unmapped} {
		sort.Strings(list)
	}
	return result
}

// IAMRetrySafe is deliberately conservative. Every binding must be read-only.
// A method without a binding might consume a one-time proof over gRPC.
func (m *Method) IAMRetrySafe() bool {
	if len(m.Bindings) == 0 {
		return false
	}
	for _, b := range m.Bindings {
		if b == nil || !(strings.EqualFold(b.Verb, "GET") || strings.EqualFold(b.Verb, "HEAD")) {
			return false
		}
	}
	return true
}
