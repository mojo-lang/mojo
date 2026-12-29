package generator

import (
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/compiler/ncraft/data"
	"github.com/stretchr/testify/require"
)

func TestServiceNames(t *testing.T) {
	for _, tc := range []struct{ declared, bare, server, grpc string }{
		{"Book", "Book", "BookServer", "BookServer"},
		{"BookService", "Book", "BookServer", "BookServiceServer"},
		{"BookServer", "Book", "BookServer", "BookServerServer"},
		{"HTTPService", "HTTP", "HTTPServer", "HTTPServiceServer"},
		{"Service", "Service", "Server", "ServiceServer"},
		{"Server", "Server", "Server", "ServerServer"},
	} {
		t.Run(tc.declared, func(t *testing.T) {
			require.Equal(t, tc.bare, data.GetInterfaceBaredName(tc.declared))
			require.Equal(t, tc.server, data.GetInterfaceServerName(tc.declared))
			require.Equal(t, tc.grpc, (&data.Interface{Name: tc.declared}).GRPCServerName())
		})
	}
}

func TestConflictingServiceNames(t *testing.T) {
	service := sourceService()
	service.AllInterfaces = []*data.Interface{
		service.Interface, {Name: "Book", BaredName: "Book"}, {Name: "BookService", BaredName: "Book"},
	}
	files, err := (&Options{}).GenerateService(service)
	require.ErrorContains(t, err, `"Book" and "BookService" resolve to the same Go package stem "book"`)
	require.Empty(t, files)
}
