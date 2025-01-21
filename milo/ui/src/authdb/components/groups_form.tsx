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

import Box from '@mui/material/Box';
import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Typography from '@mui/material/Typography';
import { useState } from 'react';

import { GroupsOverview } from '@/authdb/components/groups_overview';

interface GroupsFormProps {
  name: string;
  refetchList: () => void;
}

interface TabPanelProps {
  children?: React.ReactNode;
  index: number;
  value: number;
}

function CustomTabPanel(props: TabPanelProps) {
  const { children, value, index } = props;

  return (
    <div
      role="tabpanel"
      hidden={value !== index}
      id={`simple-tabpanel-${index}`}
    >
      {value === index && <Box sx={{ pl: 3, pr: 3, pt: 2 }}>{children}</Box>}
    </div>
  );
}

function a11yProps(index: number) {
  return {
    id: `simple-tab-${index}`,
    'aria-controls': `simple-tabpanel-${index}`,
  };
}

// eslint-disable-next-line @typescript-eslint/no-unused-vars
export function GroupsForm({ name, refetchList }: GroupsFormProps) {
  const [value, setValue] = useState<number>(0);
  /*
  const navigate = useNavigate();
  const [descriptionMode, setDescriptionMode] = useState<boolean>(false);
  const [ownersMode, setOwnersMode] = useState<boolean>(false);
  const [description, setDescription] = useState<string>();
  const [owners, setOwners] = useState<string>();
  const [etag, setEtag] = useState<string>();
  const [showOwnersEdit, setShowOwnersEdit] = useState<boolean>();
  const [showDescriptionEdit, setShowDescriptionEdit] = useState<boolean>();
  const [isExternal, setIsExternal] = useState<boolean>();
  const [successEditedGroup, setSuccessEditedGroup] = useState<boolean>(false);
  const [errorMessage, setErrorMessage] = useState<string>('');
  const [isUpdating, setIsUpdating] = useState<boolean>();
  const [openDeleteDialog, setOpenDeleteDialog] = useState<boolean>();
  const [savedDescription, setSavedDescription] = useState<string>('');
  const [savedOwners, setSavedOwners] = useState<string>('');
  const [descriptionErrorMessage, setDescriptionErrorMessage] =
    useState<string>('');
  const [ownersErrorMessage, setOwnersErrorMessage] = useState<string>('');
  const membersRef = createRef<FormListElement>();
  const subgroupsRef = createRef<FormListElement>();
  const globsRef = createRef<FormListElement>();
  const client = useAuthServiceClient();
  const {
    isLoading,
    isError,
    data: response,
    error,
    refetch,
  } = useQuery({
    ...client.GetGroup.query({ name: name }),
    onSuccess: (response) => {
      setIsExternal(isExternalGroupName(response?.name));
    },
    refetchOnWindowFocus: false,
  });
  

  const updateMutation = useMutation({
    mutationFn: (request: UpdateGroupRequest) => {
      return client.UpdateGroup(request);
    },
    onSuccess: (response) => {
      const members: string[] =
        response?.members?.map((member) => stripPrefix('user', member)) ||
        ([] as string[]);
      membersRef.current?.changeItems(members);
      globsRef.current?.changeItems(response?.globs as string[]);
      subgroupsRef.current?.changeItems(response?.nested as string[]);
      if (!descriptionMode) {
        setDescription(response?.description);
      }
      if (!ownersMode) {
        setOwners(response?.owners);
      }
      setSavedDescription(response?.description);
      setSavedOwners(response?.owners);
      setEtag(response?.etag);
      // Refetch to update values as cache will display previous values.
      refetch().then(() => {
        setIsUpdating(false);
        setSuccessEditedGroup(true);
        refetchList();
      });
    },
    onError: () => {
      setErrorMessage('Error editing group');
      setIsUpdating(false);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (request: DeleteGroupRequest) => {
      return client.DeleteGroup(request);
    },
    onSuccess: () => {
      navigate(getURLPathFromAuthGroup('administrators'), { replace: true });
      refetchList();
    },
    onError: () => {
      setErrorMessage('Error deleting group');
    },
  });

  const changeDescriptionMode = () => {
    if (descriptionMode) {
      submitField('description');
    } else {
      setDescriptionMode(!descriptionMode);
    }
  };

  const changeOwnersMode = () => {
    if (ownersMode) {
      submitField('owners');
    } else {
      setOwnersMode(!ownersMode);
    }
  };
  

  const submitForm = (updateMask: string[]) => {
    setIsUpdating(true);
    setErrorMessage('');
    setSuccessEditedGroup(false);
    const editedMembers = addPrefixToItems(
      'user',
      membersRef.current?.getItems() || [],
    );
    const editedSubgroups = subgroupsRef.current?.getItems();
    const editedGlobs = addPrefixToItems(
      'user',
      globsRef.current?.getItems() || [],
    );
    const editedGroup = AuthGroup.fromPartial({
      name: name,
      description: description || '',
      owners: owners || '',
      etag: etag || '',
      nested: editedSubgroups || [],
      members: editedMembers,
      globs: editedGlobs,
    });
    updateMutation.mutate({ group: editedGroup, updateMask: updateMask });
  };

  
  const checkFieldSubmit = (keyPressed: string, field: string) => {
    if (keyPressed !== 'Enter') {
      return;
    }
    submitField(field);
  };

  const validateDescription = useCallback(() => {
    let message = '';
    if (!description) {
      message = 'Description is required.';
    }
    setDescriptionErrorMessage(message);
    return message === '';
  }, [description]);

  const validateOwners = useCallback(() => {
    let message = '';
    if (owners && !nameRe.test(owners)) {
      message = 'Invalid owners name. Must be a group.';
    }
    setOwnersErrorMessage(message);
    return message === '';
  }, [owners]);

  useEffect(() => {
    validateDescription();
  }, [description, validateDescription]);

  useEffect(() => {
    validateOwners();
  }, [owners, validateOwners]);

  const submitField = (field: string) => {
    if (field === 'description') {
      if (!validateDescription()) {
        return;
      }
      setDescriptionMode(false);
      if (description === savedDescription) {
        return;
      }
    } else if (field === 'owners') {
      if (!validateOwners()) {
        return;
      }
      setOwnersMode(false);
      if (owners === savedOwners) {
        return;
      }
    }
    submitForm([field]);
  };

  const deleteGroup = () => {
    setOpenDeleteDialog(false);
    deleteMutation.mutate({ name: name, etag: etag || '' });
  };

  const handleDeleteDialogClose = () => {
    setOpenDeleteDialog(false);
  };


  if (isLoading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center">
        <CircularProgress />
      </Box>
    );
  }

  if (isError) {
    return (
      <div className="section" data-testid="groups-form-error">
        <Alert severity="error">
          <AlertTitle>Failed to load groups form </AlertTitle>
          <Box sx={{ padding: '1rem' }}>{`${error}`}</Box>
        </Alert>
      </div>
    );
  }

  const initialDescription = response?.description;
  if (description === undefined) {
    setSavedDescription(initialDescription || '');
    setDescription(initialDescription || '');
  }
  const initialOwners = response?.owners;
  if (owners === undefined) {
    setSavedOwners(initialOwners || '');
    setOwners(initialOwners || '');
  }
  if (etag === undefined) {
    setEtag(response?.etag);
  }

  
  const members: string[] =
    response?.members?.map((member) => stripPrefix('user', member)) ||
    ([] as string[]);
  const subgroups: string[] = (response?.nested || []) as string[];
  const globs: string[] = (response?.globs || []) as string[];
  const callerCanModify: boolean = response?.callerCanModify || false;
  const callerCanViewMembers: boolean = response?.callerCanViewMembers || false;
  const numRedacted: number = response?.numRedacted || 0;*/

  const handleChange = (_event: React.SyntheticEvent, newValue: number) => {
    setValue(newValue);
  };

  return (
    <>
      <Box sx={{ width: '100%' }}>
        <Typography variant="h4" sx={{ p: '30px' }}>
          {name}
        </Typography>
        <Box sx={{ borderBottom: 1, borderColor: 'divider' }}>
          <Tabs value={value} onChange={handleChange}>
            <Tab label="Overview" {...a11yProps(0)} />
            <Tab label="Realms Permissions" {...a11yProps(1)} />
            <Tab label="Full Listing" {...a11yProps(2)} />
          </Tabs>
        </Box>
        <CustomTabPanel value={value} index={0}>
          <GroupsOverview name={name} />
        </CustomTabPanel>
        <CustomTabPanel value={value} index={1}>
          Item Two
        </CustomTabPanel>
        <CustomTabPanel value={value} index={2}>
          Item Three
        </CustomTabPanel>
      </Box>
    </>
  );
}
