package httptransport

import (
	"text/template"

	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
	_go "github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/go"
	"github.com/mojo-lang/mojo/go/pkg/compiler/util"
)

func createParamUnmarshaler(parameter *data.HTTPParameter, funcMap template.FuncMap) (string, error) {
	initParent := `{{define "init_parent"}}{{if .GetEnclosingField}}
	{{template "init_parent" .GetEnclosingField}}
	initHTTPParam(&req.{{GoName .GetEnclosingField.FullName}}){{end}}
{{end}}
{{template "init_parent" .}}
{{if .GetGoType.IsPointer}}{{ToLowerCamel .Field.FullName}}Initialized := initHTTPParam(&req.{{GoName .Field.FullName}})
{{end}}`

	query := `err = mjhttp.UnmarshalQueryParam(queryParams, {{if not .GetGoType.IsPointer}}&{{end}}req.{{GoName .Field.FullName}}, "{{.Name}}"{{if ne .Name .FullName}}, "{{.FullName}}"{{end}})
    {{if .GetGoType.IsPointer}}if err != nil {
        if core.IsNotFoundError(err) {
            if {{ToLowerCamel .Field.FullName}}Initialized {
                req.{{GoName .Field.FullName}} = nil
            }
        } else {
            return nil, core.NewInvalidArgumentError("invalid request parameter")
        }
    }
    {{- else -}}
    if err != nil && !core.IsNotFoundError(err) {
        return nil, core.NewInvalidArgumentError("invalid request parameter")
    }
    {{end}}
`
	path := `err = mjhttp.UnmarshalPathParam(pathParams, {{if not .GetGoType.IsPointer}}&{{end}}req.{{GoName .Field.FullName}}, "{{.Name}}"{{if ne .Name .FullName}}, "{{.FullName}}"{{end}})
    {{if .GetGoType.IsPointer}}
     if err != nil {
        if core.IsNotFoundError(err) {
            if {{ToLowerCamel .Field.FullName}}Initialized {
                req.{{GoName .Field.FullName}} = nil
            }
        } else {
            return nil, core.NewInvalidArgumentError("invalid request parameter")
        }
    }
    {{- else -}}
    if err != nil && !core.IsNotFoundError(err) {
        return nil, core.NewInvalidArgumentError("invalid request parameter")
    }
    {{end}}
`
	tmpl := ""
	if parameter.Location == "path" {
		tmpl = initParent + path
	} else {
		tmpl = initParent + query
	}

	code, err := util.ApplyTemplate("Field Unmarshal", tmpl, parameter, funcMap)
	if err != nil {
		return "", err
	}

	bytes, err := _go.FormatCode(code)
	if err != nil {
		return "", err
	}

	return string(bytes), nil
}
