// Retire the React root-scope worker without touching other apps' caches.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', event => {
  event.waitUntil((async () => {
    for (const name of await caches.keys()) {
      if (name.startsWith('financial-steward-static-')) await caches.delete(name);
    }
    await self.clients.claim();
    await self.registration.unregister();
  })());
});
