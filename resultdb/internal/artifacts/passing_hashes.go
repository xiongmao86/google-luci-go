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
	"regexp"

	"cloud.google.com/go/bigquery"
	"github.com/dgryski/go-farm"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/auth/realms"
)

// normalizeRegex is a regex to normalize a log line by removing things that are likely to change between test runs, like timestamps, numbers, ip addresses, tmp file names, etc
var normalizePattern = `(?:(?:(Sat|Sun|Mon|Tue|Wed|Thu|Fri|Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec|UTC|PDT|PST)[,\s]+))|(?:(?:([A-Fa-f0-9]{1,4}::?){1,7}[A-Fa-f0-9]{1,4}))|(?:(?:([A-Fa-f0-9]{2}[:-]){5}[A-Fa-f0-9]{2}))|(?:(?:https?\:\S*))|(?:(?:\/[user|usr|tmp|dev|home|run|devices|lib|root]+\/\S*))|(?:(?:chromeos\d+-row\d+-\S*|chrome-bot@\S*))|(?:(?:SSID=\S*))|(?:(?:hexdump\(len=.*))|(?:(?:\w{32,}))|(?:(?:0x[A-Fa-f0-9]+|[A-Fa-f0-9x]{8,}|[A-Fa-f0-9]{4,}[\-\_\'\]+|\:[A-Fa-f0-9]{4,}))|(?:(?:(-)?[0-9]+))`
var normalizeRegex = regexp.MustCompile(normalizePattern)

type HashRow struct {
	PassingHash int64
}

func FetchPassingHashes(ctx context.Context, client *bigquery.Client, realm string, testID string, artifactID string, numPassesToCompare int32) (map[int64]struct{}, error) {
	project, _ := realms.Split(realm)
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
		AND STARTS_WITH(artifact_shard, @artifactShardPrefix)
		AND test_status = 'PASS'
		LIMIT @numPassesToCompare)
		SELECT
		distinct farm_fingerprint(regexp_replace(line, r'` + normalizePattern + `', '')) as PassingHash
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
		{Name: "artifactShardPrefix", Value: fmt.Sprintf("%s:", artifactID)},
		{Name: "numPassesToCompare", Value: numPassesToCompare},
	}
	// Execute the query.
	it, err := q.Read(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "BQ read").Err()
	}
	// Iterate through the results.
	passingHashes := map[int64]struct{}{}
	for {
		var row HashRow
		err := it.Next(&row)
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, errors.Annotate(err, "fetching BQ row").Err()
		}
		passingHashes[row.PassingHash] = struct{}{}
	}
	return passingHashes, nil
}

// HashLine calculates a hash for a line of a log file.
// It first normalizes the line to increase the probablility that it will match in two different test runs (e.g. removing timestamps).
// It uses the farm.Fingerprint64 hash as it needs to match the hash done in BigQuery above.
func HashLine(line string) int64 {
	normalized := normalizeRegex.ReplaceAllString(line, "")
	return int64(farm.Fingerprint64([]byte(normalized)))
}
