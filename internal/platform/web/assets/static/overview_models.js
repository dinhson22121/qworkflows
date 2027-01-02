(() => {
  const BAR_CAP_PX = 24;
  const BAR_SHARE = 0.6;

  const fitBars = (doc) => {
    for (const chart of doc.querySelectorAll(".ov4-mstack")) {
      const slotPx = chart.clientWidth / Number(chart.dataset.columns);
      chart.style.setProperty("--ov4-bar", `${Math.min(BAR_CAP_PX, slotPx * BAR_SHARE)}px`);
    }
  };

  if (typeof module !== "undefined" && module.exports) {
    module.exports = { fitBars };
  } else if (typeof document !== "undefined") {
    window.addEventListener("resize", () => fitBars(document));
    new MutationObserver(() => fitBars(document)).observe(document.body, { childList: true, subtree: true });
    fitBars(document);
  }
})();
