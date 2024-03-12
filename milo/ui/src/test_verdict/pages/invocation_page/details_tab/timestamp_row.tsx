import { DateTime } from 'luxon';

import { Timestamp } from '@/common/components/timestamp';

export interface TimestampRowProps {
  readonly label: string;
  readonly dateISO?: string;
}

export function TimestampRow({ label, dateISO }: TimestampRowProps) {
  return (
    <tr>
      <td>{label}:</td>
      <td>
        {dateISO ? <Timestamp datetime={DateTime.fromISO(dateISO)} /> : 'N/A'}
      </td>
    </tr>
  );
}
