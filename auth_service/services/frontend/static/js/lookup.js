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

class LookupPage {
    constructor(element) {
        this.element = document.getElementById(element)
        this.search = document.getElementById('search-box')
        this.searchButton = document.getElementById('search-button')
    }


    attachEventListeners(lookupCallback) {
        this.element.addEventListener('getRelevantSubgraph', (event) => {
            console.log(`subgraph event triggered`)
            lookupCallback(event.detail.principal)
        })
        

        // when enter is pressed in search box
        this.search.addEventListener('search', (event) => {
            event.preventDefault()
            this.normalizePrincipal(this.search.value)
            this.lookup()
        })

        

        // when Search button is clicked
        this.searchButton.addEventListener('click', (event) => {
            event.preventDefault()
            this.normalizePrincipal(this.search.value)
            this.lookup()
        })
    }


    initializeHistory(cb) {
        let p = this.principalFromURL();
        window.history.replaceState({'principal': p}, null, this.thisPageURL(p));
        window.onpopstate = (event) => {
            let s = event.state;
            if (s && s.hasOwnProperty('principal')) {
                cb();
            }
        }
    }

    principalFromURL() {
        return common.getQueryParameter('p');
    }
    
    thisPageURL() {
        return common.getLookupURL(this.principal)
    }

    updateHistory() {
        if (this.principal != this.principalFromURL()) {
            window.history.pushState({'principal': principal}, null, this.thisPageURL());
        }
    }

    lookup() {
        this.updateHistory(principal)
    }

    normalizePrincipal(principal) {
        let isEmail = principal.indexOf('@') != -1 && principal.indexOf('/') == -1;
        let isGlob = principal.indexOf('*') != -1;
        if ((isEmail || isGlob) && principal.indexOf(':') == -1) {
            principal = 'user:' + principal;
        }
        this.principal = principal
    }
    


    setResults() {

    }
}

class LookupComponent extends LookupPage {
    
    resetState() {

    }
}


class GroupsGraph {
    constructor() {
        this.groupsGraph = {}
        this.subgraph = {}
        this.directlyIncludedGroups = {}
        this.directlyIncludedGroups = {}
    }

    traverseSubgraph() {
    }

    buildSubgraph(response) {
        this.subgraph.nodes = response.nodes
        console.log(this.subgraph)
    }

    getRelevantSubgraph(principal) {
        api.lookup(principal)
            .then((response) => {
                console.log(response)
                this.buildSubgraph(response)
            })
            .catch((err) => {
                console.log(`error getting subgraph: ${err}`);
            })
    }
}

window.onload = () => {
    let groupsGraph = new GroupsGraph();
    // groupsGraph.getRelevantSubgraph('user:cjacomet@google.com');
    lookupPage = new LookupPage('content-box');
    lookupPage.attachEventListeners(groupsGraph.getRelevantSubgraph)
    lookupPage.initializeHistory(lookupPage.lookup)
    lookupPage.lookup(lookupPage.principalFromURL())

}
