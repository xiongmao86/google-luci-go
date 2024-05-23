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

package artifacts

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/bigquery"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"google.golang.org/api/iterator"
)

type HashRow struct {
	PassingHash int64
}

func GetPassingHashes(ctx context.Context, client *bigquery.Client, realm string, testID string, artifactID string, numPassesToCompare int32) ([]int64, error) {
	passingHashes := []int64{}
	project, _, _ := strings.Cut(realm, ":")
	start := time.Now()
	q := client.Query(`
	with passes as (
		SELECT
				content
			FROM
				` + "`luci-resultdb.internal.text_artifacts`" + `
			WHERE
				DATE(partition_time) >= DATE_SUB(CURRENT_DATE(), INTERVAL 1 DAY)
				AND project = @project
				AND test_id = @testID
				AND artifact_shard LIKE @artifactShard
				AND test_status = 'PASS'
			LIMIT @numPassesToCompare)
	 SELECT
		distinct farm_fingerprint(regexp_replace(line, r'(?:(?:(Sat|Sun|Mon|Tue|Wed|Thu|Fri|Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec|UTC|PDT|PST)[,\s]+))|(?:(?:([A-Fa-f0-9]{1,4}::?){1,7}[A-Fa-f0-9]{1,4}))|(?:(?:([A-Fa-f0-9]{2}[:-]){5}[A-Fa-f0-9]{2}))|(?:(?:https?\:\S*))|(?:(?:\/[user|usr|tmp|dev|home|run|devices|lib|root]+\/\S*))|(?:(?:chromeos\d+-row\d+-\S*|chrome-bot@\S*))|(?:(?:SSID=\S*))|(?:(?:hexdump\(len=.*))|(?:(?:\w{32,}))|(?:(?:0x[A-Fa-f0-9]+|[A-Fa-f0-9x]{8,}|[A-Fa-f0-9]{4,}[\-\_\'\]+|\:[A-Fa-f0-9]{4,}))|(?:(?:(-)?[0-9]+))', '')) as PassingHash
	 FROM
		UNNEST((
			SELECT
				SPLIT(string_agg(content,'\n'), '\n') AS lines
			FROM
				passes)) line
`)
	q.Parameters = []bigquery.QueryParameter{
		{Name: "project", Value: project},
		{Name: "testID", Value: testID},
		{Name: "artifactShard", Value: fmt.Sprintf("%s:%%", artifactID)},
		{Name: "numPassesToCompare", Value: numPassesToCompare},
	}
	// Execute the query.
	it, err := q.Read(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "BQ read").Err()
	}
	// Iterate through the results.
	for {
		var row HashRow
		err := it.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, errors.Annotate(err, "fetching BQ row").Err()
		}
		passingHashes = append(passingHashes, row.PassingHash)
	}
	logging.Debugf(ctx, "passing hashes query took %v", time.Since(start))
	return passingHashes, nil
}
