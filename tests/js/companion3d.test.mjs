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
  computeIdlePose,
  computeBlinkWeight,
  computeWavePose,
  computeTalkingWeight,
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

describe('companion3d idle, blink, wave, and talking poses', () => {
  test('computeIdlePose keeps arms slightly away from the body with a clear elbow bend and a slow weight shift', () => {
    const p0 = computeIdlePose(0);
    assert.ok(p0.leftArmZ > -1.4 && p0.leftArmZ < -1.25);
    assert.ok(p0.rightArmZ < 1.4 && p0.rightArmZ > 1.25);
    assert.ok(Math.abs(p0.leftLowerArmY) >= 0.4 && Math.abs(p0.leftLowerArmY) <= 0.6);
    assert.ok(Math.abs(p0.leftLowerArmY) >= 0.4 && Math.abs(p0.rightLowerArmY) >= 0.4);
    assert.notEqual(computeIdlePose(0).weightX, computeIdlePose(2).weightX);
  });

  test('computeIdlePose returns bounded breathing, sway, lowered arms, and slight elbow bend', () => {
    const p0 = computeIdlePose(0);
    const p1 = computeIdlePose(0.8);
    assert.ok(p0.leftArmZ < -1.0 && p0.rightArmZ > 1.0);
    assert.ok(p0.leftLowerArmY < 0 && p0.rightLowerArmY > 0);
    assert.notEqual(p0.breathY, p1.breathY);
    assert.ok(Math.abs(p1.headYaw) <= 0.061);
  });

  test('computeBlinkWeight stays zero outside blink window and peaks near 1 inside it', () => {
    assert.equal(computeBlinkWeight(0.5, 4.0, 0.2), 0);
    assert.equal(computeBlinkWeight(3.7, 4.0, 0.2), 0);
    const peak = computeBlinkWeight(3.9, 4.0, 0.2);
    assert.ok(peak > 0.99 && peak <= 1.0);
    assert.equal(computeBlinkWeight(4.1, 4.0, 0.2), 0);
  });

  test('computeWavePose activates smoothly, raises right forearm beside shoulder, and ends after duration', () => {
    assert.equal(computeWavePose(-0.1).active, false);
    const mid = computeWavePose(0.7, 1.4);
    assert.equal(mid.active, true);
    assert.equal(mid.blend, 1);
    assert.ok(mid.lowerArmZ < -1.5 && mid.lowerArmY > 1.0);
    assert.equal(computeWavePose(1.5, 1.4).active, false);
  });

  test('computeTalkingWeight is zero when silent and bounded when talking', () => {
    assert.equal(computeTalkingWeight(1.0, false), 0);
    const w = computeTalkingWeight(0.1, true);
    assert.ok(w >= 0 && w <= 0.55);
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

describe('companion3d pebble frame rate', () => {
  test('raises the frame rate for the pebble only while it hops or wobbles', () => {
    assert.equal(companion3d.frameRateFor(false, false, 30), 30);
    assert.equal(companion3d.frameRateFor(false, false, 20), 20);
    assert.equal(companion3d.frameRateFor(false, false, 12), 12);
    assert.equal(companion3d.frameRateFor(true, false, 12), 30);
    assert.equal(companion3d.frameRateFor(false, true, 12), 20);
  });
});

describe('companion3d relaxed rest pose and head clearance', () => {
  test('blends the alternative rest pose in for a few seconds every 30 seconds and back out', () => {
    assert.equal(companion3d.computeRestWeight(0), 0);
    assert.equal(companion3d.computeRestWeight(15), 0);
    assert.equal(companion3d.computeRestWeight(26), 1);
    assert.equal(companion3d.computeRestWeight(30), 0);
    const ramp = companion3d.computeRestWeight(21.75);
    assert.ok(ramp > 0 && ramp < 1);
  });

  test('places the head top at the requested pixel distance below the top of the stage', () => {
    const fov = DEFAULTS.cameraFov;
    const framing = companion3d.frameForBody({ headTopY: 1.6, hipsY: 0.95, centerX: 0, centerZ: 0, fov, viewHeightPx: 300, headTopPx: 60, reservePx: 44 });
    const visibleH = 2 * framing.baseDistance * Math.tan((fov * Math.PI) / 360);
    assert.ok(Math.abs((framing.targetY + visibleH / 2 - 1.6) / visibleH - 60 / 300) < 0.005);
  });
});
