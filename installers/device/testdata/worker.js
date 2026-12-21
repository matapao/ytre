// The runtime check's worker (runtime_test.go), served only at the name its digest makes: it answers /answer itself,
// with that name.
"use strict";
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));
self.addEventListener("fetch", (e) => {
  if (new URL(e.request.url).pathname === "/answer") e.respondWith(new Response("worker " + self.location.pathname));
});
