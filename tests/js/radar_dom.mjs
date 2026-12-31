const COMPOUND = /^([a-z]+)?((?:\.[\w-]+|\[[\w-]+(?:="[^"]*")?\])*)$/;
const PART = /\.([\w-]+)|\[([\w-]+)(?:="([^"]*)")?\]/g;

function parseCompound(selector) {
  const match = COMPOUND.exec(selector);
  if (!match) throw new Error(`unsupported selector ${selector}`);
  const parts = [...match[2].matchAll(PART)].map(([, cls, attr, value]) => (cls ? { cls } : { attr, value }));
  return { tag: match[1]?.toUpperCase() ?? null, parts };
}

export class FakeElement {
  constructor(tag, attrs = {}) {
    this.tagName = tag.toUpperCase();
    this.attrs = new Map(Object.entries(attrs).map(([name, value]) => [name, String(value)]));
    this.children = [];
    this.parentNode = null;
    this.hidden = false;
    this.mutations = 0;
    this.classList = {
      contains: (name) => this.classes().includes(name),
      add: (name) => this.setAttribute('class', [...new Set([...this.classes(), name])].join(' ')),
      toggle: (name, force) => {
        const on = force ?? !this.classes().includes(name);
        const next = this.classes().filter((cls) => cls !== name);
        this.setAttribute('class', (on ? [...next, name] : next).join(' '));
        return on;
      },
    };
  }

  classes() {
    return (this.getAttribute('class') ?? '').split(' ').filter(Boolean);
  }

  getAttribute(name) {
    return this.attrs.has(name) ? this.attrs.get(name) : null;
  }

  setAttribute(name, value) {
    this.mutations += 1;
    this.attrs.set(name, String(value));
  }

  removeAttribute(name) {
    this.mutations += 1;
    this.attrs.delete(name);
  }

  append(...nodes) {
    nodes.forEach((node) => {
      node.parentNode = this;
      this.children.push(node);
    });
    return this;
  }

  descendants() {
    return this.children.flatMap((child) => [child, ...child.descendants()]);
  }

  querySelectorAll(selector) {
    return this.descendants().filter((node) => matches(node, selector));
  }

  querySelector(selector) {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  closest(selector) {
    for (let node = this; node; node = node.parentNode) {
      if (matches(node, selector)) return node;
    }
    return null;
  }

  setPointerCapture() {}

  releasePointerCapture() {}

  createSVGPoint() {
    return { x: 0, y: 0, matrixTransform(matrix) { return { x: this.x + matrix.e, y: this.y + matrix.f }; } };
  }

  getScreenCTM() {
    return null;
  }
}

function matches(node, selector) {
  if (!(node instanceof FakeElement)) return false;
  const { tag, parts } = parseCompound(selector);
  if (tag && node.tagName !== tag) return false;
  return parts.every((part) => (part.cls
    ? node.classes().includes(part.cls)
    : node.getAttribute(part.attr) !== null && (part.value === undefined || node.getAttribute(part.attr) === part.value)));
}

export function element(tag, attrs = {}, children = []) {
  return new FakeElement(tag, attrs).append(...children);
}

export function createWindow() {
  const doc = element('document');
  const body = element('body');
  doc.append(body);
  const timers = [];
  const frames = [];
  const storage = new Map();
  const add = (target) => (type, fn) => {
    target.set(type, [...(target.get(type) ?? []), fn]);
  };
  const docListeners = new Map();
  const winListeners = new Map();
  doc.addEventListener = add(docListeners);
  const win = {
    document: doc,
    storage,
    timers,
    frames,
    localStorage: {
      getItem: (key) => storage.get(key) ?? null,
      setItem: (key, value) => storage.set(key, String(value)),
    },
    setTimeout: (fn) => {
      timers.push(fn);
      return timers.length;
    },
    clearTimeout: (id) => {
      timers[id - 1] = null;
    },
    requestAnimationFrame: (fn) => {
      frames.push(fn);
      return frames.length;
    },
    cancelAnimationFrame: (id) => {
      frames[id - 1] = null;
    },
    addEventListener: add(winListeners),
    emit(type, event = {}) {
      const payload = { type, target: body, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, ...event };
      (docListeners.get(type) ?? []).forEach((fn) => fn(payload));
      return payload;
    },
    emitWindow(type, event) {
      (winListeners.get(type) ?? []).forEach((fn) => fn(event));
    },
    runFrames() {
      while (frames.length) {
        const fn = frames.shift();
        if (fn) fn();
      }
    },
    runTimers() {
      const pending = timers.splice(0).filter(Boolean);
      pending.forEach((fn) => fn());
    },
  };
  doc.body = body;
  return { win, doc, body };
}
