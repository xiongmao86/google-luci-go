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

base_metric_fields = {
    "build_created": ["experiments"],
    "build_started": ["experiments"],
    "build_completed": ["status", "experiments"],
    "build_scheduling_duration": ["experiments"],
    "build_cycle_duration": ["status", "experiments"],
    "build_run_duration": ["status", "experiments"],
    "builder_count": ["status"],
    "builder_max_age_scheduled": [],
    "builder_conseccutive_failure_count": ["status"],
}

def _validate_base(base):
    """ Validates the base.

    Args:
      base: the base to be validated.
    """
    base = validate.string("base", base, required = True)
    if base_metric_fields.get(base) != None:
        return base
    fail("invalid custom metric base %s" % (base))

def _get_field_expression(field):
    if field == "experiments":
        return "build.experiments.to_string()"
    if field == "status":
        return "build.status.to_string()"
    fail("invalid base metric field %s" % (field))

def _add_base_fields(
        base,  # @unused
        fields):
    """ Validates the fields then append base fields to it.

    Args:
      base: base of the custom metric.
      fields: a string map.
    """
    fields = validate.str_dict("fields", fields, required = False)
    for f in base_metric_fields[base]:
        if fields.get(f):
            continue
        fields[f] = _get_field_expression(f)
    return fields

def _custom_metric(
        ctx,  # @unused
        name,
        base,
        predicates,
        fields = None):
    """ Defines a custom metric for builds or builders.

    To add a custom metric, you need to first register it in buildbucket's service
    config specifying its name, the standard build metric it bases on and metric
    fields (including the base fields from the standard build metric).

    Args:
      ctx: the implicit rule context, see lucicfg.rule(...).
      name: custom metric name. It must be a pre-registered custom metric in
        buildbucket's service config.
      base: the standard build metric this metric bases on. The allowed values are:
        ["build_created", "build_started", "build_completed",
         "build_scheduling_duration", "build_scheduling_duration","build_cycle_duration",
         "builder_count", "builder_max_age_scheduled", "builder_conseccutive_failure_count"].
        Please see details from [here](https://source.chromium.org/chromium/infra/infra_superproject/+/main:infra/go/src/go.chromium.org/luci/buildbucket/appengine/internal/metrics/v2.go).
      predicates: a list of predicate strings. Required.
        * If this is to report events of all builds under the builder, use the
          standard build metrics instead.
        * If this is to report events of all builds under the builder, but with
          additional metric fields, copied from a build metadata, such as tags,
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

      fields: a string dict describing how to generate metric field values.
        * Each key is a metric field.
        * Each element must be a string expression on how to generate that field,
          formatted in https://github.com/google/cel-spec. currently supports:
          * status string value: "build.status.to_string()"
          * build experiments: "build.experiments.to_string()"
          * value of a build string field, e.g.
            * string(build.input.properties.out_key)
          * a tag value: "build.tags.get_value(\"branch\")"
          * random string literal: "\"m121\""
        All the registered fields for this metric in buildbucket's service config
        need to be add here. Except for the base fields from the standard build
        metrics, which will be added automatically. The base fields are:
        * build_created: ["experiments"]
        * build_started: ["experiments"]
        * build_completed: ["status", "experiments"]
        * build_scheduling_duration: ["experiments"]
        * build_run_duration: ["status", "experiments"]
        * build_cycle_duration: ["status", "experiments"]
        * builder_count: ["status"]
        * builder_max_age_scheduled: []
        * builder_conseccutive_failure_count: ["status"]
        Additional metric fields that are not listed in the registration in
        buildbucket's service config is allowed, but they will be ignored in
        metric reporting until being added to buildbucket's service config.
    """
    name = validate.string("name", name, required = True)
    base = _validate_base(base)
    key = keys.custom_metric(name)
    graph.add_node(key, props = {
        "name": name,
        "base": base,
        "predicates": validate.str_list("predicates", predicates, required = True),
        "fields": _add_base_fields(base, fields),
    })
    return graph.keyset(key)

custom_metric = lucicfg.rule(impl = _custom_metric)
