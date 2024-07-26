# Copyright 2024 The LUCI Authors.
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

"""Defines luci.custom_metric(...) rule."""

load("@stdlib//internal/graph.star", "graph")
load("@stdlib//internal/luci/common.star", "keys")
load("@stdlib//internal/lucicfg.star", "lucicfg")
load("@stdlib//internal/validate.star", "validate")

def _custom_metric(
        ctx,  # @unused
        name,
        predicates,
        extra_fields = None):
    """ Defines a custom metric for builds or builders.

    To add a custom metric, you need to first register it in buildbucket's service
    config specifying its name, the standard build metric it bases on and metric
    extra_fields.

    Args:
      ctx: the implicit rule context, see lucicfg.rule(...).
      name: custom metric name. It must be a pre-registered custom metric in
        buildbucket's service config.
      predicates: a list of predicate strings. Required.
        * If this is to report events of all builds under the builder, use the
          standard build metrics instead.
        * If this is to report events of all builds under the builder, but with
          additional metric extra_fields, copied from a build metadata, such as tags,
          then add a predicate for the metadata.
          e.g., "build.tags.get_value("key")!=\"\""

        Elements in the list are concatenated with AND during evaluation, meaning
        the builds must satisfy all predicates to reported to this custom metrics.
        But you could use "||" inside an element to accept a build that satisfys a
        portion of that predicate.

        Each element must be a boolean expression formatted in
        https://github.com/google/cel-spec. Current supported use cases are:
        * a build field have non-empty value, e.g.
          * "has(build.tags)"
          * "has(build.input.properties.out_key)"
        * a build string field matchs a value, e.g.
          * "string(build.output.properties.out_key) == \"out_val\""
          * "build.summary_markdown == \"failure\""
        * build ends with a specific status: "build.status.to_string()==\"INFRA_FAILURE\""
        * a specific element exists in a repeated field, e.g.
          * "build.input.experiments.exists(e, e==\"luci.buildbucket.exp\")"
          * "build.steps.exists(s, s.name==\"compile\")"
          * "build.tags.exists(t, t.key==\"os\")"
        * a build tag has a specific value: "build.tags.get_value(\"os\")==\"Linux\""

      extra_fields: a string dict describing how to generate metric field values.
        * Each key is a metric field.
        * Each element must be a string expression on how to generate that field,
          formatted in https://github.com/google/cel-spec. currently supports:
          * status string value: "build.status.to_string()"
          * build experiments: "build.experiments.to_string()"
          * value of a build string field, e.g.
            * string(build.input.properties.out_key)
          * a tag value: "build.tags.get_value(\"branch\")"
          * random string literal: "\"m121\""
        All the registered extra_fields for this metric in buildbucket's service config
        need to be add here.
        Additional metric extra_fields that are not listed in the registration in
        buildbucket's service config is allowed, but they will be ignored in
        metric reporting until being added to buildbucket's service config.
    """
    name = validate.string("name", name, required = True)
    key = keys.custom_metric(name)
    graph.add_node(key, props = {
        "name": name,
        "predicates": validate.str_list("predicates", predicates, required = True),
        "extra_fields": validate.str_dict("extra_fields", extra_fields, required = False),
    })
    return graph.keyset(key)

custom_metric = lucicfg.rule(impl = _custom_metric)
