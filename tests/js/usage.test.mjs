import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const { createUsageController } = createRequire(import.meta.url)('../../internal/platform/web/assets/static/usage.js');

function rect(top, height) {
  return () => ({ top, bottom: top + height });
}

function setup({ narrow = false, reduced = false, fail = false, rowTop = 0 } = {}) {
  const calls = { pushed: [], assigned: [], reloaded: 0, scrolls: [], refreshed: 0 };
  const row = { getBoundingClientRect: rect(rowTop, 40) };
  const box = { scrollTop: 0, getBoundingClientRect: rect(100, 200), querySelector: () => row };
  const listeners = {};
  const env = {
    document: {
      addEventListener: (type, handler) => { listeners[type] = handler; },
      querySelector: () => box,
      getElementById: () => ({ scrollIntoView: (options) => calls.scrolls.push(options.behavior) }),
    },
    addEventListener: (type, handler) => { listeners[type] = handler; },
    matchMedia: (query) => ({ matches: query.includes('reduced') ? reduced : narrow }),
    history: { pushState: (_state, _title, href) => calls.pushed.push(href) },
    location: { assign: (href) => calls.assigned.push(href), reload: () => { calls.reloaded += 1; } },
    QWLive: {
      refreshLive: async () => {
        calls.refreshed += 1;
        if (fail) throw new Error('offline');
        return true;
      },
    },
  };
  return { env, calls, box, listeners, controller: createUsageController(env) };
}

function click(href, extra = {}) {
  const event = { prevented: false, preventDefault() { this.prevented = true; }, button: 0, ...extra };
  event.target = { closest: () => (href ? { getAttribute: () => href } : null) };
  return event;
}

describe('choosing a day', () => {
  test('pushes the day without the fragment and refreshes in place', async () => {
    const { controller, calls } = setup();
    const event = click('/usage?day=2026-12-24&days=30#day-2026-12-24');
    await controller.onClick(event);
    assert.ok(event.prevented);
    assert.deepEqual(calls.pushed, ['/usage?day=2026-12-24&days=30']);
    assert.equal(calls.refreshed, 1);
    assert.deepEqual(calls.scrolls, []);
    assert.deepEqual(calls.assigned, []);
  });

  test('brings the day card into view on a narrow screen', async () => {
    const smooth = setup({ narrow: true });
    await smooth.controller.onClick(click('/usage?day=2026-12-24'));
    assert.deepEqual(smooth.calls.scrolls, ['smooth']);
    const still = setup({ narrow: true, reduced: true });
    await still.controller.onClick(click('/usage?day=2026-12-24'));
    assert.deepEqual(still.calls.scrolls, ['auto']);
  });

  test('loads the page when the refresh fails', async () => {
    const { controller, calls } = setup({ fail: true });
    await controller.onClick(click('/usage?day=2026-12-24'));
    assert.deepEqual(calls.assigned, ['/usage?day=2026-12-24']);
  });

  test('leaves other clicks and new-tab clicks to the browser', () => {
    const { controller, calls } = setup();
    for (const event of [click(null), click('/usage?day=1', { metaKey: true }), click('/usage?day=1', { button: 1 })]) {
      assert.equal(controller.onClick(event), null);
      assert.ok(!event.prevented);
    }
    assert.deepEqual(calls.pushed, []);
  });

  test('back and forward refresh, and reload when that fails', async () => {
    const good = setup();
    await good.controller.onPopState();
    assert.equal(good.calls.refreshed, 1);
    const bad = setup({ fail: true });
    await bad.controller.onPopState();
    assert.equal(bad.calls.reloaded, 1);
  });

  test('refreshes once when the local date changes, also with a chosen day', async () => {
    const { env, calls, controller } = setup();
    let now = new Date(2026, 11, 25, 23, 59);
    let tick;
    env.now = () => now;
    env.setInterval = (handler) => { tick = handler; };
    controller.start();
    await tick();
    assert.equal(calls.refreshed, 0);
    now = new Date(2026, 11, 26, 0, 1);
    await tick();
    await tick();
    assert.equal(calls.refreshed, 1);
  });

  test('scrolls only the ledger to the chosen day', () => {
    for (const [rowTop, moved] of [[40, -60], [150, 0], [330, 70]]) {
      const { controller, box, listeners } = setup({ rowTop });
      controller.start();
      assert.equal(box.scrollTop, moved);
      assert.ok(listeners.click && listeners.popstate);
    }
  });
});
