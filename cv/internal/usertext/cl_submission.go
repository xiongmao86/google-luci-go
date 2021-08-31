// Copyright 2021 The LUCI Authors.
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

package usertext

import (
	"fmt"
	"strings"
)

func SFormatCLSubmissions(cls []int64) (string, error) {
	var sb strings.Builder
	var err error
	switch len(cls) {
	case 0:
		err = tmplCLsSubmitted.Execute(&sb, map[string]interface{}{
			"Pre":  "No ",
			"Post": "",
		})
	case 1:
		err = tmplOneCLSubmitted.Execute(&sb, map[string]interface{}{
			"CL": cls[0],
		})
	default:
		err = tmplCLsSubmitted.Execute(&sb, map[string]interface{}{
			"Pre":  "",
			"Post": listify(cls),
		})
	}
	return sb.String(), err
}

func listify(cls []int64) string {
	var sb strings.Builder
	for i, v := range cls {
		if i == len(cls)-1 && len(cls) > 1 {
			sb.WriteString(" and ")
		} else if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(fmt.Sprintf("%d", v))
	}
	sb.WriteString(" ")
	return sb.String()
}

var tmplOneCLSubmitted = tmplMust(`
CL {{.CL}} submitted successfully.
`)
var tmplCLsSubmitted = tmplMust(`
{{.Pre -}} CLs {{.Post -}} submitted successfully.
`)
