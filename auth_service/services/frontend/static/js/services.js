// Copyright 2024 The LUCI Authors.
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
// Utility functions.

const listReplicas = () => {
    return api.listReplicas();
}


class ServicesTable {
    constructor(element) {
        this.element = document.querySelector(element);
        this.tableBody = this.element.querySelector('tbody');

        this.rowTemplate = document.querySelector('#service-row-template');
    }

    clear() {
        this.tableBody.innerHTML = '';
    }

    setServices(services) {
        this.clear();

        services.forEach((service) => {
            const clone = this.rowTemplate.content.cloneNode(true);

            const serviceID = clone.querySelector('#service-id');
            serviceID.textContent = service.replicaId;
            serviceID.setAttribute('href', service.replicaUrl);

            clone.querySelector('#status').textContent = service.pushStatus;
            clone.querySelector('#last-authdb-rev').textContent = service.authDbRev;
            clone.querySelector('#auth-api').textContent = service.authCodeVersion;

            let lag = 'N/A';
            if (Object.hasOwn(service, 'pushStarted')
                    && Object.hasOwn(service, 'pushFinished')) {
                const lag = Date.parse(service.pushFinished) - Date.parse(service.pushStarted);
                clone.querySelector('#lag').textContent = `${lag} ms`;
            }

            this.tableBody.appendChild(clone);
        });
    }
}



window.onload = () => {
    const servicesTable = new ServicesTable('#services-table');

    console.log('Fetching...');
    listReplicas()
    .then((response) => {
        servicesTable.setServices(response.replicas);
    })
    .catch((err) => {
        console.error('Error listing replicas:', err);
    });
}