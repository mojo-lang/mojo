package generator

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit/generator/templates"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
	"github.com/stretchr/testify/require"
)

func TestCompiledIAMMethods(t *testing.T) {
	svc := sourceService()
	manifest := &data.IAMManifest{Version: 1, Service: "test.Catalog", Methods: []data.IAMMethod{
		{RPC: "/test.Catalog/get_item", HTTP: []string{"GET /items/{item}", "GET /v1/items/{item}"}, Access: "resource", Credential: "session", Requirement: "catalog:items/read"},
		{RPC: "/test.Catalog/list_items", Access: "flow", Credential: "challenge", Requirement: "auth.list_items"},
	}}
	fields := &data.IAMFieldManifest{Methods: []data.IAMMethodFields{{RPC: manifest.Methods[0].RPC, Dynamic: "items.columns.v1", Capabilities: []string{"fields", "rows"}}}}
	file, err := iamDescriptor(svc, manifest, fields)
	require.NoError(t, err)
	require.Equal(t, "pkg/catalog-service/svc/iam.go", file.Name)
	body, err := io.ReadAll(file.Reader)
	require.NoError(t, err)
	for _, s := range []string{`return "items.columns.v1", []string{"fields", "rows"}, true`, "return \"\", nil, false", `Name: "get_item"`, `Credential: "challenge"`, `"GET /v1/items/{item}"`, `"catalog:items/read"`, `credential.Bind("test.Catalog"`, "WrapAllLabeledExcept(engine.Wrap)"} {
		require.Contains(t, string(body), s)
	}
	manifest.Methods = append(manifest.Methods, data.IAMMethod{RPC: "/test.Catalog/create_item", Access: "unmapped"})
	_, err = iamDescriptor(svc, manifest, nil)
	require.ErrorContains(t, err, "/test.Catalog/create_item")
}

func TestIAMClientRetryGuard(t *testing.T) {
	svc := sourceService()
	svc.Extensions = map[string]interface{}{"ClientPackage": "catalog_client"}
	svc.Interface.Methods[0].Bindings = []*data.HTTPBinding{{Verb: "GET"}}
	svc.Interface.Methods[1].Bindings = []*data.HTTPBinding{{Verb: "GET"}, {Verb: "POST"}}
	svc.Interface.Methods[2].Bindings = []*data.HTTPBinding{{Verb: "POST"}}
	paths := []string{"pkg/NAME-client/sd_client.go.tmpl", "pkg/NAME-client/grpc_client.go.tmpl", "pkg/NAME-client/options.go.tmpl"}
	render := func() string {
		files, err := (&Options{}).generateTemplatedFiles(svc, paths, templates.Client)
		require.NoError(t, err)
		var body bytes.Buffer
		for _, f := range files {
			_, err = io.Copy(&body, f.Reader)
			require.NoError(t, err)
		}
		return body.String()
	}
	legacy := render()
	require.NotContains(t, legacy, "singleAttempt")
	require.NotContains(t, legacy, "WithDisableRetry")
	require.NotContains(t, legacy, "CheckRedirect")
	svc.Interface.Decl = &lang.InterfaceDecl{Attributes: []*lang.Attribute{lang.NewBoolAttribute("iam", "protected")}}
	guarded := render()
	require.Equal(t, 2, strings.Count(guarded, "return singleAttempt(ctx,"))
	require.Equal(t, 1, strings.Count(guarded, "return call(ctx,"))
	require.Equal(t, 2, strings.Count(guarded, "grpc.WithDisableRetry()"))
	require.Contains(t, guarded, "http.ErrUseLastResponse")
}

func TestIAMReleaseSnapshot(t *testing.T) {
	const name = "test.Catalog"
	old := `{"version":1,"service":"test.Catalog","methods":[{"rpc":"/test.Catalog/read","requirement":"system:catalog/read","fields":[{"direction":"response","path":"name","jsonPath":"name","numbers":[2],"type":"mojo.core.String","key":"resource.name","registered":true}]}]}`
	refs := `{"version":1,"service":"test.Catalog","references":[{"rpc":"/test.Catalog/read","direction":"response","key":"resource.name","type":"mojo.core.String"}]}`
	o := &Options{PreviousFiles: map[string]io.Reader{"iam/fields/" + name + ".json": strings.NewReader(old), "iam/references/" + name + ".json": strings.NewReader(refs)}}
	next := &data.IAMFieldManifest{Version: 1, Service: name, Methods: []data.IAMMethodFields{
		{RPC: "/test.Catalog/read", Requirement: "system:catalog/read", Fields: []data.IAMField{{Direction: "response", Path: "name", JSONPath: "name", Numbers: []int64{2}, Type: "mojo.core.String", Key: "resource.name", Registered: true}}},
	}}
	require.NoError(t, o.checkIAMFields(next))
	require.NoError(t, o.checkIAMFields(next))
	next.Methods[0].Fields[0].Type = "mojo.core.Int32"
	require.ErrorContains(t, o.checkIAMFields(next), "incompatible type")
	delete(o.PreviousFiles, "iam/fields/"+name+".json")
	require.ErrorContains(t, o.checkIAMFields(next), "field reference")
}
