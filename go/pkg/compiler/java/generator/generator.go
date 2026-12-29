package generator

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/compiler/java/generator/data"
	"github.com/mojo-lang/mojo/go/pkg/compiler/java/generator/generator"
	"github.com/mojo-lang/mojo/go/pkg/compiler/util"
	"github.com/mojo-lang/mojo/go/pkg/logs"
)

func GenerateService(services []*data.Service, output string) error {
	files, err := FeignFiles(services)
	if err != nil {
		return err
	}
	guard := &util.PathGuard{DisableClear: true}
	for _, file := range files {
		if err := file.WriteTo(output, guard); err != nil {
			return err
		}
	}
	return nil
}

func toData(services []*data.Service) *data.Data {
	ss := make(map[string][]*data.Service)
	for _, service := range services {
		// RPC-only methods have no Spring MVC mapping or fallback.
		iface := *service.Interface
		iface.Methods = nil
		for _, method := range service.Interface.Methods {
			if method.GetFirstBinding() != nil {
				iface.Methods = append(iface.Methods, method)
			}
		}
		if len(iface.Methods) != 0 {
			client := *service
			client.Interface = &iface
			ss[service.PackageFullName] = append(ss[service.PackageFullName], &client)
		}
	}

	d := &data.Data{}
	for _, s := range ss {
		pkg := &data.ServicePackage{
			Services: s,
		}

		if len(s) > 0 {
			pkg.PackageName = s[0].PackageName
			pkg.FullPackageName = s[0].PackageFullName
			pkg.JavaPackageName = s[0].Java.PackageName
			pkg.JavaServicePackageName = s[0].Java.ServicePackageName
			d.Packages = append(d.Packages, pkg)
		}
	}

	sort.Slice(d.Packages, func(i, j int) bool {
		return d.Packages[i].FullPackageName < d.Packages[j].FullPackageName
	})
	return d
}

// FeignFiles renders the versioned HTTP clients separately from protoc output.
func FeignFiles(services []*data.Service) (util.GeneratedFiles, error) {
	gen := &generator.Generator{}
	if err := gen.Generate(toData(services)); err != nil {
		return nil, err
	}
	return gen.Files, nil
}

func UpdateProtoJavaFiles(dir string) error {
	var files []string
	err := filepath.Walk(dir, func(p string, f os.FileInfo, err error) error {
		if f != nil && !f.IsDir() && strings.HasSuffix(path.Base(f.Name()), "Proto.java") {
			files = append(files, p)
		}
		return nil
	})

	if err != nil {
		logs.Errorw("filepath.Walk() failed", "error", err.Error())
		return err
	}

	for _, file := range files {
		if !util.IsAllGeneratedFile(file) {
			continue
		}

		content, err := os.ReadFile(file)
		newContent := strings.ReplaceAll(string(content), "com.google.protobuf.MojoProtos", "org.mojolang.mojo.MojoProtos")

		if string(content) != newContent {
			if err = os.WriteFile(file, []byte(newContent), fs.ModePerm); err != nil {
				return err
			}
		}
	}

	return nil
}
