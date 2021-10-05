package main

import (
	"context"
	"flag"
	"log"

	rc "github.com/bazelbuild/remote-apis-sdks/go/pkg/client"
)

func main() {
	// extract glog flag used in remote-apis-sdks
	flag.Parse()
	logtostderr := flag.Lookup("logtostderr")
	logtostderr.Value.Set("true")
	v := flag.Lookup("v")
	v.Value.Set("9")

	ctx := context.Background()

	dialParams := rc.DialParams{
		Service:    "[::]:9000",
		NoSecurity: true,
	}
	client, err := rc.NewClient(ctx, "instance", dialParams)
	if err != nil {
		panic(err)
	}
	dg, err := client.WriteBlob(ctx, []byte("foo"))
	if err != nil {
		panic(err)
	}

	data, _, err := client.ReadBlob(ctx, dg)
	if err != nil {
		panic(err)
	}
	log.Printf("Fetched digest=%s, data=%s", dg, data)
}
