// Copyright 2022 The LUCI Authors.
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
// Constants.

// Enum for kinds of principals.
const PrincipalKind = Object.freeze({
  'PRINCIPAL_KIND_UNSPECIFIED': 0,
  'IDENTITY': 1,
  'GROUP': 2,
  'GLOB': 3,
});

const doLookup = (principal) => {
  // Normalize the principal to the form the API expects. As everywhere in the
  // UI, we assume 'user:' prefix is implied in emails and globs. In addition,
  // emails all have '@' symbol and (unlike external groups such as google/a@b)
  // don't have '/', and globs all have '*' symbol. Everything else is assumed
  // to be a group.
  let isEmail = principal.indexOf('@') != -1 && principal.indexOf('/') == -1;
  let isGlob = principal.indexOf('*') != -1;
  if ((isEmail || isGlob) && principal.indexOf(':') == -1) {
    principal = 'user:' + principal;
  }

  let kind = PrincipalKind.GROUP;
  if (isGlob) {
    kind = PrincipalKind.GLOB;
  } else if (isEmail) {
    kind = PrincipalKind.IDENTITY;
  }
  const lookupPrincipalRequest = {
    'kind': kind,
    'name': principal,
  }
  return api.groupLookup(lookupPrincipalRequest);
}

////////////////////////////////////////////////////////////////////////////////
// Text field to search for a principal.

class SearchBox {

  constructor(element) {
    // Root DOM element.
    this.element = document.querySelector(element);
  }

}

window.onload = () => {
  // Set up global UI elements.
  const searchBox = new SearchBox('#search-box');
  const searchBtn = document.querySelector('#search-btn');
  const doSearch = () => {
    const name = searchBox.element.value;
    console.log('Search term is:', name);
    doLookup(name).then((response) => {
      console.log('Response is:', response);
    });
  }

  // Search if the search button is clicked.
  searchBtn.addEventListener('click', (event) => {
    doSearch();
  });

  // Search if "Enter" is hit.
  searchBox.element.addEventListener('keyup', (e) => {
    if (e.keyCode == 13) {
      doSearch();
    }
  });
}
