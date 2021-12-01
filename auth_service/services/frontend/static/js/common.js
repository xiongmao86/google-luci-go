// Copyright 2021 The LUCI Authors. All rights reserved.
// Use of this source code is governed under the Apache License, Version 2.0
// that can be found in the LICENSE file.

var common = (function () {
  'use strict';

  var exports = {};

  // Strips '<prefix>:' from a string if it starts with it.
  exports.stripPrefix = (prefix, str) => {
    if (!str) {
      return '';
    }
    if (str.slice(0, prefix.length + 1) == prefix + ':') {
      return str.slice(prefix.length + 1, str.length);
    } else {
      return str;
    }
  };

  // Adds the active class to the selected element,
  // highlighting the element.
  exports.setSelection = (name, element, elementClass) => {
    const selectionChangedEvent = new CustomEvent('selectionChanged', {
      bubble: true,
      detail: {
        selected: name,
      }
    });
    const selectorElements = Array.from(document.getElementsByClassName(elementClass));

    selectorElements.forEach((currentSelection) => {
      if (currentSelection.dataset.name === name) {
        currentSelection.classList.add('active');
      } else {
        currentSelection.classList.remove('active');
      }
    });

    // This is used for the group scroller but not navbar.
    element.dispatchEvent(selectionChangedEvent);
  }

  return exports;
})();