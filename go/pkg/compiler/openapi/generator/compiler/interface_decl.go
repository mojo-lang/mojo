package compiler

import (
	"bytes"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/logs"
	"github.com/mojo-lang/mojo/go/pkg/markdown"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/http"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
	"github.com/mojo-lang/mojo/go/pkg/mojo/openapi"

	"github.com/mojo-lang/mojo/go/pkg/compiler/context"
	langcompiler "github.com/mojo-lang/mojo/go/pkg/compiler/mojo/compiler"
)

var methods = []string{"http.get", "http.post", "http.put", "http.delete", "http.patch", "http.options", "http.head", "http.trace"}

func CompileInterface(ctx context.Context, decl *lang.InterfaceDecl) (*openapi.OpenAPI, error) {
	thisCtx := context.WithType(ctx, decl)

	api := openapi.New()
	api.Openapi = &core.Version{
		Major: 3,
		Minor: 0,
		Patch: 3,
	}

	var version *core.Version
	pkg := context.Package(thisCtx)
	if pkg != nil {
		version = pkg.Version
	}

	title := ""
	description := ""
	document := decl.Document.Parse().GetStructured()
	if document != nil && len(document.Blocks) > 0 {
		if header := document.Blocks[0].GetHeader(); header != nil {
			h, err := markdown.New().RenderInlinesToString(header.Text...)
			if err != nil {
				logs.Warnw("failed to render header text", "error", err.Error())
			} else {
				title = h
			}
		} else if paragraph := document.Blocks[0].GetParagraph(); paragraph != nil {
			p, err := markdown.New().RenderBlocksToString(document.Blocks[0])
			if err != nil {
				logs.Warnw("failed to render paragraph text", "error", err.Error())
			} else {
				title = p
			}
		}

		if len(document.Blocks) > 1 {
			var err error
			description, err = markdown.New().RenderBlocksToString(document.Blocks[1:]...)
			if err != nil {
				logs.Warnw("failed to render description text", "error", err.Error())
			}
		}
	}

	api.Info = &openapi.Info{
		Title:          title,
		Description:    &openapi.CachedDocument{Cache: description},
		TermsOfService: "",
		Contact:        nil,
		License:        nil,
		Version:        version,
	}

	methodCtx := context.WithValues(thisCtx, "interface.attributes", decl.Attributes)
	for _, method := range decl.Type.Methods {
		err := compileMethod(methodCtx, method, api)
		if err != nil {
			return nil, err
		}
	}
	return api, nil
}

func compileMethod(ctx context.Context, method *lang.FunctionDecl, api *openapi.OpenAPI) error {
	thisCtx := context.WithType(ctx, method)

	summary, description := compileDescription(ctx, method)
	resource, _ := lang.GetStringAttribute(method.Attributes, "http.resource")
	if resource == "" {
		if attrs, ok := ctx.Value("interface.attributes").([]*lang.Attribute); ok {
			resource, _ = lang.GetStringAttribute(attrs, "http.resource")
		}
	}
	for _, attribute := range method.Attributes {
		if attribute.PackageName != "http" {
			continue
		}
		switch attribute.Name {
		case "get", "post", "put", "patch", "delete", "options", "head", "trace":
		default:
			continue
		}
		if len(attribute.Arguments) == 0 {
			continue
		}
		value := attribute.Arguments[0].GetStringLiteralExpr()
		if value == nil || value.Value == "" {
			continue
		}
		path, pathParams := CompilePath(value.Value)
		paramCtx := context.WithValues(thisCtx, "pathParams", pathParams)
		body, _, err := ResolveHTTPBody(method, attribute.Name, pathParams)
		if err != nil {
			return err
		}
		parameters, err := compileParameters(paramCtx, method, body)
		if err != nil {
			return err
		}
		requestBody, err := compileRequestBody(paramCtx, body)
		if err != nil {
			return err
		}
		op := &openapi.Operation{
			Summary: summary, Description: description, OperationId: method.Name,
			Parameters: parameters, Responses: compileResponses(paramCtx, method), RequestBody: requestBody,
		}
		if resource != "" {
			op.Tags = []string{resource}
		}
		item := &openapi.PathItem{}
		item.SetOperation(attribute.Name, op)
		if previous := api.Paths.Vals[path]; previous != nil {
			item = previous.Merge(item)
		}
		api.Paths.Vals[path] = item
	}

	return nil
}

func compileDescription(ctx context.Context, method *lang.FunctionDecl) (string, *openapi.CachedDocument) {
	_ = ctx
	sd := method.Document.Parse().GetStructured()
	md := markdown.New()
	summary := ""
	description := ""

	if sd != nil {
		if len(sd.Blocks) > 0 {
			summary, _ = md.RenderBlocksToString(sd.Blocks[0])
		}
		if len(sd.Blocks) > 1 {
			description, _ = md.RenderBlocksToString(sd.Blocks[1:]...)
		}
	}

	return summary, &openapi.CachedDocument{Cache: description}
}

func compileParameter(ctx context.Context, decl *lang.ValueDecl) (*openapi.Parameter, error) {
	parameter := &openapi.Parameter{
		Name: decl.Name,
	}

	parameter.Description = decl.Document.GetContent()
	parameter.Description = strings.TrimSpace(parameter.Description)

	// enum type

	schema, err := compileNominalType(ctx, decl.Type)
	if err != nil {
		return nil, err
	}
	parameter.Schema = schema

	if v, e := decl.GetBoolAttribute(core.RequiredAttributeName); e == nil && v {
		parameter.Required = true
	}
	if v, e := decl.GetBoolAttribute("deprecated"); e == nil && v {
		parameter.Deprecated = true
	}

	pathParams, _ := ctx.Value("pathParams").(map[string]bool)
	if unwrappedField, ok := ctx.Value("unwrappedField").(string); ok && len(unwrappedField) > 0 {
		fullName := unwrappedField + "." + decl.Name
		parameter.Name = unwrappedField + "_" + decl.Name
		if pathParams[fullName] {
			parameter.In = openapi.Parameter_LOCATION_PATH
			parameter.Required = true
		} else {
			parameter.In = openapi.Parameter_LOCATION_QUERY
		}
	} else if pathParams[decl.Name] {
		parameter.In = openapi.Parameter_LOCATION_PATH
		parameter.Required = true
	} else {
		parameter.In = openapi.Parameter_LOCATION_QUERY
	}

	return parameter, nil
}

func CompileParameters(ctx context.Context, method *lang.FunctionDecl, httpMethod string) ([]*openapi.ReferenceableParameter, error) {
	path, _ := ctx.Value("pathParams").(map[string]bool)
	body, _, err := ResolveHTTPBody(method, httpMethod, path)
	if err != nil {
		return nil, err
	}
	return compileParameters(ctx, method, body)
}

func compileParameters(ctx context.Context, method *lang.FunctionDecl, body *lang.ValueDecl) ([]*openapi.ReferenceableParameter, error) {
	thisCtx := context.WithType(ctx, method)
	var parameters []*openapi.ReferenceableParameter
	params := method.Signature.GetParameters()
	if pagination, _ := lang.GetBoolAttribute(method.Attributes, core.PaginationAttributeName); pagination {
		params = append(params, langcompiler.PaginationRequestFields()...)
	}
	if query, _ := lang.GetBoolAttribute(method.Attributes, core.QueryAttributeName); query {
		params = append(params, langcompiler.QueryRequestFields()...)

		pkg := context.Package(ctx)
		cp := pkg.ResolvedDependencies["mojo.core"]
		ids := []*lang.Identifier{
			cp.GetIdentifier("mojo.core.FieldMask"),
			cp.GetIdentifier("mojo.core.Ordering"),
		}

		if service := context.InterfaceDecl(ctx); service != nil {
			service.ResolvedIdentifiers = lang.MergeDependencies(service.ResolvedIdentifiers, ids)
		}

		if sf := context.SourceFile(ctx); sf != nil {
			sf.ResolvedIdentifiers = lang.MergeDependencies(sf.ResolvedIdentifiers, ids)
		}
	}

	for _, param := range params {
		if param == body {
			continue
		} else if v, err := param.GetBoolAttribute("unwrap"); err == nil && v {

			if decl := param.Type.GetTypeDeclaration().GetStructDecl(); decl != nil {
				declCtx := context.WithValues(thisCtx, "unwrappedField", param.Name)
				for _, field := range decl.GetType().GetFields() {
					parameter, err := compileParameter(declCtx, field)
					if err != nil {
						return nil, err
					}
					if parameter != nil {
						parameters = append(parameters, openapi.NewReferenceableParameter(parameter))
					}
				}
			}
		} else {
			parameter, err := compileParameter(ctx, param)
			if err != nil {
				return nil, err
			}
			if parameter != nil {
				parameters = append(parameters, openapi.NewReferenceableParameter(parameter))
			}

			// A nested route such as {book.name} becomes {book_name}. Keep
			// the parent query binding and document each path field as well.
			path, _ := ctx.Value("pathParams").(map[string]bool)
			if len(path) > 0 {
				for _, field := range param.Type.GetTypeDeclaration().GetStructDecl().GetAllFields() {
					if !path[param.Name+"."+field.Name] {
						continue
					}
					fieldCtx := context.WithValues(thisCtx, "unwrappedField", param.Name)
					part, err := compileParameter(fieldCtx, field)
					if err != nil {
						return nil, err
					}
					parameters = append(parameters, openapi.NewReferenceableParameter(part))
				}
			}
		}
	}
	return parameters, nil
}

func compileRequestBody(ctx context.Context, body *lang.ValueDecl) (*openapi.ReferenceableRequestBody, error) {
	if body == nil {
		return nil, nil
	}
	schema, err := compileNominalType(ctx, body.GetType())
	if err != nil {
		return nil, err
	}
	contentType := core.ApplicationJson
	if style, _ := body.GetStringAttribute(http.StyleAttributeFullName); style == "raw" {
		contentType = core.ApplicationOctetStream
		if schema.GetSchema() != nil {
			schema.GetSchema().Format = "binary"
		}
	}
	return openapi.NewReferenceableRequestBody(&openapi.RequestBody{
		Required: true,
		Content:  map[string]*openapi.MediaType{contentType: {Schema: schema}},
	}), nil
}

func compileResponses(ctx context.Context, method *lang.FunctionDecl) *openapi.Responses {
	responses := &openapi.Responses{Vals: map[string]*openapi.ReferenceableResponse{
		"200": openapi.NewReferenceableResponse(&openapi.Response{
			Description: "OK",
			Headers:     nil,
			Content:     nil,
		}),
	}}

	if method.Signature.Result != nil {
		schema, err := compileNominalType(ctx, method.Signature.GetResultType())
		if err != nil {
			return nil
		}
		responses.Vals["200"].GetResponse().Content = map[string]*openapi.MediaType{
			core.ApplicationJson: {Schema: schema},
		}
	}

	return responses
}

func CompilePath(path string) (string, map[string]bool) {
	return compilePath(path, false)
}

// CompileRoutePath preserves regular expressions for server routing. OpenAPI
// and HTTP clients use CompilePath's plain parameter names instead.
func CompileRoutePath(path string) string {
	compiled, _ := compilePath(path, true)
	return compiled
}

func compilePath(path string, keepPatterns bool) (string, map[string]bool) {
	ts := core.NewTemplateString(path)
	p := bytes.Buffer{}
	parameters := make(map[string]bool)
	for _, segment := range ts.Segments {
		if segment.Templated {
			name, pattern, hasPattern := strings.Cut(segment.Content, ":")
			p.WriteByte('{')
			p.WriteString(strings.ReplaceAll(name, ".", "_"))
			if keepPatterns && hasPattern {
				p.WriteByte(':')
				p.WriteString(pattern)
			}
			p.WriteByte('}')

			parameters[name] = true
		} else {
			p.WriteString(segment.Content)
		}
	}
	return p.String(), parameters
}
