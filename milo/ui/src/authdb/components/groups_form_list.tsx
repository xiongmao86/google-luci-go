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
import Button from '@mui/material/Button';
import IconButton from '@mui/material/IconButton';
import EditIcon from '@mui/icons-material/Edit';
import ClearIcon from '@mui/icons-material/Clear';
import CancelIcon from '@mui/icons-material/Cancel';
import AddCircleIcon from '@mui/icons-material/AddCircle';
import DoneIcon from '@mui/icons-material/Done';
import Table from '@mui/material/Table';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableRow from '@mui/material/TableRow';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import {useState} from 'react';

interface GroupsFormListProps {
    initialMembers: string[];
}

export function GroupsFormList({ initialMembers } :GroupsFormListProps) {
    const [membersMode, setMembersMode] = useState<boolean>();
    const [members, setMembers] = useState<string[]>(initialMembers);
    const [addingMember, setAddingMember] = useState<boolean>();
    const [currentMember, setCurrentMember] = useState<string>();
    const changeMembersMode = () => {
        setMembersMode(!membersMode);
      }
  
    const changeAddingMember = () => {
        setAddingMember(!addingMember);
      }

    const addToMembers = (name: string | undefined) => {
        if (name) {
          let newMembers = Array.from(members || []);
          newMembers.push(name);
          setMembers(newMembers);
          setCurrentMember('');
        }
    }

    const removeFromMembers = (index: number) => {
        let newMembers = Array.from(members || []);
        newMembers.splice(index, 1);
        setMembers(newMembers);
    }
  
    const membersTextfield = document.getElementById('membersTextfield');
    if (membersTextfield) {
      membersTextfield.addEventListener('keydown', (e) => {
        if (e.key == 'Enter') {
          addToMembers(currentMember);
        }
      });
    }

  return (
    <TableContainer>
    <Table sx={{ p: 0, pt: '15px', width: '100%' }}>
      <TableRow>
        <TableCell colSpan={2}>
          <Typography variant="h6"> Members</Typography>
        </TableCell>
        <TableCell align='right'>
            <IconButton color='primary' onClick={changeMembersMode} sx={{p: 0}}>
              {membersMode
              ? <ClearIcon />
              : <EditIcon />
              }
            </IconButton>
          </TableCell>
      </TableRow>
      {members && members.map((member, index) =>
        <TableRow key={index} style={{height: '34px'}} sx={{pb: 0, pt: 0, borderBottom: '1px solid grey'}}>
          <TableCell sx={{pb: 0, pt: 0}} colSpan={2}>{member}</TableCell>
          {membersMode && <TableCell align='right' sx={{pb: 0, pt: 0}}>
            <IconButton color='error' sx={{p: 0}} onClick={() => removeFromMembers(index as number)}><CancelIcon />
            </IconButton>
          </TableCell>}
        </TableRow>
      )}
      {membersMode && addingMember && (
        <TableRow>
          <TableCell sx={{p: 0, pt: '15px', pr: '15px'}} style={{width: '94%'}}>
            <TextField label='New Member' style={{width: '100%'}} onChange={(e) => setCurrentMember(e.target.value)} id='membersTextfield' value={currentMember}></TextField>
          </TableCell>
          <TableCell align='center' style={{width: '3%'}} sx={{p: 0, pt: '15px'}}>
            <IconButton color='success' sx={{p: 0}} onClick={() => {addToMembers(currentMember)}}>
              <DoneIcon />
            </IconButton>
          </TableCell>
          <TableCell align='center' style={{width: '3%'}} sx={{p: 0, pt: '15px'}}>
            <IconButton color='error' sx={{p: 0}} onClick={changeAddingMember}>
              <ClearIcon />
            </IconButton>
          </TableCell>
        </TableRow>)
      }
      {membersMode && !addingMember &&
        <TableRow>
          <Button sx={{mt: '10px'}} variant="outlined" startIcon={<AddCircleIcon />} onClick={changeAddingMember}>
            Add
          </Button>
      </TableRow>
      }
    </Table>
  </TableContainer>);
}
