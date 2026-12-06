// Apply a saved preference before painting; system colors remain the default.
    try {
      const theme = localStorage.getItem("dex-report-theme") || localStorage.getItem("dex-testreport-theme");
      if (theme === "light" || theme === "dark") document.documentElement.dataset.theme = theme;
    } catch (_) { /* Local file storage may be unavailable. */ }
document.addEventListener("DOMContentLoaded", () => {
      const themeButton = document.getElementById("theme-toggle");
      const systemTheme = window.matchMedia("(prefers-color-scheme: dark)");
      const currentTheme = () => document.documentElement.dataset.theme
        || (systemTheme.matches ? "dark" : "light");
      const updateThemeButton = () => {
        const dark = currentTheme() === "dark";
        const label = dark ? "Ativar tema claro" : "Ativar tema escuro";
        themeButton.classList.toggle("is-dark", dark);
        themeButton.setAttribute("aria-label", label);
        themeButton.title = label;
      };
      themeButton.addEventListener("click", () => {
        const theme = currentTheme() === "dark" ? "light" : "dark";
        document.documentElement.dataset.theme = theme;
        try { localStorage.setItem("dex-report-theme", theme); } catch (_) {}
        updateThemeButton();
      });
      if (systemTheme.addEventListener) {
        systemTheme.addEventListener("change", updateThemeButton);
      } else if (systemTheme.addListener) {
        systemTheme.addListener(updateThemeButton);
      }
      updateThemeButton();
});
