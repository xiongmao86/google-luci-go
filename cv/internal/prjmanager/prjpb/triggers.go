// Copyright 2023 The LUCI Authors.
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

package prjpb

import (
	"go.chromium.org/luci/cv/internal/prjmanager/copyonwrite"
)

// COWTriggerCLs copy-on-write modifies TriggerCLs.
func (p *PState) COWTriggerCLs(m func(*TriggerCL) *TriggerCL, toAdd []*TriggerCL) ([]*TriggerCL, bool) {
	in := cowTriggerCLs(p.GetTriggerCls())
	out, updated := copyonwrite.Update(in, triggerCLModifier(m), cowTriggerCLs(toAdd))
	return []*TriggerCL(out.(cowTriggerCLs)), updated
}

func triggerCLModifier(f func(*TriggerCL) *TriggerCL) copyonwrite.Modifier {
	if f == nil {
		return nil
	}
	return func(v any) any {
		if v := f(v.(*TriggerCL)); v != nil {
			return v
		}
		return copyonwrite.Deletion
	}
}

type cowTriggerCLs []*TriggerCL

// It's important that TriggerCLs are always sorted.
var _ copyonwrite.SortedSlice = cowTriggerCLs(nil)

func (c cowTriggerCLs) At(index int) any {
	return c[index]
}

func (c cowTriggerCLs) Append(v any) copyonwrite.Slice {
	return append(c, v.(*TriggerCL))
}

func (c cowTriggerCLs) CloneShallow(length int, capacity int) copyonwrite.Slice {
	r := make(cowTriggerCLs, length, capacity)
	copy(r, c[:length])
	return r
}

func (c cowTriggerCLs) LessElements(a any, b any) bool {
	return a.(*TriggerCL).GetClid() < b.(*TriggerCL).GetClid()
}

func (c cowTriggerCLs) Len() int               { return len(c) }
func (c cowTriggerCLs) Less(i int, j int) bool { return c[i].GetClid() < c[j].GetClid() }
func (c cowTriggerCLs) Swap(i int, j int)      { c[i], c[j] = c[j], c[i] }
