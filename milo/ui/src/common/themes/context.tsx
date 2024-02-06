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

import { PaletteMode, ThemeProvider } from '@mui/material';
import { ReactNode, createContext, useContext, useState } from 'react';

import { createLuciTheme } from './base';

export interface LuciThemeContext {
  mode: PaletteMode;
}

export const LuciThemeCtx = createContext<LuciThemeContext | null>(null);

interface LuciThemeSetterContext {
  setMode: (mode: PaletteMode) => void;
}

export const LuciThemeSetterCtx = createContext<LuciThemeSetterContext | null>(
  null,
);

interface LuciThemeProviderProps {
  readonly defaultMode: PaletteMode;
  readonly children: ReactNode;
}

export function LuciThemeProvider({
  defaultMode,
  children,
}: LuciThemeProviderProps) {
  const [mode, setMode] = useState<PaletteMode>(defaultMode);
  const theme = createLuciTheme(mode);

  return (
    <LuciThemeCtx.Provider
      value={{
        mode,
      }}
    >
      <LuciThemeSetterCtx.Provider
        value={{
          setMode: (currentMode: PaletteMode) => setMode(currentMode),
        }}
      >
        <ThemeProvider theme={theme}>{children}</ThemeProvider>
      </LuciThemeSetterCtx.Provider>
    </LuciThemeCtx.Provider>
  );
}

export function useSetLuciThemeMode() {
  const ctx = useContext(LuciThemeSetterCtx);

  if (!ctx) {
    throw new Error(
      'useSetLuciThemeMode can only be used in a LuciThemeProvider',
    );
  }

  return ctx.setMode;
}

export function useLuciThemeMode() {
  const ctx = useContext(LuciThemeCtx);

  if (!ctx) {
    throw new Error('useLuciThemeMode can only be used in a LuciThemeProvider');
  }

  return ctx.mode;
}
