package rpc

func main() {
	server := Builds{}
	if err := server.Batch(context.Background(), &pb.BatchRequest{}); err != nil {
		panic(err) // violates panic tip
	}
}