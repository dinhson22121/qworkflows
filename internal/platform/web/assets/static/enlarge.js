(function (root) {
  const BODY_SELECTOR = '.ws-main';
  const PAGE_SELECTOR = '.ws-page';
  const NAV_SELECTOR = '.qw-side';
  const BUTTON_SELECTOR = '[data-enlarge]';
  const CARD_SELECTOR = '[data-enlarge-card]';
  const OVERLAY_SELECTOR = '#ws-filter-menu:not([hidden]), dialog[open], [aria-modal="true"]';
  const TOP_BAR_SHARE = 0.9;

  function buttonOf(ctx, name) {
    return ctx.body.querySelector(`[data-enlarge-card="${name}"] ${BUTTON_SELECTOR}`);
  }

  function place(ctx) {
    const rect = ctx.win.document.querySelector(NAV_SELECTOR)?.getBoundingClientRect();
    const isTopBar = Boolean(rect) && rect.width >= ctx.win.innerWidth * TOP_BAR_SHARE;
    const top = isTopBar ? Math.max(0, rect.bottom) : 0;
    const left = isTopBar || !rect ? 0 : rect.right;
    ctx.body.style.setProperty('--ws-enlarge-top', `${top}px`);
    ctx.body.style.setProperty('--ws-enlarge-left', `${left}px`);
  }

  function scrolledParts(card) {
    return [card, ...card.querySelectorAll('*')]
      .filter((node) => node.scrollTop || node.scrollLeft)
      .map((node) => ({ node, top: node.scrollTop, left: node.scrollLeft }));
  }

  function restore(ctx) {
    const { current } = ctx;
    if (!current) return;
    ctx.current = null;
    delete ctx.body.dataset.enlarged;
    const button = buttonOf(ctx, current.name);
    button.setAttribute('aria-pressed', 'false');
    current.scrolls.forEach(({ node, top, left }) => Object.assign(node, { scrollTop: top, scrollLeft: left }));
    ctx.win.scrollTo(current.pageX, current.pageY);
    button.focus({ preventScroll: true });
  }

  function enlarge(ctx, button) {
    const card = button.closest(CARD_SELECTOR);
    const name = card.dataset.enlargeCard;
    place(ctx);
    ctx.current = { name, card, scrolls: scrolledParts(card), pageX: ctx.win.scrollX, pageY: ctx.win.scrollY };
    ctx.body.dataset.enlarged = name;
    button.setAttribute('aria-pressed', 'true');
    button.focus({ preventScroll: true });
  }

  function toggle(ctx, button) {
    const wasEnlarged = ctx.current?.name === button.closest(CARD_SELECTOR).dataset.enlargeCard;
    restore(ctx);
    if (!wasEnlarged) enlarge(ctx, button);
  }

  function onKey(ctx, event) {
    if (!ctx.current) return;
    if ((event.ctrlKey || event.metaKey) && event.key?.toLowerCase() === 'k') {
      restore(ctx);
      return;
    }
    if (event.key !== 'Escape' || event.defaultPrevented || event.isComposing) return;
    if (ctx.win.document.querySelector(OVERLAY_SELECTOR)) return;
    event.preventDefault();
    restore(ctx);
  }

  function holdFocus(ctx, target) {
    if (!ctx.current || ctx.current.card.contains(target) || !target.closest?.(PAGE_SELECTOR)) return;
    buttonOf(ctx, ctx.current.name).focus({ preventScroll: true });
  }

  function bind(win) {
    const doc = win.document;
    const body = doc.querySelector(BODY_SELECTOR);
    if (!body) return null;
    const ctx = { win, body, current: null };
    doc.addEventListener('click', (event) => {
      const button = event.target.closest?.(BUTTON_SELECTOR);
      if (button) toggle(ctx, button);
    });
    doc.addEventListener('keydown', (event) => onKey(ctx, event));
    doc.addEventListener('focusin', (event) => holdFocus(ctx, event.target));
    const follow = () => {
      if (ctx.current) place(ctx);
    };
    win.addEventListener('resize', follow);
    win.addEventListener('scroll', follow, { passive: true });
    return ctx;
  }

  const api = { bind };
  root.QWEnlarge = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bind(root);
  }
})(globalThis);
