package data

import (
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
)

func TestIAMManifest(t *testing.T) {
	intf := &Interface{Decl: &lang.InterfaceDecl{}, Name: "Example"}
	s := &Service{PackageFullName: "test.v1", Interface: intf}
	if v, err := s.CompileIAM(); err != nil || v != nil {
		t.Fatal("unmanaged service changed")
	}
	intf.Decl.Attributes = []*lang.Attribute{lang.NewBoolAttribute("iam", "protected")}
	method := &Method{Name: "read", Decl: &lang.FunctionDecl{Attributes: []*lang.Attribute{
		lang.NewStringAttribute("iam", "access", "self"), lang.NewStringAttribute("iam", "credential", "session"), lang.NewStringAttribute("iam", "requirement", "profile.read"),
	}}, Bindings: []*HTTPBinding{{Verb: "post", Path: "/me"}, {Verb: "get", Path: "/people/{id}"}}}
	intf.Methods = []*Method{method, {Name: "check", Decl: &lang.FunctionDecl{}}}
	v, err := s.CompileIAM()
	if err != nil {
		t.Fatal(err)
	}
	if v.Methods[0].Access != "unmapped" || v.Methods[1].HTTP[0] != "GET /people/{id}" || v.Methods[1].RPC != "/test.v1.Example/read" {
		t.Fatal(v)
	}
	method.Bindings = append(method.Bindings, &HTTPBinding{Verb: "GET", Path: "/people/{name}"})
	if _, err = s.CompileIAM(); err == nil {
		t.Fatal("duplicate route")
	}
	method.Bindings = nil
	method.Decl.Attributes = append(method.Decl.Attributes, lang.NewStringAttribute("iam", "credential", "none"))
	if _, err = s.CompileIAM(); err == nil {
		t.Fatal("duplicate attribute")
	}
	method.Decl.Attributes = method.Decl.Attributes[:2]
	if _, err = s.CompileIAM(); err == nil {
		t.Fatal("incomplete declaration")
	}
}
func TestIAMDiff(t *testing.T) {
	old := &IAMManifest{Methods: []IAMMethod{{RPC: "before"}, {RPC: "removed"}}}
	next := &IAMManifest{Methods: []IAMMethod{{RPC: "after", RenamedFrom: "before", Access: "self", Credential: "session", Requirement: "profile.read", HTTP: []string{"GET /me"}}, {RPC: "new", HTTP: []string{"GET /me"}}}}
	d := CompareIAM([]*IAMManifest{old}, []*IAMManifest{next})
	if len(d.Renamed) != 1 || len(d.Added) != 1 || len(d.Removed) != 1 || len(d.Conflicts) != 1 || len(d.Unmapped) != 1 || len(d.Changed) != 1 {
		t.Fatal(d)
	}
}
