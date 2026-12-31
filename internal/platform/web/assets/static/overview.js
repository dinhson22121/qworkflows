(function (root) {
  function createOverviewController() {
    function start() {}
    return { start };
  }

  const api = { createOverviewController };
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    createOverviewController().start();
  }
})(globalThis);
