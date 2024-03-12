import { Fragment } from 'react';

import { GerritClLink } from '@/common/components/gerrit_cl_link';
import { SourceSpec } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/invocation.pb';

import { GitilesCommitRow } from './gitiles_commit_row';

export interface SourceSpecSectionProps {
  readonly sourceSpec: SourceSpec;
}

export function SourceSpecSection({ sourceSpec }: SourceSpecSectionProps) {
  return (
    <>
      {sourceSpec.sources && (
        <>
          <table>
            <tbody>
              {sourceSpec.sources.gitilesCommit && (
                <GitilesCommitRow commit={sourceSpec.sources.gitilesCommit} />
              )}
              {sourceSpec.sources.changelists?.length > 0 && (
                <tr>
                  <td>Changelists:</td>
                  <td>
                    {sourceSpec.sources.changelists.map((cl, i) => (
                      <Fragment key={i}>
                        {i > 0 ? `, ` : ``}
                        <GerritClLink cl={cl} />
                      </Fragment>
                    ))}
                  </td>
                </tr>
              )}
              {sourceSpec.sources.isDirty && (
                <tr>
                  <td>Is Dirty:</td>
                  <td>Yes</td>
                </tr>
              )}
            </tbody>
          </table>
        </>
      )}
      {sourceSpec.inherit && (
        <p>
          This invocation inherits its sources from its including invocation.
        </p>
      )}
    </>
  );
}
