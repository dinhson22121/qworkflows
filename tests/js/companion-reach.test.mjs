import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const assets = '../../internal/platform/web/assets/static';
const reach = require(`${assets}/companion-reach.js`);
const director = require(`${assets}/companion-director.js`);
const engine = await import(`${assets}/vendor/companion3d-engine.min.mjs`);

const near = (a, b, tolerance = 1e-3) => assert.ok(Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2]) < tolerance, `${a} is not near ${b}`);
const add = (a, b) => a.map((v, i) => v + b[i]);
const sub = (a, b) => a.map((v, i) => v - b[i]);

function solved(shoulder, elbow, wrist, target) {
  const turn = reach.solveArm({ shoulder, elbow, wrist, target });
  const upperArm = sub(elbow, shoulder);
  const forearm = reach.rotate(turn.lower, sub(wrist, elbow));
  return add(shoulder, reach.rotate(turn.upper, add(upperArm, forearm)));
}

describe('two bone reach', () => {
  const shoulder = [0, 0, 0];
  const elbow = [0.3, 0, 0];
  const wrist = [0.3, 0.25, 0];

  test('puts the wrist on a target within the arm', () => {
    near(solved(shoulder, elbow, wrist, [0.1, 0.2, 0.3]), [0.1, 0.2, 0.3]);
  });

  test('stretches towards a target that is too far', () => {
    near(solved(shoulder, elbow, wrist, [0, 0, 5]), [0, 0, 0.55], 0.01);
  });

  test('copes with a straight arm and an opposite target', () => {
    near(solved(shoulder, elbow, [0.55, 0, 0], [-0.4, 0, 0]), [-0.4, 0, 0], 0.01);
  });
});

function skeleton({ eyes = true } = {}) {
  const scene = new engine.Group();
  const nodes = {};
  const bone = (name, parent, [x, y, z]) => {
    const node = new engine.Group();
    node.position.set(x, y, z);
    (nodes[parent] ?? scene).add(node);
    nodes[name] = node;
  };
  bone('neck', null, [0, 1.32, 0]);
  bone('head', 'neck', [0, 0.08, 0]);
  if (eyes) {
    bone('leftEye', 'head', [0.03, 0.06, 0.03]);
    bone('rightEye', 'head', [-0.03, 0.06, 0.03]);
  }
  bone('rightUpperArm', null, [-0.15, 1.25, 0]);
  bone('rightLowerArm', 'rightUpperArm', [0, -0.25, 0]);
  bone('rightHand', 'rightLowerArm', [0, 0, 0.22]);
  bone('rightMiddleIntermediate', 'rightHand', [0, 0.09, 0]);
  bone('rightIndexDistal', 'rightHand', [0, 0.1, 0]);
  return { humanoid: { getNormalizedBoneNode: (name) => nodes[name] ?? null }, nodes };
}

const at = (node) => node.getWorldPosition(new engine.Vector3()).toArray();

describe('reaching for the face', () => {
  test('measures the mouth below the eyes, and keeps a hand that is further out where it is', () => {
    const vrm = skeleton();
    near(reach.anchorFor(engine, vrm, 'mouth').toArray(), [0, 1.392, 0.22], 0.001);
    vrm.nodes.rightHand.position.set(0, 0, 0);
    near(reach.anchorFor(engine, vrm, 'mouth').toArray(), [0, 1.392, 0.094], 0.001);
  });

  test('brings the finger to the mouth', () => {
    const vrm = skeleton();

    reach.applyReach(engine, vrm, { mouth: 1, chin: 0 });

    near(at(vrm.nodes.rightMiddleIntermediate), reach.anchorFor(engine, vrm, 'mouth').toArray(), 0.02);
  });

  test('goes only as far as the weight asks', () => {
    const vrm = skeleton();
    const before = at(vrm.nodes.rightMiddleIntermediate);
    const goal = reach.anchorFor(engine, vrm, 'mouth').toArray();

    reach.applyReach(engine, vrm, { mouth: 0.5 });

    near(at(vrm.nodes.rightMiddleIntermediate), before.map((v, i) => (v + goal[i]) / 2), 0.03);
  });

  test('leaves the arm alone without weight or without eyes', () => {
    for (const [vrm, weights] of [[skeleton(), { mouth: 0, chin: 0 }], [skeleton(), undefined], [skeleton({ eyes: false }), { chin: 1 }]]) {
      const before = at(vrm.nodes.rightHand);

      reach.applyReach(engine, vrm, weights);

      near(at(vrm.nodes.rightHand), before, 1e-9);
    }
  });
});

describe('clips that bring a hand to the face', () => {
  function reachOf(situation, gesture) {
    const made = director.createDirector({ random: () => 0, hourNow: () => 12 });
    made.observe({ situation: 'idle' }, 0);
    if (gesture) made.gesture(gesture, '', 1);
    made.frame(1);
    return made.frame(2.5).reach;
  }

  test('a giggle reaches the mouth, thinking the chin, resting neither', () => {
    assert.deepEqual(reachOf('idle', 'happy'), { mouth: 1, chin: 0 });
    assert.deepEqual(reachOf('idle', 'think'), { mouth: 0, chin: 1 });
    assert.deepEqual(reachOf('idle'), { mouth: 0, chin: 0 });
  });
});
