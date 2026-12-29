package gokit

import (
	"os"
	"path/filepath"

	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/gokit/generator"
	"github.com/mojo-lang/mojo/go/pkg/compiler/util"
)

type Options = generator.Options

func GenerateClient(ds *data.Service, options Options) error {
	files, err := options.GenerateClient(ds)
	if err != nil {
		return err
	}

	return generateFiles(files, options.Output)
}

func GenerateService(ds *data.Service, options Options) error {
	files, err := options.GenerateService(ds)
	if err != nil {
		return err
	}

	return generateServiceFiles(files, options.Output)
}

func GenerateModelPackage(ds *data.Service, options Options) error {
	files, err := options.GenerateModelPackage(ds)
	if err != nil {
		return err
	}
	return generateServiceFiles(files, options.Output)
}

func generateServiceFiles(files []*util.GeneratedFile, output string) error {
	if err := generateFiles(files, output); err != nil || len(files) == 0 {
		return err
	}
	return removeLegacyModelPlaceholders(output)
}

// The former internal/model templates contained only template comments and
// produced zero-byte files. Leave edited copies and unrelated files alone.
func removeLegacyModelPlaceholders(output string) error {
	dir := output
	for _, part := range []string{"internal", "model"} {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() { // Do not follow symlinks.
			return nil
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	removed := 0
	for _, entry := range entries {
		if entry.Name() != "ENTITY_model.go" && entry.Name() != "ENTITY_query.go" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() && info.Size() == 0 {
			if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
				return err
			}
			removed++
		}
	}
	if removed > 0 && removed == len(entries) {
		return os.Remove(dir)
	}
	return nil
}

func generateFiles(files []*util.GeneratedFile, output string) error {
	guard := &util.PathGuard{
		OnlyClearGenerated: true,
		Suffixes:           []string{".go", ".mod", ".md", ".sh", ".yaml"},
	}
	for _, file := range files {
		if err := file.WriteTo(output, guard); err != nil {
			return err
		}
	}
	return nil
}

// GenerateManifests never touches the caller's service source, configuration
// or module files. Validate every managed service before writing anything.
func GenerateManifests(services []*data.Service, options Options) error {
	var files []*util.GeneratedFile
	for _, service := range services {
		artifacts, err := options.GenerateIAM(service, false)
		if err != nil {
			return err
		}
		files = append(files, artifacts...)
	}
	return generateFiles(files, options.Output)
}
