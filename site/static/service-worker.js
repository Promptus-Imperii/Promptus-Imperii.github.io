// Replaces the pwa module's service worker (see layouts/partials/pwa.html). Browsers that still
// have the old one check this file on a later visit, install it, and it unregisters itself.
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", () => self.registration.unregister());
