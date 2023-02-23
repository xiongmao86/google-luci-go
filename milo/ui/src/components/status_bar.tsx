// Copyright 2023 The LUCI Authors.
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

import { css, keyframes } from '@emotion/react';

export interface Component {
  color: string;
  weight: number;
}

export interface StatusBarParams {
  readonly color: string;
  readonly isLoading: boolean;
}

const progressBarStripes = keyframes`
  0% {
    background-position: 1rem 0;
  }
  100% {
    background-position: 0 0;
  }
`;

const styles = ({ isLoading }: { isLoading: boolean }) => css`
  height: 5px;
  ${isLoading &&
  css`
    background-image: linear-gradient(
      45deg,
      rgba(255, 255, 255, 0.15) 25%,
      transparent 25%,
      transparent 50%,
      rgba(255, 255, 255, 0.15) 50%,
      rgba(255, 255, 255, 0.15) 75%,
      transparent 75%,
      transparent
    );
    background-size: 1rem 1rem;
    animation: ${progressBarStripes} 1s linear infinite;
  `}
`;

export function StatusBar({ color, isLoading }: StatusBarParams) {
  return <div css={styles({ isLoading })} style={{ backgroundColor: color }} />;
}
