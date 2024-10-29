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

describe('FieldMask', () => {
  describe('JSON serialization', () => {
    it('can convert camel case to snake case', () => {
      const srcMsg = FieldMask.fromPartial({
        paths: ['fieldA', 'fieldB', 'yetAnotherField'],
      });
      const json = FieldMask.toJSON(srcMsg);
      expect(json).toEqual({
        paths: ['field_a', 'field_b', 'yet_another_field'],
      });
    });

    it('does not insert _ in front of numbers', () => {
      const srcMsg = FieldMask.fromPartial({
        paths: ['field1', 'field2', 'camelCaseField'],
      });
      const json = FieldMask.toJSON(srcMsg);
      expect(json).toEqual({
        paths: ['field1', 'field2', 'camel_case_field'],
      });
    });

    it('supports a mix of camel case and snake cases', () => {
      const srcMsg = FieldMask.fromPartial({
        paths: ['snake_case_field', 'camelCaseField'],
      });
      const json = FieldMask.toJSON(srcMsg);
      expect(json).toEqual({
        paths: ['snake_case_field', 'camel_case_field'],
      });
    });

    it('supports field path', () => {
      const srcMsg = FieldMask.fromPartial({
        paths: [
          'aPath.toMy.propertyField',
          'another_path.to_yet.another_field',
        ],
      });
      const json = FieldMask.toJSON(srcMsg);
      expect(json).toEqual({
        paths: [
          'a_path.to_my.property_field',
          'another_path.to_yet.another_field',
        ],
      });
    });
  });
});
