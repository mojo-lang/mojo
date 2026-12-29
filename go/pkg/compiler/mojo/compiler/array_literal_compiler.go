package compiler

import (
	"fmt"

	"github.com/mojo-lang/mojo/go/pkg/compiler/context"
	"github.com/mojo-lang/mojo/go/pkg/compiler/plugin"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
)

type arrayLiteralCompiler struct{ plugin.BasicPlugin }

func init() {
	plugin.RegisterPlugin(newArrayLiteralCompiler(nil))
}

func newArrayLiteralCompiler(core.Options) plugin.Plugin {
	return &arrayLiteralCompiler{plugin.BasicPlugin{
		Name: "compiler.array-literal", Group: "compiler", GroupPriority: 10,
		Priority: 12, Creator: newArrayLiteralCompiler,
	}}
}

func (c *arrayLiteralCompiler) CompileStruct(ctx context.Context, decl *lang.StructDecl) error {
	for _, nested := range decl.StructDecls {
		if err := c.CompileStruct(ctx, nested); err != nil {
			return err
		}
	}
	return checkArrayInitializers(decl.GetFullName(), decl.Type.GetFields())
}

func (c *arrayLiteralCompiler) CompileInterface(ctx context.Context, decl *lang.InterfaceDecl) error {
	for _, method := range decl.Type.GetMethods() {
		if err := checkArrayInitializers(method.GetFullName(), method.Signature.GetParameters()); err != nil {
			return err
		}
	}
	return nil
}

func checkArrayInitializers(owner string, fields []*lang.ValueDecl) error {
	for _, field := range fields {
		if value := field.GetInitialValue(); value != nil && field.Type.ArrayDepth() > 1 {
			if err := checkArrayLiteral(field.Type, value, owner+"."+field.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// Check literal shapes against the declared type, never against a sibling
// row. Identifiers and computed expressions are left to their own evaluators.
func checkArrayLiteral(t *lang.NominalType, value *lang.Expression, path string) error {
	if value == nil {
		return fmt.Errorf("%s: missing array element", path)
	}
	name := t.GetFullName()
	if literal := value.GetArrayLiteralExpr(); literal != nil {
		if name != core.ArrayTypeFullName || len(t.GenericArguments) != 1 {
			return fmt.Errorf("%s: expected %s, got an array", path, name)
		}
		for i, element := range literal.Elements {
			if err := checkArrayLiteral(t.GenericArguments[0], element, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
		return nil
	}
	switch value.Expression.(type) {
	case *lang.Expression_NullLiteralExpr:
		return fmt.Errorf("%s: unexpected null for %s", path, name)
	case *lang.Expression_IntegerLiteralExpr, *lang.Expression_FloatLiteralExpr, *lang.Expression_BoolLiteralExpr,
		*lang.Expression_StringLiteralExpr, *lang.Expression_ObjectLiteralExpr, *lang.Expression_MapLiteralExpr, *lang.Expression_StructLiteralExpr:
	default:
		return nil
	}
	valid := true
	switch name {
	case core.ArrayTypeFullName:
		valid = false
	case core.StringTypeFullName:
		valid = value.GetStringLiteralExpr() != nil
	case core.BoolTypeFullName:
		valid = value.GetBoolLiteralExpr() != nil
	case core.Float32TypeFullName, core.Float64TypeFullName, core.FloatTypeFullName, core.DoubleTypeFullName:
		valid = value.GetFloatLiteralExpr() != nil || value.GetIntegerLiteralExpr() != nil
	default:
		if spec, ok := arrayIntegerTypes[name]; ok {
			n := value.GetIntegerLiteralExpr()
			valid = n != nil
			if n != nil && spec.signed {
				limit := uint64(1) << (spec.bits - 1)
				valid = n.Value < limit || n.IsNegative && n.Value == limit
			} else if n != nil {
				valid = !n.IsNegative && (spec.bits == 64 || n.Value < uint64(1)<<spec.bits)
			}
		}
	}
	if !valid {
		return fmt.Errorf("%s: expected %s (line %d)", path, t.GetGenericFullName(), value.GetStartPosition().GetLine())
	}
	return nil
}

var arrayIntegerTypes = map[string]struct {
	bits   int
	signed bool
}{
	core.Int8TypeFullName: {8, true}, core.UInt8TypeFullName: {8, false},
	core.Int16TypeFullName: {16, true}, core.UInt16TypeFullName: {16, false},
	core.Int32TypeFullName: {32, true}, core.UInt32TypeFullName: {32, false},
	core.Int64TypeFullName: {64, true}, core.UInt64TypeFullName: {64, false},
	core.IntTypeFullName: {64, true}, core.UIntTypeFullName: {64, false},
	core.ByteTypeFullName: {8, false}, core.SizeTypeFullName: {64, false},
}
