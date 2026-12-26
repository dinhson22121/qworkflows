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
  compactStagePx: 260,
  minFrameBand: 0.2,
  clickSlopPx: 6,
  clickReach: 0.25,
  engineUrl: '/static/vendor/companion3d-engine.min.mjs',
  motionsUrl: '/static/models/companion-motions.glb',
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

  function frameRateFor(interactive, talking, motionFps = DEFAULTS.idleFps) {
  if (interactive) {
    return DEFAULTS.activeFps;
  }
  return Math.max(talking ? DEFAULTS.maxFps : DEFAULTS.idleFps, motionFps);
  }

  function sizeChanged(prev, next, minDeltaPx = DEFAULTS.resizeMinDeltaPx) {
  return Math.abs(next.width - prev.width) >= minDeltaPx || Math.abs(next.height - prev.height) >= minDeltaPx;
  }

  function createNoopController() {
  return {
    play() {},
    pause() {},
    wave() {},
    gesture() {},
    setLookAt(enabled) {
      if (s.disposed) return;
      s.lookAt = Boolean(enabled);
      if (!s.lookAt) {
        s.look = root.QWCompanionMotion.initialLook();
        s.pendingPoint = null;
      }
    },
    setTalking() {},
    setState() {},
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
  const visibleH = bodyHeight / Math.max(1 - headTop - reserve, DEFAULTS.minFrameBand);
  const tanHalf = Math.tan((fov * Math.PI) / 360);
  return {
    targetX: centerX,
    targetY: hipsY - reserve * visibleH + visibleH / 2,
    targetZ: centerZ,
    baseDistance: Math.max(visibleH / (2 * tanHalf), 0.85),
  };
  }

  function bodyMeasures(engine, vrm) {
  vrm.scene.updateMatrixWorld(true);
  const box = new engine.Box3().setFromObject(vrm.scene);
  const center = box.getCenter(new engine.Vector3());
  const hips = vrm.humanoid?.getNormalizedBoneNode('hips');
  const head = vrm.humanoid?.getNormalizedBoneNode('head');
  const hipsPos = new engine.Vector3();
  const headPos = new engine.Vector3();
  let hipsY = box.min.y + box.getSize(new engine.Vector3()).y * 0.5;
  let centerX = center.x;
  let centerZ = center.z;
  if (hips) {
    hips.getWorldPosition(hipsPos);
    hipsY = hipsPos.y;
    centerX = hipsPos.x;
    centerZ = hipsPos.z;
  }
  if (head) {
    head.getWorldPosition(headPos);
    centerX = hips ? (hipsPos.x + headPos.x) * 0.5 : headPos.x;
  }
  return { headTopY: box.max.y, hipsY, centerX, centerZ };
  }

  function mapStateToEvent(state, prevFailedAt) {
  const situation = state?.situation ?? '';
  if (situation === 'waiting') return { event: 'waiting', failedAt: prevFailedAt };
  const failedAt = state?.failedAt ?? '';
  if (failedAt && failedAt !== prevFailedAt) return { event: 'failed', failedAt };
  if (situation === 'finished') return { event: 'finished', failedAt: prevFailedAt };
  return { event: 'none', failedAt: prevFailedAt };
  }

  function applyFrame(vrm, frame, { presence = null, baseHipsPos = null } = {}) {
  const pres = root.QWCompanionPresence;
  if (pres) {
    pres.applyPresenceToVrm(vrm, frame, presence, { baseHipsPos });
    return;
  }
  root.QWCompanionPlayer?.applyToVrm(vrm, frame, { baseHipsPos });
  }

  function isClickOnCharacter(down, up, box) {
  const moved = Math.hypot(up.x - down.x, up.y - down.y);
  const offCentre = Math.abs(up.x - (box.left + box.width / 2));
  return moved <= DEFAULTS.clickSlopPx && offCentre <= box.width * DEFAULTS.clickReach;
  }

  function watchContext(canvas, { onLost, onRestored }) {
  canvas.addEventListener('webglcontextlost', (event) => {
    event.preventDefault();
    onLost();
  });
  canvas.addEventListener('webglcontextrestored', () => onRestored());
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

  function texturesOf(scene) {
  const found = new Set();
  scene.traverse((obj) => {
    for (const mat of [obj.material ?? []].flat()) {
      const uniforms = Object.values(mat.uniforms ?? {}).map((uniform) => uniform?.value);
      for (const value of [...Object.values(mat), ...uniforms]) {
        if (value?.isTexture) found.add(value);
      }
    }
  });
  return [...found];
  }

  async function warmUp({ renderer, scene, camera, pause, stop }) {
  for (const texture of texturesOf(scene)) {
    if (stop()) return;
    renderer.initTexture?.(texture);
    await pause();
  }
  if (!stop()) await renderer.compileAsync?.(scene, camera);
  }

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
    lookAt: options.lookAt !== false,
    visible: !doc.hidden,
    inView: true,
    talking: false,
    zoom: DEFAULTS.defaultZoom,
    yaw: 0,
    pitch: 0,
    elapsedSec: 0,
    clips: null,
    player: null,
    presence: null,
    activeBody: 'Idle_Loop',
    baseHipsPos: null,
    pendingState: options.state ?? null,
    lastFailedAt: options.state?.failedAt ?? '',
    clock: typeof options.clock === 'function' ? options.clock : () => win.performance.now() / 1000,
    motionFps: DEFAULTS.idleFps,
    contextLost: false,
    pressedAt: null,
    look: motion.initialLook(),
    pendingPoint: null,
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
  const NO_LOOK = Object.freeze({ pitch: 0, yaw: 0 });

  function motionStill() {
    return s.paused || s.reducedMotion;
  }

  function lookFps() {
    return motion().lookMoving(s.look) ? DEFAULTS.maxFps : DEFAULTS.idleFps;
  }

  function aimEyes(gaze = [0, 0]) {
    const head = s.vrm?.humanoid?.getNormalizedBoneNode('head');
    if (!head || !s.vrm.lookAt || !s.engine) {
      return;
    }
    const at = new s.engine.Vector3();
    head.getWorldPosition(at);
    const reach = DEFAULTS.lookReach;
    const yaw = s.look.yaw + gaze[0];
    const pitch = s.look.pitch + gaze[1];
    s.vrm.lookAt.lookAt(new s.engine.Vector3(
      at.x + Math.sin(yaw) * reach,
      at.y + Math.sin(pitch) * reach,
      at.z + Math.cos(yaw) * reach,
    ));
  }

  function poseNow(dt) {
    if (!s.presence || !s.player || !s.clips) return;
    const pres = s.presence.step(dt);
    if (pres.bodyClip !== s.activeBody && s.clips[pres.bodyClip]) {
      s.activeBody = pres.bodyClip;
      s.player.play(s.clips[s.activeBody], { loop: true, blendSec: 0.35, inPlace: true, soften: true });
    }
    const body = s.player.step(dt);
    const ptr = motion().headOffset(s.look);
    const combined = {
      ...pres,
      eye: [pres.eye[0] + s.look.yaw, pres.eye[1] + s.look.pitch],
      head: [pres.head[0] + ptr.yaw, pres.head[1] - ptr.pitch, pres.head[2]],
    };
    s.motionFps = DEFAULTS.idleFps;
    applyFrame(s.vrm, body, { presence: combined, baseHipsPos: s.baseHipsPos });
    aimEyes(pres.eye);
  }

  function poseStill() {
    if (!s.clips?.Idle_Loop) return;
    const frame = root.QWCompanionPlayer.sampleClip(s.clips.Idle_Loop, 0, { loop: false, inPlace: true, soften: true, targetRestHipsY: s.body?.hipsY ?? 0 });
    const neutral = { eye: [0, 0], head: [0, 0, 0], neckYaw: 0, blink: 0, breath: 0, expressions: { happy: 0, sad: 0 } };
    applyFrame(s.vrm, frame, { presence: neutral, baseHipsPos: s.baseHipsPos });
    aimEyes();
    s.vrm.update(0);
  }

  function renderOnce() {
    if (!s.renderer || !s.scene || !s.camera || s.disposed) {
      return;
    }
    s.renderer.render(s.scene, s.camera);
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

  function advanceLook(dt) {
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
    if (!s.limiter.shouldRender(nowMs, frameRateFor(s.dragging, s.talking, Math.max(s.motionFps, lookFps())))) {
      return;
    }
    const dt = s.lastTickMs === null ? 0 : Math.min((nowMs - s.lastTickMs) / 1000, 0.1);
    s.lastTickMs = nowMs;
    s.elapsedSec += dt;
    advanceLook(dt);
    poseNow(dt);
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
    poseStill,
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
    const shiftX = -visH * (s.camera.aspect || 1) * s.alignX;
    s.camera.position.set(frame.targetX + shiftX, frame.targetY, frame.targetZ + dist);
    s.camera.lookAt(frame.targetX + shiftX, frame.targetY, frame.targetZ);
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
    if (s.disposed || !s.visible || !s.inView || !s.lookAt || loop.motionStill()) {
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
    s.pressedAt = { x: ev.clientX, y: ev.clientY };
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
    reactToClick(ev);
  }

  function reactToClick(ev) {
    if (ev.type !== 'pointerup' || loop.motionStill()) {
      return;
    }
    const up = { x: ev.clientX, y: ev.clientY };
    if (isClickOnCharacter(s.pressedAt, up, s.stage.getBoundingClientRect())) {
      s.presence?.trigger('headpat');
    }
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
        if (ev.target !== s.stage) break;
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
      s.presence?.setOptions({ paused: false });
      syncPlayButton(s);
      s.options.onPausedChange?.(s.paused);
      loop.updateLoopState();
    },
    pause() {
      if (s.disposed) return;
      s.paused = true;
      s.presence?.setOptions({ paused: true });
      syncPlayButton(s);
      s.options.onPausedChange?.(s.paused);
      loop.stopLoop();
      s.look = motion().initialLook();
      s.pendingPoint = null;
      if (s.vrm) loop.poseStill();
      loop.renderOnce();
    },
    setState(state) {
      if (s.disposed) return;
      s.pendingState = state;
      const mapped = mapStateToEvent(state, s.lastFailedAt);
      s.lastFailedAt = mapped.failedAt;
      s.presence?.setEvent(mapped.event);
      if (s.paused && s.vrm) {
        loop.poseStill();
        loop.renderOnce();
      }
    },
  };
  }

  function createController(s, camera, loop) {
  return {
    ...createPlayback(s, loop),
    wave() {
      if (s.disposed || loop.motionStill()) return;
      s.presence?.trigger('headpat');
    },
    gesture(name) {
      if (s.disposed || loop.motionStill()) return;
      if (name === 'glance' || name === 'lost' || name === 'thinking' || name === 'headpat' || name === 'idle') {
        s.presence?.trigger(name);
      }
    },
    setLookAt(enabled) {
      if (s.disposed) return;
      s.lookAt = Boolean(enabled);
      if (!s.lookAt) {
        s.look = root.QWCompanionMotion.initialLook();
        s.pendingPoint = null;
      }
    },
    setTalking() {},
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
    if (!s.contextLost) s.renderer.forceContextLoss?.();
    s.renderer = null;
  }
  s.scene = null;
  s.camera = null;
  s.pivot = null;
  s.stage.remove();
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
  s.element.appendChild(s.stage);
  s.doc.addEventListener('visibilitychange', input.onVisibilityChange);
  s.doc.addEventListener('pointermove', input.onDocPointerMove, root.QWCompanionMotion.LOOK_LISTENER_OPTIONS);
  s.stage.addEventListener('pointerdown', input.onPointerDown);
  s.stage.addEventListener('pointermove', input.onPointerMove);
  s.stage.addEventListener('pointerup', input.onPointerUp);
  s.stage.addEventListener('pointercancel', input.onPointerUp);
  s.stage.addEventListener('keydown', input.onKeyDown);
  }

  function followContext(s) {
  watchContext(s.renderer.domElement, {
    onLost() {
      s.contextLost = true;
      s.controller.dispose();
      s.options.onContextLost?.();
    },
    onRestored: () => s.options.onContextRestored?.(),
  });
  }

  function nextTurn(s) {
  return new Promise((resolve) => s.win.setTimeout(resolve, 0));
  }

  function warmUpScene(s) {
  return warmUp({
    renderer: s.renderer,
    scene: s.scene,
    camera: s.camera,
    pause: () => nextTurn(s),
    stop: () => s.disposed,
  });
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
  syncPlayButton(s);
  loadScene(s, camera, loop, input, { onReady, onError });
  return s.controller;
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

  async function initRecordedMotions(s, engine) {
  const animLoader = new engine.GLTFLoader();
  const pack = await animLoader.loadAsync(s.options.motionsUrl ?? DEFAULTS.motionsUrl);
  if (s.disposed) return false;
  const retarget = root.QWCompanionRetarget;
  const playerMod = root.QWCompanionPlayer;
  const presenceMod = root.QWCompanionPresence;
  s.clips = {
    Idle_Loop: retarget.compileClip(pack, { animationName: 'Idle_Loop' }),
    Idle_FoldArms_Loop: retarget.compileClip(pack, { animationName: 'Idle_FoldArms_Loop' }),
  };
  const hipsNode = s.vrm.humanoid?.getNormalizedBoneNode('hips');
  s.baseHipsPos = hipsNode ? hipsNode.position.toArray() : null;
  const hipsPos = new engine.Vector3();
  if (hipsNode) hipsNode.getWorldPosition(hipsPos);
  const maxEyeYaw = Math.min(0.28, ((s.vrm.lookAt?.applier?.rangeMapHorizontalOuter?.outputScale ?? 15) * Math.PI) / 180);
  const maxEyePitch = Math.min(0.2, ((s.vrm.lookAt?.applier?.rangeMapVerticalDown?.outputScale ?? 10) * Math.PI) / 180);
  s.player = playerMod.createPlayer({ targetRestHipsY: hipsPos.y });
  s.presence = presenceMod.createPresenceDirector({ seed: Math.floor(s.random() * 1e9) || 1, maxEyeYaw, maxEyePitch });
  s.presence.setOptions({ paused: s.paused, reducedMotion: s.reducedMotion });
  if (s.pendingState) {
    const mapped = mapStateToEvent(s.pendingState, s.lastFailedAt);
    s.lastFailedAt = mapped.failedAt;
    s.presence.setEvent(mapped.event);
  }
  s.activeBody = 'Idle_Loop';
  s.player.play(s.clips.Idle_Loop, { loop: true, blendSec: 0, inPlace: true, soften: true });
  playerMod.warmUpVrm(s.vrm, s.player.step(0.016), { durationSec: 1.0, baseHipsPos: s.baseHipsPos });
  return true;
  }

  async function prepareModel(s, engine) {
  s.engine = engine;
  buildSceneGraph(s);
  followContext(s);
  const loader = new engine.GLTFLoader();
  registerCspTexturePlugin(loader, engine);
  loader.register((parser) => new engine.VRMLoaderPlugin(parser, { autoUpdateHumanBones: true }));
  const loadedVrm = await loadModel(s, engine, loader);
  if (!loadedVrm) return false;
  engine.VRMUtils.rotateVRM0(loadedVrm);
  s.vrm = loadedVrm;
  s.pivot.add(s.vrm.scene);
  await warmUpScene(s);
  if (s.disposed) return false;
  if (!(await initRecordedMotions(s, engine))) return false;
  s.body = bodyMeasures(engine, s.vrm);
  await nextTurn(s);
  return !s.disposed;
  }

  function showModel(s, camera, loop, input) {
  attachDom(s, input);
  observeStage(s, camera, loop);
  camera.applyOrbit();
  camera.applyCamera();
  camera.applyResize();
  if (s.paused) {
    loop.poseStill();
    loop.renderOnce();
  }
  }

  function loadScene(s, camera, loop, input, { onReady, onError }) {
  const engineUrl = s.options.engineUrl ?? DEFAULTS.engineUrl;
  import(engineUrl)
    .then(async (mod) => {
      if (s.disposed || !(await prepareModel(s, mod))) return;
      showModel(s, camera, loop, input);
      onReady(s.controller);
      loop.updateLoopState();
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
    validateLabels,
    hasCommandModifier,
    frameRateFor,
    sizeChanged,
    frameForBody,
    isClickOnCharacter,
    watchContext,
    warmUp,
    createInput,
    applyFrame,
    mountCompanion,
  };

  root.QWCompanion3D = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
