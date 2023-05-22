# Generic Envoy for Cloud Run services

For Cloud Run services in [Multi-Container](https://cloud.google.com/run/docs/deploying#sidecars) 
architecture, this directory contains a generic Envoy proxy config and a 
dockerfile to compile to a container. It enables the ability to serve both 
HTTP/1 traffic and gRPC traffic on the same Cloud Run service. 

Note: The actual application container(s) should expose HTTP/1 port on 8081 and 
gRPC port on 8082.