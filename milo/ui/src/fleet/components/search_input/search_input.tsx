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

import SearchIcon from '@mui/icons-material/Search';
import { Chip, TextField, TextFieldProps } from '@mui/material';

export type SearchInputProps = TextFieldProps & {
  searchInput: React.RefObject<HTMLInputElement | null>;
  searchQuery: string;
  onChange: (event: React.ChangeEvent<HTMLInputElement>) => void;
  chipContents?: string[];
  onChipDelete?: () => void;
};

export const SearchInput = ({
  searchInput,
  searchQuery,
  onChange,
  style,
  chipContents,
  onChipDelete,
  ...textFieldProps
}: SearchInputProps) => {
  return (
    <div
      role="menu"
      tabIndex={0}
      style={{
        display: 'flex',
        alignItems: 'center',
        gap: 15,
        padding: '0 10px',
        ...style,
      }}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          searchInput.current?.focus();
        }
      }}
      onFocus={() => {
        searchInput.current?.focus();
      }}
      id="search"
    >
      <TextField
        {...textFieldProps}
        inputRef={searchInput}
        placeholder={textFieldProps.placeholder ?? 'search'}
        variant="standard"
        onChange={onChange}
        value={searchQuery}
        fullWidth
        // eslint-disable-next-line jsx-a11y/no-autofocus
        autoFocus
        autoComplete="off"
        onKeyDown={(e) => {
          textFieldProps.onKeyDown?.(e);
          if (e.defaultPrevented) {
            return;
          }
          e.stopPropagation();
          if (e.key === 'Backspace' && searchQuery === '' && onChipDelete) {
            onChipDelete();
          }
          if (
            e.key === 'Escape' ||
            e.key === 'ArrowDown' ||
            e.key === 'Enter' ||
            (e.key === 'j' && e.ctrlKey)
          ) {
            e.currentTarget.parentElement?.focus();
            e.preventDefault();
          }
        }}
        slotProps={{
          input: {
            startAdornment: (
              <>
                <SearchIcon sx={{ marginRight: '10px' }} />
                {chipContents?.map((content) => (
                  <Chip
                    key={content}
                    label={content}
                    sx={{ marginBottom: '5px', marginRight: '5px' }}
                  />
                ))}
              </>
            ),
            sx: {
              fontSize: 14,
            },
          },
        }}
      />
    </div>
  );
};
