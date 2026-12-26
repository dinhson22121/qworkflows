import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const companion3d = require('../../internal/platform/web/assets/static/companion3d.js');
const {
  DEFAULTS,
  REQUIRED_LABELS,
  clampZoom,
  stepZoom,
  clampOrbit,
  createFrameLimiter,
  validateLabels,
  mountCompanion,
} = companion3d;

const VALID_LABELS = Object.freeze({
  zoomIn: 'Zoom in',
  zoomOut: 'Zoom out',
  reset: 'Reset view',
  play: 'Play animation',
  pause: 'Pause animation',
  stage: '3D companion',
});

describe('companion3d classic script exposure', () => {
  test('attaches QWCompanion3D on globalThis and exports via module.exports', () => {
    assert.equal(globalThis.QWCompanion3D, companion3d);
    assert.equal(typeof globalThis.QWCompanion3D.mountCompanion, 'function');
  });
});

describe('companion3d zoom and orbit limits', () => {
  test('clampZoom bounds zoom within min and max and handles non-finite input', () => {
    assert.equal(clampZoom(0.1), DEFAULTS.minZoom);
    assert.equal(clampZoom(5.0), DEFAULTS.maxZoom);
    assert.equal(clampZoom(1.1), 1.1);
    assert.equal(clampZoom(Number.NaN), DEFAULTS.defaultZoom);
  });

  test('stepZoom increments and clamps cleanly', () => {
    assert.ok(Math.abs(stepZoom(1.0, 1) - (1.0 + DEFAULTS.zoomStep)) < 1e-9);
    assert.equal(stepZoom(DEFAULTS.maxZoom, 1), DEFAULTS.maxZoom);
    assert.equal(stepZoom(DEFAULTS.minZoom, -1), DEFAULTS.minZoom);
  });

  test('clampOrbit bounds yaw and pitch', () => {
    assert.deepEqual(clampOrbit(5, -5), { yaw: DEFAULTS.maxYaw, pitch: DEFAULTS.minPitch });
    assert.deepEqual(clampOrbit(-5, 5), { yaw: DEFAULTS.minYaw, pitch: DEFAULTS.maxPitch });
    assert.deepEqual(clampOrbit(0.2, 0.1), { yaw: 0.2, pitch: 0.1 });
  });
});

describe('companion3d frame limiter', () => {
  test('caps rendering at 30 fps and resets cleanly', () => {
    const limiter = createFrameLimiter(30);
    assert.equal(limiter.shouldRender(0), true);
    assert.equal(limiter.shouldRender(16), false);
    assert.equal(limiter.shouldRender(32), false);
    assert.equal(limiter.shouldRender(34), true);
    assert.equal(limiter.shouldRender(50), false);
    limiter.reset();
    assert.equal(limiter.shouldRender(50), true);
  });
});

describe('companion3d required labels and graceful fallback', () => {
  test('throws synchronously when options.labels is missing or incomplete', () => {
    assert.throws(() => mountCompanion(null, { modelUrl: '/static/models/companion.vrm' }), TypeError);
    for (const key of REQUIRED_LABELS) {
      const partial = { ...VALID_LABELS };
      delete partial[key];
      assert.throws(() => validateLabels(partial), TypeError);
      assert.throws(() => mountCompanion(null, { modelUrl: '/static/models/companion.vrm', labels: { ...VALID_LABELS, [key]: '   ' } }), TypeError);
    }
  });

  test('calls onError when element or WebGL is missing', async () => {
    let err = null;
    const ctrl = mountCompanion(null, {
      modelUrl: '/static/models/companion.vrm',
      labels: VALID_LABELS,
      onError(e) { err = e; },
    });
    await new Promise((r) => setImmediate(r));
    assert.ok(err instanceof Error);
    assert.doesNotThrow(() => {
      ctrl.play();
      ctrl.pause();
      ctrl.wave();
      ctrl.setTalking(true);
      ctrl.setLookAt(false);
      ctrl.resetView();
      ctrl.dispose();
    });
  });
});

describe('companion3d keyboard modifiers', () => {
  test('ignores zoom keys pressed with Ctrl, Cmd or Alt so the browser keeps its own zoom', () => {
    assert.equal(companion3d.hasCommandModifier({ ctrlKey: true }), true);
    assert.equal(companion3d.hasCommandModifier({ metaKey: true }), true);
    assert.equal(companion3d.hasCommandModifier({ altKey: true }), true);
  });

  test('handles plain zoom keys without modifiers', () => {
    assert.equal(companion3d.hasCommandModifier({ key: '+' }), false);
    assert.equal(companion3d.hasCommandModifier({ key: '0', shiftKey: true }), false);
  });
});

describe('companion3d frame rate tiers and resize gate', () => {
  test('caps the render budget at 20 fps when talking, 12 fps when only idle motion runs, 30 fps while waving or dragging', () => {
    assert.equal(DEFAULTS.maxFps, 20);
    assert.equal(DEFAULTS.idleFps, 12);
    assert.equal(DEFAULTS.activeFps, 30);
    assert.equal(companion3d.frameRateFor(true, false), 30);
    assert.equal(companion3d.frameRateFor(false, true), 20);
    assert.equal(companion3d.frameRateFor(false, false), 12);
  });

  test('frame limiter honours the per-call fps so an idle tick is skipped at 12 fps', () => {
    const limiter = createFrameLimiter(20);
    assert.equal(limiter.shouldRender(0, 12), true);
    assert.equal(limiter.shouldRender(40, 12), false);
    assert.equal(limiter.shouldRender(84, 12), true);
    assert.equal(limiter.shouldRender(100, 30), false);
    assert.equal(limiter.shouldRender(120, 30), true);
  });

  test('sizeChanged ignores sub-2px jitter and reports real changes in either axis', () => {
    const base = { width: 340, height: 300 };
    assert.equal(companion3d.sizeChanged(base, { width: 340, height: 300 }), false);
    assert.equal(companion3d.sizeChanged(base, { width: 341, height: 301 }), false);
    assert.equal(companion3d.sizeChanged(base, { width: 342, height: 300 }), true);
    assert.equal(companion3d.sizeChanged(base, { width: 340, height: 298 }), true);
  });

  test('renders at most 1.5 device pixels per CSS pixel', () => {
    assert.equal(DEFAULTS.maxDpr, 1.5);
  });
});

describe('companion3d centred framing', () => {
  const fov = DEFAULTS.cameraFov;
  const visibleHeight = (framing) => 2 * framing.baseDistance * Math.tan((fov * Math.PI) / 360);

  test('frames the character on the horizontal centre of the stage by default', () => {
    assert.equal(DEFAULTS.alignX, 0);
  });

  test('frames from the hips up: head in the upper part, hips at the bottom edge', () => {
    const framing = companion3d.frameForBody({ headTopY: 1.6, hipsY: 0.95, centerX: 0.1, centerZ: -0.2, fov, viewHeightPx: 300 });
    const visibleH = visibleHeight(framing);
    const topY = framing.targetY + visibleH / 2;
    const bottomY = framing.targetY - visibleH / 2;
    assert.ok(Math.abs((topY - 1.6) / visibleH - DEFAULTS.frameHeadTopRatio) < 0.005);
    assert.ok(Math.abs(bottomY - 0.95) < 0.005);
    assert.equal(framing.targetX, 0.1);
    assert.equal(framing.targetZ, -0.2);
  });

  test('keeps the requested pixel reserve free below the hips, without changing the head position', () => {
    const framing = companion3d.frameForBody({ headTopY: 1.6, hipsY: 0.95, centerX: 0, centerZ: 0, fov, viewHeightPx: 300, reservePx: 44 });
    const visibleH = visibleHeight(framing);
    const bottomY = framing.targetY - visibleH / 2;
    assert.ok(Math.abs((0.95 - bottomY) / visibleH - 44 / 300) < 0.005);
    assert.ok(Math.abs((framing.targetY + visibleH / 2 - 1.6) / visibleH - DEFAULTS.frameHeadTopRatio) < 0.005);
  });

  test('makes the character bigger than the old mid-thigh framing', () => {
    const framing = companion3d.frameForBody({ headTopY: 1.6, hipsY: 0.95, centerX: 0, centerZ: 0, fov, viewHeightPx: 300 });
    assert.ok(visibleHeight(framing) < 1.5);
  });
});

describe('companion3d pointer look frame rate', () => {
  test('raises the frame rate only while the head is still turning', () => {
    assert.equal(companion3d.frameRateFor(false, false, 20), 20);
    assert.equal(companion3d.frameRateFor(false, false, 12), 12);
    assert.equal(companion3d.frameRateFor(true, false, 12), 30);
    assert.equal(companion3d.frameRateFor(false, true, 12), 20);
  });
});

describe('companion3d head clearance', () => {
  test('places the head top at the requested pixel distance below the top of the stage', () => {
    const fov = DEFAULTS.cameraFov;
    const framing = companion3d.frameForBody({ headTopY: 1.6, hipsY: 0.95, centerX: 0, centerZ: 0, fov, viewHeightPx: 300, headTopPx: 60, reservePx: 44 });
    const visibleH = 2 * framing.baseDistance * Math.tan((fov * Math.PI) / 360);
    assert.ok(Math.abs((framing.targetY + visibleH / 2 - 1.6) / visibleH - 60 / 300) < 0.005);
  });
});

describe('companion3d context and click', () => {
  test('keeps a lost context restorable and reports both events', () => {
    const listeners = {};
    const canvas = { addEventListener: (type, fn) => { listeners[type] = fn; } };
    const seen = [];
    companion3d.watchContext(canvas, { onLost: () => seen.push('lost'), onRestored: () => seen.push('restored') });
    let prevented = false;
    listeners.webglcontextlost({ preventDefault: () => { prevented = true; } });
    listeners.webglcontextrestored({});
    assert.equal(prevented, true);
    assert.deepEqual(seen, ['lost', 'restored']);
  });

  test('takes a press on her as a click, not a drag or a press beside her', () => {
    const box = { left: 100, width: 300 };
    assert.equal(companion3d.isClickOnCharacter({ x: 250, y: 90 }, { x: 252, y: 91 }, box), true);
    assert.equal(companion3d.isClickOnCharacter({ x: 250, y: 90 }, { x: 290, y: 90 }, box), false);
    assert.equal(companion3d.isClickOnCharacter({ x: 120, y: 90 }, { x: 120, y: 90 }, box), false);
  });
});

describe('companion3d Space on something focused inside the stage', () => {
  function press(target) {
    const calls = [];
    const s = { stage: {}, paused: false, controller: { pause: () => calls.push('pause'), play: () => calls.push('play') } };
    let prevented = false;
    companion3d.createInput(s, {}, {}).onKeyDown({ key: ' ', target: target ?? s.stage, preventDefault: () => { prevented = true; } });
    return { calls, prevented };
  }

  test('pauses when the stage itself has focus', () => {
    assert.deepEqual(press(), { calls: ['pause'], prevented: true });
  });

  test('is left to the focused button or link', () => {
    assert.deepEqual(press({ tagName: 'BUTTON' }), { calls: [], prevented: false });
    assert.deepEqual(press({ tagName: 'A' }), { calls: [], prevented: false });
  });
});

describe('companion3d small and hidden stages', () => {
  const fov = DEFAULTS.cameraFov;
  const body = { headTopY: 1.6, hipsY: 0.95, centerX: 0, centerZ: 0, fov, reservePx: 58, headTopPx: 80 };

  test('never gives the camera an invalid number', () => {
    for (const viewHeightPx of [0, 1, 60, 133, 134, 150]) {
      const framing = companion3d.frameForBody({ ...body, viewHeightPx });
      assert.ok(Number.isFinite(framing.targetY), `targetY at ${viewHeightPx}`);
      assert.ok(Number.isFinite(framing.baseDistance) && framing.baseDistance > 0, `distance at ${viewHeightPx}`);
    }
  });

  test('keeps the framing of a normal stage', () => {
    const framing = companion3d.frameForBody({ ...body, viewHeightPx: 300 });
    const visibleH = 2 * framing.baseDistance * Math.tan((fov * Math.PI) / 360);
    assert.ok(Math.abs(visibleH - 0.65 / (1 - 80 / 300 - 58 / 300)) < 0.005);
  });
});

describe('companion3d warm up before the first frame', () => {
  const texture = (name) => ({ isTexture: true, name });

  function scene(...materials) {
    return { traverse(visit) { materials.forEach((material) => visit({ material })); } };
  }

  function fakeRenderer(log) {
    return {
      initTexture: (t) => log.push(t.name),
      compileAsync: async () => log.push('compile'),
    };
  }

  test('uploads every texture once, one per turn, then compiles', async () => {
    const log = [];
    const shared = texture('a');
    const graph = scene({ map: shared, uniforms: { shade: { value: texture('b') }, none: { value: null } } }, [{ map: shared }]);

    await companion3d.warmUp({ renderer: fakeRenderer(log), scene: graph, camera: {}, pause: async () => log.push('pause'), stop: () => false });

    assert.deepEqual(log, ['a', 'pause', 'b', 'pause', 'compile']);
  });

  test('stops when the card is gone', async () => {
    const log = [];
    let disposed = false;

    await companion3d.warmUp({ renderer: fakeRenderer(log), scene: scene({ map: texture('a'), normalMap: texture('b') }), camera: {}, pause: async () => { disposed = true; }, stop: () => disposed });

    assert.deepEqual(log, ['a']);
  });
});
