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

import { expect } from 'chai';
import { Duration } from 'luxon';
import { destroy, types } from 'mobx-state-tree';
import sinon, { SinonFakeTimers } from 'sinon';

import { FakeStorage } from '../libs/test_utils/fake_storage';
import { BuildStepsConfig, UserConfig } from './user_config';

describe('BuildStepsConfig', () => {
  it('should set pins recursively', async () => {
    const store = BuildStepsConfig.create({});
    after(() => destroy(store));

    // When pinned is true, set pins for all ancestors.
    store.setStepPin('parent|step|child', true);
    expect(store.stepIsPinned('parent')).to.be.true;
    expect(store.stepIsPinned('parent|step')).to.be.true;
    expect(store.stepIsPinned('parent|step|child')).to.be.true;
    expect(store.stepIsPinned('parent|step|child2')).to.be.false;
    expect(store.stepIsPinned('parent|step2')).to.be.false;
    expect(store.stepIsPinned('parent|step2|child1')).to.be.false;

    store.setStepPin('parent|step|child2', true);
    expect(store.stepIsPinned('parent')).to.be.true;
    expect(store.stepIsPinned('parent|step')).to.be.true;
    expect(store.stepIsPinned('parent|step|child')).to.be.true;
    expect(store.stepIsPinned('parent|step|child2')).to.be.true;
    expect(store.stepIsPinned('parent|step2')).to.be.false;
    expect(store.stepIsPinned('parent|step2|child1')).to.be.false;

    store.setStepPin('parent|step2|child', true);
    expect(store.stepIsPinned('parent')).to.be.true;
    expect(store.stepIsPinned('parent|step')).to.be.true;
    expect(store.stepIsPinned('parent|step|child')).to.be.true;
    expect(store.stepIsPinned('parent|step|child2')).to.be.true;
    expect(store.stepIsPinned('parent|step2')).to.be.true;
    expect(store.stepIsPinned('parent|step2|child')).to.be.true;

    // When pinned is false, remove pins for all descendants.
    store.setStepPin('parent|step', false);
    expect(store.stepIsPinned('parent')).to.be.true;
    expect(store.stepIsPinned('parent|step')).to.be.false;
    expect(store.stepIsPinned('parent|step|child')).to.be.false;
    expect(store.stepIsPinned('parent|step|child2')).to.be.false;
    expect(store.stepIsPinned('parent|step2')).to.be.true;
    expect(store.stepIsPinned('parent|step2|child')).to.be.true;
  });
});

describe('UserConfig', () => {
  let timer: SinonFakeTimers;
  beforeEach(() => {
    timer = sinon.useFakeTimers();
  });
  afterEach(() => {
    timer.restore();
  });

  it('should interact with storage correctly', () => {
    const storage = new FakeStorage();
    const transientKeysTTL = Duration.fromObject({ hour: 2 }).toMillis();
    const store1 = UserConfig.create({ cacheKey: 'cacheKey' }, { storage, transientKeysTTL });
    after(() => destroy(store1));

    store1.build.steps.setStepPin('parent|child', true);
    store1.build.steps.setStepPin('parent|child2', true);
    store1.build.inputProperties.setFolded('inputKey1', true);
    store1.build.inputProperties.setFolded('inputKey2', true);
    store1.build.outputProperties.setFolded('outputKey1', true);
    store1.build.outputProperties.setFolded('outputKey2', true);

    timer.runAll();
    timer.tick(Duration.fromObject({ hour: 1 }).toMillis());

    store1.build.steps.setStepPin('parent|child2', true);
    store1.build.inputProperties.setFolded('inputKey2', true);
    store1.build.inputProperties.setFolded('inputKey3', true);
    store1.build.outputProperties.setFolded('outputKey2', true);
    store1.build.outputProperties.setFolded('outputKey3', true);

    timer.runAll();
    timer.tick(Duration.fromObject({ hour: 1 }).toMillis());

    const store2 = UserConfig.create({ cacheKey: 'cacheKey' }, { storage, transientKeysTTL });
    after(() => destroy(store2));

    // Keys that were stale.
    expect(store2.build.steps.stepIsPinned('parent|child')).to.be.false;
    expect(store2.build.inputProperties.isFolded('inputKey1')).to.be.false;
    expect(store2.build.outputProperties.isFolded('outputKey1')).to.be.false;

    // Keys that were recently created/updated.
    expect(store2.build.steps.stepIsPinned('parent|child2')).to.be.true;
    expect(store2.build.inputProperties.isFolded('inputKey2')).to.be.true;
    expect(store2.build.inputProperties.isFolded('inputKey3')).to.be.true;
    expect(store2.build.outputProperties.isFolded('outputKey2')).to.be.true;
    expect(store2.build.outputProperties.isFolded('outputKey3')).to.be.true;
  });

  it('should interact with storage correctly when not a root store', () => {
    const RootStore = types
      .model({
        userConfig: UserConfig,
      })
      .actions((self) => ({
        modifyDefaultBuildTabNameFromParent(tabName: string) {
          self.userConfig.build.setDefaultTab(tabName);
        },
      }));

    const storage = new FakeStorage();
    const store1 = RootStore.create({ userConfig: { cacheKey: 'cacheKey' } }, { storage });
    after(() => destroy(store1));

    store1.modifyDefaultBuildTabNameFromParent('new tab name');
    expect(store1.userConfig.build.defaultTabName).to.eq('new tab name');

    timer.runAll();
    timer.tick(Duration.fromObject({ hour: 1 }).toMillis());

    const store2 = UserConfig.create({ cacheKey: 'cacheKey' }, { storage });
    after(() => destroy(store2));
    expect(store2.build.defaultTabName).to.eq('new tab name');
  });
});
