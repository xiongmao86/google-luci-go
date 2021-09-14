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

var groups = (function () {
    'use strict';

    var exports = {};

    const GROUPS_ROOT_URL = 'auth/groups';

    // Trims group description to fit single line.
    function trimGroupDescription(desc) {
        if (desc == null) {
            return '';
        }
        var firstLine = desc.split('\n')[0];
        if (firstLine.length > 55) {
            firstLine = firstLine.slice(0, 55) + '...';
        }
        return firstLine;
    }

    var GroupChooser = function (element) {
        // Root DOM element.
        this.element = document.getElementById(element);

        this.interactionDisabled = false;
    };

    // Loads list of groups from a server. Updates group chooser UI.
    // Returns deferred.
    GroupChooser.prototype.refetchGroups = function () {
        var self = this;
        var defer = api.groups();
        defer
            .then(response => {
                self.setGroupList(response.groups);
            }).
            catch(err => { console.log(err); });
        return defer;
    };

    // Sets groupList (group-chooser) element.
    GroupChooser.prototype.setGroupList = function (groups) {
        var self = this;

        // Adds list item to group-chooser.
        var addElement = function (group) {
            var item = document.createElement('li');
            item.classList.add('list-group-item');
            item.id = 'chooser-element';
            item.setAttribute('data-group-name', group.name);
            console.log('group.name: ' + group.name);

            // Group name element.
            var name = document.createElement('p');
            name.classList.add('fw-bold');
            name.classList.add('fs-6');
            name.classList.add('mb-0');
            name.innerHTML = group.name;

            // Description element.
            var desc = document.createElement('small');
            desc.classList.add('mb-0')
            desc.innerHTML = trimGroupDescription(group.description);

            // Add both children to the item.
            item.appendChild(name);
            item.appendChild(desc);

            item.addEventListener('click', function() {
                if (!self.interactionDisabled) {
                    self.setSelection(item.dataset.groupName, null);
                    console.log(this);
                }
                return false;
            });

            self.element.appendChild(item);


            return item;
        };

        groups.map(group => {
            addElement(group);
        });

        console.log(self.interactionDisabled);
     
  
    };


    // Registers new event listener that is called whenever selection changes.
    const onSelectionChanged = new CustomEvent('selectionChanged', {
        bubbles: true,
        detail: { }
    });

    // Returns name of the selected group or null if 'Create new group' is selected.
    // Returns 'undefined' if nothing is selected.
    GroupChooser.prototype.getSelection = function () {
        var active = Array.from(document.getElementsByClassName('list-group-item active'));
        console.log('active: ' + active);
        // 'group-name' attribute of 'Create new group' button is 'null'.
        // return active.length ? active.setAttribute('data-group-name') : undefined;
    };

    // Highlights a group as chosen in group list.
    // If |name| is null, then highlights 'Create new group' button.
    // Also triggers 'selectionChanged' event, passing |state| to the handlers.
    GroupChooser.prototype.setSelection = function (name, state) {
        // Nothing to do?
        var self = this;
        if (this.getSelection() === name) {
            return;
        }
        var selectionMade = false;
        console.log(document.getElementById('chooser-element'));
        var elements = Array.from(document.getElementsByClassName('list-group-item'));
        console.log(elements);

        elements.forEach(element => {  
            console.log('name: ' + name);
            if (element.dataset.groupName === name) {
                element.classList.add('active');
                selectionMade = true;
                console.log(element); 
            } else {
                element.classList.remove('active');
            }
        });
        // elements.map(currentItem =>  {
        //     if (currentItem.data('group-name') === name) {
        //         currentItem.addClass('active');
        //         selectionMade = true;
        //     } else {
        //         currentItem.removeClass('active');
        //     }
        //     });
        if (selectionMade) {
            // currentItem.ensureGroupVisible(name);
            console.log('trigerring handler...');
            self.element.dispatchEvent(onSelectionChanged, {selection: name, state: state});
        }
    };


    ////////////////////////////////////////////////////////////////////////////////
    // Common code for 'New group' and 'Edit group' forms.

    var GroupForm = function (element, groupName) {
        this.element = document.getElementById(element);
        this.groupName = groupName;
    };

    GroupForm.prototype.show = function (parent) {
        if (this.groupName) {
            setCurrentGroupInURL(this.groupName);
        }
    };

    ////////////////////////////////////////////////////////////////////////////////
    // Form to view\edit existing group.

    var EditGroupForm = function (groupName) {
        // Call parent constructor.
        GroupForm.call(this, 'edit-group-form', groupName);
        // Name of the group this form operates on.
        this.groupName = groupName;
    };

    // Inherit from GroupForm.
    EditGroupForm.prototype = Object.create(GroupForm.prototype);

    // Loads contents of this from the server.
    EditGroupForm.prototype.load = function() {
        var self = this;
        var defer = api.groupRead(this.groupName);
        defer.then((response) => {
            console.log(response);
            self.buildForm(response);
        });
        return defer;
    };

    EditGroupForm.prototype.buildForm = function(group) {
        console.log(group);
        var heading = document.getElementById('group-heading');
        var textnode = document.createTextNode(group.name);
        var children = heading.childNodes;
        heading.replaceChild(textnode, children[0]);
        console.log(children);
        console.log(this.element.childNodes);
        document.getElementById('description-box').value = group.description;
        document.getElementById('owners-box').value = group.owners;
        var memsList = '';
        group.members.map(member => {
            memsList += member + '\n';
        })
        document.getElementById('membersAndGlobs').value = memsList;
        var nestedList = '';
        group.nested.map(current => {
            nestedList += current + '\n';
        })
        document.getElementById('nested').value = nestedList;
    };

    ////////////////////////////////////////////////////////////////////////////////
    // Address bar manipulation (to put the currently selected group in URL).
    const initializeGroupInURL = () => {
        var groupName = getCurrentGroupInURL() || common.getAnchor();
        if (groupName) {
            window.history.replaceState(
                { 'group': groupName }, null, GROUPS_ROOT_URL + groupName);
        }
    };

    const getCurrentGroupInURL = () => {
        var p = window.location.pathname;
        if (p.startsWith(GROUPS_ROOT_URL)) {
            return p.slice(GROUPS_ROOT_URL.length);
        }
        return '';
    };

    const setCurrentGroupInURL = (groupName) => {
        if (getCurrentGroupInURL() != groupName) {
            console.log('Pushing to history', groupName);
            window.history.pushState(
                { 'group': groupName }, null, GROUPS_ROOT_URL + groupName);
        }
    };

    const onCurrentGroupInURLChange = (cb) => {
        window.onpopstate = (event) => {
            var s = event.state;
            if (s && s.hasOwnProperty('group')) {
                console.log('Navigated back to', s.group);
                cb(s.group);
            }
        };
    };


    ////////////////////////////////////////////////////////////////////////////////
    // Main entry point, sets up all high-level UI logic.


    exports.onContentLoaded = function () {
        // Setup global UI elements.
        var groupChooser = new GroupChooser('group-chooser');

        // Called to setup 'Edit the group' flow (including deletion of a group).
        // |state| is whatever was passed to 'groupChooser.setSelection' as a second
        // argument or null if selection changed due to user action.
        const startEditGroupFlow = (groupName, state) => {
            var form = new EditGroupForm(groupName);
            form.load();
        };

        // Attach event handlers.
        // groupChooser.onSelectionChanged(function (selection, state) {

        // });
        groupChooser.element.addEventListener('selectionChanged', function (event) {
            console.log('event: ' + event.target.value)
            if (selection === null) {
                console.log('selection was null');
            } else {
                // startEditGroupFlow(selection, null);
                console.log('selection was ' + selection);
            }
        });




        groupChooser.refetchGroups();
        startEditGroupFlow('auth-trusted-services', null);
    };

    return exports;
}());