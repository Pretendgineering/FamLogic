// Shows an alert when FamLogic is closed. The server sends only what the person's preview level allows: the group,
// and for some levels the kind of alert, never what a record says. Nothing here contacts any other service.
const WORDS = {
  sos: 'Someone you watch over needs help.',
  safety: 'A safety alert needs you.',
  chat: 'You have a new message.',
  calendar: 'Something changed on the calendar.',
  tasks: 'Something changed in your tasks.',
  chores: 'Something changed in chores.',
  routines: 'Something changed in routines.',
  meals: 'Something changed in meals.',
  maintenance: 'Something is due in maintenance.',
  health: 'A reminder is waiting for you.',
};

function wordsFor(payload) {
  const category = payload && payload.category;
  const sos = category === 'sos';
  return {
    title: sos ? 'SOS' : 'FamLogic',
    body: (category && WORDS[category]) || 'You have a new alert.',
    // One notification per kind of thing in a group, so a second message replaces the first.
    tag: [payload && payload.group, category || 'alert', category === 'chat' ? payload && payload.ref : ''].join(':'),
    sos,
  };
}

self.addEventListener('push', (event) => {
  let payload = {};
  try {
    payload = event.data ? event.data.json() : {};
  } catch (e) {
    payload = {};
  }
  const w = wordsFor(payload);
  event.waitUntil(
    self.registration.showNotification(w.title, {
      body: w.body,
      tag: w.tag,
      icon: '/icon-192.png',
      badge: '/favicon-32.png',
      requireInteraction: w.sos,
      renotify: true,
      data: { group: payload.group || '', category: payload.category || '' },
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((all) => {
      for (const c of all) {
        if ('focus' in c) return c.focus();
      }
      return self.clients.openWindow ? self.clients.openWindow('/') : undefined;
    }),
  );
});

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));
