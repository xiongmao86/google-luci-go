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

import { assert } from 'chai';
import Sinon, * as sinon from 'sinon';

import { batched, BatchOption } from './batched_fn';

describe('batched_fn', () => {
  let batchedFn: (
    opt: BatchOption,
    batchKey: string,
    batchParam: number[],
    shouldErr?: boolean
  ) => Promise<[string, number[]]>;
  let fnSpy: Sinon.SinonSpy<[string, number[], boolean?], Promise<[string, number[]]>>;
  let timer: sinon.SinonFakeTimers;

  beforeEach(() => {
    timer = sinon.useFakeTimers();
    const fn = (batchKey: string, batchParam: number[], shouldErr = false) => {
      if (shouldErr) {
        return Promise.reject('fn call err');
      }
      return Promise.resolve<[string, number[]]>([batchKey, batchParam]);
    };

    fnSpy = sinon.spy(fn);
    batchedFn = batched({
      fn: fnSpy,
      combineParamSets: ([batchKey1, batchParam1, shouldErr1], [batchKey2, batchParam2, shouldErr2]) => {
        if (batchKey1 !== batchKey2) {
          return { ok: false, value: '' };
        }
        return {
          ok: true,
          value: [batchKey1, [...batchParam1, ...batchParam2], shouldErr1 || shouldErr2],
        };
      },
      splitReturn: (paramSets, ret) => {
        let pivot = 0;
        const splitRets: Array<[string, number[]]> = [];
        for (const [, batchParam] of paramSets) {
          splitRets.push([ret[0], ret[1].slice(pivot, pivot + batchParam.length)]);
          pivot += batchParam.length;
        }

        return splitRets;
      },
    });
  });

  afterEach(() => {
    timer.restore();
  });

  it('should batch calls together', async () => {
    const prom1 = batchedFn({ maxPendingMs: 10 }, 'key1', [1, 2]);
    const prom2 = batchedFn({ maxPendingMs: 10 }, 'key1', [3, 4, 5]);
    assert.strictEqual(fnSpy.callCount, 0);

    // Should process the pending batch at 10ms.
    assert.strictEqual(timer.runAll(), 10);
    assert.strictEqual(fnSpy.callCount, 1);
    assert.strictEqual(fnSpy.getCall(0).args[0], 'key1');
    assert.deepEqual(fnSpy.getCall(0).args[1], [1, 2, 3, 4, 5]);

    // Check returns.
    const ret1 = await prom1;
    const ret2 = await prom2;
    assert.deepEqual(ret1, ['key1', [1, 2]]);
    assert.deepEqual(ret2, ['key1', [3, 4, 5]]);

    // Start a new batch.
    const prom3 = batchedFn({ maxPendingMs: 20 }, 'key1', [6, 7]);
    const prom4 = batchedFn({ maxPendingMs: 20 }, 'key1', [8]);
    assert.strictEqual(fnSpy.callCount, 1);

    // Should process the pending batch at 30ms.
    assert.strictEqual(timer.runAll(), 30);
    assert.strictEqual(fnSpy.callCount, 2);
    assert.strictEqual(fnSpy.getCall(1).args[0], 'key1');
    assert.deepEqual(fnSpy.getCall(1).args[1], [6, 7, 8]);

    // Check returns.
    const ret3 = await prom3;
    const ret4 = await prom4;
    assert.deepEqual(ret3, ['key1', [6, 7]]);
    assert.deepEqual(ret4, ['key1', [8]]);
  });

  it('should process calls within maxPendingMs', async () => {
    // Make the first call with a high maximum pending duration.
    const prom1 = batchedFn({ maxPendingMs: 100 }, 'key1', [1, 2]);
    assert.strictEqual(fnSpy.callCount, 0);

    timer.tick(10);
    // The first call hasn't reached its maximum pending duration yet.
    assert.strictEqual(fnSpy.callCount, 0);

    // Make the second call with a lower maximum pending duration.
    const prom2 = batchedFn({ maxPendingMs: 10 }, 'key1', [3, 4, 5]);
    assert.strictEqual(fnSpy.callCount, 0);

    timer.tick(10);
    // The second call reached its maximum pending duration.
    // The call should've been resolved.
    assert.strictEqual(fnSpy.callCount, 1);
    assert.strictEqual(fnSpy.getCall(0).args[0], 'key1');
    assert.deepEqual(fnSpy.getCall(0).args[1], [1, 2, 3, 4, 5]);
    const ret1 = await prom1;
    assert.deepEqual(ret1, ['key1', [1, 2]]);

    // The first call should've been resolved with the second call.
    const ret2 = await prom2;
    assert.deepEqual(ret2, ['key1', [3, 4, 5]]);
  });

  it('should start a new batch when the calls cannot be batched together', async () => {
    const prom1 = batchedFn({ maxPendingMs: 100 }, 'key1', [1, 2]);
    assert.strictEqual(fnSpy.callCount, 0);

    timer.tick(10);
    // The first call hasn't reached its maximum pending duration yet.
    assert.strictEqual(fnSpy.callCount, 0);

    // Schedule a second call that cannot be combined with the first call.
    const prom2 = batchedFn({ maxPendingMs: 100 }, 'key2', [3, 4, 5]);

    // The first call should be processed immediately, since a new batch is
    // forced to start.
    assert.strictEqual(fnSpy.callCount, 1);
    assert.strictEqual(fnSpy.getCall(0).args[0], 'key1');
    assert.deepEqual(fnSpy.getCall(0).args[1], [1, 2]);
    const ret1 = await prom1;
    assert.deepEqual(ret1, ['key1', [1, 2]]);

    // Should be processed the second batch at 110ms.
    assert.strictEqual(timer.runAll(), 110);
    assert.strictEqual(fnSpy.callCount, 2);
    assert.strictEqual(fnSpy.getCall(1).args[0], 'key2');
    assert.deepEqual(fnSpy.getCall(1).args[1], [3, 4, 5]);
    const ret2 = await prom2;
    assert.deepEqual(ret2, ['key2', [3, 4, 5]]);
  });

  it('should forward error to all batched calls', async () => {
    const prom1 = batchedFn({ maxPendingMs: 10 }, 'key1', [1, 2]);
    const prom2 = batchedFn({ maxPendingMs: 10 }, 'key1', [3, 4, 5], true);
    assert.strictEqual(fnSpy.callCount, 0);

    // Should process the pending batch at 10ms.
    assert.strictEqual(timer.runAll(), 10);
    assert.strictEqual(fnSpy.callCount, 1);
    assert.strictEqual(fnSpy.getCall(0).args[0], 'key1');
    assert.deepEqual(fnSpy.getCall(0).args[1], [1, 2, 3, 4, 5]);

    // Check returns.
    try {
      await prom1;
      assert.fail("should've thrown an error");
    } catch (e) {
      assert.equal(e, 'fn call err');
    }
    try {
      await prom2;
      assert.fail("should've thrown an err");
    } catch (e) {
      assert.equal(e, 'fn call err');
    }

    // Start a new batch.
    const prom3 = batchedFn({ maxPendingMs: 20 }, 'key1', [6, 7]);
    const prom4 = batchedFn({ maxPendingMs: 20 }, 'key1', [8]);
    assert.strictEqual(fnSpy.callCount, 1);

    // The new batch should work just fine.
    assert.strictEqual(timer.runAll(), 30);
    assert.strictEqual(fnSpy.callCount, 2);
    assert.strictEqual(fnSpy.getCall(1).args[0], 'key1');
    assert.deepEqual(fnSpy.getCall(1).args[1], [6, 7, 8]);

    // Check returns.
    const ret3 = await prom3;
    const ret4 = await prom4;
    assert.deepEqual(ret3, ['key1', [6, 7]]);
    assert.deepEqual(ret4, ['key1', [8]]);
  });
});
