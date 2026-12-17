// Service worker: shows a friendly page when the server cannot be reached.
// Everything else always comes from the network, so notes are never stale.

const VERSION = "dev"; // replaced by the server with the asset version
const CACHE = "notities-" + VERSION;
const OFFLINE_PAGE = "/static/offline.html";
const OFFLINE_FILES = [OFFLINE_PAGE, "/static/css/app.css", "/static/fonts/instrument-sans.woff2",
  "/static/fonts/source-serif-4.woff2", "/static/icons/icon-192.png"];

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(CACHE).then((cache) => cache.addAll(OFFLINE_FILES)));
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(removeOldCaches().then(() => self.clients.claim()));
});

self.addEventListener("fetch", (event) => {
  if (event.request.mode === "navigate") {
    event.respondWith(fetch(event.request).catch(() => caches.match(OFFLINE_PAGE)));
    return;
  }
  const path = new URL(event.request.url).pathname;
  if (OFFLINE_FILES.includes(path)) {
    event.respondWith(fetch(event.request).catch(() => caches.match(path)));
  }
});

async function removeOldCaches() {
  const names = await caches.keys();
  const old = names.filter((name) => name.startsWith("notities-") && name !== CACHE);
  await Promise.all(old.map((name) => caches.delete(name)));
}
