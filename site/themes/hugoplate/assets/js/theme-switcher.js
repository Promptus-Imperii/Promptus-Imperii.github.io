// Applies the dark or light theme. data-default on the script tag is site.Params.theme_default.
(function () {
  "use strict";
  const theme = document.currentScript.dataset.default;
  let darkMode = theme === "dark";
  if (theme === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches) {
    darkMode = true;
  }
  if (localStorage.getItem("theme") === "dark") darkMode = true;
  else if (localStorage.getItem("theme") === "light") darkMode = false;
  document.documentElement.classList.toggle("dark", darkMode);

  // Show the theme switcher once the theme is applied.
  document.addEventListener("DOMContentLoaded", () => {
    document.querySelectorAll("[data-theme-switcher]").forEach((ts) => {
      ts.checked = darkMode;
      ts.addEventListener("click", () => {
        document.documentElement.classList.toggle("dark");
        localStorage.setItem(
          "theme",
          document.documentElement.classList.contains("dark") ? "dark" : "light",
        );
      });
    });
    document.querySelector(".theme-switcher")?.classList.remove("hidden");
  });
})();
