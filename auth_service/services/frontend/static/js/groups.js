// Copyright 2021 The LUCI Authors.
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

class GroupChooser {
  constructor(element) {
    // Root DOM element.
    this.element = document.getElementById(element);
  }

  // Loads list of groups from a server. Updates group chooser UI.
  // Returns deferred.
  refetchGroups() {
    let self = this;
    let defer = api.groups();
    defer
      .then((response) => {
        self.setGroupList(response.groups);
      })
      .catch((err) => {
        console.log(err);
      });
    return defer;
  }

  // Sets groupList (group-chooser) element.
  setGroupList(groups) {
    let self = this;

    // Adds list item to group-chooser.
    let addElement = function (group) {
      let item = document.createElement('li');
      item.classList.add('list-group-item');
      item.setAttribute('data-group-name', group.name);

      // Group name element.
      let name = document.createElement('p');
      name.classList.add('fw-bold');
      name.classList.add('fs-6');
      name.classList.add('mb-0');
      name.innerHTML = group.name;

      // Description element.
      let desc = document.createElement('small');
      desc.classList.add('mb-0');
      desc.innerHTML = trimGroupDescription(group.description);

      // Add both children to the item.
      item.appendChild(name);
      item.appendChild(desc);

      item.addEventListener('click', function () {
        self.setSelection(group.name);
      });

      self.element.appendChild(item);
      return item;
    };

    groups.map((group) => {
      addElement(group);
    });
  }

  // Adds the active class the selected element, highlighting the clicked on item.
  setSelection(name) {
    let selectionMade = false;
    let groupElements = Array.from(
      document.getElementsByClassName('list-group-item')
    );
    const selectionChangedEvent = new CustomEvent('selectionChanged', {
      bubble: true,
      detail: {
        group: name,
      },
    });

    groupElements.forEach(function (element) {
      if (element.dataset.groupName === name) {
        element.classList.add('active');
      } else {
        element.classList.remove('active');
      }
    });
    this.element.dispatchEvent(selectionChangedEvent);
  }
}

////////////////////////////////////////////////////////////////////////////////
// Common code for 'New group' and 'Edit group' forms.
class GroupForm {
  constructor(element, groupName) {
    this.element = document.getElementById(element);
    this.groupName = groupName;
  }

  show(parent) {
    if (this.groupName) {
      setCurrentGroupInURL(this.groupName);
    }
  }
}

////////////////////////////////////////////////////////////////////////////////s
// Form to view\edit existing group.
class EditGroupForm extends GroupForm {
  constructor(groupName) {
    // Call parent constructor.
    super('edit-group-form', groupName);
    // Reset the form before doing anything with it.
    this.element.reset();
    // Name of the group this form operates on.
    this.groupName = groupName;
  }

  // Loads contents of this from the server.
  load() {
    let self = this;
    let defer = api.groupRead(this.groupName);
    defer.then((response) => {
      self.buildForm(response);
    });
    return defer;
  }

  // Builds the form from the response.
  buildForm(group) {
    // Clone to not manipulate original response.
    const groupClone = { ...group };
    // TODO (cjacomet): Add other environment specifics.

    let members = groupClone.members
      ? groupClone.members.map((member) => common.stripPrefix('user', member))
      : [];
    let globs = groupClone.globs
      ? groupClone.globs.map((glob) => common.stripPrefix('user', glob))
      : [];
    let membersAndGlobs = [].concat(members, globs);

    // TODO (cjacomet): Assert that we can split membersAndGlobs.

    // Converts lists to single text blob.
    groupClone.membersAndGlobs = membersAndGlobs.join('\n') + '\n';
    groupClone.nested = (groupClone.nested || []).join('\n') + '\n';

    // TODO (cjacomet): Set up external group handling.
    // TODO (cjacomet): Set up form submission and deletion.

    this.populateForm(groupClone);
  }

  // Populates the form with the text lists of the group.
  populateForm(group) {
    let heading = document.getElementById('group-heading');
    let textnode = document.createTextNode(group.name);
    let children = heading.childNodes;
    heading.replaceChild(textnode, children[0]);
    document.getElementById('description-box').value = group.description || '';
    document.getElementById('owners-box').value = group.owners;
    document.getElementById('membersAndGlobs').value = group.membersAndGlobs;
    document.getElementById('nested').value = group.nested;
  }
}

// Trims group description to fit single line.
function trimGroupDescription(desc) {
  'use strict';
  if (desc == null) {
    return '';
  }
  let firstLine = desc.split('\n')[0];
  if (firstLine.length > 55) {
    firstLine = firstLine.slice(0, 55) + '...';
  }
  return firstLine;
}

window.onload = () => {
  // Setup global UI elements.
  let groupChooser = new GroupChooser('group-chooser');

  let startEditGroupFlow = (groupName) => {
    let form = new EditGroupForm(groupName);
    form.load();
  };

  groupChooser.element.addEventListener(
    'selectionChanged',
    (e) => {
      if (e.detail.group === null) {
        console.log('new group flow');
      } else {
        startEditGroupFlow(e.detail.group);
      }
    },
    false
  );

  groupChooser.refetchGroups();
};
