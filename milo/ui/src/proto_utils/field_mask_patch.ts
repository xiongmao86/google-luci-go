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

import { FieldMask } from '@/proto/google/protobuf/field_mask.pb';

// Our pRPC servers do not consistently support the shorthand syntax for field
// masks. Patch the field mask JSON serialization method to use the object
// notation so Devs are not confused when the server failed to parse the JSON
// shorthand syntax.
FieldMask.toJSON = (message: FieldMask): string => {
  return {
    paths: message.paths.map((path) =>
      // This implementation mimics the behavior of `toSnakeCase` in
      // luci/common/proto/fieldmasks.go
      // See https://crrev.com/0961ad2e9d39015ab7a16ca654db51b3dc563c70/common/proto/fieldmasks.go#115
      path.replace(/[A-Z]/g, (letter) => `_${letter.toLowerCase()}`),
    ),
  } as unknown as string;
};
