package gokit_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	buildbase "github.com/mojo-lang/mojo/go/pkg/compiler/cmd/build/builder"
	clientbuild "github.com/mojo-lang/mojo/go/pkg/compiler/cmd/build/ncraft/gokit"
	"github.com/mojo-lang/mojo/go/pkg/compiler/cmd/commander"
	"github.com/mojo-lang/mojo/go/pkg/compiler/context"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/compiler"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/stretchr/testify/require"
)

func TestGeneratedHTTPAndGRPCClients(t *testing.T) {
	for _, name := range []string{"protoc", "protoc-gen-go", "protoc-gen-go-grpc"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("requires %s", name)
		}
	}
	root := t.TempDir()
	write := func(name, content string) {
		name = filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0755))
		require.NoError(t, os.WriteFile(name, []byte(content), 0644))
	}
	write("package.mojo", `package sample { repository:'example.com/acme/library'
 authors:[{organization:'example.com'}] }`)
	write("mojo/sample/v1/books.mojo", `type Book { name: String @1 }
 interface BookService {
 @http.get('/books/{isbn}')
 @http.get('/alternative/{isbn}')
 get_book(isbn: String @1, count: Int32 @2, labels: [String] @3) -> Book
 @http.post('/books')
 create_book(book: Book @1 @http.body) -> Book
 @http.get('/books')
 list_books() -> [Book]
 @http.post('/matrix')
 batch_matrix(rows: [[Int32]] @1) -> [[Int32]]
 @http.delete('/books/{isbn}')
 delete_book(isbn: String @1)
 @http.post('/raw')
 raw_body(body: String @1 @http.body @http.style('raw')) -> Book
 @http.post('/lookup/{book.name}')
 lookup(book: Book @1) -> Book
 rpc_only() -> Book
 @http.get('/fail')
 fail() -> Book
 }
 type Credentials { token: String @1 @http.sensitive }
 interface AuditServer {
 @http.get('/audit')
 audit() -> Book
 }
 interface HTTPService {
 @http.get('/latest')
 latest_book() -> Book
 }
 interface Health {
 @http.get('/ping')
 ping() -> String
 @http.post('/sign')
 sign(domain: String @1, input: Credentials @2 @http.body) -> Book
 @http.post('/bytes')
 upload(data: Bytes @1 @http.body @http.style('raw')) -> Book
 @http.post('/check')
 check(book: Book @1) -> Book
 @http.post('/lookup-health/{book.name}')
 lookup_health(book: Book @1) -> Book
 }`)

	// Exercise the actual build target. Dependency resolution runs below in the
	// generated module, with the current checkout replacing the Mojo runtime.
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n[ \"$1 $2\" = 'mod tidy' ] || exit 1\npwd > tidy-directory.txt\n"), 0755))
	originalPath := os.Getenv("PATH")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+originalPath)
	build := commander.Builder{Path: root, Targets: "api,client"}
	require.NoError(t, build.Execute())
	t.Setenv("PATH", originalPath)
	pkg := build.Package
	imports := make(core.Options)
	for _, p := range pkg.GetAllPackages() {
		imports[p.FullName] = p.GetGoPackageImport()
	}
	for _, p := range pkg.GetAllDependentPackages() {
		imports[p.FullName] = p.GetGoPackageImport()
	}
	compiled, err := compiler.CompilePackage(compiler.WithGoPackageImports(context.Empty(), imports), pkg)
	require.NoError(t, err)
	require.Len(t, compiled, 4)
	output := filepath.Join(root, "client-go")
	require.FileExists(t, filepath.Join(output, "tidy-directory.txt"))
	options := gokit.Options{Output: output, Repository: "example.com/acme/library/client-go", ApiRepository: "example.com/acme/library/go", MixedInAPI: true}
	for _, name := range []string{"book", "health", "audit", "http"} {
		for _, file := range []string{"endpoints.go", "grpc.go", "grpc_client.go", "http_client.go", "options.go", "sd_client.go", "sd_config.go"} {
			require.FileExists(t, filepath.Join(output, "pkg", name+"-client", file))
		}
		require.NoDirExists(t, filepath.Join(output, name+"-client"))
	}
	require.NoDirExists(t, filepath.Join(root, "service-go"))
	for _, file := range []string{"endpoints.go", "grpc.go", "http_client.go"} {
		code, err := os.ReadFile(filepath.Join(output, "pkg/book-client", file))
		require.NoError(t, err)
		require.Contains(t, string(code), "core.Null")
		require.Contains(t, string(code), `pb "example.com/acme/library/go/pkg/sample/v1"`)
		require.Contains(t, string(code), "pb.")
		require.NotContains(t, string(code), "*sample.")
	}
	// Client-only builds keep the same layout, including a custom module name
	// and a relocated output directory pointing back to the shared API module.
	t.Setenv("PATH", bin+string(os.PathListSeparator)+originalPath)
	require.NoError(t, (clientbuild.Builder{
		Builder: buildbase.Builder{Path: root, Package: pkg}, Type: "client",
	}).Build())
	require.NoError(t, (clientbuild.Builder{
		Builder: buildbase.Builder{Path: root, Package: pkg}, Type: "client",
		Output: filepath.Join(root, "generated"), Repository: "example.com/acme/sdk",
	}).Build())
	t.Setenv("PATH", originalPath)
	relocated, err := os.ReadFile(filepath.Join(root, "generated/client-go/go.mod"))
	require.NoError(t, err)
	require.Contains(t, string(relocated), "module example.com/acme/sdk")
	require.Contains(t, string(relocated), "example.com/acme/library/go => ../../go")
	require.NoDirExists(t, filepath.Join(root, "generated/sdk"))
	write("client-go/pkg/book-client/custom.go", "package book_client\nconst HandWritten=true\n")
	for _, service := range compiled {
		require.NoError(t, gokit.GenerateClient(service, options))
	}
	require.FileExists(t, filepath.Join(output, "pkg/book-client/custom.go"))
	// A later API/client build adds a managed service. Its private inventory
	// belongs next to the server and must never leak into public artifacts.
	write("mojo/sample/v1/vault.mojo", `type Proof {
  value: String @1 @http.sensitive
 }
 type Issued {
  label: String @1 @iam.field("resource.issued_label")
 }
 @iam.protected
 interface Vault {
  @http.post('/tokens')
  @iam.access("self")
  @iam.credential("session")
  @iam.requirement("vault.issue")
  issue(proof: Proof @1 @http.body) -> Issued
 }`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+originalPath)
	managed := commander.Builder{Path: root, Targets: "api,client"}
	require.NoError(t, managed.Execute())
	t.Setenv("PATH", originalPath)
	require.FileExists(t, filepath.Join(root, "service-go/iam/fields/sample.v1.Vault.json"))
	require.NoFileExists(t, filepath.Join(root, "service-go/go.mod"))
	for _, dir := range []string{"openapi", "document", "client-go/pkg"} {
		require.NoError(t, filepath.WalkDir(filepath.Join(root, dir), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			body, err := os.ReadFile(p)
			require.NoError(t, err)
			require.NotContains(t, string(body), "resource.issued_label", p)
			require.NotContains(t, string(body), "vault.issue", p)
			return nil
		}))
	}
	replay, err := os.ReadFile("testdata/client/managed_test.go.txt")
	require.NoError(t, err)
	write("client-go/pkg/vault-client/managed_test.go", string(replay))
	// Compile and exercise the generated module against the actual API output.
	_, source, _, _ := runtime.Caller(0)
	goRoot := filepath.Clean(filepath.Join(filepath.Dir(source), "../../../.."))
	write("go/go.mod", fmt.Sprintf("module example.com/acme/library/go\n\ngo 1.24.7\nrequire github.com/mojo-lang/mojo/go v0.0.0\nreplace github.com/mojo-lang/mojo/go => %s\n", filepath.ToSlash(goRoot)))
	module, err := os.ReadFile(filepath.Join(output, "go.mod"))
	require.NoError(t, err)
	require.Contains(t, string(module), "example.com/acme/library/go => ../go")
	replacements := "\nreplace github.com/mojo-lang/mojo/go => " + filepath.ToSlash(goRoot) + "\n"
	// Allow integration against an unpublished NCraft runtime checkout without
	// putting a machine-specific replacement in generated projects.
	if ncraftRoot := os.Getenv("NCRAFT_GO_ROOT"); ncraftRoot != "" {
		ncraftRoot, err = filepath.Abs(ncraftRoot)
		require.NoError(t, err)
		require.FileExists(t, filepath.Join(ncraftRoot, "go.mod"))
		replacements += fmt.Sprintf("replace github.com/ncraft-io/ncraft/go => %q\n", filepath.ToSlash(ncraftRoot))
	}
	write("client-go/go.mod", string(module)+replacements)
	sum, err := os.ReadFile(filepath.Join(goRoot, "go.sum"))
	require.NoError(t, err)
	write("client-go/go.sum", string(sum))
	tests, err := os.ReadFile("testdata/client/transports_test.go.txt")
	require.NoError(t, err)
	write("client-go/pkg/book-client/transports_test.go", string(tests))
	sdTests, err := os.ReadFile("testdata/client/sd_test.go.txt")
	require.NoError(t, err)
	write("client-go/pkg/book-client/sd_test.go", string(sdTests))
	cmd := exec.Command("go", "test", "-mod=mod", "./...")
	cmd.Dir = output
	cmd.Env = append(os.Environ(), "GOWORK=off")
	result, err := cmd.CombinedOutput()
	require.NoError(t, err, string(result))
	t.Log(string(result))
	// All transport sources must be independent from the service module.
	require.NoError(t, filepath.WalkDir(output, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		require.NotContains(t, string(content), "service-go/")
		return nil
	}))

	// Compile and run actual server transports as well. They need a runtime
	// with RequestToContext and BoundResponseWriter.
	serviceRoot := filepath.Join(root, "service-go")
	serviceOptions := gokit.Options{
		Output: serviceRoot, Repository: "example.com/acme/library/service-go",
		ApiRepository: options.ApiRepository, MixedInAPI: true,
	}
	for _, service := range compiled {
		require.NoError(t, gokit.GenerateService(service, serviceOptions))
	}
	read := func(name string) string {
		content, err := os.ReadFile(filepath.Join(serviceRoot, name))
		require.NoError(t, err)
		return string(content)
	}
	const handlerDir = "pkg/book-service/handlers/"
	require.Contains(t, read(handlerDir+"handlers.go"), "pb.UnimplementedBookServiceServer")
	require.Contains(t, read(handlerDir+"middlewares.go"), "/pkg/book-service/svc")
	require.Contains(t, read("cmd/book-server/main.go"), `"bookServer", "server"`)
	require.Contains(t, read("pkg/audit-service/handlers/handlers.go"), "pb.UnimplementedAuditServerServer")
	require.Contains(t, read("internal/audit-server/run.go"), "pb.RegisterAuditServerServer(")
	require.NoDirExists(t, filepath.Join(serviceRoot, "pkg/book-service-service"))
	require.NoDirExists(t, filepath.Join(serviceRoot, "internal/book-service-server"))

	for _, service := range compiled {
		if service.Interface.Name == "BookService" {
			testBookServiceUpgrade(t, service, serviceOptions)
		}
	}
	transportTests, err := os.ReadFile("testdata/client/book_server_test.go.txt")
	require.NoError(t, err)
	write("service-go/internal/book-server/book_server_test.go", string(transportTests))
	// Exercise the actual generated module. A hand-written fixture would hide
	// references to retired runtimes or stale dependency versions.
	serverModule := read("go.mod")
	require.Contains(t, serverModule, "example.com/acme/library/go => ../go")
	require.Contains(t, serverModule, "github.com/ncraft-io/ncraft/go v")
	require.NotContains(t, serverModule, "github.com/ncraft-io/ncraft-gokit")
	write("service-go/go.mod", serverModule+replacements)
	write("service-go/go.sum", string(sum))
	serverTests, err := os.ReadFile("testdata/client/server_test.go.txt")
	require.NoError(t, err)
	write("service-go/pkg/health-service/svc/server_test.go", string(serverTests))
	cmd = exec.Command("go", "test", "-mod=mod", "./...")
	cmd.Dir = serviceRoot
	cmd.Env = append(os.Environ(), "GOWORK=off")
	result, err = cmd.CombinedOutput()
	require.NoError(t, err, string(result))
	t.Log(string(result))
}

func testBookServiceUpgrade(t *testing.T, service *data.Service, options gokit.Options) {
	t.Helper()
	dir := filepath.Join(options.Output, "pkg/book-service/handlers")
	write := func(file, text string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(text), 0644))
	}
	read := func(file string) string {
		content, err := os.ReadFile(filepath.Join(dir, file))
		require.NoError(t, err)
		return string(content)
	}

	// Simulate an upgrade from the old scaffold with a customized middleware
	// and a handwritten RPC in a sibling file. The remaining RPCs are missing.
	write("handlers.go", `package handlers
import api "example.com/acme/library/go/pkg/sample/v1"
type bookServer struct { api.UnimplementedBookServer }
func NewService() api.BookServer { return &bookServer{} }
`)
	const customRPC = `package handlers
import (
 "context"
 api "example.com/acme/library/go/pkg/sample/v1"
)
func (s *bookServer) GetBook(ctx context.Context, req *api.GetBookRequest) (*api.Book,error) {
 return &api.Book{Name:"custom-"+req.GetIsbn()},nil
}
`
	write("books.go", customRPC)
	const middleware = `package handlers
import (
 api "example.com/acme/library/go/pkg/sample/v1"
 svc "example.com/acme/library/service-go/pkg/book-service-service/svc"
)
func WrapService(in api.BookServer, options map[string]interface{}) api.BookServer {
 // Preserve api.BookServer and book-service-service in this comment.
 options["custom"] = "api.BookServer"
 return in
}
func WrapEndpoints(in svc.Endpoints, options map[string]interface{}) svc.Endpoints { return in }
`
	write("middlewares.go", middleware)
	var first string
	for i := 0; i < 2; i++ {
		require.NoError(t, gokit.GenerateService(service, options))
		got := read("handlers.go")
		require.Contains(t, got, "api.UnimplementedBookServiceServer")
		require.Contains(t, got, "func NewService() api.BookServiceServer")
		require.NotContains(t, got, " GetBook(")
		require.Equal(t, customRPC, read("books.go"))
		want := strings.Replace(middleware, "/book-service-service/svc", "/book-service/svc", 1)
		want = strings.Replace(want, "api.BookServer", "api.BookServiceServer", 2)
		require.Equal(t, want, read("middlewares.go"))
		if i == 0 {
			first = got
		} else {
			require.Equal(t, first, got)
		}
	}
}
