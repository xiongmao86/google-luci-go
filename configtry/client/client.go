// Copyright 2019 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package client is a CLI to make requests to the grpc-ping service.
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"log"
	"os"
	"time"

	pb "go.chromium.org/luci/configtry/proto"
	//"go.chromium.org/luci/server/auth"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	grpcMetadata "google.golang.org/grpc/metadata"
)

var (
	logger     = log.New(os.Stdout, "", 0)
	serverAddr = flag.String("server", "", "Server address (host:port)")
	serverHost = flag.String("server-host", "", "Host name to which server IP should resolve")
	insecure   = flag.Bool("insecure", false, "Skip SSL validation? [false]")
	skipVerify = flag.Bool("skip-verify", false, "Skip server hostname verification in SSL validation [false]")
	configset  = flag.String("configset", "Hi there", "The body of the content sent to server")
)

func main() {
	flag.Parse()

	var opts []grpc.DialOption
	if *serverHost != "" {
		print("serverhost non nil ...\n")
		opts = append(opts, grpc.WithAuthority(*serverHost))
	}
	if *insecure {
		print("insecure mode..\n")
		opts = append(opts, grpc.WithInsecure())
	} else {
		print("secure mode...\n")
		cred := credentials.NewTLS(&tls.Config{
			InsecureSkipVerify: *skipVerify,
		})
		opts = append(opts, grpc.WithTransportCredentials(cred))
	}

	conn, err := grpc.Dial(*serverAddr, opts...)
	if err != nil {
		logger.Printf("Failed to dial: %v", err)
	}
	defer conn.Close()
	client := pb.NewConfigsClient(conn)
	send(client)
}

func send(client pb.ConfigsClient) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	//ctx = grpcMetadata.AppendToOutgoingContext(ctx,
	//	"authorization",
	//	"Bearer ya29.a0Ael9sCMXUCGuce4qcHwcwZRbu2G6yZYFpKdprcP__K2l4XbkWQWc6tBaXDUNgdg8_rnVrwWnnAr2733j-oAGzG93TrlPSKyJN5_efBroKsh91ZoKmN07KQsbP_If_szUL5o3F8-mtRNAB6dUxxe_vKSqKm4jpEhyJwaCgYKAQ4SAQ4SFQF4udJh9IvyEXNXq6rhB4d8dDtd7g0169")
	if !*insecure {
		ctx = grpcMetadata.AppendToOutgoingContext(ctx,
			"authorization",
			"Bearer eyJhbGciOiJSUzI1NiIsImtpZCI6Ijk2OTcxODA4Nzk2ODI5YTk3MmU3OWE5ZDFhOWZmZjExY2Q2MWIxZTMiLCJ0eXAiOiJKV1QifQ.eyJpc3MiOiJodHRwczovL2FjY291bnRzLmdvb2dsZS5jb20iLCJhenAiOiIzMjU1NTk0MDU1OS5hcHBzLmdvb2dsZXVzZXJjb250ZW50LmNvbSIsImF1ZCI6IjMyNTU1OTQwNTU5LmFwcHMuZ29vZ2xldXNlcmNvbnRlbnQuY29tIiwic3ViIjoiMTAzNjMzMTY3NjIwNDY1NjUwNzc1IiwiaGQiOiJnb29nbGUuY29tIiwiZW1haWwiOiJ5dWFuanVuaEBnb29nbGUuY29tIiwiZW1haWxfdmVyaWZpZWQiOnRydWUsImF0X2hhc2giOiJnb201d0k2Z0dMbDZseFNMd1p4enpBIiwiaWF0IjoxNjgxMzQwOTUyLCJleHAiOjE2ODEzNDQ1NTJ9.tJTrqfa5nOZIfarfBOddl4-otCymTZ0al_ld9nnOKDizFvB3NR0rj4FhVrvbhr334wBrOcxOFRXoXGTBVVmXFyC9R7hGEFujkfIVjYFBfb91lfmCe0Io6hqnY65kX8sSLMJjWxG-eE8XJgyjKSguyf1uXauwXnyDYpAbcG1zaDkChES6N3G4DqqvVHaZMC1tZCKCQWAiLHPWkJf4VkQkJrVKrYh2smg7t6S7wB_9_5vYop16vPwByZsOFxoTD58rcGj1FbYnLRCYlE7c8VaoQ_k40Ina61s5C8uuo8_HbVk_PYcGs7T0tr0nGm9EXOACSsukD9wfhAj46Diqd3cg7w")
	}
	var resp *pb.Config
	var err error
	print("sending to config service \n")
	resp, err = client.GetConfig(ctx, &pb.GetConfigRequest{
		ConfigSet: *configset,
	})

	if err != nil {
		logger.Fatalf("Error while executing Send: %v", err)
	}
	logger.Printf("  Sent a GetConfigRequest")
	respMessage := resp.GetPath()
	logger.Println("Unary Request/Unary Response")
	logger.Printf("  Received:\n    Response: %s\n", respMessage)
}
