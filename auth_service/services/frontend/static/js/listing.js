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


const pluralized = (count, noun) => {
  if (count === 1) {
    return `1 ${noun}`;
  }
  return `${count} ${noun}s`;
}

class GroupListing {
  constructor(data) {
    const template = document.querySelector('#group-listing-template');
    const clone = template.content.cloneNode(true);

    let group = {
      name: data.name,
      members: [],
      globs: [],
      nestedGroups: [],
    }
    if (Object.hasOwn(data, 'members')) {
      group.members = data.members;
    }
    if (Object.hasOwn(data, 'globs')) {
      group.globs = data.globs;
    }
    if (Object.hasOwn(data, 'nested')) {
      group.nestedGroups = data.nested;
    }

    const title = clone.querySelector('#title');
    title.textContent = group.name;
    title.href = common.getGroupPageURL(group.name);

    const totals = clone.querySelector('#summary-totals');
    let summary = pluralized(group.members.length, 'member') + ` \u2014 `;
    if (group.globs.length > 0) {
      summary += pluralized(group.globs.length, 'glob') + ` \u2014 `;
    }
    summary += pluralized(group.nestedGroups.length, 'nested group');
    totals.textContent = summary;

    const memberRowCount = group.members.length + group.globs.length;
    if (memberRowCount > 0) {
      const membersTableBody = clone.querySelector('#members-table > tbody');

      membersTableBody.innerHTML = '';

      group.globs.forEach((glob) => {
        const globRow = new GlobTableRow(glob);
        membersTableBody.appendChild(globRow.element);
      });
      group.members.forEach((member) => {
        const memberRow = new MemberTableRow(member);
        membersTableBody.appendChild(memberRow.element);
      });
    }

    if (group.nestedGroups.length > 0) {
      const nestedGroupsTableBody = clone.querySelector('#nested-groups-table > tbody');

      nestedGroupsTableBody.innerHTML = '';

      group.nestedGroups.forEach((nested) => {
        const nestedGroupRow = new NestedGroupTableRow(nested);
        nestedGroupsTableBody.appendChild(nestedGroupRow.element);
      });
    }

    this.element = clone;
  }

}


class DescendantTableRow {
  constructor(displayText, targetURL) {
    const template = document.querySelector('#descendant-item-template');
    const clone = template.content.cloneNode(true);
    this.element = clone.querySelector('tr');

    const linkEl = this.element.querySelector('a');
    linkEl.textContent = displayText;
    linkEl.setAttribute('href', targetURL);
  }
}


class MemberTableRow extends DescendantTableRow {
  constructor(member) {
    const email = common.stripPrefix('user', member);
    super(email, common.getLookupURL(email));

    this.element.classList.add('border-top');
  }
}


class GlobTableRow extends MemberTableRow {
  constructor(member) {
    super(member);
    this.element.classList.add('table-warning');
  }
}


class NestedGroupTableRow extends DescendantTableRow {
  constructor(group) {
    super(group, common.getGroupListingURL(group));
  }
}

////////////////////////////////////////////////////////////////////////////////
// Address bar manipulation.

const getCurrentGroupInURL = () => {
  return common.getQueryParameter('group');
}



////////////////////////////////////////////////////////////////////////////////


window.onload = () => {
  const groupListingSection = document.querySelector('#group-listing');

  const expandGroup = (group) => {
    api.groupExpand(group)
      .then((response) => {
        groupListingSection.innerHTML = '';
        const groupListing = new GroupListing(response);
        groupListingSection.appendChild(groupListing.element);
      })
      .catch((err) => {
        console.log('error:', err);
      })
  };

  const group = getCurrentGroupInURL();
  expandGroup(group);
}
