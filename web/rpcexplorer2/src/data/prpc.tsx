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

// Descriptors holds all type information about RPC APIs exposed by a server.
export class Descriptors {
  private serviceMap = new Map<string, Map<string, Method>>;

  // TODO: Actually fetch.
  constructor() {
    this.serviceMap.set('service1', new Map<string, Method>([
      ['method1', new Method()],
      ['method2', new Method()],
    ]));
    this.serviceMap.set('service2', new Map<string, Method>([
      ['method3', new Method()],
      ['method4', new Method()],
    ]));
  }

  // Returns a list of RPC services exposed by a server.
  services(): string[] {
    return Array.from(this.serviceMap.keys());
  }

  // Returns a list of RPC methods exposed by a particular service.
  //
  // If there's no such service, returns null.
  methods(serviceName: string): string[] | null {
    const methods = this.serviceMap.get(serviceName);
    return methods !== undefined ? Array.from(methods.keys()) : null;
  }

  // Returns description of a concrete method.
  //
  // If there's no such service or such method, returns null.
  method(serviceName: string, methodName: string): Method | null {
    const methods = this.serviceMap.get(serviceName);
    if (methods !== undefined) {
      return methods.get(methodName) || null;
    }
    return null;
  }
}


// Method describes a single RPC method.
export class Method {
  // TODO
}


// Loads RPC API descriptors from the server.
export const loadDescriptors = async (): Promise<Descriptors> => {
  // TODO: Implement.
  return new Descriptors();
};
