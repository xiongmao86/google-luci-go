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
// Selector is the dropdown selection menu containing allowlists.
class Selector {
  constructor(element) {
    // Root DOM element.
    this.element = document.getElementById(element);
    this.allowlist_map = {};
  }

  reloadAllowlists() {
    let defer = api.ip_allowlists();
    defer
      .then((response) => {
        this.populate(response.allowlists);
      })
      .catch((err) => {
        console.log(err);
      });
    return defer;
  }

  populate(allowlists) {
    let addToSelector = (name) => {
      let option = document.createElement('option');
      option.text = name;
      option.setAttribute('data-allowlist-name', name);
      this.element.appendChild(option);
    };


    // All allowlists
    allowlists.map((list) => {
      this.allowlist_map[list.name] = list;
      addToSelector(list.name);
    });

    console.log()

    this.element.addEventListener('change', (event) => {
        console.log('selected: ' + event.target.value);
        this.allowlistSelected(event.target.value);
    });
  }

  allowlistSelected(name) {
    const allowlistSelectedEvent = new CustomEvent('allowlistSelected', {
      bubble: true,
      detail: {
        ip_allowlist: name,
      }
    });

    this.element.dispatchEvent(allowlistSelectedEvent);
  }
}

////////////////////////////////////////////////////////////////////////////////
// AllowlistPane is the panel with information about some selected IP allowlist.
class AllowlistPane {
  constructor(element) {
    // Root DOM element.
    this.element = document.getElementById(element);
    this.descriptionBox = document.getElementById('description-box');
    this.subnetBox = document.getElementById('subnet-box');
  }

  populate(ipAllowlist) {
    console.log('inside populate: ' + ipAllowlist);
    this.descriptionBox.value = ipAllowlist.description;
    this.subnetBox.textContent = (ipAllowlist.subnets || []).join('\n');
  }
}

window.onload = () => {
  let selector = new Selector('allowlist-selector');
  let allowlistPane = new AllowlistPane('allowlist-pane');
  selector.reloadAllowlists();
  console.log(selector.allowlist_map);

  selector.element.addEventListener('allowlistSelected', (event) => {
    console.log('inside allowlistselected: ' + event.detail.ip_allowlist);
    if (event.detail.ip_allowlist === null) {
      console.log('allowlist is empty');
    } else {
      allowlistPane.populate(selector.allowlist_map[event.detail.ip_allowlist]);
    }
  })
  console.log(selector.allowlists);
  // allowlistPane.populate(selector.allowlists[0]);
};
