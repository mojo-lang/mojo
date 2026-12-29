package decompiler

import (
	"fmt"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core/strcase"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"

	"github.com/mojo-lang/mojo/go/pkg/compiler/context"
	"github.com/mojo-lang/mojo/go/pkg/compiler/mojo/compiler/transformer"
)

// ArrayValuesType assigns field number 1 to a synthetic array field without
// modifying the original type used by later generators.
func ArrayValuesType(t *lang.NominalType) *lang.NominalType {
	values := lang.NewArrayNominalType(t.GenericArguments[0])
	values.TypeDeclaration = t.TypeDeclaration
	values.Attributes = lang.SetIntegerAttribute(nil, core.NumberAttributeName, 1)
	for _, a := range t.Attributes {
		if !a.IsSameName(core.NumberAttributeName) {
			values.Attributes = append(values.Attributes, a)
		}
	}
	return values
}

func CompileArray(ctx context.Context, t *lang.NominalType) (*lang.StructDecl, error) {
	_ = ctx

	if t.GetFullName() != core.ArrayTypeFullName || len(t.GenericArguments) != 1 || t.GenericArguments[0] == nil {
		return nil, fmt.Errorf("expected Array with one element type, got %s", t.GetGenericFullName())
	}

	s := &lang.StructDecl{}
	s.Type = &lang.StructType{
		Fields: []*lang.ValueDecl{{
			Name: "vals",
			Type: ArrayValuesType(t),
		}},
	}

	val := t.GenericArguments[0]

	if name, _ := lang.GetStringAttribute(t.Attributes, lang.OriginalTypeAliasName); len(name) > 0 {
		if strings.Contains(name, "<") {
			nominalType, _ := lang.ParseNominalTypeFullName(name)
			s.Name = transformer.GenericTypeNamer{}.Name(nominalType)
		} else {
			s.Name = name
		}
	} else {
		switch val.GetFullName() {
		case core.BoolTypeFullName:
			s.Name = core.BoolValuesTypeName
		case core.Int32TypeFullName:
			s.Name = core.Int32ValuesTypeName
		case core.Int64TypeFullName:
			s.Name = core.Int64ValuesTypeName
		case core.UInt32TypeFullName:
			s.Name = core.UInt32ValuesTypeName
		case core.UInt64TypeFullName:
			s.Name = core.UInt64ValuesTypeName
		case core.StringTypeFullName:
			s.Name = core.StringValuesTypeName
		default:
			s.Name = transformer.Plural(strcase.ToCamel(val.Name))
		}
	}

	return s, nil
}

// MatchingArrayAlias recognizes an explicitly declared row alias, e.g.
// type Blocks = [Block]. An unrelated plural name must not capture a row.
func MatchingArrayAlias(pkg *lang.Package, name string, t *lang.NominalType) *lang.TypeAliasDecl {
	id := pkg.GetScope().GetIdentifier(name)
	alias := id.GetDeclaration().GetTypeAliasDecl()
	if alias != nil && alias.Type.GetGenericFullName() == t.GetGenericFullName() {
		return alias
	}
	return nil
}
