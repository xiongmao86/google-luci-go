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


class ServicesTable {
    constructor(element) {
        this.element = document.querySelector(element);

        this.primaryServiceId = this.element.querySelector('#primary-service-id');
        this.primaryAuthCodeVersion = this.element.querySelector('#primary-auth-code-version');

        this.replicasSection = this.element.querySelector('#replica-services');
        this.replicaRowTemplate = document.querySelector('#replica-service-row-template');
    }

    clear() {
        this.primaryServiceId.textContent = '';
        this.primaryAuthCodeVersion.textContent = '';
        this.replicasSection.innerHTML = '';
    }

    setData(primaryId, primaryAuthDBRev, primaryAuthCodeVersion, replicas) {
        this.clear();

        // Add the primary service's details.
        this.primaryServiceId.textContent = primaryId;
        this.primaryAuthCodeVersion.textContent = primaryAuthCodeVersion;

        // Add a row for each replica service.
        replicas.forEach((service) => {
            const replicaRow = this.replicaRowTemplate.content.cloneNode(true);

            // Link to the replica service.
            const serviceID = replicaRow.querySelector('#service-id');
            serviceID.textContent = service.appId;
            serviceID.setAttribute('href', service.baseUrl);

            // Set the replica's status depending on the AuthDB revision and
            // status of the last push.
            let pushStatusDetails = { message: 'Unknown', classes: ['bg-secondary'] };
            if (service.authDbRev === primaryAuthDBRev) {
                // Replica's AuthDB is up to date.
                pushStatusDetails = { message: 'OK', classes: ['bg-success'] };
            } else if (service.pushStatus === 'SUCCESS' || service.pushStatus === 'TRANSIENT_ERROR') {
                // The replica's AuthDB is stale, but we expect the next push to
                // succeed.
                pushStatusDetails = { message: 'Syncing', classes: ['bg-warning', 'text-dark'] };
            } else if (service.pushStatus === 'FATAL_ERROR') {
                // The replica's AuthDB is stale, and the most recent push
                // failed fatally.
                pushStatusDetails = { message: 'Error', classes: ['bg-danger'] };
            }
            const statusBadge = replicaRow.querySelector('#push-status');
            statusBadge.textContent = pushStatusDetails.message;
            statusBadge.classList.add(...pushStatusDetails.classes);

            // Set the replica's AuthDB revision and auth code version.
            replicaRow.querySelector('#auth-code-version').textContent = service.authCodeVersion;

            // Calculate the lag (the duration of the last push attempt,
            // successful or not).
            if (Object.hasOwn(service, 'pushStarted')
                && Object.hasOwn(service, 'pushFinished')) {
                const lag = Date.parse(service.pushFinished) - Date.parse(service.pushStarted);
                replicaRow.querySelector('#lag').textContent = `${lag} ms`;
            }

            this.replicasSection.appendChild(replicaRow);
        });
    }
}


window.onload = () => {
    const loadingBox = new common.HidableElement('#loading-box', true);
    const servicesContent = new common.HidableElement('#services-content', false);
    const servicesTable = new ServicesTable('#services-table');

    const updateServiceListing = () => {
        servicesContent.hide();
        loadingBox.show();

        api.listReplicas()
        .then((response) => {
            servicesTable.setData(
                response.primaryRevision.primaryId,
                response.primaryRevision.authDbRev,
                response.authCodeVersion,
                response.replicas);
            servicesContent.show();
        })
        .catch((err) => {
            // TODO: support showing an error on this page.
            console.error('Error listing replicas:', err);
        })
        .finally(() => {
            loadingBox.hide();
        });
    };

    updateServiceListing();
}
