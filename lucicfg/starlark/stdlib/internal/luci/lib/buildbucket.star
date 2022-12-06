# Copyright 2022 The LUCI Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""Buildbucket related structs"""

load("@stdlib//internal/validate.star", "validate")
load(
    "@stdlib//internal/luci/proto.star",
    "buildbucket_pb",
    "common_pb",
)

# compression str => common_pb.Compression_Enum.
_compression_enum = {
    "ZLIB": common_pb.ZLIB,
    "ZSTD": common_pb.ZSTD,
}

def _notification_topic(*, name, compression = "ZLIB"):
    """Converts a test presentation config to a dictionary.

    Args:
      name: a full topic name string. e.g. 'projects/my-cloud-project/topics/my-topic'.
      compression: specify a compression method, by default is "ZLIB".

    Returns:
      A populated buildbucket_pb.BuildbucketCfg.Topic() proto.
    """
    validate.string("notification_topic.name", name)
    if compression not in _compression_enum.keys():
        fail('bad "notification_topic.compression" value. It must be in %s' % _compression_enum.keys())
    return buildbucket_pb.BuildbucketCfg.Topic(name = name, compression = _compression_enum[compression])

def _common_config(*, notification_topics):
    """Define a buildbucket_pb.BuildbucketCfg.CommonConfig.

    Args:
      notification_topics: a list of buildbucket.notification_topic(...) protos.

    Returns:
      A populated buildbucket_pb.BuildbucketCfg.CommonConfig() proto.
    """
    return buildbucket_pb.BuildbucketCfg.CommonConfig(builds_notification_topics = notification_topics)

def _validate_common_config(cfg):
    """Validate a buildbucket common_config.

    Args:
      cfg: a buildbucket_pb.BuildbucketCfg.CommonConfig() proto to validate.

    Returns:
      A validated proto, if it's the correct type.
    """
    if not cfg:
        return None
    cfg = validate.type(
        "common_config",
        cfg,
        buildbucket_pb.BuildbucketCfg.CommonConfig(),
    )
    topics = cfg.builds_notification_topics
    if type(topics) != "list<proto.Message<buildbucket.BuildbucketCfg.Topic>>":
        fail("bad builds_notification_topics: got %s, want list<proto.Message<buildbucket.BuildbucketCfg.Topic>>" % type(topics))
    return cfg

buildbucket = struct(
    notification_topic = _notification_topic,
    common_config = _common_config,
    validate_common_config = _validate_common_config,
)
