package converter

import (
	"fmt"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
	"github.com/mojo-lang/mojo/go/pkg/mojo/protobuf/descriptor"

	"github.com/mojo-lang/mojo/go/pkg/compiler/context"
	"github.com/mojo-lang/mojo/go/pkg/compiler/protobuf/decompiler"
)

type Array struct {
}

func init() {
	RegisterNominalPlugin(&Array{})
}

func (p *Array) Name() string {
	return core.ArrayTypeFullName
}

func (p *Array) ConvertTo(ctx context.Context, t *lang.NominalType) (string, string, error) {
	s, err := decompiler.CompileArray(ctx, t)
	if err != nil {
		return "", "", err
	}

	msg := descriptor.NewMessage(context.FileDescriptor(ctx))
	if err := (Struct{}).Compile(ctx, s, msg); err != nil {
		return "", "", fmt.Errorf("compile array %s: %w", s.Name, err)
	}
	if len(msg.Fields) == 1 && msg.Fields[0].NestedArray != nil {
		msg.Fields[0].NestedArray.Bare = true
	}
	return "struct", s.Name, nil
}

// compileArrayElement lowers just the element of a repeated field. In
// particular, Array in a map or union still goes through its existing plugin.
func compileArrayElement(ctx context.Context, t *lang.NominalType) (string, error) {
	row, err := decompiler.CompileArray(ctx, t)
	if err != nil {
		return "", err
	}
	element := t.GenericArguments[0]
	if boxed := standardArrayBox(element); boxed != "" {
		file := context.FileDescriptor(ctx)
		if file.GetName() != "mojo/core/boxed.proto" {
			file.AppendDependency("mojo/core/boxed.proto")
		}
		return boxed, nil
	}

	// Use a local message for other elements. Preserve existing names where
	// possible and keep unrelated types (including users' own messages) apart.
	parent := context.MessageDescriptor(ctx)
	leaf := element
	for leaf.GetFullName() == core.ArrayTypeFullName {
		if len(leaf.GenericArguments) != 1 || leaf.GenericArguments[0] == nil {
			return "", fmt.Errorf("invalid nested array element")
		}
		leaf = leaf.GenericArguments[0]
	}
	if element != leaf || standardArrayBoxName(leaf.GetFullName()) != "" {
		row.Name = fmt.Sprintf("%sArray%d", leaf.Name, t.ArrayDepth())
	}
	key := fmt.Sprintf("%s/fixed=%t/signed=%t", element.GetGenericFullName(),
		leaf.HasAttribute(descriptor.FixedAttributeName), leaf.HasAttribute(descriptor.SignedAttributeName))
	base := row.Name
	pkg := context.Package(ctx)
	for suffix := 2; ; suffix++ {
		existing := parent.GetMessage(row.Name)
		if existing != nil && existing.ArrayElement == key {
			return row.Name, nil
		}
		if existing == nil && !parent.IsEnumExist(row.Name) && row.Name != leaf.Name {
			// Historically a nested declaration could resolve an existing
			// package-level row alias (e.g. DefinitionList.Item.definitions).
			// Preserve that Go type as well as top-level owners' local boxes.
			if alias := decompiler.MatchingArrayAlias(pkg, row.Name, t); alias != nil {
				if context.StructDecl(ctx).GetEnclosing() != nil && parent.ArrayElement == "" {
					// The identifier tracks the merged file after circle resolution.
					if file := pkg.GetScope().GetIdentifier(row.Name).GetSourceFileName(); file != "" {
						parent.File.AppendDependency(GetProtoFile(file))
					}
					return row.Name, nil
				}
				break
			}
			if pkg.GetScope().GetIdentifier(row.Name) == nil {
				break
			}
		}
		row.Name = fmt.Sprintf("%s%d", base, suffix)
	}

	msg := descriptor.NewMessage(parent.File).SetName(row.Name)
	msg.ArrayElement = key
	// Register explicitly, even when the containing declaration is nested
	// and its own automatic registration has been disabled.
	if err := (Struct{}).compileStructFields(context.WithDescriptor(ctx, msg), row.Type.Fields, msg); err != nil {
		return "", err
	}
	parent.AppendMessage(msg)
	return row.Name, nil
}

func standardArrayBox(element *lang.NominalType) string {
	if element.HasAttribute(descriptor.FixedAttributeName) || element.HasAttribute(descriptor.SignedAttributeName) {
		return ""
	}
	return standardArrayBoxName(element.GetFullName())
}

func standardArrayBoxName(name string) string {
	switch name {
	case core.BoolTypeFullName:
		return core.BoolValuesTypeFullName
	case core.Int8TypeFullName, core.Int16TypeFullName, core.Int32TypeFullName, core.ByteTypeFullName:
		return core.Int32ValuesTypeFullName
	case core.UInt8TypeFullName, core.UInt16TypeFullName, core.UInt32TypeFullName:
		return core.UInt32ValuesTypeFullName
	case core.IntTypeFullName, core.Int64TypeFullName:
		return core.Int64ValuesTypeFullName
	case core.UIntTypeFullName, core.UInt64TypeFullName, core.SizeTypeFullName:
		return core.UInt64ValuesTypeFullName
	case core.FloatTypeFullName, core.Float32TypeFullName:
		return core.Float32ValuesTypeFullName
	case core.DoubleTypeFullName, core.Float64TypeFullName:
		return core.Float64ValuesTypeFullName
	case core.StringTypeFullName:
		return core.StringValuesTypeFullName
	default:
		return ""
	}
}
