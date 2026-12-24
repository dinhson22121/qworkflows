export const ELEMENT = 1;
export const TEXT = 3;

export const SVG_NS = 'http://www.w3.org/2000/svg';
export const XLINK_NS = 'http://www.w3.org/1999/xlink';

export class FakeNode {
  constructor(owner, nodeType, nodeName, nodeValue = null) {
    this.ownerDocument = owner;
    this.nodeType = nodeType;
    this.nodeName = nodeName;
    this.value_ = nodeValue;
    this.childNodes = [];
    this.attributes = [];
    this.parentNode = null;
    this.classList = classListOf(this);
  }

  get nodeValue() {
    return this.value_;
  }

  set nodeValue(value) {
    this.ownerDocument.stats.mutations += 1;
    this.value_ = value;
  }

  get textContent() {
    if (this.nodeType === TEXT) return this.value_;
    return this.childNodes.map((child) => child.textContent).join('');
  }

  set textContent(value) {
    this.childNodes.slice().forEach((child) => this.removeChild(child));
    this.appendChild(this.ownerDocument.createText(value));
  }

  get isConnected() {
    return this.ownerDocument.body.contains(this);
  }

  contains(node) {
    for (let current = node; current; current = current.parentNode) {
      if (current === this) return true;
    }
    return false;
  }

  detach(node) {
    const { activeElement } = this.ownerDocument;
    if (activeElement && node.contains(activeElement)) this.ownerDocument.activeElement = null;
    if (node.parentNode) node.parentNode.childNodes.splice(node.parentNode.childNodes.indexOf(node), 1);
    node.parentNode = null;
  }

  get firstChild() {
    return this.childNodes[0] ?? null;
  }

  insertBefore(node, reference) {
    this.detach(node);
    const index = reference ? this.childNodes.indexOf(reference) : this.childNodes.length;
    this.childNodes.splice(index, 0, node);
    node.parentNode = this;
    this.ownerDocument.stats.mutations += 1;
    return node;
  }

  appendChild(node) {
    return this.insertBefore(node, null);
  }

  removeChild(node) {
    this.detach(node);
    this.ownerDocument.stats.mutations += 1;
    return node;
  }

  findAttr(namespace, localName) {
    return this.attributes.find((attr) => attr.namespaceURI === namespace && attr.localName === localName);
  }

  hasAttributeNS(namespace, localName) {
    return this.findAttr(namespace ?? null, localName) !== undefined;
  }

  getAttributeNS(namespace, localName) {
    return this.findAttr(namespace ?? null, localName)?.value ?? null;
  }

  setAttributeNS(namespace, name, value) {
    const localName = name.includes(':') ? name.split(':')[1] : name;
    const existing = this.findAttr(namespace ?? null, localName);
    this.ownerDocument.stats.mutations += 1;
    if (existing) {
      existing.value = value;
      return;
    }
    this.attributes.push({ name, namespaceURI: namespace ?? null, localName, value });
  }

  removeAttributeNS(namespace, localName) {
    this.ownerDocument.stats.mutations += 1;
    this.attributes = this.attributes.filter((attr) => !(attr.namespaceURI === (namespace ?? null) && attr.localName === localName));
  }

  hasAttribute(name) {
    return this.hasAttributeNS(null, name);
  }

  getAttribute(name) {
    return this.getAttributeNS(null, name);
  }

  setAttribute(name, value) {
    this.setAttributeNS(null, name, String(value));
  }

  focus() {
    this.ownerDocument.activeElement = this;
  }

  isEqualNode(other) {
    if (!other || other.nodeType !== this.nodeType || other.nodeName !== this.nodeName) return false;
    if (other.nodeValue !== this.nodeValue) return false;
    if (!sameAttributes(this.attributes, other.attributes)) return false;
    if (this.childNodes.length !== other.childNodes.length) return false;
    return this.childNodes.every((child, i) => child.isEqualNode(other.childNodes[i]));
  }
}

function classListOf(node) {
  const names = () => (node.getAttribute('class') ?? '').split(' ').filter(Boolean);
  return {
    contains: (name) => names().includes(name),
    toggle(name, force) {
      const classes = new Set(names());
      const on = force ?? !classes.has(name);
      if (on) classes.add(name);
      else classes.delete(name);
      node.setAttribute('class', [...classes].join(' '));
      return on;
    },
  };
}

function sameAttributes(left, right) {
  if (left.length !== right.length) return false;
  return left.every((attr) => right.some((other) => other.namespaceURI === attr.namespaceURI
    && other.localName === attr.localName && other.value === attr.value));
}

export function createDocument() {
  const doc = { stats: { mutations: 0 }, activeElement: null, listeners: [] };
  const make = (nodeType, nodeName, nodeValue) => new FakeNode(doc, nodeType, nodeName, nodeValue);
  doc.createElement = (nodeName, attrs = {}, namespace = null) => {
    const node = make(ELEMENT, namespace ? nodeName : nodeName.toUpperCase());
    node.namespaceURI = namespace;
    Object.entries(attrs).forEach(([name, value]) => node.setAttributeNS(null, name, value));
    return node;
  };
  doc.createText = (value) => make(TEXT, '#text', value);
  doc.body = doc.createElement('BODY');
  doc.getElementById = (id) => findById(doc.body, id);
  doc.dispatchEvent = (event) => {
    doc.listeners.filter((listener) => listener.type === event.type).forEach((listener) => listener.fn(event));
    return true;
  };
  doc.addEventListener = (type, fn) => doc.listeners.push({ type, fn });
  return doc;
}

function findById(node, id) {
  if (node.nodeType !== ELEMENT) return null;
  if (node.getAttribute('id') === id) return node;
  for (const child of node.childNodes) {
    const found = findById(child, id);
    if (found) return found;
  }
  return null;
}

export function el(doc, nodeName, attrs = {}, children = []) {
  const node = doc.createElement(nodeName, attrs);
  children.forEach((child) => node.appendChild(typeof child === 'string' ? doc.createText(child) : child));
  return node;
}

export function svgEl(doc, nodeName, attrs = {}, children = []) {
  const node = doc.createElement(nodeName, {}, SVG_NS);
  Object.entries(attrs).forEach(([name, value]) => node.setAttributeNS(name.startsWith('xlink:') ? XLINK_NS : null, name, value));
  children.forEach((child) => node.appendChild(typeof child === 'string' ? doc.createText(child) : child));
  return node;
}
