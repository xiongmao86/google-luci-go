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

// Binary orchestrator provides a service with APIs to create, manage, and view builds.
// It is broadly comparable to Buildbucket although not intended to completely match it's functionality
// For example, it will schedule work and execute work separately, whereas today passing a task to Swarming causes it to be scheduled and executed
package main
