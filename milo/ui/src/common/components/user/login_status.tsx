// Copyright 2022 The LUCI Authors.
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

import Avatar from '@mui/material/Avatar';
import Typography from '@mui/material/Typography';

import { ANONYMOUS_IDENTITY } from '@/common/api/auth_state';

import { LoginButton } from './login_button';
import { LogoutButton } from './logout_button';

export interface LoginStatusProps {
  readonly identity?: string;
  readonly email?: string;
  readonly picture?: string;
}

export const LoginStatus = ({ identity, email, picture }: LoginStatusProps) => {
  if (!identity || identity === ANONYMOUS_IDENTITY) {
    return <LoginButton />;
  }

  return (
    <>
      <Typography sx={{ ml: 1 }}>{email}</Typography>
      <Avatar aria-label="avatar" sx={{ mx: 1 }} alt={email} src={picture} />
      <LogoutButton />
    </>
  );
};
