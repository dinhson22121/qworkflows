(function (root) {
  const REFRESHED_EVENT = 'qw:refreshed';
  const LIVE_KEEP_ATTR = 'data-live-keep';
  const KEY_ATTRS = ['id', 'data-focus-key', 'data-group-id', 'data-agent-id', 'data-details-key'];
  const LINK_NAME = 'A';
  const LINK_KEY_ATTR = 'href';
  const ELEMENT_NODE = 1;
  const NOT_MATCHED = -1;
  const RESTYLE_KEY = 'qw_restyled';
  const RESTYLE_RETRY_MS = 1000;
  const SKIPPED_ATTRS = Object.freeze({
    DETAILS: Object.freeze(['open']),
    INPUT: Object.freeze(['value', 'checked']),
    TEXTAREA: Object.freeze(['value']),
    SELECT: Object.freeze(['value']),
    OPTION: Object.freeze(['selected']),
  });

  function keyAttrOf(node) {
    const found = KEY_ATTRS.find((name) => node.hasAttribute(name));
    if (found) return found;
    return node.nodeName === LINK_NAME && node.hasAttribute(LINK_KEY_ATTR) ? LINK_KEY_ATTR : null;
  }

  function keyOf(node) {
    if (node.nodeType !== ELEMENT_NODE) return null;
    const name = keyAttrOf(node);
    return name === null ? null : `${node.nodeName} ${name}=${node.getAttribute(name)}`;
  }

  function uniqueKeysOf(nodes) {
    const keys = nodes.map(keyOf);
    const counts = new Map();
    keys.forEach((key) => {
      if (key !== null) counts.set(key, (counts.get(key) ?? 0) + 1);
    });
    return keys.map((key) => (key !== null && counts.get(key) === 1 ? key : null));
  }

  function matchByKey(currentKeys, nextKeys, matches, used) {
    const byKey = new Map();
    currentKeys.forEach((key, i) => {
      if (key !== null) byKey.set(key, i);
    });
    nextKeys.forEach((key, j) => {
      if (key === null || !byKey.has(key)) return;
      matches[j] = byKey.get(key);
      used[matches[j]] = true;
    });
  }

  function findFree(nodes, used, keys, from, nodeName) {
    for (let i = from; i < nodes.length; i += 1) {
      if (!used[i] && keys[i] === null && nodes[i].nodeName === nodeName) return i;
    }
    return NOT_MATCHED;
  }

  function matchByPosition(currentNodes, nextNodes, matches, used, currentKeys, nextKeys) {
    let cursor = 0;
    nextNodes.forEach((node, j) => {
      if (matches[j] !== NOT_MATCHED || nextKeys[j] !== null) return;
      const i = findFree(currentNodes, used, currentKeys, cursor, node.nodeName);
      if (i === NOT_MATCHED) return;
      matches[j] = i;
      used[i] = true;
      cursor = i + 1;
    });
  }

  function matchChildren(currentNodes, nextNodes) {
    const currentKeys = uniqueKeysOf(currentNodes);
    const nextKeys = uniqueKeysOf(nextNodes);
    const matches = nextNodes.map(() => NOT_MATCHED);
    const used = currentNodes.map(() => false);
    matchByKey(currentKeys, nextKeys, matches, used);
    matchByPosition(currentNodes, nextNodes, matches, used, currentKeys, nextKeys);
    return matches;
  }

  function syncText(current, next) {
    if (current.nodeValue === next.nodeValue) return 0;
    current.nodeValue = next.nodeValue;
    return 1;
  }

  function syncAttributes(current, next) {
    const skipped = SKIPPED_ATTRS[current.nodeName] ?? [];
    const isSynced = (attr) => !skipped.includes(attr.name);
    let ops = 0;
    Array.from(current.attributes).filter(isSynced).forEach((attr) => {
      if (next.hasAttributeNS(attr.namespaceURI, attr.localName)) return;
      current.removeAttributeNS(attr.namespaceURI, attr.localName);
      ops += 1;
    });
    Array.from(next.attributes).filter(isSynced).forEach((attr) => {
      if (current.getAttributeNS(attr.namespaceURI, attr.localName) === attr.value) return;
      current.setAttributeNS(attr.namespaceURI, attr.name, attr.value);
      ops += 1;
    });
    return ops;
  }

  function patchNode(current, next) {
    if (current.nodeType !== ELEMENT_NODE) return syncText(current, next);
    if (current.hasAttribute(LIVE_KEEP_ATTR) || current.isEqualNode(next)) return 0;
    return syncAttributes(current, next) + patchChildren(current, next);
  }

  function patchChildren(current, next) {
    const currentNodes = Array.from(current.childNodes);
    const nextNodes = Array.from(next.childNodes);
    const matches = matchChildren(currentNodes, nextNodes);
    const kept = new Set(matches.filter((i) => i !== NOT_MATCHED));
    let ops = 0;
    currentNodes.forEach((node, i) => {
      if (kept.has(i)) return;
      current.removeChild(node);
      ops += 1;
    });
    nextNodes.forEach((node, j) => {
      const i = matches[j];
      const target = i === NOT_MATCHED ? node : currentNodes[i];
      if (i !== NOT_MATCHED) ops += patchNode(target, node);
      if (current.childNodes[j] === target) return;
      current.insertBefore(target, current.childNodes[j] ?? null);
      ops += 1;
    });
    return ops;
  }

  const STYLE_ATTRIBUTES = ['lang', 'data-theme', 'data-version'];

  function styleOf(doc) {
    const root = doc.documentElement;
    return root ? STYLE_ATTRIBUTES.map((name) => root.getAttribute(name) ?? '').join('|') : '';
  }

  function hasOtherChoice(select) {
    const options = Array.from(select.options);
    return select.selectedIndex !== Math.max(0, options.findIndex((option) => option.defaultSelected));
  }

  function hasUnsentInput(doc) {
    const fields = doc.querySelectorAll('textarea, input[type="text"], input[type="search"], input[type="number"]');
    return Array.from(fields).some((field) => field.value !== field.defaultValue) ||
      Array.from(doc.querySelectorAll('select')).some(hasOtherChoice) ||
      doc.querySelector('.chat-question-card [aria-checked="true"], dialog[open], [popover]:is(:popover-open), [aria-modal="true"]') !== null;
  }

  function sessionStore(win) {
    try {
      return win.sessionStorage ?? null;
    } catch {
      return null;
    }
  }

  let restyle = null;

  function cancelRestyle(win) {
    if (restyle?.timer) win.clearTimeout(restyle.timer);
    restyle = null;
  }

  function reloadForRestyle(doc, win, store) {
    if (hasUnsentInput(doc)) {
      restyle.timer = win.setTimeout(() => reloadForRestyle(doc, win, store), RESTYLE_RETRY_MS);
      return true;
    }
    store.setItem(RESTYLE_KEY, restyle.step);
    win.location.reload();
    return true;
  }

  function reloadWhenRestyled(doc, nextDoc, win) {
    const current = styleOf(doc);
    const next = styleOf(nextDoc);
    const store = sessionStore(win);
    if (!store || next === current) {
      cancelRestyle(win);
      store?.removeItem(RESTYLE_KEY);
      return false;
    }
    const step = `${current}>${next}`;
    if (store.getItem(RESTYLE_KEY) === step) return false;
    if (restyle) {
      restyle.step = step;
      return true;
    }
    restyle = { step, timer: null };
    return reloadForRestyle(doc, win, store);
  }

  function forgetFinishedRestyle(doc, win) {
    const store = sessionStore(win);
    const step = store?.getItem(RESTYLE_KEY);
    if (step && !step.startsWith(`${styleOf(doc)}>`)) store.removeItem(RESTYLE_KEY);
  }

  if (root.document) forgetFinishedRestyle(root.document, root);

  function announceRefresh(doc, EventType = globalThis.CustomEvent) {
    doc.dispatchEvent(new EventType(REFRESHED_EVENT));
  }

  const api = { REFRESHED_EVENT, patchChildren, syncAttributes, announceRefresh, reloadWhenRestyled };
  root.QWPatch = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  }
})(globalThis);
