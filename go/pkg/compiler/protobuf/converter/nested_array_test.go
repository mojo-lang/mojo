package converter

import (
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
	"github.com/mojo-lang/mojo/go/pkg/mojo/protobuf/descriptor"
	"github.com/stretchr/testify/require"
)

func nestedField(name string, number int64, typ *lang.NominalType) *lang.ValueDecl {
	outer := lang.NewArrayNominalType(typ)
	outer.SetIntegerAttribute(core.NumberAttributeName, number)
	return &lang.ValueDecl{Name: name, Type: outer}
}

func TestNestedArrayScalarBoxes(t *testing.T) {
	for _, tt := range []struct{ name, box string }{
		{"Int32", "Int32Values"}, {"Int64", "Int64Values"}, {"UInt32", "UInt32Values"}, {"UInt64", "UInt64Values"},
		{"Bool", "BoolValues"}, {"String", "StringValues"}, {"Float32", "Float32Values"}, {"Float64", "Float64Values"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, file := descriptorContext()
			row := lang.NewArrayNominalType(scalarType(tt.name, 0))
			row.SetIntegerAttribute(core.NumberAttributeName, 44)
			field := nestedField("rows", 19, row)
			decl := &lang.StructDecl{Name: "Grid", Type: &lang.StructType{Fields: []*lang.ValueDecl{field}}}
			msg := descriptor.NewMessage(file)
			require.NoError(t, (Struct{}).Compile(ctx, decl, msg))
			require.Empty(t, msg.Messages)
			require.Equal(t, []string{"mojo/core/boxed.proto"}, file.GetDependencies())
			require.Equal(t, "mojo.core."+tt.box, msg.Fields[0].GetTypeName())
			require.Equal(t, int32(19), msg.Fields[0].GetNumber())
			require.Equal(t, 2, msg.Fields[0].NestedArray.Depth)
			n, err := row.GetIntegerAttribute(core.NumberAttributeName)
			require.NoError(t, err)
			require.Equal(t, int64(44), n)
		})
	}
}

func TestNestedArrayWrapperIdentity(t *testing.T) {
	ctx, file := descriptorContext()
	makeRows := func(pkg string) *lang.NominalType {
		return lang.NewArrayNominalType(&lang.NominalType{Name: "Point", PackageName: pkg})
	}
	fixed := scalarType("Int32", 0)
	fixed.SetBoolAttribute(descriptor.FixedAttributeName, true)
	signedFixed := scalarType("Int32", 0)
	signedFixed.SetBoolAttribute(descriptor.FixedAttributeName, true)
	signedFixed.SetBoolAttribute(descriptor.SignedAttributeName, true)
	decl := &lang.StructDecl{Name: "Grid", Type: &lang.StructType{Fields: []*lang.ValueDecl{
		nestedField("left", 1, makeRows("left")),
		nestedField("right", 2, makeRows("right")),
		nestedField("other", 3, makeRows("left")),
		nestedField("fixed", 4, lang.NewArrayNominalType(fixed)),
		nestedField("plain", 5, lang.NewArrayNominalType(scalarType("Int32", 0))),
		nestedField("signed_fixed", 6, lang.NewArrayNominalType(signedFixed)),
	}}}
	msg := descriptor.NewMessage(file)
	require.NoError(t, (Struct{}).Compile(ctx, decl, msg))
	require.Len(t, msg.Messages, 4)
	for i, want := range map[int]string{0: "left.Point", 1: "right.Point", 3: "fixed32", 5: "sfixed32"} {
		box := msg.GetMessage(msg.Fields[i].GetTypeName())
		require.NotNil(t, box)
		require.Len(t, box.Fields, 1)
		require.True(t, box.Fields[0].IsRepeated())
		require.Equal(t, want, box.Fields[0].GetTypeName())
		require.Equal(t, int32(1), box.Fields[0].GetNumber())
	}
	require.Equal(t, msg.Fields[0].GetTypeName(), msg.Fields[2].GetTypeName())
	require.Equal(t, "mojo.core.Int32Values", msg.Fields[4].GetTypeName())
}

func TestInvalidNestedArray(t *testing.T) {
	ctx, file := descriptorContext()
	bad := &lang.NominalType{PackageName: "mojo.core", Name: "Array"}
	for _, arg := range []*lang.NominalType{bad, lang.NewArrayNominalType(bad)} {
		decl := &lang.StructDecl{Name: "Grid", Type: &lang.StructType{Fields: []*lang.ValueDecl{nestedField("rows", 1, arg)}}}
		require.ErrorContains(t, (Struct{}).Compile(ctx, decl, descriptor.NewMessage(file)), "Grid.rows")
		require.Empty(t, file.Messages)
	}
}
