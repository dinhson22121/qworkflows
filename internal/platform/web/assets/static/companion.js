(function (root) {
  'use strict';

  const CARD_SELECTOR = '[data-companion-card]';
  const STAGE_SELECTOR = '[data-companion-stage]';
  const FIGURE_SELECTOR = '[data-companion-figure]';
  const TOGGLE_SELECTOR = '[data-companion-toggle]';
  const SUBTITLE_SELECTOR = '[data-companion-subtitle]';
  const BUBBLE_SELECTOR = '[data-companion-bubble]';
  const PAUSED_KEY = 'qw-companion-paused';
  const PAUSED_CLASS = 'is-paused';
  const MOUNTED_CLASS = 'is-mounted';
  const TALK_MS = 1800;
  const WAVE_SITUATIONS = ['waiting', 'finished'];
  const REFRESHED_EVENT = 'qw:refreshed';

  function nextPaused(stored, reduced) {
    if (stored === '1') return true;
    if (stored === '0') return false;
    return Boolean(reduced);
  }

  function nextWave(previous, current) {
    return current !== previous && WAVE_SITUATIONS.includes(current);
  }

  function parseLabels(text) {
    try {
      return JSON.parse(text ?? '');
    } catch {
      return null;
    }
  }

  function situationOf(subtitle) {
    return subtitle?.querySelector?.('[data-situation]')?.dataset?.situation ?? '';
  }

  function createMount(env, figure, toggle, labels, reduced, isPaused, setPaused) {
    let controller = null;
    let situation = '';
    const mount = () => {
      controller = env.QWCompanion3D.mountCompanion(figure, {
        modelUrl: figure.dataset.modelUrl,
        pebble: figure.dataset.pebble !== '0',
        labels,
        reducedMotion: reduced,
        paused: isPaused(),
        onPausedChange: setPaused,
        onReady(ready) {
          controller = ready;
          controller.setSituation?.(situation);
          figure.classList.add(MOUNTED_CLASS);
          if (toggle) toggle.hidden = true;
        },
        onError() {
          controller = null;
          figure.classList.remove(MOUNTED_CLASS);
          if (toggle) toggle.hidden = false;
        },
      });
    };
    const dispose = () => {
      controller?.dispose();
      controller = null;
      figure.classList.remove(MOUNTED_CLASS);
    };
    env.addEventListener?.('pagehide', dispose);
    env.addEventListener?.('pageshow', (event) => {
      if (event.persisted && controller === null) mount();
    });
    return {
      mount,
      dispose,
      wave: () => controller?.wave(),
      talk: (active) => controller?.setTalking(active),
      setSituation(name) {
        situation = name;
        controller?.setSituation?.(name);
      },
    };
  }

  function watchCard(env, card, companion) {
    const subtitle = card.querySelector(SUBTITLE_SELECTOR);
    const bubble = card.querySelector(BUBBLE_SELECTOR);
    if (!subtitle || !bubble || !env.document?.addEventListener) return null;
    let situation = situationOf(subtitle);
    let text = bubble.textContent.trim();
    let talkTimer = null;
    const react = () => {
      const nextSituation = situationOf(subtitle);
      if (nextWave(situation, nextSituation)) companion?.wave();
      if (nextSituation !== situation) companion?.setSituation(nextSituation);
      situation = nextSituation;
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
    const storage = env.localStorage;
    const reduced = env.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
    let paused = nextPaused(storage?.getItem(PAUSED_KEY) ?? null, reduced);
    const render = () => {
      stage.classList.toggle(PAUSED_CLASS, paused);
      if (toggle) {
        toggle.setAttribute('aria-pressed', String(paused));
        toggle.setAttribute('aria-label', paused ? toggle.dataset.labelPlay : toggle.dataset.labelPause);
      }
    };
    const setPaused = (next) => {
      paused = next;
      storage?.setItem(PAUSED_KEY, paused ? '1' : '0');
      render();
    };
    render();
    toggle?.addEventListener('click', () => setPaused(!paused));
    const labels = parseLabels(figure.dataset.labels);
    const companion = env.QWCompanion3D && labels
      ? createMount(env, figure, toggle, labels, reduced, () => paused, setPaused)
      : null;
    if (companion) {
      companion.setSituation(situationOf(card.querySelector(SUBTITLE_SELECTOR)));
      companion.mount();
    }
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

  const api = { nextPaused, nextWave, parseLabels, mountCard, bindAll };
  root.QWCompanion = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bindAll({
      document,
      localStorage: root.localStorage,
      matchMedia: root.matchMedia?.bind(root),
      addEventListener: root.addEventListener?.bind(root),
      QWCompanion3D: root.QWCompanion3D,
    });
  }
})(globalThis);
