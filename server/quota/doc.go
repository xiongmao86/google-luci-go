// Copyright 2022 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package quota provides an implementation for server quotas which are backed
// by Redis.
//
// Rationale
//
// Quotas are a way to restrict shared resource consumption in order to provide
// fairness and prevent abuse. The quota library implements a way to configure
// and track resource limits for users for application-specific resources.
//
// We intend that this library be a 'good enough' implementation that it can
// serve the needs of many (if not all) LUCI services and provide additional
// common benefits (logging, metrics, administration API/UI) so that each
// individual service doesn't need to re-invent these mechanisms.
//
// The current implementation is based on Redis and is fully synchronous.
// There's a possibility in the future that we could extend the implementation
// to other datastores or to allow the application to make a tradeoff between
// accuracy and latency.
//
// Logical Model
//
// There are 2 different types of entities managed by the quota libary: Policies
// and Accounts. The library provides a variety of Operations which all work in
// terms of these entities.
//
// A Policy has an application-specific identifier (ASI) as its name Name and
// stores a numeric Default, Limit and Replenishment and ReplenishmentInterval.
//
// Policies are grouped together and versioned atomically under a
// 'Policy namespace'. The quota library allows many versions of a given Policy
// namespace to exist simultaneously, to allow easier config updates/rollouts.
//
// Accounts hold the balance of a specific owning identity for a specific
// resource. They contain the 'current balance', the 'last update time', and the
// 'last applied policy' (because the Policy which applies to particular
// individual could change over time, e.g. moving a given user from 'anonymous'
// to 'administrator' Policies). The last applied policy is just used for
// debugging/administrative purposes (e.g. providing a sensible "reset quota"
// button).
//
// Operations combined a Policy with an Account in one of a few pre-defined
// ways:
//   * Delta - make a positive or negative adjustment to an Account balance
//     constrained by a Policy.
//   * Reset - set the Account balance to one of the constants in the Policy
//     (i.e. Default, Zero or Limit).
//   * Set - set the Account balance to an arbitrary value (optional Policy
//     will cap the value)
//
// Administration
//
// TBD
//
// Application-specific identifiers (ASIs)
//
// The quota library has several application-specific identifiers (ASIs). These
// ASIs end up ~verbatim in Redis as row keys. This means that your storage
// costs and lookup performance will be proportional to their length.
//
// The quota libary reserves the character "~" for partitioning ASIs when
// synthesizing a full redis key.
//
// Additionally, two characters will be treated specially as a convention:
//   * "|" is available to separate sections within an ASI.
//   * "{", if the first character in an ASI section, indicates that the
//     remainder of that section is encoded with ascii85 (an encoding which
//     conveniently excludes "~", "|", and "{"). Functions in this library
//     which attempt to do this interpretation will return the raw string
//     instead of failing (e.g. if you had `{z` in a section, it would be
//     returned as `{z` rather than as an error).
//
// The quota library provides functions to encode/decode a series of arbitrary
// section strings to/from a single string.
//
// See "Recommended key formats" below for suggested ASI patterns.
//
// Recommended key formats
//
// Naming is hard :). Here's a schema for the various ASIs which may work for
// you, or at least provide inspiration for a scheme that you like.
//
// Terms:
//   * app - A short identifier for the application that the object belongs to
//     (e.g. "cv", "bb", "rdb", etc.). The application prefix allows multiple
//     components (e.g. pRPC services) within the same quota storage to express
//     policies/accounts without collision.
//   * domain - A domain which this object covers. Could be a luci project, global,
//     or any other large-scale domain.
//   * where - Description of where the resource is which this policy constrains
//     (e.g. a builder, CQ group, Service.RPCName, etc.)
//   * what - Description for what kind of resource this policy constrains (e.g.
//     qps, time used, cost, count, etc.)
//   * who - The identity which owns this account balance. (e.g. a user account,
//     a group (i.e. collective ownership), a project, etc.)
//   * description - A descriptive name which indicates who this policy
//     applies to (group name, user name, "default", etc.) or other identifying
//     meaning for this policy. Frequently (but not always) this string is
//     specified wholly or partially by the users configuring the application
//     and the description is something that makes sense to them, not
//     necessarially the application owners.
//
// Policy namespace: "app|domain"
// Why: Policy namespaces are atomically written when the set of policies to use
// changes (e.g. when ingesting new configuration files from LUCI Config for
// specific project, or for the service itself).
//
// Policy name: "where|what|description"
// Why: Recall that policy names are already namespaced and so implicitly have
// "app|domain" in front of them. We may need a 'where' because a given
// application manages many resource groups for users (e.g. many CQ groups in
// a LUCI project, many RPCs on a service, many buckets and/or builders in
// Buildbucket, etc.). The policy also will apply to a single 'kind' of resource
// (qps, memory usage, cost, whatever). Finally, users will have many different
// policies for this combination of attributes, usually selected as an
// application-specific function of the identity of the account attempting to do
// the Operation.
//
// Account name: "app|domain|where|what|who"
// Why: Accounts hold the current balance of a specific resource type at
// a certain location, and so "app|domain|where|what" makes sense. This is then
// combined with the specific identity (or group, for collective quotas) which
// owns this balance.
//
// Access control and Administration
//
// The quota library also implements an administration service. Access via this
// service is granted via realm permissions:
//   * quota.accounts.read - Allows reading single accounts
//     binding context:
//       * appID - the short application ID as supplied to
//         quota.RegisterApplication or quota.ApplicationOptions.Register
//       * resourceType - the application specific resource type.
//       * namespace - the application specific account namespace.
//   * quota.accounts.list - Allows listing accounts
//     binding context:
//       * appID - the short application ID as supplied to
//         quota.RegisterApplication or quota.ApplicationOptions.Register
//       * resourceType - the application specific resource type.
//   * quota.accounts.write - Allows modifying accounts. Note that this only
//     applies to resourceTypes which the application itself has indicated can
//     be manually administered.
//     binding context:
//       * appID - the short application ID as supplied to
//         quota.RegisterApplication or quota.ApplicationOptions.Register
//       * resourceType - the application specific resource type.
//       * namespace - the application specific account namespace.
//   * quota.policies.read - Allows reading policy contents.
//     binding context:
//       * appID - the short application ID as supplied to
//         quota.RegisterApplication or quota.ApplicationOptions.Register
//   * quota.policies.load - Allows loading new policy contents.
//     binding context:
//       * appID - the short application ID as supplied to
//         quota.RegisterApplication or quota.ApplicationOptions.Register
//       * manual_version - Set to "t" if the user is attempting to load policy
//         configuration with a manual version set. Otherwise this context item
//         is omitted.
//
// If these permissions are granted in @internal:<service deployment>, those
// permissions will apply to ALL realms handled by this service.
//
// Implementation notes
//
// TBD
package quota
