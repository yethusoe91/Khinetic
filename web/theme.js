(() => {
  const root = document.documentElement;
  const dark = matchMedia("(prefers-color-scheme: dark)");
  const themes = ["rose", "dusk", "sage", "mist", "calm"];
  const fonts = ["theme", "rounded", "inter", "system", "serif", "mono"];
  const sizes = [0.9, 1, 1.1, 1.2, 1.35];
  const apply = () => {
    let theme = "sage", mode = "dark";
    try {
      theme = localStorage.getItem("theme") || theme;
      mode = localStorage.getItem("mode") || mode;
    } catch {}
    if (!themes.includes(theme)) theme = "sage";
    if (!["system", "light", "dark"].includes(mode)) mode = "dark";
    root.dataset.theme = theme;
    root.dataset.mode = mode;
    root.dataset.scheme = mode === "system" ? (dark.matches ? "dark" : "light") : mode;
    let texture = "on";
    try { texture = localStorage.getItem("texture") === "off" ? "off" : "on"; } catch {}
    root.dataset.texture = texture;
    let font = "theme", size = 1;
    try {
      font = localStorage.getItem("font") || font;
      size = Number(localStorage.getItem("textSize")) || size;
    } catch {}
    if (!fonts.includes(font)) font = "theme";
    if (!sizes.includes(size)) size = 1;
    root.dataset.font = font;
    root.dataset.textSize = String(size);
    if (root.classList.contains("native-mac")) {
      const zoom = window.__TAURI_INTERNALS__?.invoke("set_zoom", { scale: size });
      (zoom || Promise.reject()).then(() => { root.dataset.zoom = "on"; }, () => {
        root.dataset.zoom = "off";
        window.dispatchEvent(new Event("zoom-off"));
      });
    }
  };
  apply();
  if (new Date().getMonth() === 11) root.dataset.season = "xmas";
  dark.addEventListener("change", apply);
  window.applyTheme = apply;
})();
