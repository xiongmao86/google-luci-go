// Copyright 2023 The LUCI Authors.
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

import { observer } from 'mobx-react-lite';

import { MiloLink } from '../../../components/link';
import { getBotLink, getBuildbucketLink, getInvocationLink } from '../../../libs/build_utils';
import { getSwarmingTaskURL } from '../../../libs/url_utils';
import { useStore } from '../../../store';

export const InfraSection = observer(() => {
  const store = useStore();

  const build = store.buildPage.build;
  if (!build) {
    return <></>;
  }

  const botLink = build.data.infra?.swarming ? getBotLink(build.data.infra.swarming) : null;
  const invocationLink = build.data.infra?.resultdb?.invocation
    ? getInvocationLink(build.data.infra.resultdb.invocation)
    : null;

  return (
    <>
      <h3>Infra</h3>
      <table>
        <tbody>
          <tr>
            <td>Buildbucket ID:</td>
            <td>
              <MiloLink link={getBuildbucketLink(CONFIGS.BUILDBUCKET.HOST, build.data.id)} target="_blank" />
            </td>
          </tr>
          {build.data.infra?.swarming && (
            <>
              <tr>
                <td>Swarming Task:</td>
                <td>
                  {build.data.infra.swarming.taskId ? (
                    <a
                      href={getSwarmingTaskURL(build.data.infra.swarming.hostname, build.data.infra.swarming.taskId)}
                      target="_blank"
                    >
                      {build.data.infra.swarming.taskId}
                    </a>
                  ) : (
                    'N/A'
                  )}
                </td>
              </tr>
              <tr>
                <td>Bot:</td>
                <td>{botLink ? <MiloLink link={botLink} target="_blank" /> : 'N/A'}</td>
              </tr>
              <tr>
                <td>Service Account:</td>
                <td>{build.data.infra.swarming.taskServiceAccount}</td>
              </tr>
              <tr>
                <td>Ancestor Builds:</td>
                <td>
                  {!build.data.ancestorIds?.length
                    ? 'no ancestor builds'
                    : build.data.ancestorIds.map((id) => (
                        <a href="/b/${id}" target="_blank">
                          {id}
                        </a>
                      ))}
                </td>
              </tr>
            </>
          )}
          {build?.recipeLink && (
            <tr>
              <td>Recipe:</td>
              <td>
                <MiloLink link={build.recipeLink} target="_blank" />
              </td>
            </tr>
          )}
          <tr>
            <td>ResultDB Invocation:</td>
            <td>{invocationLink ? <MiloLink link={invocationLink} target="_blank" /> : 'None'}</td>
          </tr>
        </tbody>
      </table>
    </>
  );
});
