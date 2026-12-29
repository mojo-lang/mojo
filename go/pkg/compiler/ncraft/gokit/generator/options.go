package generator

import (
	"bytes"
	"io"
	"strings"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/logs"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core/strcase"
	"github.com/pkg/errors"

	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
	_go "github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/go"
	clientgen "github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit/generator/client"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit/generator/handlers"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit/generator/httptransport"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit/generator/model"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit/generator/templates"
	"github.com/mojo-lang/mojo/go/pkg/compiler/util"
)

type HandlerTemplate struct {
	Interface string
	Methods   string
	Extension string
}

type Options struct {
	Repository    string // the repository for the generated gokit service
	MixedInAPI    bool
	ApiRepository string
	ApiLocalPath  string
	Version       string
	VersionDate   string
	Output        string
	PreviousFiles map[string]io.Reader

	ExtensionData map[string]interface{}

	HandlerTemplate *HandlerTemplate
}

func (o *Options) SyncTo(ds *data.Service) {
	ds.CombinedAPI = o.MixedInAPI
	ds.Go.RepositoryPath = o.Repository
	ds.Go.ApiRepositoryPath = o.ApiRepository
	ds.Go.ApiLocalPath = o.ApiLocalPath
	if ds.Go.ApiLocalPath == "" {
		ds.Go.ApiLocalPath = "../go"
	}
}

func (o *Options) GenerateClient(ds *data.Service) ([]*util.GeneratedFile, error) {
	if err := clientgen.PrepareService(ds); err != nil {
		return nil, err
	}
	o.SyncTo(ds)
	return o.generateTemplatedFiles(ds, templates.ClientNames(), templates.Client)
}

func (o *Options) GenerateService(ds *data.Service) ([]*util.GeneratedFile, error) {
	o.SyncTo(ds)
	files, err := o.generateTemplatedFiles(ds, templates.ServiceNames(), templates.Service)
	if err != nil {
		return nil, err
	}
	models, err := (model.Model{}).GenerateEntities(ds.Entities)
	if err != nil {
		return nil, err
	}
	contracts, err := o.GenerateIAM(ds, true)
	if err != nil {
		return nil, err
	}
	files = append(files, contracts...)
	return append(files, models...), nil
}

// GenerateIAM compiles the same private review artifacts for API-only and
// server builds. Only the server target writes the Go binding.
func (o *Options) GenerateIAM(ds *data.Service, withDescriptor bool) ([]*util.GeneratedFile, error) {
	var files []*util.GeneratedFile
	manifest, err := ds.CompileIAM()
	if err != nil {
		return nil, err
	}
	if manifest != nil {
		fields, err := ds.CompileIAMFields(manifest)
		if err != nil {
			return nil, err
		}
		if err := o.checkIAMFields(fields); err != nil {
			return nil, err
		}
		descriptor, err := iamDescriptor(ds, manifest, fields)
		if err != nil {
			return nil, err
		}
		if withDescriptor {
			files = append(files, descriptor)
		}
		mapping, err := jsoniter.MarshalIndent(fields, "", "  ")
		if err != nil {
			return nil, err
		}
		files = append(files, &util.GeneratedFile{Name: "iam/fields/" + manifest.Service + ".json", Reader: bytes.NewReader(append(mapping, '\n'))})
		body, err := jsoniter.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return nil, err
		}
		files = append(files, &util.GeneratedFile{Name: "iam/" + manifest.Service + ".json", Reader: bytes.NewReader(append(body, '\n'))})
	}
	return files, nil
}

// GenerateModelPackage supports backend packages containing only entities.
func (o *Options) GenerateModelPackage(ds *data.Service) ([]*util.GeneratedFile, error) {
	o.SyncTo(ds)
	files, err := (model.Model{}).GenerateEntities(ds.Entities)
	if err != nil || len(files) == 0 {
		return files, err
	}
	module, err := applyTemplateFromPath("go.mod.tmpl", ds, templates.Service)
	if err != nil {
		return nil, err
	}
	return append(files, &util.GeneratedFile{Name: "go.mod", Reader: module, SkipIfExist: true}), nil
}

// GenerateTemplatedFiles generate the service or client files
func (o *Options) generateTemplatedFiles(ds *data.Service, tmplPaths []string, getter templates.FileGetter) ([]*util.GeneratedFile, error) {
	// All services share one output tree. Check it before writing the first
	// package so Book and BookService cannot overwrite each other's files.
	stems := make(map[string]string, len(ds.AllInterfaces))
	for _, iface := range ds.AllInterfaces {
		stem := strcase.ToKebab(iface.BaredName)
		if other, exists := stems[stem]; exists {
			return nil, errors.Errorf("interfaces %q and %q resolve to the same Go package stem %q", other, iface.Name, stem)
		}
		stems[stem] = iface.Name
	}

	if tmpl := o.HandlerTemplate; tmpl != nil {
		if len(tmpl.Interface) > 0 {
			handlers.ResetHandlerInterface(tmpl.Interface)
		}
		if len(tmpl.Methods) > 0 {
			handlers.ResetHandlerMethods(tmpl.Methods)
		}
		if len(tmpl.Extension) > 0 {
			handlers.ResetHandlerExtension(tmpl.Extension)
		}
	}

	previous, err := o.snapshotPreviousFiles()
	if err != nil {
		return nil, err
	}
	var codeGenFiles util.GeneratedFiles
	var handlerFiles map[string][]byte

	// Remove the suffix "-service" since it's added back in by templatePathToActual
	svcName := strcase.ToKebab(ds.Interface.BaredName)

	for _, tmplPath := range tmplPaths {
		// Entity models are rendered separately into pkg/model. Do not emit
		// the legacy placeholder templates alongside the generated models.
		switch tmplPath {
		case "pkg/model/ENTITY_model.go.tmpl":
			continue
		}
		// Re-derive the actual path for this file based on the service output
		// path provided by the ncraft main.go
		actualPath := templatePathToActual(tmplPath, ds.Go.PackageName, svcName)
		var prev io.Reader
		if source, ok := previous[actualPath]; ok {
			prev = bytes.NewReader(source)
		}
		if tmplPath == handlers.ServerHandlerPath || tmplPath == handlers.MiddlewaresPath {
			if handlerFiles == nil {
				handlerFiles, err = o.handlerSources(actualPath, previous)
				if err != nil {
					return nil, err
				}
			}
			if original, ok := handlerFiles[actualPath]; ok {
				updated, err := handlers.UpgradeServerNames(ds, actualPath, original)
				if err != nil {
					return nil, err
				}
				if tmplPath == handlers.MiddlewaresPath && !bytes.Equal(updated, original) {
					// This file is normally preserved verbatim. Write only the
					// targeted migration, without formatting user code.
					codeGenFiles = append(codeGenFiles, &util.GeneratedFile{Name: actualPath, Reader: bytes.NewReader(updated)})
					continue
				}
				handlerFiles[actualPath] = updated
			}
		}
		file, err := generateTemplateFile(tmplPath, actualPath, ds, prev, getter, handlerFiles)
		if err != nil {
			return nil, logs.NewErrorw("cannot render templates", "error", err.Error())
		}

		codeGenFiles = append(codeGenFiles, &util.GeneratedFile{
			Name:                actualPath,
			Reader:              file,
			SkipIfExist:         false,
			SkipIfUserCodeMixed: tmplPath != handlers.ServerHandlerPath,
		})
	}

	return codeGenFiles, nil
}

// generateTemplateFile
func generateTemplateFile(tmplPath string, actualPath string, ds *data.Service, prevFile io.Reader, getter templates.FileGetter, handlerFiles map[string][]byte) (io.Reader, error) {
	var genCode io.Reader
	var err error

	switch tmplPath {
	case handlers.ServerHandlerPath:
		h, err := handlers.NewPackage(ds.Interface, actualPath, handlerFiles)
		if err != nil {
			return nil, errors.Wrapf(err, "cannot parse previous handler: %q", actualPath)
		}

		if genCode, err = h.Render(tmplPath, ds); err != nil {
			return nil, errors.Wrapf(err, "cannot render templates: %s", tmplPath)
		}
	case handlers.HookPath:
		hook := handlers.NewHook(prevFile)
		if genCode, err = hook.Render(tmplPath, ds); err != nil {
			return nil, errors.Wrapf(err, "cannot render templates: %s", tmplPath)
		}
	case handlers.MiddlewaresPath:
		m := handlers.NewMiddlewares()
		m.Load(prevFile)
		if genCode, err = m.Render(tmplPath, ds); err != nil {
			return nil, errors.Wrapf(err, "cannot render templates: %s", tmplPath)
		}
	case httptransport.ServerHttpTransportPath:
		transport, err := httptransport.NewServerHttpTransport(ds)
		if err != nil {
			return nil, errors.Wrap(err, "failed to create the server http transport")
		}
		if genCode, err = transport.Render(tmplPath, ds); err != nil {
			return nil, errors.Wrapf(err, "cannot render templates: %s", tmplPath)
		}
	case httptransport.ClientHttpTransportPath:
		transport, err := httptransport.NewClientHttpTransport(ds)
		if err != nil {
			return nil, errors.Wrap(err, "failed to create the server http transport")
		}
		if genCode, err = transport.Render(tmplPath, ds); err != nil {
			return nil, errors.Wrapf(err, "cannot render templates: %s", tmplPath)
		}
	default:
		if genCode, err = applyTemplateFromPath(tmplPath, ds, getter); err != nil {
			return nil, errors.Wrapf(err, "cannot render templates: %s", tmplPath)
		}
	}

	codeBytes, err := io.ReadAll(genCode)
	if err != nil {
		return nil, err
	}

	// ignore error as we want to write the code either way to inspect after
	// writing to disk
	formattedCode := codeBytes
	if strings.HasSuffix(actualPath, ".go") {
		formattedCode = _go.FormatCodeBytes(codeBytes)
	}

	return bytes.NewReader(formattedCode), nil
}

// templatePathToActual accepts a templateFilePath and the svcName of the
// service and returns what the relative file path of what should be written to
// disk
func templatePathToActual(tmplPath, pkgName string, svcName string) string {
	// Switch "NAME" in path with svcName.
	pkgName = strcase.ToKebab(pkgName)
	svcName = strcase.ToKebab(svcName)

	actual := strings.Replace(tmplPath, "PKGNAME", pkgName, -1)
	actual = strings.Replace(actual, "NAME", svcName, -1)
	return strings.TrimSuffix(actual, ".tmpl")
}

// applyTemplateFromPath calls applyTemplate with the templates at tmplPath
func applyTemplateFromPath(tmplPath string, ds *data.Service, getter templates.FileGetter) (io.Reader, error) {
	tmplBytes, err := getter(tmplPath)
	if err != nil {
		return nil, errors.Wrapf(err, "unable to find templates file: %v", tmplPath)
	}

	return util.ApplyTemplate(tmplPath, string(tmplBytes), ds, ds.FuncMap)
}
