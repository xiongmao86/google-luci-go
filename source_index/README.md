# LUCI Source Index

LUCI Source Index is a service designed to provide mapping from commit positions
to their corresponding commit hashes.

 - Self link: http://go/luci-source-index
 - Design doc: http://go/luci-source-index-dd

## Index commits from a new repository
1. Update Source Index's [service-level configuration](https://luci-config.appspot.com/#/services/luci-source-index)
   to include the new host and repository.
2. Ensure that Source Index's backend service account (backend-service@luci-source-index.iam.gserviceaccount.com) have
   read access to the repository. You can send a request ([example](http://b/361245989)) to the Git admin for that
   repository and ask them for the grant.
3. The following steps are only needed if the repository is in a host new to Source Index. You may need to ask the Git
   admin of that Gitiles host to help you perform step 4 and 5.
4. Ensure that the Gitiles host has enabled PubSub integration
   ([instruction](http://go/chops-luci-test-gob-cloud-pubsub#quickstart)).
5. Ensure that the terraform annealing account has the permission to create a PubSub subscription for the Gitiles host
   ([example request](http://b/361245401)).
6. Create a PubSub subscription so Source Index can listens to Gitiles update events (TODO: add an example CL once a
   PubSub subscription lands in prod).
    * Use `.../gitiles/jsonpb` endpoint if the PubSub topic's message format is JSON.
    * Use `.../gitiles/wirepb` endpoint of tht PubSub topic's message format is PROTOBUF.
    * Ask the Git admin of that Gitiles host if you are not sure.
