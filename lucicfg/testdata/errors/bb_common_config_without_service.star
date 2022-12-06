luci.project(
    name = "proj",
    # no 'buildbucket' attribute
    bb_common_config = buildbucket.common_config(notification_topics = [buildbucket.notification_topic(name = "my-topic")]),
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/errors/bb_common_config_without_service.star: in <toplevel>
#   <builtin>: in _project
#   @stdlib//internal/graph.star: in _add_node
# Error: missing "buildbucket" in luci.project(...), it is required for defining buckets or common_config
