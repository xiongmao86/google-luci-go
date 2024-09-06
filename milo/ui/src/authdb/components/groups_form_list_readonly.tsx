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
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableRow from '@mui/material/TableRow';
import Typography from '@mui/material/Typography';
import {useState, useEffect} from 'react';

import './groups_list.css';

interface GroupsFormListReadonlyProps {
    initialItems: string[];
    name: string;
    isExternal: boolean;
}

export function GroupsFormListReadonly({ initialItems, name, isExternal } :GroupsFormListReadonlyProps) {
    const [items, setItems] = useState<string[]>(initialItems);
    // If group is external, this will be the only list, so we allow the max height to be larger to show more members.
    const maxHeight = isExternal ? '1000px' : '500px';

    useEffect(() => {
        setItems(initialItems)
    }, [initialItems])

    return (
    <>
    <Typography variant="h6" sx={{m: '16px'}}> {name}</Typography>
      <TableContainer data-testid='groups-form-list-readonly' sx={{maxHeight: `${maxHeight}`}}>
      <Table sx={{ p: 0, pt: '15px', width: '100%' }}>
        <TableBody>
        {items && items.map((item, index) =>
          <TableRow key={index} style={{height: '34px'}} sx={{borderBottom: '1px solid grey'}} data-testid={`item-row-${item}`}>
            <TableCell sx={{p: 0, pt: '1px'}} style={{minHeight: '30px'}}>
              <Typography variant="body2" sx={{ml: 1.5}}>{item}</Typography>
            </TableCell>
            </TableRow>
        )}
        </TableBody>
      </Table>
    </TableContainer>
  </>);
}
