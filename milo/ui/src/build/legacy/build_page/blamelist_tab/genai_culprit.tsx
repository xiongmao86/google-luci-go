import {
  Link,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
} from '@mui/material';
import { Link as RouterLink } from 'react-router';

import { GenAiSuspect } from '@/proto/go.chromium.org/luci/bisection/proto/v1/genai.pb';

export interface GenAiCulpritProps {
  readonly bbid: string;
  readonly suspect?: GenAiSuspect;
}

export function GenAiCulprit({ bbid, suspect }: GenAiCulpritProps) {
  if (!suspect || !bbid) {
    return <></>;
  }

  if (
    ![
      'Confirmed Culprit',
      'Verification Scheduled',
      'Under Verification',
    ].includes(suspect!.verificationDetails!.status)
  ) {
    return <></>;
  }

  return (
    <>
      <div css={{ padding: '0px 5px 15px 10px' }}>
        <Table className="genai-table" size="small">
          <TableHead>
            <TableRow>
              <TableCell width={150}>Verification status</TableCell>
              <TableCell>Suspect identified by AI Analysis</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            <TableRow>
              <TableCell>
                <Link
                  component={RouterLink}
                  // TODO: handle the case where the first failed build does not exist
                  // in LUCI Bisection; currently, this link will navigate to a page
                  // that will display an error alert
                  to={`/ui/bisection/analysis/b/${bbid}`}
                >
                  {suspect?.verificationDetails?.status}
                </Link>
              </TableCell>
              <TableCell>
                <Link
                  href={suspect!.reviewUrl}
                  target="_blank"
                  rel="noreferrer"
                  underline="always"
                >
                  {suspect!.reviewTitle}
                </Link>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </>
  );
}
