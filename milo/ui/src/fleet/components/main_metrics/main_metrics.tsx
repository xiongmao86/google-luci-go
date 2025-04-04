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

import styled from '@emotion/styled';
import { Alert, Button, Skeleton, Typography } from '@mui/material';
import { ReactElement } from 'react';

import { colors } from '@/fleet/theme/colors';
import { theme } from '@/fleet/theme/theme';

const Container = styled.div`
  padding: 16px 21px;
  gap: 28;
  border: 1px solid ${colors.grey[300]};
  border-radius: 4;
`;

const HAS_RIGHT_SIBLING_STYLES = {
  borderRight: `1px solid ${colors.grey[300]}`,
  marginRight: 15,
  paddingRight: 10,
};

export type Metric = {
  name: string;
  value?: number;
  total?: number;
  Icon?: ReactElement;
  onClick?: () => unknown;
};

export type MainMetricsProps = {
  loloMetrics: { title: string; metrics: Metric[] }[];
  errorMessage?: string;
  isLoading?: boolean;
};

// TODO: b/393624377 - Refactor this component to make it easier to test.
export function MainMetrics({
  loloMetrics,
  errorMessage,
  isLoading,
}: MainMetricsProps) {
  const getContent = () => {
    if (errorMessage) {
      return <Alert severity="error">{errorMessage}</Alert>;
    }

    return (
      <div
        css={{
          display: 'flex',
          maxWidth: 1100,
        }}
      >
        {loloMetrics.map(({ title, metrics }, i) => (
          <div
            key={'metrics' + title}
            css={{
              ...(i !== loloMetrics.length - 1 ? HAS_RIGHT_SIBLING_STYLES : {}),
              flexGrow: 0.2,
            }}
          >
            <Typography variant="subhead1">{title}</Typography>
            <div
              css={{
                display: 'flex',
                justifyContent: 'space-around',
                marginTop: 5,
                flexWrap: 'wrap',
              }}
            >
              {metrics.map((m) => (
                <SingleMetric
                  key={'single-metric' + title + m.name}
                  {...m}
                  loading={isLoading}
                />
              ))}
            </div>
          </div>
        ))}
      </div>
    );
  };

  return (
    <Container>
      <Typography variant="h4">Main metrics</Typography>
      <div css={{ marginTop: 24 }}>{getContent()}</div>
    </Container>
  );
}

type SingleMetricProps = Metric & {
  loading?: boolean;
};

export function SingleMetric({
  name,
  value,
  total,
  Icon,
  onClick,
  loading,
}: SingleMetricProps) {
  const percentage = total && typeof value !== 'undefined' ? value / total : -1;

  const renderPercent = () => {
    if (percentage < 0) return <></>;
    return loading ? (
      <Skeleton width={16} height={18} />
    ) : (
      <Typography variant="caption" color={colors.grey[700]}>
        {percentage.toLocaleString(undefined, {
          style: 'percent',
          maximumFractionDigits: 1,
          minimumFractionDigits: 0,
        })}
      </Typography>
    );
  };

  const content = (
    <>
      <Typography variant="body2">{name}</Typography>
      <div css={{ display: 'flex', gap: 4, alignItems: 'center' }}>
        {Icon && Icon}
        {loading ? (
          <Skeleton variant="text" width={34} height={36} />
        ) : (
          <>
            <Typography variant="h3">{value || 0}</Typography>
            {total ? (
              <Typography
                variant="caption"
                sx={{ textWrap: 'nowrap' }}
              >{` / ${total}`}</Typography>
            ) : (
              <></>
            )}
          </>
        )}
      </div>
      {renderPercent()}
    </>
  );

  if (onClick)
    return (
      <Button
        variant="text"
        sx={{
          marginRight: 'auto',
          display: 'block',
          textAlign: 'left',
          color: theme.palette.text.primary,
        }}
        onClick={onClick}
      >
        {content}
      </Button>
    );

  return <div css={{ marginRight: 'auto' }}>{content}</div>;
}
