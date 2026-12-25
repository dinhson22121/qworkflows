(function (root) {
  'use strict';

  const pose = root.QWCompanionPose ?? require('./companion-pose.js');
  const PASSES = 3;
  const MARGIN = 1e-4;
  const ANCHORS = Object.freeze({
    mouth: Object.freeze({ tip: 'rightMiddleIntermediate', down: 0.85, out: 0.8 }),
    chin: Object.freeze({ tip: 'rightIndexDistal', down: 1.3, out: 0.7 }),
  });
  const sub = (a, b) => a.map((value, i) => value - b[i]);
  const add = (a, b) => a.map((value, i) => value + b[i]);
  const dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
  const cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]];
  const length = (a) => Math.hypot(...a);
  const clamp = (value, low, high) => Math.min(high, Math.max(low, value));

  function unit(a) {
    const size = length(a);
    return size > 1e-9 ? a.map((value) => value / size) : null;
  }

  function square(a) {
    return unit(cross(a, Math.abs(a[0]) < Math.abs(a[1]) ? [1, 0, 0] : [0, 1, 0])) ?? [0, 0, 1];
  }

  function turnAbout(axis, angle) {
    const s = Math.sin(angle / 2);
    return [axis[0] * s, axis[1] * s, axis[2] * s, Math.cos(angle / 2)];
  }

  function rotate([x, y, z, w], v) {
    const t = cross([x, y, z], v).map((value) => 2 * value);
    return add(add(v, t.map((value) => w * value)), cross([x, y, z], t));
  }

  function between(from, to) {
    const a = unit(from);
    const b = unit(to);
    if (!a || !b) return [0, 0, 0, 1];
    const axis = unit(cross(a, b)) ?? square(a);
    return turnAbout(axis, Math.acos(clamp(dot(a, b), -1, 1)));
  }

  function solveArm({ shoulder, elbow, wrist, target }) {
    const back = sub(shoulder, elbow);
    const ahead = sub(wrist, elbow);
    const a = length(back);
    const b = length(ahead);
    const reach = clamp(length(sub(target, shoulder)), Math.abs(a - b) + MARGIN, a + b - MARGIN);
    const bent = Math.acos(clamp(dot(back, ahead) / (a * b), -1, 1));
    const wanted = Math.acos(clamp((a * a + b * b - reach * reach) / (2 * a * b), -1, 1));
    const lower = turnAbout(unit(cross(back, ahead)) ?? square(back), wanted - bent);
    const moved = add(elbow, rotate(lower, ahead));
    return { upper: between(sub(moved, shoulder), sub(target, shoulder)), lower };
  }

  const boneOf = (vrm, name) => vrm.humanoid?.getNormalizedBoneNode(name);
  const positionOf = (engine, node) => node.getWorldPosition(new engine.Vector3());
  const worldTurnOf = (node) => node.getWorldQuaternion(node.quaternion.clone());
  const turnOf = (node, values) => node.quaternion.clone().set(...values);

  function anchorFor(engine, vrm, name) {
    const [neck, head, left, right] = ['neck', 'head', 'leftEye', 'rightEye'].map((bone) => boneOf(vrm, bone));
    if (!neck || !head || !left || !right) return null;
    const unitLength = positionOf(engine, neck).distanceTo(positionOf(engine, head));
    const turned = worldTurnOf(head);
    const eyes = positionOf(engine, left).add(positionOf(engine, right)).multiplyScalar(0.5);
    const tip = boneOf(vrm, ANCHORS[name].tip);
    const { down, out } = ANCHORS[name];
    const ahead = tip ? positionOf(engine, tip).sub(eyes).applyQuaternion(turned.clone().invert()).z : 0;
    const offset = new engine.Vector3(0, -down * unitLength, Math.max(out * unitLength, ahead));
    return eyes.add(offset.applyQuaternion(turned));
  }

  function turnArm(engine, arm, goal, tip) {
    const [upper, lower, hand] = arm;
    const wrist = positionOf(engine, hand).toArray();
    const target = add(wrist, sub(goal, positionOf(engine, tip).toArray()));
    const turn = solveArm({
      shoulder: positionOf(engine, upper).toArray(),
      elbow: positionOf(engine, lower).toArray(),
      wrist,
      target,
    });
    const upperWorld = worldTurnOf(upper);
    const lowerWorld = worldTurnOf(lower);
    const nextLower = upperWorld.clone().invert().multiply(turnOf(lower, turn.lower)).multiply(lowerWorld);
    upper.quaternion.copy(worldTurnOf(upper.parent).invert().multiply(turnOf(upper, turn.upper)).multiply(upperWorld));
    lower.quaternion.copy(nextLower);
  }

  function reachFor(engine, vrm, name, weight) {
    const arm = ['rightUpperArm', 'rightLowerArm', 'rightHand'].map((bone) => boneOf(vrm, bone));
    const tip = boneOf(vrm, ANCHORS[name].tip);
    const anchor = anchorFor(engine, vrm, name);
    if (!anchor || !tip || arm.includes(null) || arm.includes(undefined)) return;
    const goal = positionOf(engine, tip).lerp(anchor, Math.min(weight, 1)).toArray();
    for (let pass = 0; pass < PASSES; pass += 1) turnArm(engine, arm, goal, tip);
  }

  function applyReach(engine, vrm, weights) {
    for (const [name, weight] of Object.entries(weights ?? {})) {
      if (weight > 0) reachFor(engine, vrm, name, weight);
    }
  }

  const api = { ANCHORS, rotate, solveArm, anchorFor, applyReach };
  root.QWCompanionReach = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
