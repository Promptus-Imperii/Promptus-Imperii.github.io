// Replaces the pwa module's service worker, which the site no longer registers (it loaded Workbox
// from a CDN that the Content-Security-Policy blocks). Browsers that still have the old one check
// this file on a later visit, install it, and it unregisters itself.
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", () => self.registration.unregister());
