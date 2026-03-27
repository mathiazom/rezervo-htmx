const CACHE = 'rezervo-v1';
const SHELL = ['/static/manifest.json', '/static/icons/icon.svg'];

self.addEventListener('install', (e) => {
    e.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)));
    self.skipWaiting();
});

self.addEventListener('activate', (e) => {
    e.waitUntil(
        caches.keys().then((keys) =>
            Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k)))
        )
    );
    self.clients.claim();
});

self.addEventListener('fetch', (e) => {
    const url = new URL(e.request.url);

    // Cache-first for shell assets
    if (SHELL.includes(url.pathname)) {
        e.respondWith(caches.match(e.request).then((r) => r || fetch(e.request)));
        return;
    }

    // Network-first for navigation (never serve stale booking data)
    if (e.request.mode === 'navigate') {
        e.respondWith(
            fetch(e.request).catch(
                () =>
                    new Response(
                        `<!DOCTYPE html><html lang="no"><head>
<meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Ingen tilkobling</title>
<style>*{box-sizing:border-box}body{font-family:system-ui,sans-serif;background:#030712;color:#f9fafb;display:flex;align-items:center;justify-content:center;min-height:100dvh;margin:0;padding:1rem}
.c{text-align:center}.t{font-size:1.25rem;font-weight:700;margin-bottom:.5rem}.s{color:#6b7280;font-size:.9rem}</style>
</head><body><div class="c"><div style="font-size:3rem;margin-bottom:1rem">📡</div>
<div class="t">Ingen tilkobling</div><div class="s">Sjekk internettforbindelsen og prøv igjen</div></div></body></html>`,
                        { headers: { 'Content-Type': 'text/html; charset=utf-8' } }
                    )
            )
        );
        return;
    }

    // Default: network only
    e.respondWith(fetch(e.request));
});
