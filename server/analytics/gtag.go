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

package analytics

import (
	"context"
	"fmt"
	"html/template"
	"regexp"
)

var rGA4Allowed = regexp.MustCompile(`G-[A-Z0-9]+`)

// GTagSnippet returns an HTML snippet for Google Analytics 4.
// If the module is not initialized or no measurement id is given,
// it will return an empty html template.
func GTagSnippet(ctx context.Context) (template.HTML, error) {
	var measurementID string
	if v := ctx.Value(theAnalyticsIDKey); v != nil {
		measurementID = v.(string)
	}

	if measurementID == "" {
		return "", nil
	}

	if !rGA4Allowed.MatchString(measurementID) {
		return "", fmt.Errorf("the GA4 measurement id %s does not match G-[A-Z0-9]+", measurementID)
	}

	return template.HTML(
		fmt.Sprintf(`
			<!-- Global site tag (gtag.js) - Google Analytics -->
			<script async src="https://www.googletagmanager.com/gtag/js?id=%s"></script>
			<script>
			window.dataLayer = window.dataLayer || [];
			function gtag(){dataLayer.push(arguments);}
			gtag('js', new Date());

			gtag('config', '%s');
			</script>`,
			template.JSEscapeString(measurementID),
			template.JSEscapeString(measurementID),
		),
	), nil
}
