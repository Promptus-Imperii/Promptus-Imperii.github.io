// main script
(function () {
  "use strict";

  // Lazy stylesheets, see partials/essentials/style.html.
  document.querySelectorAll("link[data-lazy-style]").forEach((link) => {
    link.media = "all";
  });
})();
