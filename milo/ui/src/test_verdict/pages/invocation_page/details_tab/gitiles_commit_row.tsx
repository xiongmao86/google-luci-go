import { getGitilesCommitURL } from '@/common/tools/gitiles_utils';
import { GitilesCommit } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/common.pb';

export interface GitilesCommitRowProps {
  readonly commit: GitilesCommit;
}

export function GitilesCommitRow({ commit }: GitilesCommitRowProps) {
  const gitilesCommit = {
    host: commit.host,
    project: commit.project,
    id: commit.commitHash,
    ref: commit.ref,
    position: commit.position,
  };
  return (
    <tr>
      <td>Revision:</td>
      <td>
        <a
          href={getGitilesCommitURL(gitilesCommit)}
          target="_blank"
          rel="noreferrer"
        >
          {`${commit.ref} CP #${commit.position}`}
        </a>
      </td>
    </tr>
  );
}
