(function (root) {
  'use strict';

  const CARD_SELECTOR = '[data-companion-card]';
  const STAGE_SELECTOR = '[data-companion-stage]';
  const FIGURE_SELECTOR = '[data-companion-figure]';
  const TOGGLE_SELECTOR = '[data-companion-toggle]';
  const CREDIT_SELECTOR = '[data-companion-credit]';
  const SUBTITLE_SELECTOR = '[data-companion-subtitle]';
  const BUBBLE_SELECTOR = '[data-companion-bubble]';
  const PAUSED_KEY = 'qw-companion-paused';
  const PAUSED_CLASS = 'is-paused';
  const MOUNTED_CLASS = 'is-mounted';
  const TALK_MS = 1800;
  const REFRESHED_EVENT = 'qw:refreshed';
  const MESSAGE_SENT_EVENT = 'qw:message-sent';
  const GESTURE_EVENT = 'qw:companion-gesture';
  const TALK_EVENT = 'qw:companion-talk';

  function nextPaused(stored, reduced) {
    if (stored === '1') return true;
    if (stored === '0') return false;
    return Boolean(reduced);
  }

  function parseLabels(text) {
    try {
      return JSON.parse(text ?? '');
    } catch {
      return null;
    }
  }

  function stateOf(subtitle) {
    const data = subtitle?.querySelector?.('[data-situation]')?.dataset ?? {};
    return { situation: data.situation ?? '', activity: data.activity ?? '', failedAt: data.failed ?? '' };
  }

  function safeStorage(read) {
    const attempt = (action) => {
      try {
        return action(read());
      } catch {
        return null;
      }
    };
    return {
      getItem: (key) => attempt((storage) => storage?.getItem(key) ?? null),
      setItem: (key, value) => attempt((storage) => storage?.setItem(key, value)),
    };
  }

  function bindPageCache(env, onHide, onRevive) {
    env.addEventListener?.('pagehide', onHide);
    env.addEventListener?.('pageshow', (event) => {
      if (event.persisted) onRevive();
    });
  }

  function modelSource(figure, credit) {
    let url = figure.dataset.modelUrl;
    let fallback = figure.dataset.fallbackUrl;
    return {
      url: () => url,
      own: () => Boolean(fallback),
      fallBack() {
        if (!fallback) return false;
        url = fallback;
        fallback = '';
        if (credit) credit.hidden = true;
        return true;
      },
    };
  }

  function createMount(env, figure, toggle, source, labels, reduced, isPaused, setPaused) {
    let controller = null;
    let state = stateOf(null);
    let remounted = false;
    const showArt = () => {
      controller = null;
      figure.classList.remove(MOUNTED_CLASS);
      if (toggle) toggle.hidden = false;
    };
    const mount = () => {
      controller = env.QWCompanion3D.mountCompanion(figure, {
        modelUrl: source.url(),
        calm: source.own(),
        labels,
        reducedMotion: reduced,
        paused: isPaused(),
        state,
        onPausedChange: setPaused,
        onContextLost() {
          showArt();
          if (source.fallBack()) mount();
        },
        onContextRestored() {
          if (remounted || controller !== null) return;
          remounted = true;
          mount();
        },
        onReady(ready) {
          controller = ready;
          controller.setState?.(state);
          figure.classList.add(MOUNTED_CLASS);
          if (toggle) toggle.hidden = true;
        },
        onError() {
          showArt();
          if (source.fallBack()) mount();
        },
      });
    };
    const dispose = () => {
      controller?.dispose();
      controller = null;
      figure.classList.remove(MOUNTED_CLASS);
    };
    bindPageCache(env, dispose, () => {
      if (controller === null) mount();
    });
    return {
      mount,
      dispose,
      setState(next) {
        state = next;
        controller?.setState?.(next);
      },
      talk: (active) => controller?.setTalking(active),
      wave: () => controller?.wave(),
      gesture: (name, mood) => controller?.gesture?.(name, mood),
    };
  }

  function watchCard(env, card, companion) {
    const subtitle = card.querySelector(SUBTITLE_SELECTOR);
    const bubble = card.querySelector(BUBBLE_SELECTOR);
    if (!subtitle || !bubble || !env.document?.addEventListener) return null;
    let text = bubble.textContent.trim();
    let talkTimer = null;
    const react = () => {
      companion?.setState(stateOf(subtitle));
      const nextText = bubble.textContent.trim();
      if (nextText === text) return;
      text = nextText;
      companion?.talk(true);
      clearTimeout(talkTimer);
      talkTimer = setTimeout(() => companion?.talk(false), TALK_MS);
    };
    env.document.addEventListener(REFRESHED_EVENT, react);
    return react;
  }

  function mountCard(env, card) {
    const stage = card?.querySelector?.(STAGE_SELECTOR);
    const toggle = card?.querySelector?.(TOGGLE_SELECTOR);
    const figure = card?.querySelector?.(FIGURE_SELECTOR);
    if (!stage || !figure) return null;
    const storage = safeStorage(() => env.localStorage);
    const reduced = env.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
    let paused = nextPaused(storage.getItem(PAUSED_KEY), reduced);
    const render = () => {
      stage.classList.toggle(PAUSED_CLASS, paused);
      if (toggle) {
        toggle.setAttribute('aria-pressed', String(paused));
        toggle.setAttribute('aria-label', paused ? toggle.dataset.labelPlay : toggle.dataset.labelPause);
      }
    };
    const setPaused = (next) => {
      paused = next;
      storage.setItem(PAUSED_KEY, paused ? '1' : '0');
      render();
    };
    render();
    toggle?.addEventListener('click', () => setPaused(!paused));
    const labels = parseLabels(figure.dataset.labels);
    const companion = env.QWCompanion3D && labels
      ? createMount(env, figure, toggle, modelSource(figure, card.querySelector(CREDIT_SELECTOR)), labels, reduced, () => paused, setPaused)
      : null;
    companion?.setState(stateOf(card.querySelector(SUBTITLE_SELECTOR)));
    companion?.mount();
    card.addEventListener?.(MESSAGE_SENT_EVENT, () => companion?.wave());
    card.addEventListener?.(GESTURE_EVENT, (event) => companion?.gesture(event.detail.gesture, event.detail.mood));
    card.addEventListener?.(TALK_EVENT, (event) => companion?.talk(event.detail));
    const watcher = watchCard(env, card, companion);
    return { companion, watcher };
  }

  function bindAll(env) {
    const doc = env?.document;
    if (!doc?.querySelectorAll) return [];
    const results = [];
    for (const card of doc.querySelectorAll(CARD_SELECTOR)) {
      const bound = mountCard(env, card);
      if (bound) results.push(bound);
    }
    return results;
  }

  const api = { nextPaused, parseLabels, safeStorage, mountCard, bindAll };
  root.QWCompanion = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bindAll({
      document,
      get localStorage() {
        return root.localStorage;
      },
      matchMedia: root.matchMedia?.bind(root),
      addEventListener: root.addEventListener?.bind(root),
      QWCompanion3D: root.QWCompanion3D,
    });
  }
})(globalThis);
