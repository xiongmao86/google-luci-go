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
            item.setAttribute('data-group-name', group.name);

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
                self.setSelection(group.name, null);
            });

            self.element.appendChild(item);
            return item;
        };

        groups.map(group => {
            addElement(group);
        });
    }

    GroupChooser.prototype.getSelection = function (groups) {

    }

    GroupChooser.prototype.setSelection = function (name, state) {
        var selectionMade = false;
        var groupElements = Array.from(document.getElementsByClassName('list-group-item'));

        groupElements.forEach(function(element) {
            if (element.dataset.groupName === name) {
                element.classList.add('active');
            } else {
                element.classList.remove('active');
            }
        });
    };


    exports.onContentLoaded = function () {
        // Setup global UI elements.
        var groupChooser = new GroupChooser('group-chooser');
        groupChooser.refetchGroups();
    };

    return exports;
}());