package main

import (
	"fmt"
	"net"

	"github.com/bazelbuild/remote-apis-sdks/go/pkg/fakes"
	"google.golang.org/grpc"

	regrpc "github.com/bazelbuild/remote-apis/build/bazel/remote/execution/v2"
	bsgrpc "google.golang.org/genproto/googleapis/bytestream"
)

func main() {
	cas := fakes.NewCAS()
	ac := fakes.NewActionCache()
	exec := fakes.NewExec(ac, cas)
	lis, err := net.Listen("tcp", ":9000")
	defer lis.Close()
	fmt.Printf("Lisener: addr=%s\n", lis.Addr().String())
	if err != nil {
		panic(err)
	}
	s := grpc.NewServer()
	bsgrpc.RegisterByteStreamServer(s, cas)
	regrpc.RegisterContentAddressableStorageServer(s, cas)
	regrpc.RegisterCapabilitiesServer(s, exec)
	s.Serve(lis)
}
