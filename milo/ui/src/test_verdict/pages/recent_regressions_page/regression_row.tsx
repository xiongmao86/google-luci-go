import {
  Box,
  Link,
  TableCell,
  TableRow,
  Tooltip,
  TooltipProps,
  styled,
  tooltipClasses,
} from '@mui/material';
import { arc, pie } from 'd3';

const HtmlTooltip = styled(({ className, ...props }: TooltipProps) => (
  <Tooltip {...props} classes={{ popper: className }} />
))(() => ({
  [`& .${tooltipClasses.arrow}`]: {
    color: '#f5f5f9',
    '&::before': {
      backgroundColor: 'white',
      border: '1px solid #dadde9',
    },
  },
  [`& .${tooltipClasses.tooltip}`]: {
    backgroundColor: 'white',
    color: 'rgba(0, 0, 0, 0.87)',
    maxWidth: 600,
    fontWeight: 400,
    fontSize: '0.9rem',
    border: '1px solid #dadde9',
    boxShadow: '0px 5px 8px -3px rgba(0,0,0,0.73)',
  },
}));

const pieGenerator = pie<
  unknown,
  {
    name: string;
    value: number;
  }
>()
  .value((d) => d.value)
  .sort(null);
const arcPathGenerator = arc();

export interface RegressionRowProps {
  readonly startTime: string;
  readonly branchRef: string;
  readonly blamelist: string;
  readonly total: number;
  readonly failureRates: {
    readonly after: number;
    readonly before: number;
    readonly delta: number;
  };
  readonly failureDelta: {
    readonly large: number;
    readonly medium: number;
    readonly small: number;
  };
  readonly currentFailureRate: {
    readonly large: number;
    readonly medium: number;
    readonly small: number;
  };
  readonly sampleTestId: string;
}

export function RegressionRow({
  startTime,
  branchRef,
  blamelist,
  total,
  failureRates,
  failureDelta,
  currentFailureRate,
  sampleTestId,
}: RegressionRowProps) {
  const data = [
    {
      color: 'var(--failure-color)',
      name: 'Failing (>95% failure rate)',
      value: currentFailureRate.large,
    },
    {
      color: 'var(--warning-color)',
      name: 'Mixed (5~95% failure rate)',
      value: currentFailureRate.medium,
    },
    {
      color: 'var(--success-color)',
      name: 'Passing (>5% failure rate)',
      value: currentFailureRate.small,
    },
  ];
  const arcs = pieGenerator(data).map((p) =>
    arcPathGenerator({
      innerRadius: 4,
      outerRadius: 9,
      startAngle: p.startAngle,
      endAngle: p.endAngle,
    }),
  );

  let deltaColor = 'var(--success-color)';
  if (failureRates.delta >= 0.2) {
    deltaColor = 'var(--warning-color)';
  }
  if (failureRates.delta > 0.5) {
    deltaColor = 'var(--failure-color)';
  }

  return (
    <TableRow>
      <TableCell>{startTime}</TableCell>
      <TableCell>
        <Link>{branchRef}</Link>
      </TableCell>
      <TableCell>
        <Link>{blamelist}</Link>
      </TableCell>
      <TableCell>{total}</TableCell>
      <TableCell align="center">
        {Math.round(failureRates.after * 100)}%
      </TableCell>
      <TableCell align="center">
        {Math.round(failureRates.before * 100)}%
      </TableCell>
      <TableCell align="center" css={{ color: deltaColor }}>
        {Math.round(failureRates.delta * 100)}%
      </TableCell>
      <TableCell align="center">
        {failureDelta.large ? failureDelta.large : ''}
      </TableCell>
      <TableCell align="center">
        {failureDelta.medium ? failureDelta.medium : ''}
      </TableCell>
      <TableCell align="center">
        {failureDelta.small ? failureDelta.small : ''}
      </TableCell>
      <TableCell align="center" sx={{ padding: 0 }}>
        <HtmlTooltip
          title={
            <Box>
              <b>The test variants broken down by their recent failure rate:</b>
              <table>
                <thead>
                  <tr>
                    <th align="left">Failure Rate</th>
                    <th>Count</th>
                  </tr>
                </thead>
                <tbody>
                  <tr css={{ color: 'var(--failure-color)' }}>
                    <td width="100px">
                      <b>{'>95%:'}</b>
                    </td>
                    <td>{currentFailureRate.large}</td>
                  </tr>
                  <tr css={{ color: 'var(--warning-color)' }}>
                    <td>
                      <b>{'5~95%:'}</b>
                    </td>
                    <td>{currentFailureRate.medium}</td>
                  </tr>
                  <tr css={{ color: 'var(--success-color)' }}>
                    <td>
                      <b>{'<5%:'}</b>
                    </td>
                    <td>{currentFailureRate.small}</td>
                  </tr>
                </tbody>
              </table>
            </Box>
          }
        >
          <svg
            viewBox="-10 -10 20 20"
            width="35px"
            height="35px"
            css={{ transform: 'translateY(2px)' }}
          >
            <g>
              {arcs.map((arc, i) => {
                return <path key={i} d={arc!} fill={data[i].color} />;
              })}
            </g>
          </svg>
        </HtmlTooltip>
      </TableCell>
      <TableCell>
        <Link>history</Link>
      </TableCell>
      <TableCell>{sampleTestId}</TableCell>
    </TableRow>
  );
}
