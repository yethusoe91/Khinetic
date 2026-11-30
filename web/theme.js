(() => {
  const root = document.documentElement;
  const dark = matchMedia("(prefers-color-scheme: dark)");
  const themes = ["rose", "dusk", "sage", "mist"];
  const apply = () => {
    let theme = "rose", mode = "system";
    try {
      theme = localStorage.getItem("theme") || theme;
      mode = localStorage.getItem("mode") || mode;
    } catch {}
    if (!themes.includes(theme)) theme = "rose";
    if (!["system", "light", "dark"].includes(mode)) mode = "system";
    root.dataset.theme = theme;
    root.dataset.mode = mode;
    root.dataset.scheme = mode === "system" ? (dark.matches ? "dark" : "light") : mode;
  };
  apply();
  dark.addEventListener("change", apply);
  window.applyTheme = apply;
})();
