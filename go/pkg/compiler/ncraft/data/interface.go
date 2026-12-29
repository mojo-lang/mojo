package data

import (
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/lang"
)

type Interface struct {
	Decl       *lang.InterfaceDecl
	Name       string // Declared service name, also used for service discovery.
	BaredName  string // Directory and client package stem, e.g. Book.
	ServerName string // Local server, handler receiver and configuration stem, e.g. BookServer.

	HasSubscription bool
	Methods         []*Method

	Extensions map[string]interface{}
}

// GRPCServerName follows protoc-gen-go-grpc, which appends Server to the
// complete service name, even for declarations like BookService or AuditServer.
func (i *Interface) GRPCServerName() string {
	return i.Name + "Server"
}

func GetInterfaceServerName(name string) string {
	if strings.HasSuffix(name, "Service") {
		return strings.TrimSuffix(name, "Service") + "Server"
	} else if strings.HasSuffix(name, "Server") {
		return name
	} else {
		return name + "Server"
	}
}

func GetInterfaceBaredName(name string) string {
	bare := strings.TrimSuffix(strings.TrimSuffix(name, "Service"), "Server")
	if bare == "" {
		// A service named exactly Service or Server still needs a package stem.
		return name
	}
	return bare
}
