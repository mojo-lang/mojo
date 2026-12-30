package data

import (
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
	"github.com/stretchr/testify/require"
)

func iamField(name string, t *lang.NominalType, n int64, attrs ...*lang.Attribute) *lang.ValueDecl {
	t.SetIntegerAttribute(core.NumberAttributeName, n)
	return &lang.ValueDecl{Name: name, Type: t, Attributes: attrs}
}
func fieldService(result *lang.StructDecl, attrs ...*lang.Attribute) (*Service, *IAMManifest) {
	m := &Method{Name: "lookup", Decl: &lang.FunctionDecl{Attributes: attrs}, Response: &Message{Decl: result}}
	s := &Service{Interface: &Interface{Name: "Catalog", Methods: []*Method{m}}}
	manifest := &IAMManifest{Version: 1, Service: "test.Catalog", Methods: []IAMMethod{{RPC: "/test.Catalog/lookup", Requirement: "test:catalog/read"}}}
	return s, manifest
}
func TestIAMNestedFieldsAndCycles(t *testing.T) {
	item := &lang.StructDecl{Name: "Item", PackageName: "test", Type: &lang.StructType{}}
	ref := func() *lang.NominalType {
		return &lang.NominalType{Name: "Item", PackageName: "test", TypeDeclaration: lang.NewStructTypeDeclaration(item)}
	}
	title := iamField("title", &lang.NominalType{PackageName: "mojo.core", Name: "String"}, 7, lang.NewStringAttribute("iam", "field", "resource.title"), lang.NewStringAttribute("mojo.core", "alias", "display_title"))
	item.Type.Fields = []*lang.ValueDecl{title, iamField("children", lang.NewArrayNominalType(ref()), 9)}
	outer := &lang.StructDecl{Name: "Response", Type: &lang.StructType{Fields: []*lang.ValueDecl{
		iamField("current_items", lang.NewArrayNominalType(ref()), 3, lang.NewBoolAttribute("http", "sensitive")),
	}}}
	s, m := fieldService(outer)
	catalog, err := s.CompileIAMFields(m)
	require.NoError(t, err)
	fields := catalog.Methods[0].Fields
	require.Len(t, fields, 3)
	require.False(t, fields[0].Registered)
	require.Equal(t, IAMField{Direction: "response", Path: "current_items.title", JSONPath: "currentItems.displayTitle", Numbers: []int64{3, 7}, Type: "mojo.core.String", Many: true, Sensitive: true, Registered: true, Key: "resource.title"}, fields[1])
	require.True(t, fields[2].Recursive)
	require.False(t, fields[2].Registered)
	refs := &IAMReferences{Version: 1, Service: m.Service, References: []IAMReference{{RPC: m.Methods[0].RPC, Direction: "response", Key: "resource.title", Type: "mojo.core.String", Many: true}}}
	require.NoError(t, catalog.CheckReferences(refs))
	refs.References[0].Many = false
	require.Error(t, catalog.CheckReferences(refs))
	refs.References[0].Many = true
	refs.References[0].Key = "resource.removed"
	require.Error(t, catalog.CheckReferences(refs))
	for _, bad := range []*lang.ValueDecl{
		iamField("display_title", &lang.NominalType{Name: "String"}, 11),
		iamField("different", &lang.NominalType{Name: "Bool"}, 7),
		iamField("extra", &lang.NominalType{Name: "String"}, 11, lang.NewStringAttribute("iam", "field", "resource.title")),
		iamField("broken", &lang.NominalType{Name: "String"}, 11, lang.NewStringAttribute("iam", "field", "*")),
	} {
		item.Type.Fields = append(item.Type.Fields[:2], bad)
		_, err = s.CompileIAMFields(m)
		require.Error(t, err)
	}
	item.Type.Fields = item.Type.Fields[:2]
	title.Type.Name = "Bool"
	modified, err := s.CompileIAMFields(m)
	require.NoError(t, err)
	_, conflicts := CompareIAMFields(catalog, modified)
	require.Len(t, conflicts, 1)
	title.Type.Name = "String"
	title.Attributes = nil
	modified, err = s.CompileIAMFields(m)
	require.NoError(t, err)
	changed, conflicts := CompareIAMFields(catalog, modified)
	require.Len(t, changed, 1)
	require.Len(t, conflicts, 1)
}

func TestIAMDynamicRequirements(t *testing.T) {
	object := &lang.StructDecl{Name: "Object", PackageName: "mojo.core"}
	cap := func(x string) *lang.Attribute { return lang.NewStringAttribute("iam", "capabilities", x) }
	version := func(v string) *lang.Attribute { return lang.NewStringAttribute("iam", "dynamic", v) }
	s, m := fieldService(object, cap("rows,fields,sort,mask,filter"), version("unitable.columns.v1"))
	c, err := s.CompileIAMFields(m)
	require.NoError(t, err)
	require.Equal(t, []string{"fields", "filter", "mask", "rows", "sort"}, c.Methods[0].Capabilities)
	require.Equal(t, "$", c.Methods[0].Fields[0].Path)
	require.False(t, c.Methods[0].Fields[0].Registered)
	for _, bad := range [][]*lang.Attribute{
		{cap("rows")}, {cap("unexpected")}, {cap("fields,fields"), version("table.v1")}, {cap("fields"), version("table")},
		{cap("fields"), version("table.v0")}, {cap("fields"), version("table.v1"), version("other.v1")},
	} {
		s.Interface.Methods[0].Decl.Attributes = bad
		_, err = s.CompileIAMFields(m)
		require.Error(t, err)
	}
	m.Methods[0].Requirement = "unrelated/list"
	require.Error(t, c.Validate(m))
}

func TestIAMDynamicMapAndUnknownMethod(t *testing.T) {
	object := &lang.NominalType{Name: "Object", PackageName: "mojo.core"}
	key := &lang.NominalType{Name: "String", PackageName: "mojo.core"}
	columns := iamField("columns", lang.NewMapNominalType(key, object), 5)
	response := &lang.StructDecl{Name: "Lookup", Type: &lang.StructType{Fields: []*lang.ValueDecl{columns}}}
	s, m := fieldService(response, lang.NewStringAttribute("iam", "capabilities", "fields"))
	_, err := s.CompileIAMFields(m)
	require.ErrorContains(t, err, "dynamic Object mapping")
	method := s.Interface.Methods[0].Decl
	method.Attributes = append(method.Attributes, lang.NewStringAttribute("iam", "dynamic", "table.columns.v1"))
	c, err := s.CompileIAMFields(m)
	require.NoError(t, err)
	require.True(t, c.Methods[0].Fields[0].Many)
	require.False(t, c.Methods[0].Fields[0].Registered)
	columns.Attributes = []*lang.Attribute{lang.NewStringAttribute("iam", "field", "resource.columns")}
	_, err = s.CompileIAMFields(m)
	require.ErrorContains(t, err, "static field key")
	m.Methods[0].Access = "unmapped"
	_, err = s.CompileIAMFields(m)
	require.ErrorContains(t, err, "unclassified method")
}

func TestIAMCredentialAndRetryScope(t *testing.T) {
	require.True(t, (IAMMethod{Access: "self", Credential: "pat"}).validCredential())
	for _, access := range []string{"admin", "resolver", "resource", "flow", "delegated", "public"} {
		require.False(t, (IAMMethod{Access: access, Credential: "pat"}).validCredential())
	}
	m := &Method{}
	require.False(t, m.IAMRetrySafe())
	m.Bindings = []*HTTPBinding{{Verb: "get"}, {Verb: "HEAD"}}
	require.True(t, m.IAMRetrySafe())
	m.Bindings = append(m.Bindings, &HTTPBinding{Verb: "post"})
	require.False(t, m.IAMRetrySafe())
}

func TestTaskCredentialsRequireDelegatedMethod(t *testing.T) {
	for access := range credentials {
		require.Equal(t, access == "delegated", (IAMMethod{Access: access, Credential: "task"}).validCredential())
	}
}

func TestScopedExecutionCapabilities(t *testing.T) {
	capabilities, err := dataCapabilities("update,delete,create,relation,query,aggregate,export,preview,download")
	require.NoError(t, err)
	require.Equal(t, []string{"aggregate", "create", "delete", "download", "export", "preview", "query", "relation", "update"}, capabilities)
	for _, bad := range []string{"create,create", "delete,delete", "unsafe_sql", "all", "raw", "download,download"} {
		_, err := dataCapabilities(bad)
		require.Error(t, err)
	}
}
