package document

import (
	"testing"

	jsoniter "github.com/json-iterator/go"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// These three fields predate the general nested-array support. Keep both
// scoped wrappers and the shared package-level Blocks alias usable.
func TestListRows(t *testing.T) {
	for _, tt := range []struct {
		src  string
		list proto.Message
	}{
		{`{"items":[[],[]]}`, &OrderedList{Items: []*OrderedList_Blocks{}}},
		{`{"items":[[],[]]}`, &BulletList{Items: []*BulletList_Blocks{}}},
		{`{"definitions":[[],[]]}`, &DefinitionList_Item{Definitions: []*Blocks{}}},
	} {
		require.NoError(t, jsoniter.UnmarshalFromString(tt.src, tt.list))
		data, err := proto.Marshal(tt.list)
		require.NoError(t, err)
		copy := tt.list.ProtoReflect().New().Interface()
		require.NoError(t, proto.Unmarshal(data, copy))
		output, err := jsoniter.MarshalToString(copy)
		require.NoError(t, err)
		require.JSONEq(t, tt.src, output)
	}
}
