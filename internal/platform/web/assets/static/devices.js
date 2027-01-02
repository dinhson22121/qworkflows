(function (root) {
  const COPY = '[data-copy]';
  const CONFIRM = 'form[data-confirm]';

  function createDevicesController(env) {
    const doc = env.document;

    function copyText(button) {
      const source = doc.getElementById(button.dataset.copy);
      if (!source || !env.navigator?.clipboard) return Promise.resolve(false);
      return env.navigator.clipboard.writeText(source.textContent).then(
        () => {
          button.textContent = button.dataset.copied || button.textContent;
          return true;
        },
        () => false,
      );
    }

    function onClick(event) {
      const button = event.target.closest?.(COPY);
      if (!button) return;
      event.preventDefault();
      copyText(button);
    }

    function onSubmit(event) {
      const form = event.target.closest?.(CONFIRM);
      if (!form) return;
      if (!env.confirm(form.dataset.confirm)) event.preventDefault();
    }

    function start() {
      doc.addEventListener('click', onClick);
      doc.addEventListener('submit', onSubmit);
    }

    return { start, copyText, onClick, onSubmit };
  }

  const api = { createDevicesController };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  root.QWDevices = api;
  if (typeof document !== 'undefined' && root.document) {
    createDevicesController({
      document: root.document,
      navigator: root.navigator,
      confirm: (message) => root.confirm(message),
    }).start();
  }
})(typeof window !== 'undefined' ? window : globalThis);
