# CQ PubSub Messages

This includes the payload message of the PubSub topics, where CQ publishes
messages for CQ run events, such as RunEnded.

## Adding a new topic

1. Update the terraform config to create a new topic.
2. Add a new proto message for the topic in this folder.
3. Register a new server/tq.TaskClass with the proto message and topic in
   cv/internal/run/common/pubsub.
4. Publish messages to the topic via the registered TaskClass.
