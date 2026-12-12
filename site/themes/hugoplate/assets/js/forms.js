// Shows the "Er is iets fout gegaan" message (#failed) on the signup and contact pages when a
// request fails without an answer from our backend: no connection, a timeout, or a page from the
// proxy in front of it. The backend's own answers arrive as an <hx-partial> and show their own
// message instead. See https://htmx.org/essays/hypermedia-friendly-scripting/
(function () {
  "use strict";
  const showFailed = (show) => {
    const failed = document.getElementById("failed");
    if (failed) failed.hidden = !show;
  };
  // A captcha solution works only once. When it may have been used, the widget still says it is
  // verified, so reset it: the next try then gets a new solution instead of a captcha error.
  // The backend claims a solution only for a valid request and gives it back when the signup
  // fails afterwards, so its other errors (invalid fields, 429, 500) keep the solution usable.
  const resetCaptcha = () => {
    document.querySelectorAll("altcha-widget").forEach((widget) => widget.reset?.());
  };

  document.addEventListener("htmx:before:request", () => {
    showFailed(false);
    // Otherwise errors from an earlier try stay next to a new #failed message.
    document.getElementById("errors")?.replaceChildren();
  });
  document.addEventListener("htmx:error", () => {
    showFailed(true);
    resetCaptcha();
  });
  document.addEventListener("htmx:before:swap", (event) => {
    const { ctx, tasks } = event.detail;
    const hasPartial = tasks.some((task) => task.type === "partial");
    // Our backend answers 200 only with a partial, so a 200 without one came from somewhere else.
    if (ctx.response.status >= 400 || !hasPartial) showFailed(!hasPartial);
    if (!hasPartial || ctx.response.headers.get("Captcha-Invalid")) resetCaptcha();
  });
  // Back after a successful signup shows the page from the back/forward cache, with a used captcha.
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) resetCaptcha();
  });
})();
