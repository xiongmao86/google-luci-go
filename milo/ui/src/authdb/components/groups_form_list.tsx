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
import AddCircleIcon from '@mui/icons-material/AddCircle';
import Checkbox from '@mui/material/Checkbox';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogTitle from '@mui/material/DialogTitle';
import DialogContent from '@mui/material/DialogContent';
import DialogContentText from '@mui/material/DialogContentText';
import RemoveCircleOutlineIcon from '@mui/icons-material/RemoveCircleOutline';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableRow from '@mui/material/TableRow';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import {useState, forwardRef, useImperativeHandle, useEffect} from 'react';
import {  isMember, isGlob, isSubgroup } from '@/authdb/common/helpers';
import './groups_list.css';

interface GroupsFormListProps {
    // Sets the starting items array. Used on initial GetGroup call from groups_form.
    initialValues: string[];
    // This will be either members, subgroups or globs. Used for header in form and to check validity of added items.
    name: string;
    // groups_form function called when items are added or removed in this array.
    // Also called when items are 'reset' (same as initial).
    // This allows groups_form component to know of edited state.
    itemsChanged: () => void;
}

export interface FormListElement {
  getItems: () => string[];
  setReadonly: () => void;
  changeItems: (items: string[]) => void;
  isChanged: () => boolean;
}

type Item = {
  value: string;
  checked: boolean;
};

// Converts string (of item names) array to Item array.
const asItems = (values: string[]) => {
  let items: Item[] = [];
  values.forEach((item) => {
    items.push({
      value: item,
      checked: false,
    })
  })
  return items;
};

export const GroupsFormList = forwardRef<FormListElement, GroupsFormListProps>(({initialValues, name, itemsChanged}, ref) => {
    const [addingItem, setAddingItem] = useState<boolean>();
    const [newItems, setNewItems] = useState<string>('');
    const [errorMessage, setErrorMessage] = useState<string>('');
    // The initial form items which reflect the items currently in auth service backend.
    const [savedValues, setSavedValues] = useState<string[]>(initialValues);
    // The current edited item list, including removed & added items.
    const [items, setItems] = useState<Item[]>(asItems(initialValues));
    const [openRemoveDialog, setOpenRemoveDialog] = useState<boolean>();

    const handleRemoveDialogClose = () => {
      setOpenRemoveDialog(false);
    }
  
    useImperativeHandle(ref, () => ({
      getItems: () => {
        return getCurrentItemList();
      },
      setReadonly: () => {
        setAddingItem(false);
        setNewItems("");
      },
      changeItems: (newItems: string[]) => {
        setItems(asItems(newItems));
        setSavedValues(newItems);
      },
      isChanged: () => {
        return !(items.length === savedValues.length && items.every((val, index) => val.value === savedValues[index]));
      }
    }));

    const resetTextfield = () => {
        setAddingItem(!addingItem);
        setNewItems('');
        setErrorMessage('');
      }

    // Returns item list with removed items taken away to be sent for update.
    const getCurrentItemList = () => {
      let updatedItems: string[] = []
      items.forEach((item) => {
        if (item.checked) {
          updatedItems.push(item.value);
        }
      })
      return updatedItems;
    }

    const hasValues = (value: string) => {
      for (const item of items) {
        if (item.value == value) {
          return true;
        }
      }
      return false;
    }
    const addToItems = () => {
      // Make sure item added is not a duplicate.
      /*
      for (const item of items) {
        if (item.value == currentItem!) {
          setErrorMessage('Duplicate item.');
          return;
        }
      }*/
      // If this is members or globs, verify accordingly before adding.
      // If it doesn't meet the requirements, show error message.
      let newItemsArray = newItems.split(/[\n ]+/).filter((item) => item !== "");
      const duplicateValues = newItemsArray.filter(value => hasValues(value));
      
      if (name === 'Members') {
        let membersArray = newItems.split(/[\n ]+/).filter((item) => item !== "");
        let invalidMembers = membersArray.filter((member) => !(isMember(member)));
        if (invalidMembers.length > 0 || duplicateValues.length > 0) {
          let errorMessage = 'Invalid members: ' + duplicateValues.join(', ') + ', ' + invalidMembers.join(', ');
          setErrorMessage(errorMessage);
        } else {
          setErrorMessage('');
          let updatedItems = items;
          updatedItems.push(...asItems(membersArray));
          setItems(updatedItems);
          resetTextfield();
        }
      } else if (name === 'Globs') {
        let globsArray = newItems.split(/[\n ]+/).filter((item) => item !== "");
        let invalidGlobs = globsArray.filter((glob) => !isGlob(glob));
        if (invalidGlobs.length > 0 || duplicateValues.length > 0) {
          let errorMessage = 'Invalid globs: ' + invalidGlobs.join(', ');
          setErrorMessage(errorMessage);
        } else {
          setErrorMessage('');
        }
      } else if (name === 'Subgroups') {
        let subgroupsArray = newItems.split(/[\n ]+/).filter((item) => item !== "");
        let invalidSubgroups = subgroupsArray.filter((subgroup) => !isSubgroup(subgroup));
        if (invalidSubgroups.length > 0 || duplicateValues.length > 0) {
          let errorMessage = 'Invalid subgroups: ' + invalidSubgroups.join(', ');
          setErrorMessage(errorMessage);
        } else {
          setErrorMessage('');
        }
      }
        /*
        if (!isMember(currentItem!)) {
          setErrorMessage('Each member should be an email address.');
          return;
        }
      } else if (name == 'Globs') {
        if (!isGlob(currentItem!)) {
          setErrorMessage('Each glob should use at least one wildcard (i.e. *).');
          return;
        }
      } else if (name == 'Subgroups') {
        if (!isSubgroup(currentItem!)) {
          setErrorMessage('Invalid subgroup name.');
          return;
        }
      }
      if (currentItem) {
        setItems([...items, {value: currentItem, checked: false, removed: false}]);
        resetTextfield()
      }
        */
    }

    useEffect(() => {
      itemsChanged();
    }, [items])

    const isNewItem = (item: string) => {
      if (savedValues.includes(item)) {
        return false;
      }
      return true;
    }

    const handleChange = (index: number) => {
      const updatedItems = [...items];
      updatedItems[index].checked = !updatedItems[index].checked;
      setItems(updatedItems);
    }
    
    const hasSelected = () => {
      for (const item of items) {
        if (item.checked) {
          return true;
        }
      }
      return false;
    }

    const removeItems = () => {
      let updatedItems = [...items];
      for (let i = updatedItems.length - 1; i >= 0; i--) {
        if (updatedItems[i].checked) {
          updatedItems.splice(i, 1);
        }
      }
      setItems(updatedItems);
      setOpenRemoveDialog(false);
    }
    
    const getRemovedMembers = () => {
      let removedItems = [];
      for (const item of items) {
        if (item.checked) {
          removedItems.push(item.value);
        }
      }
      return removedItems.join(', ');
    }
  
    return (
    <TableContainer data-testid='groups-form-list'>
    <Table sx={{ p: 0, pt: '15px', width: '100%' }} data-testid='mouse-enter-table'>
        <TableBody>
      <TableRow>
        <TableCell colSpan={2} sx={{pb :0, mb: 1.5}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '45px'}}>
          <Typography variant="h6"> {name}</Typography>
          {hasSelected() &&
            <Button variant="contained" color="error" sx={{ml: 2}} startIcon={<RemoveCircleOutlineIcon />} onClick={() => setOpenRemoveDialog(true)}>Remove</Button>
          }
        </TableCell>
      </TableRow>
      {items && items.map((item, index) =>
        <TableRow key={index} style={{height: '34px'}} sx={{borderBottom: '1px solid grey'}} className='item-row' data-testid={`item-row-${item.value}`}>
          <TableCell sx={{p: 0, pt: '1px'}} style={{display: 'flex', flexDirection: 'row', alignItems:'center', minHeight: '30px'}}>
            <Checkbox sx={{pt: 0, pb: 0}} checked={item.checked} data-testid={`checkbox-button-${item.value}`} id={`${index}`} onChange={() => {handleChange(index)}}/>
            {isNewItem(item.value)
            ? <Typography variant="body2" color="green">{item.value}</Typography>
            : <Typography variant="body2">{item.value}</Typography>
            }
          </TableCell>
        </TableRow>
      )}
      {addingItem && (
        <>
        <TableRow>
          <TableCell sx={{p: 0, pt: '15px', pr: '15px'}} style={{width: '94%'}}>
            <TextField multiline placeholder='Add new members, one per line' label='Add new members, one per line' style={{width: '100%'}} onChange={(e) => setNewItems(e.target.value)} value={newItems} data-testid='add-textfield' error={errorMessage !== ''} helperText={errorMessage}></TextField>
          </TableCell>
        </TableRow>
        <TableRow>
          <Button sx={{mt: '10px', mr: 1.5}} variant='contained' color='success' onClick={() => {addToItems()}} data-testid='confirm-button'>
            Confirm
          </Button>
          <Button sx={{mt: '10px'}} variant='contained' color='error' onClick={resetTextfield} data-testid='clear-button'>
            Cancel
          </Button>
        </TableRow>
      </>
      )}
      {!addingItem &&
        <TableRow>
            <TableCell>
          <Button sx={{mt: '10px'}} variant="outlined" startIcon={<AddCircleIcon />} onClick={resetTextfield} data-testid='add-button'>
            Add
          </Button>
          </TableCell>
      </TableRow>
      }
      </TableBody>
    </Table>
    <Dialog
    open={openRemoveDialog || false}
    onClose={handleRemoveDialogClose}
    data-testid="remove-confirm-dialog"
  >
    <DialogTitle>
      {`Are you sure you want to remove the following members?`}
    </DialogTitle>
    <DialogContent>
      <DialogContentText>
        {getRemovedMembers()}
      </DialogContentText>
    </DialogContent>
    <DialogActions>
      <Button onClick={handleRemoveDialogClose} disableElevation variant="outlined">Cancel</Button>
      <Button onClick={removeItems} disableElevation variant="contained" color="error" data-testid='remove-confirm-button'>Remove</Button>
    </DialogActions>
  </Dialog>
  </TableContainer>
  )
  }
);