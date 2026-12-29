package httptransport_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/compiler/context"
	_ "github.com/mojo-lang/mojo/go/pkg/compiler/mojo/compiler"
	_ "github.com/mojo-lang/mojo/go/pkg/compiler/mojo/mpm"
	_ "github.com/mojo-lang/mojo/go/pkg/compiler/mojo/parser"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/compiler"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit/generator/httptransport"
	api "github.com/mojo-lang/mojo/go/pkg/compiler/openapi/generator"
	"github.com/mojo-lang/mojo/go/pkg/compiler/plugin"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/openapi"
	"github.com/stretchr/testify/require"
)

func TestHTTPBodyContract(t *testing.T) {
	for _, tc := range []struct{ name, method, wantErr string }{
		{"two bodies", `@http.post('/a')
 run(a: String @1 @http.body,b: String @2 @http.body)`, "conflicting HTTP body"},
		{"nested path", `@http.post('/a/{input.secret}')
 run(input: Input @1 @http.body)`, "conflicting HTTP body"},
		{"query and body", `@http.post('/a')
 run(input: Input @1 @http.body @http.query('q'))`, "conflicting HTTP body"},
		{"unsafe alias", `@http.post('/a')
 @http.get('/b')
 run(input: Input @1 @http.body)`, "conflicting HTTP body"},
		{"scalar in URL", `@http.get('/a/{password}')
 run(password: String @1 @http.sensitive)`, "sensitive parameter"},
		{"nested in URL", `@http.get('/a')
 run(inputs: [Input] @1)`, "sensitive parameter"},
		{"inherited in URL", `@http.get('/a')
 run(input: Child @1)`, "sensitive parameter"},
		{"alias in URL", `@http.get('/a')
 run(inputs: Inputs @1)`, "sensitive parameter"},
		{"implicit aliases", `@http.post('/items')
 @http.get('/items/{item.id}')
 run(item: Item @1)
 @http.post('/upload')
 upload(data: Bytes @1 @http.body @http.style('raw'))`, ""},
		{"write mask", `@http.put('/a')
 @http.patch('/b')
 run(input: Item @1 @http.body, update_mask: FieldMask @2)`, ""},
		{"aliases", `@http.post('/a')
 @http.post('/b/{domain}')
 run(domain: String @1,input: Input @2 @http.body)`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Join(root, "mojo/sample/v1"), 0755))
			require.NoError(t, os.WriteFile(filepath.Join(root, "package.mojo"), []byte(`package sample { repository: 'example.com/sample' }`), 0644))
			source := `type Input { secret: String @1 @http.sensitive }
type Child: Input { id: Int32 @2 }
type Inputs = [Input]
type Item { id: Int32 @1 }
interface Test {
` + tc.method + "\n}"
			require.NoError(t, os.WriteFile(filepath.Join(root, "mojo/sample/v1/test.mojo"), []byte(source), 0644))
			pkg, err := plugin.NewPlugins("mpm", "syntax", "semantic", "compiler").ParsePath(context.Empty(), root)
			require.NoError(t, err)
			imports := make(core.Options)
			for _, p := range pkg.GetAllPackages() {
				imports[p.FullName] = p.GetGoPackageImport()
			}
			for _, p := range pkg.GetAllDependentPackages() {
				imports[p.FullName] = p.GetGoPackageImport()
			}
			compiled, err := compiler.CompilePackage(compiler.WithGoPackageImports(context.Empty(), imports), pkg)
			doc := api.NewCompiler()
			docErr := doc.CompilePackages(pkg.GetAllPackages())
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.ErrorContains(t, docErr, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.NoError(t, docErr)
			require.Len(t, compiled, 1)
			bindings := compiled[0].Interface.Methods[0].Bindings
			require.Len(t, bindings, 2)
			if tc.name == "write mask" {
				g, err := httptransport.NewServerHttpTransport(compiled[0])
				require.NoError(t, err)
				reader, err := g.Render("", compiled[0])
				require.NoError(t, err)
				src, err := io.ReadAll(reader)
				require.NoError(t, err)
				require.Contains(t, string(src), `key != "update_mask"`)
				require.Contains(t, string(src), `len(masks) != 1`)
				require.Contains(t, string(src), `UnmarshalQueryParam(queryParams, req.UpdateMask, "update_mask")`)
				return
			}
			if tc.name == "implicit aliases" {
				require.NotNil(t, bindings[0].Body)
				require.Nil(t, bindings[1].Body)
				require.Len(t, doc.APIs, 1)
				for _, d := range doc.APIs {
					post := d.Paths.Vals["/items"].GetPost()
					require.NotNil(t, post.GetRequestBody())
					require.Empty(t, post.GetParameters())
					get := d.Paths.Vals["/items/{item_id}"].GetGet()
					require.Nil(t, get.GetRequestBody())
					require.Len(t, get.GetParameters(), 2)
					id := get.Parameters[1].GetParameter()
					require.Equal(t, "item_id", id.Name)
					require.Equal(t, openapi.Parameter_LOCATION_PATH, id.In)
					require.True(t, id.Required)
					raw := d.Paths.Vals["/upload"].GetPost().GetRequestBody().GetRequestBody()
					require.Contains(t, raw.GetContent(), core.ApplicationOctetStream)
				}
				return
			}
			for _, b := range bindings {
				require.Equal(t, "input", b.Body.Name)
				require.Equal(t, "body", b.Body.Location)
				require.Equal(t, true, b.Extensions["Sensitive"])
				require.Len(t, b.Parameters, 2)
			}
			require.Len(t, doc.APIs, 1)
			for _, d := range doc.APIs {
				for path, location := range map[string]openapi.Parameter_Location{"/a": openapi.Parameter_LOCATION_QUERY, "/b/{domain}": openapi.Parameter_LOCATION_PATH} {
					op := d.Paths.Vals[path].GetPost()
					require.NotNil(t, op.GetRequestBody())
					require.Len(t, op.GetParameters(), 1)
					require.Equal(t, location, op.Parameters[0].GetParameter().GetIn())
				}
			}
			g, err := httptransport.NewServerHttpTransport(compiled[0])
			require.NoError(t, err)
			reader, err := g.Render("", compiled[0])
			require.NoError(t, err)
			src, err := io.ReadAll(reader)
			require.NoError(t, err)
			require.NotContains(t, string(src), "UnmarshalQueryParam(queryParams, req.Input")
			require.NotContains(t, string(src), "err.Error()")
			require.NotContains(t, string(src), "request body '%s'")
		})
	}
}
