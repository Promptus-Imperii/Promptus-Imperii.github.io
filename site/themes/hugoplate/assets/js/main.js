// main script
(function () {
  "use strict";

  // Lazy stylesheets, see partials/essentials/style.html.
  document.querySelectorAll("link[data-lazy-style]").forEach((link) => {
    link.media = "all";
  });

  // Language switcher, see partials/components/language-switcher.html. The CSP blocks inline
  // handlers, so it can't use onchange.
  document.querySelectorAll("select[data-language-switcher]").forEach((select) => {
    select.addEventListener("change", () => {
      location.href = select.value;
    });
  });

  // Dropdown Menu Toggler For Mobile
  // ----------------------------------------
  const dropdownMenuToggler = document.querySelectorAll(
    ".nav-dropdown > .nav-link",
  );

  dropdownMenuToggler.forEach((toggler) => {
    toggler?.addEventListener("click", (e) => {
      e.target.closest(".nav-item").classList.toggle("active");
    });
  });
})();
