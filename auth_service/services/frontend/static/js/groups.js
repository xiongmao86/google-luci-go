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

    var GroupChooser = function ($element, allowCreateGroup) {
        // Root jquery DOM element.
        this.$element = $element
        // True to fetch and show external groups.
        this.showExternalGroups = false;
        // True to show "Create a new group" item.
        this.allowCreateGroup = allowCreateGroup;
        // Currently known list of groups as shown in UI.
        this.groupList = [];
        // Just names. To avoid building this list for use in search all the time.
        this.groupNames = [];
        // Same list, but as a dict: group name -> group object.
        this.groupMap = {};
        // Mapping group name -> jQuery element, plus null -> "new group" element.
        this.groupToItemMap = {};
        // If true, selection won't change on clicks in UI.

        // Make group chooser use scroll bar.
        this.$element.slimScroll({ height: '657px', wheelStep: 1 });
    };

    // Loads list of groups from a server. Updates group chooser UI.
    // Returns deferred.
    GroupChooser.prototype.refetchGroups = function () {
        var self = this;
        var defer = api.groups(!this.showExternalGroups);
        defer
            .then(response => {
                self.setGroupList(response.groups);
            }).
            catch(err => { console.log(err); });
        return defer;
    };

    GroupChooser.prototype.setGroupList = function (groups) {
        var self = this;

        self.groupList = common.sortGroupsByName(groups);
        self.groupMap = {};
        self.groupToItemMap = {};
        self.groupNames = [];

        self.groupList.map(group => {
            self.groupMap[group.name] = group;
            self.groupNames.push(group.name);
        });

        var addElement = function (markup, group) {
            var item = $(markup);
            item.addClass('chooser-element');
            item.data('group-name', group.name);
            item.html(`<h5>${group.name}</h5><small>${trimGroupDescription(group.description)}</small>`);
            item.appendTo(self.$element)
            return item;
        };

        self.$element.addClass('list-group');
        self.$element.empty();

        groups.map(group => {
            var result = common.render('group-chooser-item-template', group);
            self.groupToItemMap[group.name] = addElement(result, group);
            self.groupToItemMap[group.name].text = group.name;
        });
    }

    exports.onContentLoaded = function () {
        // Setup global UI elements.
        var groupChooser = new GroupChooser($('#group-chooser'), false);
        groupChooser.refetchGroups();
    };

    return exports;
}());