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
  pebbleLift: 0.5,
  pebbleDepth: 0.1,
  waveDurationSec: 1.4,
  blinkPeriodSec: 4.2,
  blinkDurationSec: 0.16,
  smileWeight: 0.28,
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
    leftArmZ: -1.1 - Math.sin(t * 0.9) * 0.025,
    rightArmZ: 1.1 + Math.sin(t * 0.9) * 0.025,
    leftLowerArmY: -0.5,
    rightLowerArmY: 0.5,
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

  function frameForBody({ headTopY, hipsY, centerX, centerZ, fov, viewHeightPx = 1, reservePx = 0 }) {
  const bodyHeight = Math.max(headTopY - hipsY, 0.3);
  const reserve = Math.min(Math.max(reservePx / Math.max(viewHeightPx, 1), 0), 0.4);
  const visibleH = bodyHeight / (1 - DEFAULTS.frameHeadTopRatio - reserve);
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

  function applyPose(vrm, elapsedSec, waveStartSec, talking, headPose = NO_GESTURE) {
  const idle = computeIdlePose(elapsedSec);
  const wave = waveStartSec === null ? NO_WAVE : computeWavePose(elapsedSec - waveStartSec);
  setBoneRot(vrm, 'spine', 0, 0, idle.spineSwayZ);
  setBoneRot(vrm, 'chest', idle.chestPitch, 0, 0);
  setBoneRot(vrm, 'head', idle.headPitch + headPose.pitch, idle.headYaw + headPose.yaw, headPose.roll);
  setBoneRot(vrm, 'leftUpperArm', 0, 0, idle.leftArmZ);
  setBoneRot(vrm, 'leftLowerArm', 0, idle.leftLowerArmY, 0);
  if (wave.active) {
    const b = wave.blend;
    setBoneRot(
      vrm,
      'rightUpperArm',
      wave.upperArmX * b,
      wave.upperArmY * b,
      idle.rightArmZ * (1 - b) + wave.upperArmZ * b,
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
    setBoneRot(vrm, 'rightUpperArm', 0, 0, idle.rightArmZ);
    setBoneRot(vrm, 'rightLowerArm', 0, idle.rightLowerArmY, 0);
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

  const stage = doc.createElement('div');
  stage.className = 'c3d-stage';
  stage.tabIndex = 0;
  stage.setAttribute('role', 'region');
  stage.setAttribute('aria-label', labels.stage);

  let disposed = false;
  let paused = typeof options.paused === 'boolean' ? options.paused : reducedMotion;
  let visible = !doc.hidden;
  let inView = true;
  let talking = false;
  let zoom = DEFAULTS.defaultZoom;
  let yaw = 0;
  let pitch = 0;
  let elapsedSec = 0;
  let waveStartSec = null;
  let gesture = root.QWCompanionMotion.initialGesture();
  let look = root.QWCompanionMotion.initialLook();
  let pendingPoint = null;
  let situation = '';
  let situationSinceSec = 0;
  let pebble = null;
  let pebbleFps = DEFAULTS.idleFps;
  const random = typeof options.random === 'function' ? options.random : Math.random;
  let rafId = null;
  let lastTickMs = null;
  let renderer = null;
  let scene = null;
  let camera = null;
  let pivot = null;
  let vrm = null;
  let engine = null;
  let body = null;
  let resizeObserver = null;
  let intersectionObserver = null;
  let dragging = false;
  let dragX = 0;
  let dragY = 0;
  let appliedSize = { width: 0, height: 0 };
  let lastResizeMs = -Infinity;
  let resizeTimer = null;
  const limiter = createFrameLimiter(DEFAULTS.maxFps);

  const controls = buildControls(doc, labels, {
    onZoomIn() {
      zoom = stepZoom(zoom, 1);
      applyCamera();
      renderOnce();
    },
    onZoomOut() {
      zoom = stepZoom(zoom, -1);
      applyCamera();
      renderOnce();
    },
    onReset() {
      controller.resetView();
    },
    onTogglePlay() {
      if (paused) {
        controller.play();
      } else {
        controller.pause();
      }
    },
  });

  function syncPlayButton() {
    controls.toggleBtn.replaceChildren(makeIcon(doc, paused ? 'play' : 'pause'));
    controls.toggleBtn.setAttribute('aria-label', paused ? labels.play : labels.pause);
  }
  syncPlayButton();

  const alignX = typeof options.alignX === 'number' && Number.isFinite(options.alignX)
    ? options.alignX
    : DEFAULTS.alignX;

  function reservePx() {
    const value = win.getComputedStyle?.(stage).getPropertyValue('--c3d-reserve-bottom');
    return Number.parseFloat(value) || 0;
  }

  function reserveRatio() {
    return Math.min(Math.max(reservePx() / Math.max(stage.clientHeight, 1), 0), 0.4);
  }

  function lookFps() {
    return root.QWCompanionMotion.lookMoving(look) ? DEFAULTS.maxFps : DEFAULTS.idleFps;
  }

  function currentHeadPose() {
    const motion = root.QWCompanionMotion;
    return motion.headOffset(motion.gesturePoseAt(gesture, elapsedSec), look);
  }

  function aimEyes() {
    const head = vrm?.humanoid?.getNormalizedBoneNode('head');
    if (!head || !vrm.lookAt || !engine) {
      return;
    }
    const at = new engine.Vector3();
    head.getWorldPosition(at);
    const reach = DEFAULTS.lookReach;
    vrm.lookAt.lookAt(new engine.Vector3(at.x + Math.sin(look.yaw) * reach, at.y + Math.sin(look.pitch) * reach, at.z + Math.cos(look.yaw) * reach));
  }

  function onDocPointerMove(ev) {
    if (disposed || !visible || !inView || motionStill()) {
      return;
    }
    pendingPoint = { x: ev.clientX, y: ev.clientY };
  }

  function motionStill() {
    return paused || reducedMotion;
  }

  function updatePebble() {
    const motion = root.QWCompanionMotion;
    const pose = motionStill() ? motion.PEBBLE_REST : motion.computePebblePose(situation, elapsedSec, elapsedSec - situationSinceSec);
    pebbleFps = pose.fps;
    pebble?.apply(pose);
  }

  function placePebble(frame, visH, visW, shiftX) {
    const floorY = frame.targetY - visH / 2 + visH * reserveRatio();
    pebble?.setAnchor({
      x: frame.targetX + shiftX - visW * DEFAULTS.pebbleSideRatio,
      y: floorY + root.QWCompanionPebble.RADIUS_M * DEFAULTS.pebbleLift,
      z: frame.targetZ + DEFAULTS.pebbleDepth,
    });
  }

  function applyCamera() {
    if (!camera || !body) {
      return;
    }
    const frame = frameForBody({
      ...body,
      fov: camera.fov,
      viewHeightPx: stage.clientHeight,
      reservePx: reservePx(),
    });
    const dist = frame.baseDistance / zoom;
    const visH = 2 * dist * Math.tan((camera.fov * Math.PI) / 360);
    const visW = visH * (camera.aspect || 1);
    const shiftX = -visW * alignX;
    camera.position.set(frame.targetX + shiftX, frame.targetY, frame.targetZ + dist);
    camera.lookAt(frame.targetX + shiftX, frame.targetY, frame.targetZ);
    placePebble(frame, visH, visW, shiftX);
    updatePebble();
  }

  function applyOrbit() {
    if (!pivot) {
      return;
    }
    pivot.rotation.y = yaw;
    pivot.rotation.x = pitch;
  }

  function applyResize() {
    resizeTimer = null;
    if (!renderer || !camera || disposed) {
      return;
    }
    lastResizeMs = win.performance.now();
    const dpr = Math.min(win.devicePixelRatio || 1, DEFAULTS.maxDpr);
    const next = { width: Math.max(1, stage.clientWidth), height: Math.max(1, stage.clientHeight) };
    const dprChanged = dpr !== renderer.getPixelRatio();
    const sizeDiffers = sizeChanged(appliedSize, next);
    if (!dprChanged && !sizeDiffers) {
      return;
    }
    if (dprChanged) {
      renderer.setPixelRatio(dpr);
    }
    if (sizeDiffers) {
      appliedSize = next;
      renderer.setSize(next.width, next.height, false);
    }
    camera.aspect = appliedSize.width / appliedSize.height;
    camera.updateProjectionMatrix();
    applyCamera();
    renderOnce();
  }

  function scheduleResize() {
    if (disposed || resizeTimer !== null) {
      return;
    }
    const waitMs = DEFAULTS.resizeIntervalMs - (win.performance.now() - lastResizeMs);
    if (waitMs <= 0) {
      applyResize();
      return;
    }
    resizeTimer = win.setTimeout(applyResize, waitMs);
  }

  function renderOnce() {
    if (!renderer || !scene || !camera || disposed) {
      return;
    }
    renderer.render(scene, camera);
  }

  function isInteractive() {
    return waveStartSec !== null || dragging;
  }

  function shouldAnimate() {
    return !disposed && !paused && visible && inView && Boolean(vrm);
  }

  function stopLoop() {
    if (rafId !== null) {
      win.cancelAnimationFrame(rafId);
      rafId = null;
    }
    lastTickMs = null;
  }

  function tick(nowMs) {
    rafId = null;
    if (!shouldAnimate()) {
      return;
    }
    rafId = win.requestAnimationFrame(tick);
    if (!limiter.shouldRender(nowMs, frameRateFor(isInteractive(), talking, Math.max(pebbleFps, lookFps())))) {
      return;
    }
    const dt = lastTickMs === null ? 0 : Math.min((nowMs - lastTickMs) / 1000, 0.1);
    lastTickMs = nowMs;
    elapsedSec += dt;
    const motion = root.QWCompanionMotion;
    gesture = motion.stepGesture(gesture, { nowSec: elapsedSec, random, talking, allowed: !reducedMotion });
    look = motion.stepLook(look, {
      nowSec: elapsedSec,
      dtSec: dt,
      point: pendingPoint,
      rect: pendingPoint ? stage.getBoundingClientRect() : null,
      allowed: !reducedMotion,
    });
    pendingPoint = null;
    aimEyes();
    const stillWaving = applyPose(vrm, elapsedSec, waveStartSec, talking, currentHeadPose());
    if (!stillWaving && waveStartSec !== null) {
      waveStartSec = null;
    }
    updatePebble();
    vrm.update(dt);
    renderer.render(scene, camera);
  }

  function updateLoopState() {
    if (shouldAnimate()) {
      if (rafId === null) {
        limiter.reset();
        lastTickMs = null;
        rafId = win.requestAnimationFrame(tick);
      }
      return;
    }
    stopLoop();
  }

  function onVisibilityChange() {
    visible = !doc.hidden;
    updateLoopState();
  }

  function onPointerDown(ev) {
    if (ev.target?.closest?.('.c3d-controls')) {
      return;
    }
    dragging = true;
    dragX = ev.clientX;
    dragY = ev.clientY;
    stage.classList.add('is-dragging');
    stage.setPointerCapture?.(ev.pointerId);
  }

  function onPointerMove(ev) {
    if (!dragging) {
      return;
    }
    const dx = ev.clientX - dragX;
    const dy = ev.clientY - dragY;
    dragX = ev.clientX;
    dragY = ev.clientY;
    const next = clampOrbit(yaw + dx * DEFAULTS.dragSensitivity, pitch + dy * DEFAULTS.dragSensitivity);
    yaw = next.yaw;
    pitch = next.pitch;
    applyOrbit();
    renderOnce();
  }

  function onPointerUp(ev) {
    if (!dragging) {
      return;
    }
    dragging = false;
    stage.classList.remove('is-dragging');
    stage.releasePointerCapture?.(ev.pointerId);
  }

  function onKeyDown(ev) {
    if (hasCommandModifier(ev)) return;
    switch (ev.key) {
      case '+':
      case '=':
        ev.preventDefault();
        zoom = stepZoom(zoom, 1);
        applyCamera();
        renderOnce();
        break;
      case '-':
      case '_':
        ev.preventDefault();
        zoom = stepZoom(zoom, -1);
        applyCamera();
        renderOnce();
        break;
      case '0':
        ev.preventDefault();
        controller.resetView();
        break;
      case ' ':
        ev.preventDefault();
        if (paused) controller.play();
        else controller.pause();
        break;
      case 'ArrowLeft':
        ev.preventDefault();
        yaw = clampOrbit(yaw - DEFAULTS.keyRotateStep, pitch).yaw;
        applyOrbit();
        renderOnce();
        break;
      case 'ArrowRight':
        ev.preventDefault();
        yaw = clampOrbit(yaw + DEFAULTS.keyRotateStep, pitch).yaw;
        applyOrbit();
        renderOnce();
        break;
      case 'w':
      case 'W':
        controller.wave();
        break;
      default:
        break;
    }
  }

  const controller = {
    play() {
      if (disposed) return;
      paused = false;
      syncPlayButton();
      options.onPausedChange?.(paused);
      updateLoopState();
    },
    pause() {
      if (disposed) return;
      paused = true;
      syncPlayButton();
      options.onPausedChange?.(paused);
      stopLoop();
      look = root.QWCompanionMotion.initialLook();
      pendingPoint = null;
      if (vrm) {
        applyPose(vrm, elapsedSec, waveStartSec, talking, currentHeadPose());
        aimEyes();
        vrm.update(0);
      }
      updatePebble();
      renderOnce();
    },
    setSituation(name) {
      if (disposed) return;
      const next = typeof name === 'string' ? name : '';
      if (next === situation) return;
      situation = next;
      situationSinceSec = elapsedSec;
      updatePebble();
      renderOnce();
    },
    wave() {
      if (disposed || !vrm) return;
      waveStartSec = elapsedSec;
      if (paused) {
        applyPose(vrm, elapsedSec + DEFAULTS.waveDurationSec * 0.45, waveStartSec, talking);
        for (let i = 0; i < 10; i++) {
          vrm.update(0.016);
        }
        renderOnce();
      }
    },
    setTalking(active) {
      talking = Boolean(active);
      if (vrm && paused) {
        applyPose(vrm, elapsedSec, waveStartSec, talking);
        vrm.update(0);
        renderOnce();
      }
    },
    resetView() {
      zoom = DEFAULTS.defaultZoom;
      yaw = 0;
      pitch = 0;
      applyOrbit();
      applyCamera();
      renderOnce();
    },
    dispose() {
      if (disposed) return;
      disposed = true;
      stopLoop();
      doc.removeEventListener('visibilitychange', onVisibilityChange);
      doc.removeEventListener('pointermove', onDocPointerMove);
      stage.removeEventListener('pointerdown', onPointerDown);
      stage.removeEventListener('pointermove', onPointerMove);
      stage.removeEventListener('pointerup', onPointerUp);
      stage.removeEventListener('pointercancel', onPointerUp);
      stage.removeEventListener('keydown', onKeyDown);
      if (resizeTimer !== null) {
        win.clearTimeout(resizeTimer);
        resizeTimer = null;
      }
      resizeObserver?.disconnect();
      intersectionObserver?.disconnect();
      if (vrm) {
        engine?.VRMUtils?.deepDispose?.(vrm.scene);
        disposeObject(vrm.scene);
        vrm = null;
      }
      if (renderer) {
        renderer.dispose();
        renderer.forceContextLoss?.();
        renderer = null;
      }
      pebble?.dispose();
      pebble = null;
      scene = null;
      camera = null;
      pivot = null;
      stage.remove();
    },
  };

  function attachPebble() {
    root.QWCompanionPebble?.attachPebble(engine, scene).then((handle) => {
      if (!handle) return;
      if (disposed) {
        handle.dispose();
        return;
      }
      pebble = handle;
      applyCamera();
      renderOnce();
    });
  }

  const engineUrl = options.engineUrl ?? DEFAULTS.engineUrl;
  import(engineUrl)
    .then(async (mod) => {
      if (disposed) return;
      engine = mod;
      renderer = new engine.WebGLRenderer({ antialias: true, alpha: true, powerPreference: 'low-power' });
      renderer.setClearColor(0x000000, 0);
      renderer.outputColorSpace = engine.SRGBColorSpace;
      renderer.domElement.className = 'c3d-canvas';

      scene = new engine.Scene();
      camera = new engine.PerspectiveCamera(DEFAULTS.cameraFov, 1, 0.05, 20);
      pivot = new engine.Group();
      scene.add(pivot);

      const hemi = new engine.HemisphereLight(0xfffaf2, 0x3b3632, 1.15);
      scene.add(hemi);
      const keyLight = new engine.DirectionalLight(0xfff5e8, 1.35);
      keyLight.position.set(1.2, 2.0, 2.2);
      scene.add(keyLight);
      const rimLight = new engine.DirectionalLight(0xdce6f2, 0.45);
      rimLight.position.set(-1.6, 1.2, -1.4);
      scene.add(rimLight);

      const loader = new engine.GLTFLoader();
      registerCspTexturePlugin(loader, engine);
      loader.register((parser) => new engine.VRMLoaderPlugin(parser, { autoUpdateHumanBones: true }));

      const gltf = await loader.loadAsync(options.modelUrl);
      if (disposed) {
        if (gltf?.userData?.vrm) {
          engine.VRMUtils?.deepDispose?.(gltf.userData.vrm.scene);
          disposeObject(gltf.userData.vrm.scene);
        }
        return;
      }
      const loadedVrm = gltf?.userData?.vrm;
      if (!loadedVrm) {
        throw new Error('loaded file is not a valid VRM model');
      }
      engine.VRMUtils.rotateVRM0(loadedVrm);
      vrm = loadedVrm;
      pivot.add(vrm.scene);

      stage.appendChild(renderer.domElement);
      stage.appendChild(controls.topWrap);
      stage.appendChild(controls.bottomWrap);
      element.appendChild(stage);

      doc.addEventListener('visibilitychange', onVisibilityChange);
      doc.addEventListener('pointermove', onDocPointerMove, root.QWCompanionMotion.LOOK_LISTENER_OPTIONS);
      stage.addEventListener('pointerdown', onPointerDown);
      stage.addEventListener('pointermove', onPointerMove);
      stage.addEventListener('pointerup', onPointerUp);
      stage.addEventListener('pointercancel', onPointerUp);
      stage.addEventListener('keydown', onKeyDown);

      if (typeof win.ResizeObserver === 'function') {
        resizeObserver = new win.ResizeObserver(() => scheduleResize());
        resizeObserver.observe(stage);
      }
      if (typeof win.IntersectionObserver === 'function') {
        intersectionObserver = new win.IntersectionObserver((entries) => {
          inView = entries.some((entry) => entry.isIntersecting);
          updateLoopState();
        });
        intersectionObserver.observe(stage);
      }

      applyPose(vrm, 0, null, false);
      for (let i = 0; i < 12; i++) {
        vrm.update(0.016);
      }
      body = bodyMeasures(engine, vrm);
      applyOrbit();
      applyCamera();
      applyResize();
      onReady(controller);
      updateLoopState();
      if (options.pebble !== false) {
        attachPebble();
      }
    })
    .catch((err) => {
      if (!disposed) {
        controller.dispose();
        onError(err);
      }
    });

  return controller;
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
