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

import {
  Cancel,
  CheckCircle,
  ChevronRight,
  Close,
  Search,
  Warning,
} from '@mui/icons-material';
import {
  Box,
  Dialog,
  DialogContent,
  FormControl,
  InputAdornment,
  LinearProgress,
  Link,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Tooltip,
  TooltipProps,
  styled,
  tooltipClasses,
} from '@mui/material';
import { useState } from 'react';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants/view';
import {
  ExpandableEntry,
  ExpandableEntryBody,
  ExpandableEntryHeader,
} from '@/generic_libs/components/expandable_entry';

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

export function HistoryPage() {
  const [showOverlay, setShowOverlay] = useState(true);

  return (
    <>
      <PageMeta
        selectedPage={UiPage.TestHistory}
        title="changepoint"
        project="chromium"
      ></PageMeta>

      <Dialog
        open={showOverlay}
        onClose={() => setShowOverlay(false)}
        maxWidth={false}
        fullWidth
        disableScrollLock
        sx={{
          '& .MuiDialog-paper': {
            margin: 0,
            maxWidth: '100%',
            width: '100%',
            maxHeight: '60%',
            height: '60%',
            position: 'absolute',
            bottom: 0,
            borderRadius: 0,
          },
        }}
      >
        <DialogContent sx={{ padding: 0 }}>
          <Box>
            <Box
              sx={{
                lineHeight: '20px',
                backgroundColor: 'var(--block-background-color)',
                fontWeight: 'bold',
                borderTop: '1px solid var(--divider-color)',
                paddingLeft: '4px',
              }}
            >
              <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 24px' }}>
                <Box>
                  <table>
                    <tbody>
                      <tr>
                        <td>Branch:</td>
                        <td css={{ fontWeight: 400 }}>
                          <Link>refs/heads/main</Link>
                        </td>
                      </tr>
                      <tr>
                        <td>Test ID:</td>
                        <td css={{ fontWeight: 400 }}>
                          {
                            'ninja://chrome/test:browser_tests/PrintManagementAppIntegrationTest.PrintManagementAppInLauncher/All.Regular_Crosapi'
                          }
                        </td>
                      </tr>
                      <tr>
                        <td>Variant:</td>
                        <td css={{ fontWeight: 400 }}>
                          builder=linux-chromeos-rel; test_suite=browser_tests;
                          os=Ubuntu-22.04;
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </Box>
                <Box
                  title="press esc to close the test variant details table"
                  onClick={() => setShowOverlay(false)}
                >
                  <Close
                    css={{
                      color: 'red',
                      cursor: 'pointer',
                      verticalAlign: 'bottom',
                      paddingBottom: '4px',
                    }}
                  />
                </Box>
              </Box>
            </Box>
            <Box
              sx={{
                display: 'grid',
                gridTemplateColumns:
                  '70px 70px 120px 24px 24px 200px 200px 200px 1fr',
                gridGap: '5px',
                lineHeight: '30px',
                backgroundColor: 'var(--block-background-color)',
                fontWeight: 'bold',
                borderTop: '1px solid var(--divider-color)',
                borderBottom: '1px solid var(--divider-color)',
              }}
            >
              <Box sx={{ paddingLeft: '5px' }}>Segments</Box>
              <Box sx={{ paddingLeft: '5px' }}>Commit</Box>
              <Box sx={{ paddingLeft: '5px' }}>Time</Box>
              <Box>
                <ChevronRight
                  sx={{
                    verticalAlign: 'bottom',
                    paddingBottom: '4px',
                    color: 'black',
                  }}
                />{' '}
              </Box>
              <Box sx={{ paddingLeft: '7px' }}>S</Box>
              <Box>Invocation</Box>
              <Box>Bugs</Box>
              <Box>Changelists</Box>
              <Box></Box>
            </Box>
            <Box
              sx={{
                display: 'grid',
                gridTemplateColumns: '70px 120px 1fr',
                gridGap: '5px',
              }}
            >
              <Box sx={{ position: 'relative' }}>
                <Box
                  sx={{
                    position: 'absolute',
                    width: '24px',
                    left: '12px',
                    top: '0px',
                    height: '136px',
                    border: '1px solid var(--success-color)',
                    backgroundColor: 'var(--success-bg-color)',
                  }}
                ></Box>
                <Box
                  sx={{
                    position: 'absolute',
                    width: '24px',
                    left: '12px',
                    top: '140px',
                    height: '1200px',
                    border: '1px solid var(--failure-color)',
                    backgroundColor: 'var(--failure-bg-color)',
                  }}
                ></Box>
                <HtmlTooltip
                  arrow
                  placement="right-start"
                  title={
                    <Box>
                      <table>
                        <tbody>
                          <tr>
                            <td colSpan={2}>
                              <b>
                                Change point has 99% chance of occurring in:
                              </b>
                            </td>
                          </tr>
                          <tr>
                            <td>Commits:</td>
                            <td>
                              <Link>1201109..1194008</Link>
                            </td>
                          </tr>
                          <tr>
                            <td>Time Range:</td>
                            <td>2023-09-25 02:00 ~ 2023-09-09 02:00</td>
                          </tr>
                        </tbody>
                      </table>
                    </Box>
                  }
                >
                  <Box
                    sx={{
                      position: 'absolute',
                      width: '16px',
                      left: '40px',
                      top: '96px',
                      height: '1200px',
                      border: '1px solid var(--canceled-color)',
                      backgroundColor: 'var(--canceled-bg-color)',
                    }}
                  ></Box>
                </HtmlTooltip>
              </Box>
              <Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1203521</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765318823599756182</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1203513</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765318823599756182</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1203186</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765318823599756182</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1203489</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765318823599756182</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1201109</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765318823599756182</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1201105</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765318823599756106</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1201093</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <Cancel className="unexpected" />
                        </Box>
                        <Box>
                          <Link>build-8765318823599756257</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1201062</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765342811017208433</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1201089</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765371995524775537</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>1201090</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <CheckCircle className="expected" />
                        </Box>
                        <Box>
                          <Link>build-8765395626418313377</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                {Array(10)
                  .fill(0)
                  .map((_, i) => (
                    <Box
                      key={i}
                      sx={{
                        display: 'grid',
                        gridTemplateColumns: '70px 120px 1fr',
                        gridGap: '5px',
                      }}
                    >
                      <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                        <Link>{1201090 - 3 * i}</Link>
                      </Box>
                      <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                        2020-12-12 12:00
                      </Box>
                      <ExpandableEntry expanded={false}>
                        <ExpandableEntryHeader onToggle={() => {}}>
                          <Box
                            sx={{
                              display: 'grid',
                              gridTemplateColumns: '24px 400px 1fr',
                              gridGap: '5px',
                            }}
                          >
                            <Box>
                              <CheckCircle className="expected" />
                            </Box>
                            <Box>
                              <Link>build-876539562641{8313377 - 16 * i}</Link>
                            </Box>
                          </Box>
                        </ExpandableEntryHeader>
                        <ExpandableEntryBody>
                          <Box>Content</Box>
                        </ExpandableEntryBody>
                      </ExpandableEntry>
                    </Box>
                  ))}
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: '70px 120px 1fr',
                    gridGap: '5px',
                  }}
                >
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    <Link>{1190350}</Link>
                  </Box>
                  <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                    2020-12-12 12:00
                  </Box>
                  <ExpandableEntry expanded={false}>
                    <ExpandableEntryHeader onToggle={() => {}}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: '24px 400px 1fr',
                          gridGap: '5px',
                        }}
                      >
                        <Box>
                          <Cancel className="unexpected" />
                        </Box>
                        <Box>
                          <Link>build-8765395626418313377</Link>
                        </Box>
                      </Box>
                    </ExpandableEntryHeader>
                    <ExpandableEntryBody>
                      <Box>Content</Box>
                    </ExpandableEntryBody>
                  </ExpandableEntry>
                </Box>
                {Array(20)
                  .fill(0)
                  .map((_, i) => (
                    <Box
                      key={i}
                      sx={{
                        display: 'grid',
                        gridTemplateColumns: '70px 120px 1fr',
                        gridGap: '5px',
                      }}
                    >
                      <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                        <Link>{1190351 - 3 * i}</Link>
                      </Box>
                      <Box sx={{ paddingLeft: '5px', lineHeight: '24px' }}>
                        2020-12-12 12:00
                      </Box>
                      <ExpandableEntry expanded={false}>
                        <ExpandableEntryHeader onToggle={() => {}}>
                          <Box
                            sx={{
                              display: 'grid',
                              gridTemplateColumns: '24px 400px 1fr',
                              gridGap: '5px',
                            }}
                          >
                            <Box>
                              <CheckCircle className="expected" />
                            </Box>
                            <Box>
                              <Link>build-87653456{26418313366 + 9 * i}</Link>
                            </Box>
                          </Box>
                        </ExpandableEntryHeader>
                        <ExpandableEntryBody>
                          <Box>Content</Box>
                        </ExpandableEntryBody>
                      </ExpandableEntry>
                    </Box>
                  ))}
              </Box>
            </Box>
          </Box>
        </DialogContent>
      </Dialog>
      <div
        css={{
          width: '100%',
          backgroundColor: 'var(--block-background-color)',
          padding: '6px 16px',
          fontFamily: "'Google Sans', 'Helvetica Neue', sans-serif",
          fontSize: '14px',
        }}
      >
        <table>
          <tbody>
            <tr>
              <td css={{ color: 'var(--light-text-color)' }}>Branch:</td>
              <td css={{ fontWeight: 400 }}>
                <Link>refs/heads/main</Link>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <LinearProgress value={100} variant="determinate" />
      <Box
        sx={{
          display: 'grid',
          mx: 20,
          gridTemplateColumns: '1fr',
          marginTop: '20px',
        }}
      >
        <FormControl>
          <TextField
            value={
              'ID:ninja://chrome/test:browser_tests/PrintManagementAppIntegrationTest.PrintManagementAppInLauncher/All.Regular_Crosapi'
            }
            onChange={() => {}}
            variant="outlined"
            size="small"
            inputProps={{
              'data-testid': 'filter-input',
            }}
            InputProps={{
              startAdornment: (
                <InputAdornment position="start">
                  <Search />
                </InputAdornment>
              ),
            }}
            sx={{
              marginLeft: '-1px',
              '& .MuiOutlinedInput-notchedOutline': {
                borderTopLeftRadius: 0,
                borderBottomLeftRadius: 0,
              },
            }}
          />
        </FormControl>
      </Box>
      <Box>
        <Table
          sx={{
            'margin-top': '20px',
            tableLayout: 'fixed',
            'td, th': {
              border: '1px solid rgba(224, 224, 224, 1)',
            },
            'th, td': {
              padding: '5px',
            },
            'th:first-of-type': {
              width: '160px',
            },
            'th:not(first-of-type)': {
              width: '70px',
            },
            'td:not(first-of-type)': {
              width: '70px',
            },
          }}
        >
          <TableHead>
            <TableRow>
              <TableCell>
                builder
                <br />
                test_suite
                <br />
                os
              </TableCell>
              <TableCell>
                1235639
                <br />
                <span css={{ color: 'gray' }}>
                  2023-12-11
                  <br />
                  09:36:19
                </span>
              </TableCell>
              <TableCell>
                1235574
                <br />
                <span css={{ color: 'gray' }}>
                  2023-12-11
                  <br />
                  04:00:09
                </span>
              </TableCell>
              <TableCell>
                1235459
                <br />
                <span css={{ color: 'gray' }}>
                  2023-12-10
                  <br />
                  04:00:10
                </span>
              </TableCell>
              <TableCell>
                1234341
                <br />
                <span css={{ color: 'gray' }}>
                  2023-12-07
                  <br />
                  05:00:00
                </span>
              </TableCell>
              <TableCell>
                1234137
                <br />
                <span css={{ color: 'gray' }}>
                  2023-12-06
                  <br />
                  21:00:00
                </span>
              </TableCell>
              <TableCell>
                1202237
                <br />
                <span css={{ color: 'gray' }}>
                  2023-09-28
                  <br />
                  02:00:00
                </span>
              </TableCell>
              <TableCell>
                1197701
                <br />
                <span css={{ color: 'gray' }}>
                  2023-09-18
                  <br />
                  05:00:00
                </span>
              </TableCell>
              <TableCell>
                1194549
                <br />
                <span css={{ color: 'gray' }}>
                  2023-09-10
                  <br />
                  04:00:00
                </span>
              </TableCell>
              <TableCell>
                1193879
                <br />
                <span css={{ color: 'gray' }}>
                  2023-09-08
                  <br />
                  02:00:00
                </span>
              </TableCell>
              <TableCell>
                1180183
                <br />
                <span css={{ color: 'gray' }}>
                  2023-08-07
                  <br />
                  09:00:00
                </span>
              </TableCell>
              <TableCell>
                1179896
                <br />
                <span css={{ color: 'gray' }}>
                  2023-08-04
                  <br />
                  23:00:00
                </span>
              </TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            <TableRow>
              <TableCell sx={{ height: '85px' }}>
                linux-chromeos-rel
                <br />
                browser_tests
                <br />
                Ubuntu-22.04
              </TableCell>
              {Array(11)
                .fill(0)
                .map((_, i) => {
                  if (i === 0) {
                    return (
                      <TableCell
                        key={i}
                        sx={{
                          position: 'relative',
                        }}
                      >
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(600% + 3px)',

                            border: '1px solid var(--success-color)',
                            backgroundColor: 'var(--success-bg-color)',
                          }}
                        >
                          <CheckCircle
                            className="expected"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          100% (14797)
                        </Box>
                      </TableCell>
                    );
                  }

                  if (i === 6) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <HtmlTooltip
                          arrow
                          title={
                            <Box>
                              <table>
                                <tbody css={{}}>
                                  <tr>
                                    <td colSpan={2}>
                                      Click to view test results.
                                    </td>
                                  </tr>
                                  <tr>
                                    <td>Commits:</td>
                                    <td>
                                      <Link>1197701..117813</Link>
                                    </td>
                                  </tr>
                                  <tr>
                                    <td>Time Range:</td>
                                    <td>2023-09-18 05:00 ~ 2023-08-01 23:00</td>
                                  </tr>
                                  <tr>
                                    <td>Unexpected Verdicts:</td>
                                    <td>3</td>
                                  </tr>
                                  <tr>
                                    <td>Flaky Verdicts:</td>
                                    <td>0</td>
                                  </tr>
                                  <tr>
                                    <td>Expected Verdicts:</td>
                                    <td>11037</td>
                                  </tr>
                                  <tr>
                                    <td>Unexpected results:</td>
                                    <td>6</td>
                                  </tr>
                                  <tr>
                                    <td>Expected results:</td>
                                    <td>11040</td>
                                  </tr>
                                </tbody>
                              </table>
                            </Box>
                          }
                        >
                          <Box
                            sx={{
                              position: 'absolute',
                              height: '55%',
                              top: '40%',
                              left: '0%',
                              width: 'calc(500% + 2px)',

                              border: '1px solid var(--failure-color)',
                              backgroundColor: 'var(--failure-bg-color)',
                            }}
                          >
                            <Cancel
                              className="unexpected"
                              css={{ verticalAlign: 'bottom' }}
                            />{' '}
                            0.03% (3){' '}
                          </Box>
                        </HtmlTooltip>
                        <HtmlTooltip
                          arrow
                          title={
                            <Box>
                              <table>
                                <tbody>
                                  <tr>
                                    <td colSpan={2}>
                                      Click to view test results.
                                    </td>
                                  </tr>
                                  <tr>
                                    <td colSpan={2}>
                                      <b>
                                        Change point has 99% chance of occurring
                                        in:
                                      </b>
                                    </td>
                                  </tr>
                                  <tr>
                                    <td>Commits:</td>
                                    <td>
                                      <Link>1201109..1194008</Link>
                                    </td>
                                  </tr>
                                  <tr>
                                    <td>Time Range:</td>
                                    <td>2023-09-25 02:00 ~ 2023-09-09 02:00</td>
                                  </tr>
                                </tbody>
                              </table>
                            </Box>
                          }
                        >
                          <Box
                            onClick={() => setShowOverlay(true)}
                            sx={{
                              position: 'absolute',
                              height: '30%',
                              top: '5%',
                              left: '-45%',
                              width: 'calc(190% - 1px)',
                              textAlign: 'center',
                              lineHeight: '25px',

                              border: '1px solid var(--canceled-color)',
                              backgroundColor: 'var(--canceled-bg-color)',
                            }}
                          >
                            Change Point
                          </Box>
                        </HtmlTooltip>
                      </TableCell>
                    );
                  }

                  return <TableCell key={i} sx={{ padding: 0 }}></TableCell>;
                })}
            </TableRow>
            <TableRow>
              <TableCell sx={{ height: '85px' }}>
                linux-chromeos-rel
                <br />
                browser_tests
                <br />
                Ubuntu-22.04.1
              </TableCell>
              {Array(11)
                .fill(0)
                .map((_, i) => {
                  if (i === 5) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(100% - 2px)',

                            border: '1px solid var(--success-color)',
                            backgroundColor: 'var(--success-bg-color)',
                          }}
                        >
                          <CheckCircle
                            className="expected"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          100% (78)
                        </Box>
                      </TableCell>
                    );
                  }

                  return <TableCell key={i} sx={{ padding: 0 }}></TableCell>;
                })}
            </TableRow>
            <TableRow>
              <TableCell sx={{ height: '85px' }}>
                linux-chromeos-code-coverage
                <br />
                browser_tests
                <br />
                Ubuntu-22.04
              </TableCell>
              {Array(11)
                .fill(0)
                .map((_, i) => {
                  if (i === 1) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(1000% + 7px)',

                            border: '1px solid var(--success-color)',
                            backgroundColor: 'var(--success-bg-color)',
                          }}
                        >
                          <CheckCircle
                            className="expected"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          100% (143)
                        </Box>
                      </TableCell>
                    );
                  }

                  return <TableCell key={i} sx={{ padding: 0 }}></TableCell>;
                })}
            </TableRow>
            <TableRow>
              <TableCell sx={{ height: '85px' }}>
                Linux ChromiumOS MSan Tests
                <br />
                browser_tests
                <br />
                Ubuntu-22.04
              </TableCell>
              {Array(11)
                .fill(0)
                .map((_, i) => {
                  if (i === 2) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(200% - 1px)',

                            border: '1px solid var(--failure-color)',
                            backgroundColor: 'var(--failure-bg-color)',
                          }}
                        >
                          <Cancel
                            className="unexpected"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          3.95% (3){' '}
                        </Box>
                      </TableCell>
                    );
                  }
                  if (i === 4) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(300% + 0px)',

                            border: '1px solid var(--warning-color)',
                            backgroundColor: 'var(--warning-bg-color)',
                          }}
                        >
                          <Warning
                            className="flaky"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          100% (7){' '}
                        </Box>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '30%',
                            top: '5%',
                            left: '-45%',
                            width: 'calc(90% - 1px)',
                            textAlign: 'center',
                            lineHeight: '25px',

                            border: '1px solid var(--canceled-color)',
                            backgroundColor: 'var(--canceled-bg-color)',
                          }}
                        >
                          Change Point
                        </Box>
                      </TableCell>
                    );
                  }

                  if (i === 7) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(100% - 2px)',

                            border: '1px solid var(--failure-color)',
                            backgroundColor: 'var(--failure-bg-color)',
                          }}
                        >
                          <Cancel
                            className="unexpected"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          1.10% (18){' '}
                        </Box>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '30%',
                            top: '5%',
                            left: '-45%',
                            width: 'calc(90% - 1px)',
                            textAlign: 'center',
                            lineHeight: '25px',

                            border: '1px solid var(--canceled-color)',
                            backgroundColor: 'var(--canceled-bg-color)',
                          }}
                        >
                          Change Point
                        </Box>
                      </TableCell>
                    );
                  }

                  if (i === 8) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(100% - 2px)',

                            border: '1px solid var(--failure-color)',
                            backgroundColor: 'var(--failure-bg-color)',
                          }}
                        >
                          <Cancel
                            className="unexpected"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          48.6% (17){' '}
                          <Warning
                            className="flaky"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          14.3% (5){' '}
                        </Box>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '30%',
                            top: '5%',
                            left: '-45%',
                            width: 'calc(90% - 1px)',
                            textAlign: 'center',
                            lineHeight: '25px',

                            border: '1px solid var(--canceled-color)',
                            backgroundColor: 'var(--canceled-bg-color)',
                          }}
                        >
                          Change Point
                        </Box>
                      </TableCell>
                    );
                  }

                  if (i === 9) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(100% - 2px)',

                            border: '1px solid var(--failure-color)',
                            backgroundColor: 'var(--failure-bg-color)',
                          }}
                        >
                          <Cancel
                            className="unexpected"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          1.51% (9){' '}
                        </Box>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '30%',
                            top: '5%',
                            left: '-45%',
                            width: 'calc(90% - 1px)',
                            textAlign: 'center',
                            lineHeight: '25px',

                            border: '1px solid var(--canceled-color)',
                            backgroundColor: 'var(--canceled-bg-color)',
                          }}
                        >
                          Change Point
                        </Box>
                      </TableCell>
                    );
                  }

                  if (i === 10) {
                    return (
                      <TableCell key={i} sx={{ position: 'relative' }}>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '55%',
                            top: '40%',
                            left: '0%',
                            width: 'calc(100% - 2px)',

                            border: '1px solid var(--failure-color)',
                            backgroundColor: 'var(--failure-bg-color)',
                          }}
                        >
                          <Cancel
                            className="unexpected"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          66.7% (20){' '}
                          <Warning
                            className="flaky"
                            css={{ verticalAlign: 'bottom' }}
                          />{' '}
                          16.7% (5){' '}
                        </Box>
                        <Box
                          sx={{
                            position: 'absolute',
                            height: '30%',
                            top: '5%',
                            left: '-45%',
                            width: 'calc(90% - 1px)',
                            textAlign: 'center',
                            lineHeight: '25px',

                            border: '1px solid var(--canceled-color)',
                            backgroundColor: 'var(--canceled-bg-color)',
                          }}
                        >
                          Change Point
                        </Box>
                      </TableCell>
                    );
                  }

                  return <TableCell key={i} sx={{ padding: 0 }}></TableCell>;
                })}
            </TableRow>
          </TableBody>
        </Table>
      </Box>
    </>
  );
}

export const element = (
  // See the documentation for `<LoginPage />` for why we handle error this way.
  <RecoverableErrorBoundary key="test-history">
    <HistoryPage />
  </RecoverableErrorBoundary>
);
