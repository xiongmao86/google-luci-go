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

////////////////////////////////////////////////////////////////////////////////
// Utility functions.

// Trims group description to fit single line.
const trimGroupDescription = (desc) => {
  'use strict';
  if (desc == null) {
    return '';
  }
  var firstLine = desc.split('\n')[0];
  if (firstLine.length > 55) {
    firstLine = firstLine.slice(0, 55) + '...';
  }
  return firstLine;
}

////////////////////////////////////////////////////////////////////////////////
// GroupChooser is a scrollable list containing the auth service groups.
class GroupChooser {

  constructor(element) {
    // Root DOM element.
    this.element = document.getElementById(element);

    this.createGroupBtn = document.getElementById("create-group-btn");
  }

  // Loads list of groups from a server.
  // Updates group chooser UI. Returns deferred.
  refetchGroups() {
    var self = this;
    var defer = api.groups();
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
    // Adds list item to group-chooser.
    const addElement = (group) => {
      if ('content' in document.createElement('template')) {
        var template = document.querySelector('#group-scroller-row-template');

        // Clone and grab elements to modify.
        var clone = template.content.cloneNode(true);
        var listEl = clone.querySelector('li');
        var name = clone.querySelector('p');
        var description = clone.querySelector('small');

        // Modify contents and append to parent.
        listEl.setAttribute('data-group-name', group.name);
        name.textContent = group.name;
        description.textContent = trimGroupDescription(group.description);
        this.element.appendChild(clone);
      } else {
        // TODO(cjacomet): Find another way to add group-chooser items.
        // HTML template element is not supported.
        console.error('Unable to load HTML template element, not supported.')
      }
      listEl.addEventListener('click', () => {
        this.setSelection(group.name);
      });
    };

    groups.map((group) => {
      addElement(group);
    });
  }

  // Adds the active class to the selected element,
  // highlighting the group clicked in the scroller.
  setSelection(name) {
    let selectionMade = false;
    const selectionChangedEvent = new CustomEvent('selectionChanged', {
      bubble: true,
      detail: {
        group: name,
      }
    });
    const groupElements = Array.from(document.getElementsByClassName('list-group-item'));

    groupElements.forEach((currentGroup) => {
      if (currentGroup.dataset.groupName === name) {
        currentGroup.classList.add('active');
      } else {
        currentGroup.classList.remove('active');
      }
    });
    this.element.dispatchEvent(selectionChangedEvent);
  }

  // Selects first group available.
  selectDefault() {
    let elements = document.getElementsByClassName('list-group-item');
    if (elements.length) {
      this.setSelection(elements[0].dataset.groupName);
    }
  }

}

////////////////////////////////////////////////////////////////////////////////
// ContentFrame is the outer frame that will load a GroupForm, this can be 
// a NewGroupForm or an EditGroupForm.
class ContentFrame {
  constructor(element) {
    // The root element of this ContentFrame (the container for the GroupForm).
    this.element = document.querySelector(element);
    // The content that this frame currently has (to load or loaded).
    this.content = null;
    // The state of the content in the frame, has it been loaded yet?
    this.loading = null;
  }
  
  // Sets the content of the content frame.
  // Previously clears any content that was in the frame.
  setContent(content) {
    if (this.content) {
      this.content.hide();
      this.content = null;
    }
    // Empty the dom element.
    if (this.element) {
      this.element.textContent = '';
    }

    // Set to the new content.
    this.content = content;
    this.loading = null;

    if (this.content) {
      this.content.show(this.element);
      // trigger content shown handler
    }
  }


  // Loads new content asynchronously using content.load(...) call.
  // |content| is an instance of GroupForm class.
  loadContent(content) {
    let self = this;
    // if (self.content) {
    //   self.content.setInteractionDisabled(true);
    // }
    // Disable interaction while we load content.
    self.loading = content;
    let defer = content.load()
      .then(() => {
        // Switch content only if another 'loadContent' wasn't called before.
        if (self.loading == content) {
          self.setContent(content);
        }
      })
      .catch((error) => {
        // Still loading same content?
        if (self.loading == content) {
          self.setContent(null);
          // append element to frame
          console.log("error unable to load content")
          // Load error pane or alert.
          // self.element.append($(common.render('frame-error-pane', error)));
        }
      });
    return defer;
  };
}

////////////////////////////////////////////////////////////////////////////////
// Common code for 'New group' and 'Edit group' forms.
class GroupForm {

  constructor(template, groupName) {
    // Set this to the cloned filled template!
    this.element = null;
    // Template to use: (new or edit).
    this.template = document.querySelector(template);
    // Name of the group this form operates on.
    this.groupName = groupName;
    this.visible = false;
    this.parent = null;
  }

  // returns a resolved promise, the subclass should overwrite this when
  // making an RPC call.
  load() {
    return new Promise(resolve => {
      resolve();
    });
  }

  hide() {
    this.visible = false;
    if (this.parent) {
      console.log(`attempting to remove ${this.groupName}`)
      while (this.parent.firstChild) {
        let fChild = this.parent.firstChild
        console.log(`attempting to remove ${fChild}`)
        this.parent.removeChild(this.parent.firstChild);
        console.log(`removed ${fChild}`)
      }
      // this.parent.removeChild(this.element);
    }
  }

  show(parent) {
    this.visible = true;
    this.parent = parent;
    this.parent.appendChild(this.element);
    console.log(`appending ${this.groupName}`)
    if (this.groupName) {
      console.log("set current group in url");
    }
  }
}

////////////////////////////////////////////////////////////////////////////////
// Form to view/edit existing groups.
class EditGroupForm extends GroupForm {

  constructor(groupName) {
    // Call parent constructor.
    super('#edit-group-form-template', groupName);
    // Name of the group this form operates on.
    this.groupName = groupName;
  }

  // Get group response and build the form.
  load() {
    var defer = api.groupRead(this.groupName);
    defer.then((response) => {
      this.buildForm(response);
    });
    return defer;
  }

  // Prepare response for html text content.
  buildForm(group) {
    const groupClone = { ...group };

    var members = (groupClone.members ? groupClone.members.map((member) => common.stripPrefix('user', member)) : []);
    var globs = (groupClone.globs ? groupClone.globs.map((glob) => common.stripPrefix('user', glob)) : []);
    var membersAndGlobs = [].concat(members, globs);

    // TODO(cjacomet): Assert that membersAndGlobs can be split.

    // Convert lists into a single text blob.
    groupClone.membersAndGlobs = membersAndGlobs.join('\n') + '\n';
    groupClone.nested = (groupClone.nested || []).join('\n') + '\n';

    // TODO(cjacomet): Set up external group handling.
    // TODO(cjacomet): Set up form submission and deletion.
    this.populateForm(groupClone);
  }

  // Populates the form with the text lists of the group.
  populateForm(group) {
    if ('content' in document.createElement('template')) {
      // Clone and grab elements to modify.
      var clone = this.template.content.cloneNode(true);
      var heading = clone.querySelector('#group-heading');
      var description = clone.querySelector('#description-box');
      var owners = clone.querySelector('#owners-box');
      var membersAndGlobs = clone.querySelector('#membersAndGlobs');
      var nested = clone.querySelector('#nested');
      var deleteBtn = clone.querySelector('#delete-btn');

      // Clear any previous html.
      if (this.element) {
        this.element.innerHTML = '';
      }

      // Modify contents and append to parent.
      heading.textContent = group.name;
      description.textContent = group.description;
      owners.textContent = group.owners;
      membersAndGlobs.textContent = group.membersAndGlobs
      nested.textContent = group.nested;
      this.element = clone;
    } else {
      // TODO(cjacomet): Find another way to add group-content group.
      // HTML template element is not supported.
      console.error('Unable to load HTML template element, not supported.')
    }

    deleteBtn.addEventListener('click', () => {
      let result = confirm(`Are you sure you want to delete ${group.name}?`)
      if (result) {
        console.log(`attempting to delete ${group.name}...`);
        api.groupDelete(group.name, group.etag)
          .then(() => {
            console.log(`deleted ${group.name} successfully!`);
            // TODO(cjacomet): Optimize this to just reload content of scroller and not entire window.
            location.reload();
          })
          .catch((error) => {
            console.log(`failed trying to delete ${group.name}: ${error}`);
            // TODO(cjacomet): Replace alert with error modal to display error to users through UI.
            alert(`failed trying to delete ${group.name}: ${error}`);
          });
      }
    })
  }
}

class NewGroupForm extends GroupForm {

  constructor(element) {
    super(element, '');
  }

  load() {
    this.buildForm()
    return super.load()
  }

  buildForm() {
    if ('content' in document.createElement('template')) {
      var clone = this.template.content.cloneNode(true);
      this.element = clone;
    } else {
      // TODO(cjacomet): Find another way to add group-content group.
      // HTML template element is not supported.
      console.error('Unable to load HTML template element, not supported.')
    }
  }
}

window.onload = () => {
  // Setup global UI elements.
  var groupChooser = new GroupChooser('group-chooser');
  var groupContent = new ContentFrame('#group-content');

  const startNewGroupFlow = () => {
    let form = new NewGroupForm('#new-group-form-template');
    groupContent.loadContent(form);
  };

  const startEditGroupFlow = (groupName) => {
    let form = new EditGroupForm(groupName);
    groupContent.loadContent(form);
  };

  groupChooser.element.addEventListener('selectionChanged', (event) => {
    if (event.detail.group === null) {
      console.log('new group flow');
    } else {
      startEditGroupFlow(event.detail.group);
    }
  });

  groupChooser.createGroupBtn.addEventListener('click', (event) => {
    console.log("create group button clicked");
    startNewGroupFlow();
    groupChooser.setSelection(null);
  })

  const jumpToCurrentGroup = (selectDefault) => {
    if (selectDefault) {
      groupChooser.selectDefault();
    }
  };

  groupChooser.refetchGroups().then(() => {
    jumpToCurrentGroup(true);
  });
};