(() => {
  const root = document.documentElement;
  const dark = matchMedia("(prefers-color-scheme: dark)");
  const themes = ["rose", "dusk", "sage", "mist", "calm"];
  const apply = () => {
    let theme = "calm", mode = "dark";
    try {
      theme = localStorage.getItem("theme") || theme;
      mode = localStorage.getItem("mode") || mode;
    } catch {}
    if (!themes.includes(theme)) theme = "calm";
    if (!["system", "light", "dark"].includes(mode)) mode = "dark";
    root.dataset.theme = theme;
    root.dataset.mode = mode;
    root.dataset.scheme = mode === "system" ? (dark.matches ? "dark" : "light") : mode;
    let texture = "on";
    try { texture = localStorage.getItem("texture") === "off" ? "off" : "on"; } catch {}
    root.dataset.texture = texture;
  };
  apply();
  if (new Date().getMonth() === 11) root.dataset.season = "xmas";
  dark.addEventListener("change", apply);
  window.applyTheme = apply;
})();
