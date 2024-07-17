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
import AlertTitle from '@mui/material/AlertTitle';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import CircularProgress from '@mui/material/CircularProgress';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogTitle from '@mui/material/DialogTitle';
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
import { useAuthServiceClient } from '@/authdb/hooks/prpc_clients';
import { useQuery, useMutation } from '@tanstack/react-query';
import { useState, useEffect, createRef } from 'react';
import { GroupsFormList, FormListElement } from '@/authdb/components/groups_form_list';
import { GroupsFormListReadonly } from '@/authdb/components/groups_form_list_readonly';
import { AuthGroup, UpdateGroupRequest, DeleteGroupRequest } from '@/proto/go.chromium.org/luci/auth_service/api/rpcpb/groups.pb';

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
  const [description, setDescription] = useState<string>('Group description');
  const [owners, setOwners] = useState<string>('Group owners');
  const [showOwnersEdit, setShowOwnersEdit] = useState<boolean>();
  const [showDescriptionEdit, setShowDescriptionEdit] = useState<boolean>();

    const changeDescriptionMode = () => {
      setDescriptionMode(!descriptionMode);
    }
    useEffect(() => {
      if (descriptionMode) {
        addDescriptionEventListener();
      }
      if (ownersMode) {
        addOwnersEventListener();
      }
    }, [descriptionMode, ownersMode]);
    const changeOwnersMode = () => {
      setOwnersMode(!ownersMode);
    }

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
    
    /*

    const resetForm = () => {
      setDescriptionMode(false);
      setOwnersMode(false);
      membersRef.current?.setReadonly();
      globsRef.current?.setReadonly();
      subgroupsRef.current?.setReadonly();
    }

    const submitForm = () => {
      setDisableSubmit(true);
      resetForm();
      setReadonlyMode();
      const editedMembers = addPrefixToItems('user', membersRef.current?.getItems()!);
      const editedSubgroups = subgroupsRef.current?.getItems();
      const editedGlobs = addPrefixToItems('user', globsRef.current?.getItems()!);
      const editedGroup = AuthGroup.fromPartial({
        "name": name,
        "description": description || "",
        "owners": owners || "",
        "etag": etag || "",
        "nested": editedSubgroups || [],
        "members": editedMembers,
        "globs": editedGlobs,
      });
      updateMutation.mutate({'group': editedGroup, updateMask: undefined});
    }*/

  return (
    <Box sx={{minHeight:'500px', p:'20px', ml:'5px'}}>
      <ThemeProvider theme={theme}>
      <FormControl data-testid="groups-form" style={{width:'100%'}}>
        <TableContainer sx={{ p: 0, width: '100%' }} >
          <Table onMouseEnter={() => setShowDescriptionEdit(true)} onMouseLeave={() => setShowDescriptionEdit(false)}>
            <TableRow>
              <TableCell sx={{pb:0}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
                <Typography variant="h6"> Description</Typography>
                {(showDescriptionEdit || descriptionMode) &&
                <IconButton color='primary' onClick={changeDescriptionMode} sx={{p: 0, ml: 1.5}}>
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
                  ? <TextareaAutosize value={description} style={{width: '100%', whiteSpace:'pre-wrap', minHeight: '75px'}} onChange={(e) => setDescription(e.target.value)} id='descriptionTextfield'></TextareaAutosize>
                  : <Typography variant="body2" style={{width: '100%'}}> {description} </Typography>
                  }
              </TableCell>
            </TableRow>
          </Table>
          <Table onMouseEnter={() => setShowOwnersEdit(true)} onMouseLeave={() => setShowOwnersEdit(false)}>
            <TableRow >
              <TableCell sx={{pb: 0}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
                <Typography variant="h6"> Owners</Typography>
                {(showOwnersEdit || ownersMode) &&
                <IconButton color='primary' onClick={changeOwnersMode} sx={{p: 0, ml: 1.5}}>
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
                ? <TextareaAutosize value={owners} style={{width: '100%'}} onChange={(e) => setOwners(e.target.value)} id='ownersTextfield'></TextareaAutosize>
                : <Typography variant="body2" style={{width: '100%'}}> {owners} </Typography>
              }
              </TableCell>
            </TableRow>
          </Table>
        </TableContainer>
      </FormControl>
      </ThemeProvider>
    </Box>
  );
}