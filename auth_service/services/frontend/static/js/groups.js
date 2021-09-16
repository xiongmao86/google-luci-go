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
        var tbody = document.querySelector('#group-chooser');
        var template = document.querySelector('#group-scroller-row-template');

        var clone = template.content.cloneNode(true);
        var name = clone.querySelector('p');
        name.textContent = group.name;
        var description = clone.querySelector('small');
        description.textContent = trimGroupDescription(group.description);
        console.log(clone);
        tbody.appendChild(clone);
      } 
      return template;
    };

    groups.map((group) => {
      addElement(group);
    });
  }
}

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

window.onload = () => {
  // Setup global UI elements.
  var groupChooser = new GroupChooser('group-chooser');
  groupChooser.refetchGroups();
};