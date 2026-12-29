package compiler

import (
	"fmt"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/http"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
)

// ResolveHTTPBody is shared by documentation and both transports. Each alias
// is evaluated independently, without attaching inferred attributes to the AST.
func ResolveHTTPBody(method *lang.FunctionDecl, verb string, path map[string]bool) (*lang.ValueDecl, bool, error) {
	var body *lang.ValueDecl
	sensitive := false
	params := method.Signature.GetParameters()
	for _, p := range params {
		inPath := path[p.Name]
		for key := range path {
			if strings.HasPrefix(key, p.Name+".") {
				inPath = true
			}
		}
		query := p.HasAttribute(http.QueryAttributeFullName) || p.HasAttribute(core.ExplodedAttributeFullName) || p.HasAttribute("unwrap")
		if inPath && p.HasAttribute(http.QueryAttributeFullName) {
			return nil, false, fmt.Errorf("%s %s: conflicting HTTP path and query for %s", verb, method.Name, p.Name)
		}
		explicit := p.HasAttribute(http.BodyAttributeFullName)
		implicit := len(params) == 1 && !inPath && !query && http.CanCarryBody(verb) && !p.Type.IsScalar()
		secret := p.HasAttribute(http.SensitiveAttributeFullName) || containsSensitive(p.Type, map[*lang.NominalType]bool{})
		if explicit || implicit {
			if body != nil || inPath || query || !http.CanCarryBody(verb) {
				return nil, false, fmt.Errorf("%s %s: conflicting HTTP body for %s", verb, method.Name, p.Name)
			}
			body, sensitive = p, secret
		} else if secret {
			return nil, false, fmt.Errorf("%s %s: sensitive parameter %s requires an HTTP body", verb, method.Name, p.Name)
		}
	}
	return body, sensitive, nil
}

func containsSensitive(t *lang.NominalType, seen map[*lang.NominalType]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	if t.HasAttribute(http.SensitiveAttributeFullName) {
		return true
	}
	for _, arg := range t.GenericArguments {
		if containsSensitive(arg, seen) {
			return true
		}
	}
	d := t.GetTypeDeclaration().GetStructDecl()
	if d == nil {
		return containsSensitive(t.GetTypeDeclaration().GetTypeAliasDecl().GetType(), seen)
	}
	for _, base := range d.GetType().GetInherits() {
		if containsSensitive(base, seen) {
			return true
		}
	}
	for _, field := range d.GetType().GetFields() {
		if field.HasAttribute(http.SensitiveAttributeFullName) || containsSensitive(field.Type, seen) {
			return true
		}
	}
	return false
}
