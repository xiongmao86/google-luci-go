// Copyright 2024 The LUCI Authors.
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

package properties

// Instantiate generates a new empty State from this Registry.
//
// This will finalize the registry, preventing any new registrations.
//
// If opts is nil, this uses DefaultInstantiateOptions.
func (r *Registry) Instantiate(opts ...InstantiateOption) (*State, error) {
	o := loadInstOpts(opts)

	r.mu.Lock()
	r.final = true
	r.mu.Unlock()

	s := &State{
		registry:    r,
		outputState: make(map[string]codec, len(r.output)),
	}

	if len(o.notifyFuncs) > 0 {
		s.notify = func() {
			for _, fn := range o.notifyFuncs {
				fn(s.version.Add(1))
			}
		}
	}

	for namespace, reg := range r.output {
		s.outputState[namespace] = reg.makeCodec()
	}

	return s, s.parseInitialState(o.initialState, o.leftoverFields)
}
