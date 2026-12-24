(function (root) {
  'use strict';

  const REQUIRED_LABELS = Object.freeze(['zoomIn', 'zoomOut', 'reset', 'play', 'pause', 'stage']);

  const DEFAULTS = Object.freeze({
  maxFps: 20,
  idleFps: 12,
  activeFps: 30,
  maxDpr: 1.5,
  resizeMinDeltaPx: 2,
  resizeIntervalMs: 200,
  minZoom: 0.75,
  maxZoom: 1.65,
  zoomStep: 0.15,
  defaultZoom: 1.0,
  minYaw: -0.9,
  maxYaw: 0.9,
  minPitch: -0.3,
  maxPitch: 0.35,
  dragSensitivity: 0.008,
  keyRotateStep: 0.12,
  alignX: 0,
  frameHeadTopRatio: 0.36,
  cameraFov: 26,
  lookReach: 1,
  pebbleSideRatio: 0.34,
  pebbleLift: 0.62,
  pebbleDepth: 0.1,
  waveDurationSec: 1.4,
  blinkPeriodSec: 4.2,
  blinkDurationSec: 0.16,
  smileWeight: 0.2,
  engineUrl: '/static/vendor/companion3d-engine.min.mjs',
  });

  function clampZoom(zoom, limits = DEFAULTS) {
  if (!Number.isFinite(zoom)) {
    return limits.defaultZoom;
  }
  return Math.min(limits.maxZoom, Math.max(limits.minZoom, zoom));
  }

  function stepZoom(zoom, direction, limits = DEFAULTS) {
  const step = limits.zoomStep ?? DEFAULTS.zoomStep;
  return clampZoom(zoom + direction * step, limits);
  }

  function clampOrbit(yaw, pitch, limits = DEFAULTS) {
  const safeYaw = Number.isFinite(yaw) ? yaw : 0;
  const safePitch = Number.isFinite(pitch) ? pitch : 0;
  return {
    yaw: Math.min(limits.maxYaw, Math.max(limits.minYaw, safeYaw)),
    pitch: Math.min(limits.maxPitch, Math.max(limits.minPitch, safePitch)),
  };
  }

  function createFrameLimiter(maxFps = DEFAULTS.maxFps) {
  let lastMs = -Infinity;
  return {
    shouldRender(nowMs, fps = maxFps) {
      const minIntervalMs = 1000 / (fps > 0 ? fps : maxFps);
      if (nowMs - lastMs + 0.5 < minIntervalMs) {
        return false;
      }
      lastMs = nowMs;
      return true;
    },
    reset() {
      lastMs = -Infinity;
    },
  };
  }

  function frameRateFor(interactive, talking, pebbleFps = DEFAULTS.idleFps) {
  if (interactive) {
    return DEFAULTS.activeFps;
  }
  return Math.max(talking ? DEFAULTS.maxFps : DEFAULTS.idleFps, pebbleFps);
  }

  function sizeChanged(prev, next, minDeltaPx = DEFAULTS.resizeMinDeltaPx) {
  return Math.abs(next.width - prev.width) >= minDeltaPx || Math.abs(next.height - prev.height) >= minDeltaPx;
  }

  const NO_WAVE = Object.freeze({
  active: false,
  blend: 0,
  upperArmX: 0,
  upperArmY: 0,
  upperArmZ: 0,
  lowerArmX: 0,
  lowerArmY: 0,
  lowerArmZ: 0,
  handX: 0,
  handZ: 0,
  });

  function computeIdlePose(timeSec) {
  const t = Number.isFinite(timeSec) ? timeSec : 0;
  return {
    breathY: Math.sin(t * 1.9) * 0.005,
    chestPitch: Math.sin(t * 1.9) * 0.022,
    spineSwayZ: Math.sin(t * 0.85) * 0.02,
    headYaw: Math.sin(t * 0.55) * 0.055,
    headPitch: Math.sin(t * 1.1) * 0.02,
    leftArmZ: -1.33 - Math.sin(t * 0.9) * 0.02,
    rightArmZ: 1.3 + Math.sin(t * 0.9) * 0.02,
    leftLowerArmY: -0.5,
    rightLowerArmY: 0.42,
    headRoll: 0.04,
    weightX: Math.sin(t * 0.45) * 0.01,
  };
  }

  function computeBlinkWeight(timeSec, periodSec = DEFAULTS.blinkPeriodSec, durationSec = DEFAULTS.blinkDurationSec) {
  if (!Number.isFinite(timeSec) || periodSec <= 0 || durationSec <= 0) {
    return 0;
  }
  const phase = ((timeSec % periodSec) + periodSec) % periodSec;
  const windowStart = periodSec - durationSec;
  if (phase < windowStart) {
    return 0;
  }
  const u = (phase - windowStart) / durationSec;
  return Math.sin(u * Math.PI);
  }

  function computeWavePose(elapsedSec, durationSec = DEFAULTS.waveDurationSec) {
  if (!Number.isFinite(elapsedSec) || elapsedSec < 0 || elapsedSec >= durationSec || durationSec <= 0) {
    return {
      active: false,
      blend: 0,
      upperArmX: 0,
      upperArmY: 0,
      upperArmZ: 0,
      lowerArmX: 0,
      lowerArmY: 0,
      lowerArmZ: 0,
      handX: 0,
      handZ: 0,
    };
  }
  const progress = elapsedSec / durationSec;
  const edge = 0.2;
  let blend = 1;
  if (progress < edge) {
    blend = progress / edge;
  } else if (progress > 1 - edge) {
    blend = (1 - progress) / edge;
  }
  const osc = Math.sin(progress * Math.PI * 6);
  return {
    active: true,
    blend,
    upperArmX: 0,
    upperArmY: -0.2,
    upperArmZ: 0.72,
    lowerArmX: 0,
    lowerArmY: 1.45,
    lowerArmZ: -2.22 + osc * 0.16,
    handX: 0,
    handZ: osc * 0.18,
  };
  }

  function computeTalkingWeight(timeSec, talking) {
  if (!talking || !Number.isFinite(timeSec)) {
    return 0;
  }
  return (0.5 + 0.5 * Math.sin(timeSec * 14)) * 0.55;
  }

  function createNoopController() {
  return {
    play() {},
    pause() {},
    wave() {},
    setTalking() {},
    setSituation() {},
    resetView() {},
    dispose() {},
  };
  }

  function hasWebGL(doc) {
  try {
    const test = doc.createElement('canvas');
    const gl = test.getContext('webgl2') || test.getContext('webgl');
    if (gl) {
      gl.getExtension('WEBGL_lose_context')?.loseContext();
      return true;
    }
    return false;
  } catch {
    return false;
  }
  }

  function mapSampler(engine, sampler) {
  const filters = {
    9728: engine.NearestFilter,
    9729: engine.LinearFilter,
    9984: engine.NearestMipmapNearestFilter,
    9985: engine.LinearMipmapNearestFilter,
    9986: engine.NearestMipmapLinearFilter,
    9987: engine.LinearMipmapLinearFilter,
  };
  const wraps = {
    33071: engine.ClampToEdgeWrapping,
    33648: engine.MirroredRepeatWrapping,
    10497: engine.RepeatWrapping,
  };
  return {
    magFilter: filters[sampler?.magFilter] ?? engine.LinearFilter,
    minFilter: filters[sampler?.minFilter] ?? engine.LinearMipmapLinearFilter,
    wrapS: wraps[sampler?.wrapS] ?? engine.RepeatWrapping,
    wrapT: wraps[sampler?.wrapT] ?? engine.RepeatWrapping,
  };
  }

  function registerCspTexturePlugin(loader, engine) {
  const bitmapCache = new Map();
  loader.register((parser) => ({
    name: 'QW_CSP_TEXTURE',
    loadTexture(textureIndex) {
      const textureDef = parser.json.textures?.[textureIndex];
      if (!textureDef) {
        return null;
      }
      const sourceIndex = textureDef.source;
      const sourceDef = parser.json.images?.[sourceIndex];
      if (!sourceDef || sourceDef.bufferView === undefined) {
        return null;
      }
      let pending = bitmapCache.get(sourceIndex);
      if (!pending) {
        pending = parser.getDependency('bufferView', sourceDef.bufferView).then((bufferView) => {
          const blob = new Blob([bufferView], { type: sourceDef.mimeType || 'image/png' });
          return createImageBitmap(blob, {
            imageOrientation: 'none',
            premultiplyAlpha: 'none',
            colorSpaceConversion: 'none',
          });
        });
        bitmapCache.set(sourceIndex, pending);
      }
      return pending.then((bitmap) => {
        const texture = new engine.Texture(bitmap);
        texture.flipY = false;
        const samplerDef = textureDef.sampler !== undefined ? parser.json.samplers?.[textureDef.sampler] : null;
        const s = mapSampler(engine, samplerDef);
        texture.magFilter = s.magFilter;
        texture.minFilter = s.minFilter;
        texture.wrapS = s.wrapS;
        texture.wrapT = s.wrapT;
        texture.needsUpdate = true;
        return texture;
      });
    },
  }));
  }

  function makeIcon(doc, kind) {
  const icon = doc.createElement('span');
  icon.className = `c3d-icon c3d-ic-${kind}`;
  icon.setAttribute('aria-hidden', 'true');
  return icon;
  }

  function buildControls(doc, labels, handlers) {
  const topWrap = doc.createElement('div');
  topWrap.className = 'c3d-controls c3d-controls-top';
  const bottomWrap = doc.createElement('div');
  bottomWrap.className = 'c3d-controls c3d-controls-bottom';

  const makeBtn = (parent, iconKind, ariaLabel, onClick) => {
    const btn = doc.createElement('button');
    btn.type = 'button';
    btn.className = 'c3d-btn';
    btn.setAttribute('aria-label', ariaLabel);
    btn.appendChild(makeIcon(doc, iconKind));
    btn.addEventListener('click', onClick);
    parent.appendChild(btn);
    return btn;
  };

  makeBtn(topWrap, 'plus', labels.zoomIn, handlers.onZoomIn);
  makeBtn(topWrap, 'minus', labels.zoomOut, handlers.onZoomOut);
  makeBtn(topWrap, 'reset', labels.reset, handlers.onReset);
  const toggleBtn = makeBtn(bottomWrap, 'pause', labels.pause, handlers.onTogglePlay);
  return { topWrap, bottomWrap, toggleBtn };
  }

  function frameForBody({ headTopY, hipsY, centerX, centerZ, fov, viewHeightPx = 1, reservePx = 0, headTopPx = null }) {
  const bodyHeight = Math.max(headTopY - hipsY, 0.3);
  const view = Math.max(viewHeightPx, 1);
  const reserve = Math.min(Math.max(reservePx / view, 0), 0.4);
  const headTop = headTopPx === null ? DEFAULTS.frameHeadTopRatio : Math.min(Math.max(headTopPx / view, 0), 0.6);
  const visibleH = bodyHeight / (1 - headTop - reserve);
  const tanHalf = Math.tan((fov * Math.PI) / 360);
  return {
    targetX: centerX,
    targetY: hipsY - reserve * visibleH + visibleH / 2,
    targetZ: centerZ,
    baseDistance: Math.max(visibleH / (2 * tanHalf), 0.85),
  };
  }

  function bodyMeasures(engine, vrm) {
  const box = new engine.Box3().setFromObject(vrm.scene);
  const center = box.getCenter(new engine.Vector3());
  const hips = vrm.humanoid?.getNormalizedBoneNode('hips');
  const hipsPos = new engine.Vector3();
  let hipsY = box.min.y + box.getSize(new engine.Vector3()).y * 0.5;
  if (hips) {
    hips.getWorldPosition(hipsPos);
    hipsY = hipsPos.y;
  }
  return { headTopY: box.max.y, hipsY, centerX: center.x, centerZ: center.z };
  }

  function setBoneRot(vrm, name, x, y, z) {
  const bone = vrm.humanoid?.getNormalizedBoneNode(name);
  if (!bone) {
    return;
  }
  bone.rotation.set(x, y, z);
  }

  const REST_B_DELTA = Object.freeze({
  leftArmZ: -0.12,
  rightArmZ: 0.12,
  leftLowerArmY: -1.8,
  rightLowerArmY: 1.85,
  leftArmX: 0.25,
  rightArmX: 0.25,
  });
  const REST_PERIOD_SEC = 30;
  const REST_WINDOW = Object.freeze({ start: 21, end: 30, ramp: 1.5 });
  const FINGER_CURL = 0.7;
  const FINGERS = Object.freeze(['Index', 'Middle', 'Ring', 'Little']);

  function smoothStep(x) {
  const u = Math.min(Math.max(x, 0), 1);
  return u * u * (3 - 2 * u);
  }

  function computeRestWeight(timeSec) {
  if (!Number.isFinite(timeSec)) {
    return 0;
  }
  const phase = ((timeSec % REST_PERIOD_SEC) + REST_PERIOD_SEC) % REST_PERIOD_SEC;
  const { start, end, ramp } = REST_WINDOW;
  if (phase < start || phase >= end) {
    return 0;
  }
  const inRamp = smoothStep((phase - start) / ramp);
  const outRamp = smoothStep((end - phase) / ramp);
  return Math.min(inRamp, outRamp);
  }

  function blendRest(weight) {
  return {
    leftArmZ: REST_B_DELTA.leftArmZ * weight,
    rightArmZ: REST_B_DELTA.rightArmZ * weight,
    leftLowerArmY: REST_B_DELTA.leftLowerArmY * weight,
    rightLowerArmY: REST_B_DELTA.rightLowerArmY * weight,
    leftArmX: REST_B_DELTA.leftArmX * weight,
    rightArmX: REST_B_DELTA.rightArmX * weight,
  };
  }

  function setFingers(vrm, side, curl) {
  for (const finger of FINGERS) {
    setBoneRot(vrm, `${side}${finger}Proximal`, 0, 0, side === 'left' ? curl : -curl);
    setBoneRot(vrm, `${side}${finger}Intermediate`, 0, 0, side === 'left' ? curl : -curl);
  }
  }

  function applyPose(vrm, elapsedSec, waveStartSec, talking, headPose = NO_GESTURE) {
  const idle = computeIdlePose(elapsedSec);
  const wave = waveStartSec === null ? NO_WAVE : computeWavePose(elapsedSec - waveStartSec);
  setBoneRot(vrm, 'spine', 0, 0, idle.spineSwayZ);
  setBoneRot(vrm, 'chest', idle.chestPitch, 0, 0);
  const rest = blendRest(computeRestWeight(elapsedSec));
  setBoneRot(vrm, 'head', idle.headPitch + headPose.pitch, idle.headYaw + headPose.yaw, idle.headRoll + headPose.roll);
  setBoneRot(vrm, 'leftUpperArm', rest.leftArmX, 0, idle.leftArmZ + rest.leftArmZ);
  setBoneRot(vrm, 'leftLowerArm', 0, idle.leftLowerArmY + rest.leftLowerArmY, 0);
  setFingers(vrm, 'left', FINGER_CURL);
  if (wave.active) {
    const b = wave.blend;
    setBoneRot(
      vrm,
      'rightUpperArm',
      wave.upperArmX * b,
      wave.upperArmY * b,
      (idle.rightArmZ + rest.rightArmZ) * (1 - b) + wave.upperArmZ * b,
    );
    setBoneRot(
      vrm,
      'rightLowerArm',
      wave.lowerArmX * b,
      idle.rightLowerArmY * (1 - b) + wave.lowerArmY * b,
      wave.lowerArmZ * b,
    );
    setBoneRot(vrm, 'rightHand', wave.handX * b, 0, wave.handZ * b);
  } else {
    setBoneRot(vrm, 'rightUpperArm', rest.rightArmX, 0, idle.rightArmZ + rest.rightArmZ);
    setBoneRot(vrm, 'rightLowerArm', 0, idle.rightLowerArmY + rest.rightLowerArmY, 0);
    setBoneRot(vrm, 'rightHand', 0, 0, 0);
  }
  vrm.scene.position.y = idle.breathY;
  vrm.scene.position.x = idle.weightX;
  const em = vrm.expressionManager;
  if (em) {
    em.setValue('happy', DEFAULTS.smileWeight);
    em.setValue('blink', computeBlinkWeight(elapsedSec));
    em.setValue('aa', computeTalkingWeight(elapsedSec, talking));
  }
  return wave.active;
  }

  function disposeObject(root) {
  if (!root) {
    return;
  }
  root.traverse((obj) => {
    if (obj.geometry) {
      obj.geometry.dispose();
    }
    const mats = Array.isArray(obj.material) ? obj.material : obj.material ? [obj.material] : [];
    for (const mat of mats) {
      for (const value of Object.values(mat)) {
        if (value && typeof value.dispose === 'function' && value.isTexture) {
          if (value.image && typeof value.image.close === 'function') {
            value.image.close();
          }
          value.dispose();
        }
      }
      if (typeof mat.dispose === 'function') {
        mat.dispose();
      }
    }
  });
  }

  const NO_GESTURE = Object.freeze({ pitch: 0, yaw: 0, roll: 0 });

  function hasCommandModifier(ev) {
  return Boolean(ev.ctrlKey || ev.metaKey || ev.altKey);
  }

  function validateLabels(labels) {
  if (!labels || typeof labels !== 'object') {
    throw new TypeError('companion3d: options.labels is required');
  }
  const out = {};
  for (const key of REQUIRED_LABELS) {
    const value = labels[key];
    if (typeof value !== 'string' || value.trim() === '') {
      throw new TypeError(`companion3d: missing required label "${key}"`);
    }
    out[key] = value;
  }
  return out;
  }

  function createState(env) {
  const { doc, win, labels, options, reducedMotion } = env;
  const motion = root.QWCompanionMotion;
  return {
    doc,
    win,
    labels,
    options,
    reducedMotion,
    element: env.element,
    stage: createStage(doc, labels),
    disposed: false,
    paused: typeof options.paused === 'boolean' ? options.paused : reducedMotion,
    visible: !doc.hidden,
    inView: true,
    talking: false,
    zoom: DEFAULTS.defaultZoom,
    yaw: 0,
    pitch: 0,
    elapsedSec: 0,
    waveStartSec: null,
    gesture: motion.initialGesture(),
    look: motion.initialLook(),
    pendingPoint: null,
    situation: '',
    situationSinceSec: 0,
    pebble: null,
    pebbleFps: DEFAULTS.idleFps,
    random: typeof options.random === 'function' ? options.random : Math.random,
    alignX: typeof options.alignX === 'number' && Number.isFinite(options.alignX) ? options.alignX : DEFAULTS.alignX,
    rafId: null,
    lastTickMs: null,
    renderer: null,
    scene: null,
    camera: null,
    pivot: null,
    vrm: null,
    engine: null,
    body: null,
    resizeObserver: null,
    intersectionObserver: null,
    dragging: false,
    dragX: 0,
    dragY: 0,
    appliedSize: { width: 0, height: 0 },
    lastResizeMs: -Infinity,
    resizeTimer: null,
    limiter: createFrameLimiter(DEFAULTS.maxFps),
    controls: null,
    controller: null,
  };
  }

  function createStage(doc, labels) {
  const stage = doc.createElement('div');
  stage.className = 'c3d-stage';
  stage.tabIndex = 0;
  stage.setAttribute('role', 'region');
  stage.setAttribute('aria-label', labels.stage);
  return stage;
  }

  function createLoop(s) {
  const motion = () => root.QWCompanionMotion;

  function motionStill() {
    return s.paused || s.reducedMotion;
  }

  function lookFps() {
    return motion().lookMoving(s.look) ? DEFAULTS.maxFps : DEFAULTS.idleFps;
  }

  function currentHeadPose() {
    return motion().headOffset(motion().gesturePoseAt(s.gesture, s.elapsedSec), s.look);
  }

  function aimEyes() {
    const head = s.vrm?.humanoid?.getNormalizedBoneNode('head');
    if (!head || !s.vrm.lookAt || !s.engine) {
      return;
    }
    const at = new s.engine.Vector3();
    head.getWorldPosition(at);
    const reach = DEFAULTS.lookReach;
    s.vrm.lookAt.lookAt(new s.engine.Vector3(
      at.x + Math.sin(s.look.yaw) * reach,
      at.y + Math.sin(s.look.pitch) * reach,
      at.z + Math.cos(s.look.yaw) * reach,
    ));
  }

  function updatePebble() {
    const pose = motionStill()
      ? motion().PEBBLE_REST
      : motion().computePebblePose(s.situation, s.elapsedSec, s.elapsedSec - s.situationSinceSec);
    s.pebbleFps = pose.fps;
    s.pebble?.apply(pose);
    if (s.shadow) {
      s.shadow.style.transform = `translate(-50%, -50%) scale(${1 - pose.lift * 0.9})`;
    }
  }

  function renderOnce() {
    if (!s.renderer || !s.scene || !s.camera || s.disposed) {
      return;
    }
    s.renderer.render(s.scene, s.camera);
  }

  function isInteractive() {
    return s.waveStartSec !== null || s.dragging;
  }

  function shouldAnimate() {
    return !s.disposed && !s.paused && s.visible && s.inView && Boolean(s.vrm);
  }

  function stopLoop() {
    if (s.rafId !== null) {
      s.win.cancelAnimationFrame(s.rafId);
      s.rafId = null;
    }
    s.lastTickMs = null;
  }

  function advanceMotion(dt) {
    s.gesture = motion().stepGesture(s.gesture, { nowSec: s.elapsedSec, random: s.random, talking: s.talking, allowed: !s.reducedMotion });
    s.look = motion().stepLook(s.look, {
      nowSec: s.elapsedSec,
      dtSec: dt,
      point: s.pendingPoint,
      rect: s.pendingPoint ? s.stage.getBoundingClientRect() : null,
      allowed: !s.reducedMotion,
    });
    s.pendingPoint = null;
  }

  function tick(nowMs) {
    s.rafId = null;
    if (!shouldAnimate()) {
      return;
    }
    s.rafId = s.win.requestAnimationFrame(tick);
    if (!s.limiter.shouldRender(nowMs, frameRateFor(isInteractive(), s.talking, Math.max(s.pebbleFps, lookFps())))) {
      return;
    }
    const dt = s.lastTickMs === null ? 0 : Math.min((nowMs - s.lastTickMs) / 1000, 0.1);
    s.lastTickMs = nowMs;
    s.elapsedSec += dt;
    advanceMotion(dt);
    aimEyes();
    const stillWaving = applyPose(s.vrm, s.elapsedSec, s.waveStartSec, s.talking, currentHeadPose());
    if (!stillWaving && s.waveStartSec !== null) {
      s.waveStartSec = null;
    }
    updatePebble();
    s.vrm.update(dt);
    s.renderer.render(s.scene, s.camera);
  }

  function updateLoopState() {
    if (shouldAnimate()) {
      if (s.rafId === null) {
        s.limiter.reset();
        s.lastTickMs = null;
        s.rafId = s.win.requestAnimationFrame(tick);
      }
      return;
    }
    stopLoop();
  }

  return {
    motionStill,
    currentHeadPose,
    aimEyes,
    updatePebble,
    renderOnce,
    stopLoop,
    updateLoopState,
  };
  }

  function createCamera(s, loop) {
  function reservePx() {
    const value = s.win.getComputedStyle?.(s.stage).getPropertyValue('--c3d-reserve-bottom');
    return Number.parseFloat(value) || 0;
  }

  function headTopPx() {
    const value = s.win.getComputedStyle?.(s.stage).getPropertyValue('--c3d-head-top');
    const parsed = Number.parseFloat(value);
    return Number.isFinite(parsed) ? parsed : null;
  }

  function reserveRatio() {
    return Math.min(Math.max(reservePx() / Math.max(s.stage.clientHeight, 1), 0), 0.4);
  }

  function glowValue() {
    const value = s.win.getComputedStyle?.(s.stage).getPropertyValue('--c3d-pebble-glow');
    return Number.parseFloat(value) || 0;
  }

  function placeShadow(anchor) {
    if (!s.shadow || !s.engine || !s.camera) {
      return;
    }
    const point = new s.engine.Vector3(anchor.x, anchor.y - root.QWCompanionPebble.RADIUS_M * DEFAULTS.pebbleLift, anchor.z);
    s.camera.updateMatrixWorld();
    point.project(s.camera);
    s.shadow.style.left = `${((point.x + 1) / 2) * s.stage.clientWidth}px`;
    s.shadow.style.top = `${((1 - point.y) / 2) * s.stage.clientHeight}px`;
  }

  function placePebble(frame, visH, visW, shiftX) {
    const floorY = frame.targetY - visH / 2 + visH * reserveRatio();
    const anchor = {
      x: frame.targetX + shiftX - visW * DEFAULTS.pebbleSideRatio,
      y: floorY + root.QWCompanionPebble.RADIUS_M * DEFAULTS.pebbleLift,
      z: frame.targetZ + DEFAULTS.pebbleDepth,
    };
    s.pebble?.setAnchor(anchor);
    s.pebble?.setGlow(glowValue());
    placeShadow(anchor);
  }

  function applyCamera() {
    if (!s.camera || !s.body) {
      return;
    }
    const frame = frameForBody({
      ...s.body,
      fov: s.camera.fov,
      viewHeightPx: s.stage.clientHeight,
      reservePx: reservePx(),
      headTopPx: headTopPx(),
    });
    const dist = frame.baseDistance / s.zoom;
    const visH = 2 * dist * Math.tan((s.camera.fov * Math.PI) / 360);
    const visW = visH * (s.camera.aspect || 1);
    const shiftX = -visW * s.alignX;
    s.camera.position.set(frame.targetX + shiftX, frame.targetY, frame.targetZ + dist);
    s.camera.lookAt(frame.targetX + shiftX, frame.targetY, frame.targetZ);
    placePebble(frame, visH, visW, shiftX);
    loop.updatePebble();
  }

  function applyOrbit() {
    if (!s.pivot) {
      return;
    }
    s.pivot.rotation.y = s.yaw;
    s.pivot.rotation.x = s.pitch;
  }

  function applyResize() {
    s.resizeTimer = null;
    if (!s.renderer || !s.camera || s.disposed) {
      return;
    }
    s.lastResizeMs = s.win.performance.now();
    const dpr = Math.min(s.win.devicePixelRatio || 1, DEFAULTS.maxDpr);
    const next = { width: Math.max(1, s.stage.clientWidth), height: Math.max(1, s.stage.clientHeight) };
    const dprChanged = dpr !== s.renderer.getPixelRatio();
    const sizeDiffers = sizeChanged(s.appliedSize, next);
    if (!dprChanged && !sizeDiffers) {
      return;
    }
    if (dprChanged) {
      s.renderer.setPixelRatio(dpr);
    }
    if (sizeDiffers) {
      s.appliedSize = next;
      s.renderer.setSize(next.width, next.height, false);
    }
    s.camera.aspect = s.appliedSize.width / s.appliedSize.height;
    s.camera.updateProjectionMatrix();
    applyCamera();
    loop.renderOnce();
  }

  function scheduleResize() {
    if (s.disposed || s.resizeTimer !== null) {
      return;
    }
    const waitMs = DEFAULTS.resizeIntervalMs - (s.win.performance.now() - s.lastResizeMs);
    if (waitMs <= 0) {
      applyResize();
      return;
    }
    s.resizeTimer = s.win.setTimeout(applyResize, waitMs);
  }

  return { applyCamera, applyOrbit, applyResize, scheduleResize };
  }

  function createInput(s, camera, loop) {
  function onDocPointerMove(ev) {
    if (s.disposed || !s.visible || !s.inView || loop.motionStill()) {
      return;
    }
    s.pendingPoint = { x: ev.clientX, y: ev.clientY };
  }

  function onVisibilityChange() {
    s.visible = !s.doc.hidden;
    loop.updateLoopState();
  }

  function onPointerDown(ev) {
    if (ev.target?.closest?.('.c3d-controls')) {
      return;
    }
    s.dragging = true;
    s.dragX = ev.clientX;
    s.dragY = ev.clientY;
    s.stage.classList.add('is-dragging');
    s.stage.setPointerCapture?.(ev.pointerId);
  }

  function onPointerMove(ev) {
    if (!s.dragging) {
      return;
    }
    const dx = ev.clientX - s.dragX;
    const dy = ev.clientY - s.dragY;
    s.dragX = ev.clientX;
    s.dragY = ev.clientY;
    const next = clampOrbit(s.yaw + dx * DEFAULTS.dragSensitivity, s.pitch + dy * DEFAULTS.dragSensitivity);
    s.yaw = next.yaw;
    s.pitch = next.pitch;
    camera.applyOrbit();
    loop.renderOnce();
  }

  function onPointerUp(ev) {
    if (!s.dragging) {
      return;
    }
    s.dragging = false;
    s.stage.classList.remove('is-dragging');
    s.stage.releasePointerCapture?.(ev.pointerId);
  }

  function zoomBy(direction) {
    s.zoom = stepZoom(s.zoom, direction);
    camera.applyCamera();
    loop.renderOnce();
  }

  function onKeyDown(ev) {
    if (hasCommandModifier(ev)) return;
    switch (ev.key) {
      case '+':
      case '=':
        ev.preventDefault();
        zoomBy(1);
        break;
      case '-':
      case '_':
        ev.preventDefault();
        zoomBy(-1);
        break;
      case '0':
        ev.preventDefault();
        s.controller.resetView();
        break;
      case ' ':
        ev.preventDefault();
        if (s.paused) s.controller.play();
        else s.controller.pause();
        break;
      case 'ArrowLeft':
        ev.preventDefault();
        s.yaw = clampOrbit(s.yaw - DEFAULTS.keyRotateStep, s.pitch).yaw;
        camera.applyOrbit();
        loop.renderOnce();
        break;
      case 'ArrowRight':
        ev.preventDefault();
        s.yaw = clampOrbit(s.yaw + DEFAULTS.keyRotateStep, s.pitch).yaw;
        camera.applyOrbit();
        loop.renderOnce();
        break;
      case 'w':
      case 'W':
        s.controller.wave();
        break;
      default:
        break;
    }
  }

  return { onDocPointerMove, onVisibilityChange, onPointerDown, onPointerMove, onPointerUp, onKeyDown };
  }

  function syncPlayButton(s) {
  s.controls.toggleBtn.replaceChildren(makeIcon(s.doc, s.paused ? 'play' : 'pause'));
  s.controls.toggleBtn.setAttribute('aria-label', s.paused ? s.labels.play : s.labels.pause);
  }

  function createPlayback(s, loop) {
  const motion = () => root.QWCompanionMotion;
  return {
    play() {
      if (s.disposed) return;
      s.paused = false;
      syncPlayButton(s);
      s.options.onPausedChange?.(s.paused);
      loop.updateLoopState();
    },
    pause() {
      if (s.disposed) return;
      s.paused = true;
      syncPlayButton(s);
      s.options.onPausedChange?.(s.paused);
      loop.stopLoop();
      s.look = motion().initialLook();
      s.pendingPoint = null;
      if (s.vrm) {
        applyPose(s.vrm, s.elapsedSec, s.waveStartSec, s.talking, loop.currentHeadPose());
        loop.aimEyes();
        s.vrm.update(0);
      }
      loop.updatePebble();
      loop.renderOnce();
    },
    setSituation(name) {
      if (s.disposed) return;
      const next = typeof name === 'string' ? name : '';
      if (next === s.situation) return;
      s.situation = next;
      s.situationSinceSec = s.elapsedSec;
      loop.updatePebble();
      loop.renderOnce();
    },
  };
  }

  function createController(s, camera, loop) {
  return {
    ...createPlayback(s, loop),
    wave() {
      if (s.disposed || !s.vrm) return;
      s.waveStartSec = s.elapsedSec;
      if (s.paused) {
        applyPose(s.vrm, s.elapsedSec + DEFAULTS.waveDurationSec * 0.45, s.waveStartSec, s.talking);
        for (let i = 0; i < 10; i++) {
          s.vrm.update(0.016);
        }
        loop.renderOnce();
      }
    },
    setTalking(active) {
      s.talking = Boolean(active);
      if (s.vrm && s.paused) {
        applyPose(s.vrm, s.elapsedSec, s.waveStartSec, s.talking);
        s.vrm.update(0);
        loop.renderOnce();
      }
    },
    resetView() {
      s.zoom = DEFAULTS.defaultZoom;
      s.yaw = 0;
      s.pitch = 0;
      camera.applyOrbit();
      camera.applyCamera();
      loop.renderOnce();
    },
    dispose() {
      if (s.disposed) return;
      s.disposed = true;
      loop.stopLoop();
      disposeListeners(s);
      s.resizeObserver?.disconnect();
      s.intersectionObserver?.disconnect();
      disposeScene(s);
    },
  };
  }

  function disposeListeners(s) {
  s.doc.removeEventListener('visibilitychange', s.inputHandlers.onVisibilityChange);
  s.doc.removeEventListener('pointermove', s.inputHandlers.onDocPointerMove);
  s.stage.removeEventListener('pointerdown', s.inputHandlers.onPointerDown);
  s.stage.removeEventListener('pointermove', s.inputHandlers.onPointerMove);
  s.stage.removeEventListener('pointerup', s.inputHandlers.onPointerUp);
  s.stage.removeEventListener('pointercancel', s.inputHandlers.onPointerUp);
  s.stage.removeEventListener('keydown', s.inputHandlers.onKeyDown);
  if (s.resizeTimer !== null) {
    s.win.clearTimeout(s.resizeTimer);
    s.resizeTimer = null;
  }
  }

  function disposeScene(s) {
  if (s.vrm) {
    s.engine?.VRMUtils?.deepDispose?.(s.vrm.scene);
    disposeObject(s.vrm.scene);
    s.vrm = null;
  }
  if (s.renderer) {
    s.renderer.dispose();
    s.renderer.forceContextLoss?.();
    s.renderer = null;
  }
  s.pebble?.dispose();
  s.pebble = null;
  s.scene = null;
  s.camera = null;
  s.pivot = null;
  s.stage.remove();
  }

  function attachPebble(s) {
  root.QWCompanionPebble?.attachPebble(s.engine, s.scene).then((handle) => {
    if (!handle) return;
    if (s.disposed) {
      handle.dispose();
      return;
    }
    s.pebble = handle;
    s.shadow.hidden = false;
    s.cameraRig.applyCamera();
    s.loop.renderOnce();
  });
  }

  function addLights(engine, scene) {
  scene.add(new engine.HemisphereLight(0xfffaf2, 0x3b3632, 1.15));
  const keyLight = new engine.DirectionalLight(0xfff5e8, 1.35);
  keyLight.position.set(-1.2, 2.0, 2.2);
  scene.add(keyLight);
  const rimLight = new engine.DirectionalLight(0xd07a5b, 0.8);
  rimLight.position.set(1.4, 1.6, -1.8);
  scene.add(rimLight);
  }

  async function loadModel(s, engine, loader) {
  const gltf = await loader.loadAsync(s.options.modelUrl);
  if (s.disposed) {
    if (gltf?.userData?.vrm) {
      engine.VRMUtils?.deepDispose?.(gltf.userData.vrm.scene);
      disposeObject(gltf.userData.vrm.scene);
    }
    return null;
  }
  const loadedVrm = gltf?.userData?.vrm;
  if (!loadedVrm) {
    throw new Error('loaded file is not a valid VRM model');
  }
  return loadedVrm;
  }

  function attachDom(s, input) {
  s.stage.appendChild(s.renderer.domElement);
  s.stage.appendChild(s.controls.topWrap);
  s.stage.appendChild(s.controls.bottomWrap);
  s.stage.appendChild(s.shadow);
  s.element.appendChild(s.stage);
  s.doc.addEventListener('visibilitychange', input.onVisibilityChange);
  s.doc.addEventListener('pointermove', input.onDocPointerMove, root.QWCompanionMotion.LOOK_LISTENER_OPTIONS);
  s.stage.addEventListener('pointerdown', input.onPointerDown);
  s.stage.addEventListener('pointermove', input.onPointerMove);
  s.stage.addEventListener('pointerup', input.onPointerUp);
  s.stage.addEventListener('pointercancel', input.onPointerUp);
  s.stage.addEventListener('keydown', input.onKeyDown);
  }

  function observeStage(s, camera, loop) {
  if (typeof s.win.ResizeObserver === 'function') {
    s.resizeObserver = new s.win.ResizeObserver(() => camera.scheduleResize());
    s.resizeObserver.observe(s.stage);
  }
  if (typeof s.win.IntersectionObserver === 'function') {
    s.intersectionObserver = new s.win.IntersectionObserver((entries) => {
      s.inView = entries.some((entry) => entry.isIntersecting);
      loop.updateLoopState();
    });
    s.intersectionObserver.observe(s.stage);
  }
  }

  function buildSceneGraph(s) {
  const engine = s.engine;
  s.renderer = new engine.WebGLRenderer({ antialias: true, alpha: true, powerPreference: 'low-power' });
  s.renderer.setClearColor(0x000000, 0);
  s.renderer.outputColorSpace = engine.SRGBColorSpace;
  s.renderer.domElement.className = 'c3d-canvas';
  s.scene = new engine.Scene();
  s.camera = new engine.PerspectiveCamera(DEFAULTS.cameraFov, 1, 0.05, 20);
  s.pivot = new engine.Group();
  s.scene.add(s.pivot);
  addLights(engine, s.scene);
  }

  function mountCompanion(element, options = {}) {
  const labels = validateLabels(options.labels);
  const doc = element?.ownerDocument ?? globalThis.document;
  const win = doc?.defaultView ?? globalThis.window;
  const onReady = typeof options.onReady === 'function' ? options.onReady : () => {};
  const onError = typeof options.onError === 'function' ? options.onError : () => {};

  if (!element || !options.modelUrl || !doc || !win || !hasWebGL(doc)) {
    Promise.resolve().then(() => onError(new Error('3D companion unavailable')));
    return createNoopController();
  }

  const reducedMotion = typeof options.reducedMotion === 'boolean'
    ? options.reducedMotion
    : Boolean(win.matchMedia?.('(prefers-reduced-motion: reduce)')?.matches);

  const s = createState({ doc, win, element, labels, options, reducedMotion });
  const loop = createLoop(s);
  const camera = createCamera(s, loop);
  const input = createInput(s, camera, loop);
  s.inputHandlers = input;
  s.loop = loop;
  s.cameraRig = camera;
  s.controller = createController(s, camera, loop);
  s.controls = buildControls(doc, labels, createControlHandlers(s, camera, loop));
  s.shadow = createShadow(doc);
  syncPlayButton(s);
  loadScene(s, camera, loop, input, { onReady, onError });
  return s.controller;
  }

  function createShadow(doc) {
  const shadow = doc.createElement('div');
  shadow.className = 'c3d-shadow';
  shadow.hidden = true;
  shadow.setAttribute('aria-hidden', 'true');
  return shadow;
  }

  function createControlHandlers(s, camera, loop) {
  return {
    onZoomIn() {
      s.zoom = stepZoom(s.zoom, 1);
      camera.applyCamera();
      loop.renderOnce();
    },
    onZoomOut() {
      s.zoom = stepZoom(s.zoom, -1);
      camera.applyCamera();
      loop.renderOnce();
    },
    onReset() {
      s.controller.resetView();
    },
    onTogglePlay() {
      if (s.paused) {
        s.controller.play();
      } else {
        s.controller.pause();
      }
    },
  };
  }

  function loadScene(s, camera, loop, input, { onReady, onError }) {
  const engineUrl = s.options.engineUrl ?? DEFAULTS.engineUrl;
  import(engineUrl)
    .then(async (mod) => {
      if (s.disposed) return;
      s.engine = mod;
      buildSceneGraph(s);
      const loader = new mod.GLTFLoader();
      registerCspTexturePlugin(loader, mod);
      loader.register((parser) => new mod.VRMLoaderPlugin(parser, { autoUpdateHumanBones: true }));
      const loadedVrm = await loadModel(s, mod, loader);
      if (!loadedVrm) return;
      mod.VRMUtils.rotateVRM0(loadedVrm);
      s.vrm = loadedVrm;
      s.pivot.add(s.vrm.scene);
      attachDom(s, input);
      observeStage(s, camera, loop);
      applyPose(s.vrm, 0, null, false);
      for (let i = 0; i < 12; i++) {
        s.vrm.update(0.016);
      }
      s.body = bodyMeasures(mod, s.vrm);
      camera.applyOrbit();
      camera.applyCamera();
      camera.applyResize();
      onReady(s.controller);
      loop.updateLoopState();
      if (s.options.pebble !== false) {
        attachPebble(s);
      }
    })
    .catch((err) => {
      if (!s.disposed) {
        s.controller.dispose();
        onError(err);
      }
    });
  }

  const api = {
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
    computeRestWeight,
    validateLabels,
    hasCommandModifier,
    frameRateFor,
    sizeChanged,
    frameForBody,
    mountCompanion,
  };

  root.QWCompanion3D = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
