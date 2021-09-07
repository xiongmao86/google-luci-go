// Copyright 2014 The LUCI Authors. All rights reserved.
// Use of this source code is governed under the Apache License, Version 2.0
// that can be found in the LICENSE file.

var common = (function () {
    'use strict';

    var exports = {};
    var templatesCache = {};

    // Returns sorted list of groups.
    //
    // Groups without '-' or '/' come first, then groups with '-'. Groups that can
    // be modified by a caller (based on 'caller_can_modify' field if available)
    // always come before read-only groups.
    exports.sortGroupsByName = function (groups) {
        return _.sortBy(groups, function (group) {
            // Note: caller_can_modify is optional, it is fine if its 'undefined'.
            var prefix = group.caller_can_modify ? 'A' : 'B';
            var name = group.name;
            if (name.indexOf('/') != -1) {
                return prefix + 'C' + name;
            }
            if (name.indexOf('-') != -1) {
                return prefix + 'B' + name;
            }
            return prefix + 'A' + name;
        });
    };


    // Fetches handlebars template code from #<templateId> element and renders it.
    // Returns rendered string.
    exports.render = function (templateId, context) {
        var template = templatesCache[templateId];
        if (!template) {
            var source = $('#' + templateId).html();
            template = Handlebars.compile(source);
            templatesCache[templateId] = template;
        }
        return template(context);
    };

    return exports;
}());