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
import { createTheme, ThemeProvider } from '@mui/material/styles';
import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import IconButton from '@mui/material/IconButton';
import EditIcon from '@mui/icons-material/Edit';
import DoneIcon from '@mui/icons-material/Done';
import Table from '@mui/material/Table';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableRow from '@mui/material/TableRow';
import { TextareaAutosize } from '@mui/base/TextareaAutosize';
import Typography from '@mui/material/Typography';
import { FormControl } from '@mui/material';
import { useState, useEffect } from 'react';
import { useMutation } from '@tanstack/react-query';
import { AuthGroup, CreateGroupRequest } from '@/proto/go.chromium.org/luci/auth_service/api/rpcpb/groups.pb';
import { useAuthServiceClient } from '@/authdb/hooks/prpc_clients';

const theme = createTheme({
  typography: {
    h6: {
      color: 'black',
    },
  },
  components: {
    MuiTableCell: {
      styleOverrides: {
        root: {
          borderBottom: 'none',
        }
      }
    },
  },
});

export function GroupsFormNew () {
  const [descriptionMode, setDescriptionMode] = useState<boolean>(true);
  const [ownersMode, setOwnersMode] = useState<boolean>(true);
  const [nameMode, setNameMode] = useState<boolean>(true);
  const [membersMode, setMembersMode] = useState<boolean>(true);
  const [globsMode, setGlobsMode] = useState<boolean>(true);
  const [subgroupsMode, setSubgroupsMode] = useState<boolean>(true);

  const [description, setDescription] = useState<string>('Group description');
  const [owners, setOwners] = useState<string>('Group owners');
  const [name, setName] = useState<string>('Group name');
  const [members, setMembers] = useState<string>('Members');
  const [globs, setGlobs] = useState<string>('Globs');
  const [subgroups, setSubgroups] = useState<string>('Subgroups');

  const [membersArray, setMembersArray] = useState<string[]>();
  const [globsArray, setGlobsArray] = useState<string[]>();
  const [subgroupsArray, setSubgroupsArray] = useState<string[]>();

  const [showOwnersEdit, setShowOwnersEdit] = useState<boolean>();
  const [showDescriptionEdit, setShowDescriptionEdit] = useState<boolean>();
  const [showNameEdit, setShowNameEdit] = useState<boolean>();
  const [showMembersEdit, setShowMembersEdit] = useState<boolean>();
  const [showGlobsEdit, setShowGlobsEdit] = useState<boolean>();
  const [showSubgroupsEdit, setShowSubgroupsEdit] = useState<boolean>();

  const [errorMessage, setErrorMessage] = useState<string>();

    useEffect(() => {
      if (descriptionMode) {
        addDescriptionEventListener();
      }
      if (ownersMode) {
        addOwnersEventListener();
      }
      if (nameMode) {
        addNameEventListener();
      }
    }, [descriptionMode, ownersMode, nameMode]);

    const addDescriptionEventListener = () => {
      const descriptionTextfield = document.getElementById('descriptionTextfield');
      if (descriptionTextfield) {
        descriptionTextfield.addEventListener('keydown', (e) => {
          if (e.key == 'Enter') {
            setDescriptionMode(false);
          };
        });
      }
    }

    const addOwnersEventListener = () => {
      const ownersTextfield = document.getElementById('ownersTextfield');
      if (ownersTextfield) {
        ownersTextfield.addEventListener('keydown', (e) => {
          if (e.key == 'Enter') {
            setOwnersMode(false);
          }
        });
      }
    }

    const addNameEventListener = () => {
        const nameTextfield = document.getElementById('nameTextfield');
        if (nameTextfield) {
            nameTextfield.addEventListener('keydown', (e) => {
                if (e.key == 'Enter') {
                    setNameMode(false);
                }
            })
        }
    }

    const confirmMembers = () => {
        if (membersMode) {
            setMembersArray(arrayFromString(members));
        }
        setMembersMode(!membersMode);
    }

    const confirmGlobs = () => {
        if (globsMode) {
            setGlobsArray(arrayFromString(globs));
        }
        setGlobsMode(!globsMode);
    }

    const confirmSubgroups = () => {
        if (subgroupsMode) {
            setSubgroupsArray(arrayFromString(subgroups));
        }
        setSubgroupsMode(!subgroupsMode);
    }

    // Splits string from textarea into items within an array.
    const arrayFromString = (items: string) => {
        // Get array of individual members based on space & newline characters.
        let array = items.split(/[\n ]+/);
        // Remove empty string in case of trailing newlines etc.
        array = array.filter(item => item != "");
        return array;
    }

    const client = useAuthServiceClient();
    const createMutation = useMutation({
      mutationFn: (request: CreateGroupRequest) => {
        return client.CreateGroup(request);
      },
      onSuccess: () => {
       console.log('created group');
      },
      onError: (error) => {
        setErrorMessage('Error creating group');
        console.log(error);
      },
      onSettled: () => {
      }
    })
    
    const createGroup = () => {
        // Make sure all fields are not currently being edited.
        if (nameMode || descriptionMode || ownersMode || membersMode || globsMode || subgroupsMode) {
            setErrorMessage('Confirm all fields before creating group.');
        } else {
            setErrorMessage('');
            //TODO: do creat group api call.
            submitForm();
        }
    }

  // Appends '<prefix>:' to a string if it doesn't have a prefix.
  const addPrefix = (prefix: string, str: string) => {
    return str.indexOf(':') == -1 ? prefix + ':' + str : str;
  };

  const addPrefixToItems = (prefix: string, items: string[]) => {
    return items.map((item) => addPrefix(prefix, item));
  };

    const submitForm = () => {
      // Name and description are required
      if (!name) {
        setErrorMessage('Group name is required.');
        return;
      }
      if (!description) {
        setErrorMessage('Description is required.');
        return;
      }
      const members = membersArray ? addPrefixToItems('user', membersArray) : [];
      const subgroups = subgroupsArray || [];
      const globs = globsArray ? addPrefixToItems('user', globsArray) : [];
      const newGroup = AuthGroup.fromPartial({
        "name": name,
        "description": description,
        "owners": owners,
        "nested": subgroups,
        "members": members,
        "globs": globs,
      });
      console.log(newGroup);
      createMutation.mutate({'group': newGroup});
    }

  return (
    <Box sx={{minHeight:'500px', p:'20px', ml:'5px'}}>
      <ThemeProvider theme={theme}>
      <FormControl data-testid="groups-form-new" style={{width:'100%'}}>
        <Typography variant="h5" sx={{pl: 1.5}}> Creating New Group </Typography>
        <TableContainer sx={{ p: 0, width: '100%' }} >
        <Table onMouseEnter={() => setShowNameEdit(true)} onMouseLeave={() => setShowNameEdit(false)}>
            <TableRow>
              <TableCell sx={{pb: 0}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
                <Typography variant="h6"> Name</Typography>
                {(showNameEdit || nameMode) &&
                <IconButton color='primary' onClick={() => setNameMode(!nameMode)} sx={{p: 0, ml: 1.5}}>
                  {nameMode
                    ? <DoneIcon />
                    : <EditIcon />
                  }
                  </IconButton>
                }
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell align='left' style={{width: '95%'}} sx={{pt: 0}}>
              {nameMode
                ? <TextareaAutosize value={name} style={{width: '100%'}} onChange={(e) => setName(e.target.value)} id='nameTextfield' data-testid='name-textarea'></TextareaAutosize>
                : <Typography variant="body2" style={{width: '100%'}}> {name} </Typography>
              }
              </TableCell>
            </TableRow>
          </Table>
          <Table onMouseEnter={() => setShowDescriptionEdit(true)} onMouseLeave={() => setShowDescriptionEdit(false)}>
            <TableRow>
              <TableCell sx={{pb: 0, pt: 0}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
                <Typography variant="h6"> Description</Typography>
                {(showDescriptionEdit || descriptionMode) &&
                <IconButton color='primary' onClick={() => setDescriptionMode(!descriptionMode)} sx={{p: 0, ml: 1.5}}>
                  {descriptionMode
                    ? <DoneIcon />
                    : <EditIcon />
                  }
                </IconButton>
                }
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell align='left' style={{width: '95%'}} sx={{pt: 0}}>
                {descriptionMode
                  ? <TextareaAutosize value={description} style={{width: '100%', whiteSpace:'pre-wrap', minHeight: '75px'}} onChange={(e) => setDescription(e.target.value)} id='descriptionTextfield' data-testid='description-textarea'></TextareaAutosize>
                  : <Typography variant="body2" style={{width: '100%'}}> {description} </Typography>
                  }
              </TableCell>
            </TableRow>
          </Table>
          <Table onMouseEnter={() => setShowOwnersEdit(true)} onMouseLeave={() => setShowOwnersEdit(false)}>
            <TableRow>
              <TableCell sx={{pb: 0, pt: 0}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
                <Typography variant="h6"> Owners</Typography>
                {(showOwnersEdit || ownersMode) &&
                <IconButton color='primary' onClick={() => setOwnersMode(!ownersMode)} sx={{p: 0, ml: 1.5}}>
                  {ownersMode
                    ? <DoneIcon />
                    : <EditIcon />
                  }
                  </IconButton>
                }
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell align='left' style={{width: '95%'}} sx={{pt: 0}}>
              {ownersMode
                ? <TextareaAutosize value={owners} style={{width: '100%'}} onChange={(e) => setOwners(e.target.value)} id='ownersTextfield' data-testid='owners-textarea'></TextareaAutosize>
                : <Typography variant="body2" style={{width: '100%'}}> {owners} </Typography>
              }
              </TableCell>
            </TableRow>
          </Table>
          <Table onMouseEnter={() => setShowMembersEdit(true)} onMouseLeave={() => setShowMembersEdit(false)}>
            <TableRow>
              <TableCell sx={{pb: 0, pt: 0}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
                <Typography variant="h6"> Members</Typography>
                {(showMembersEdit || membersMode) &&
                <IconButton color='primary' onClick={confirmMembers} sx={{p: 0, ml: 1.5}}>
                  {membersMode
                    ? <DoneIcon />
                    : <EditIcon />
                  }
                  </IconButton>
                }
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell align='left' style={{width: '95%'}} sx={{pt: 0}}>
              {membersMode
                ? <TextareaAutosize value={members} style={{width: '100%', minHeight: '100px'}} onChange={(e) => setMembers(e.target.value)} id='membersTextfield' data-testid='members-textarea'></TextareaAutosize>
                :
                <>
                  {membersArray && membersArray.map((member) =>
                    <Typography variant="body2" sx={{ml: 1.5}}>{member}</Typography>
                  )}
                </>
              }
              </TableCell>
            </TableRow>
          </Table>
          <Table onMouseEnter={() => setShowGlobsEdit(true)} onMouseLeave={() => setShowGlobsEdit(false)}>
            <TableRow>
              <TableCell sx={{pb: 0, pt: 0}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
                <Typography variant="h6"> Globs</Typography>
                {(showGlobsEdit || globsMode) &&
                <IconButton color='primary' onClick={confirmGlobs} sx={{p: 0, ml: 1.5}}>
                  {globsMode
                    ? <DoneIcon />
                    : <EditIcon />
                  }
                  </IconButton>
                }
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell align='left' style={{width: '95%'}} sx={{pt: 0}}>
              {globsMode
                ? <TextareaAutosize value={globs} style={{width: '100%', minHeight: '100px'}} onChange={(e) => setGlobs(e.target.value)} id='globsTextfield' data-testid='globs-textarea'></TextareaAutosize>
                :
                <>
                  {globsArray && globsArray.map((glob) =>
                    <Typography variant="body2" sx={{ml: 1.5}}>{glob}</Typography>
                  )}
                </>
              }
              </TableCell>
            </TableRow>
          </Table>

          <Table onMouseEnter={() => setShowSubgroupsEdit(true)} onMouseLeave={() => setShowSubgroupsEdit(false)}>
            <TableRow>
              <TableCell sx={{pb: 0, pt: 0}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
                <Typography variant="h6"> Subgroups</Typography>
                {(showSubgroupsEdit || subgroupsMode) &&
                <IconButton color='primary' onClick={confirmSubgroups} sx={{p: 0, ml: 1.5}}>
                  {subgroupsMode
                    ? <DoneIcon />
                    : <EditIcon />
                  }
                  </IconButton>
                }
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell align='left' style={{width: '95%'}} sx={{pt: 0}}>
              {subgroupsMode
                ? <TextareaAutosize value={subgroups} style={{width: '100%', minHeight: '100px'}} onChange={(e) => setSubgroups(e.target.value)} id='subgroupsTextfield' data-testid='subgroups-textarea'></TextareaAutosize>
                :
                <>
                  {subgroupsArray && subgroupsArray.map((subgroup) =>
                    <Typography variant="body2" sx={{ml: 1.5}}>{subgroup}</Typography>
                  )}
                </>
              }
              </TableCell>
            </TableRow>
          </Table>
        </TableContainer>
        <Button variant="contained" disableElevation style={{width: '30%'}} sx={{mt: 1.5, ml: '16px'}} onClick={createGroup} data-testid='create-button'>
            Create Group
        </Button>
        <div style={{padding: '5px'}}>
            {errorMessage &&
                <Alert severity="error">{errorMessage}</Alert>
            }
        </div>
      </FormControl>
      </ThemeProvider>
    </Box>
  );
}