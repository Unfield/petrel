/// <reference no-default-lib="true"/>
/// <reference lib="esnext" />
/// <reference lib="webworker" />

// Petrel's service worker shows notifications of new mail, which the
// server sends with Web Push, and opens the message when one is tapped.
// It caches nothing: Petrel needs the server for mail anyway.

const sw = self as unknown as ServiceWorkerGlobalScope;

type Message = { title: string; body?: string; url?: string; tag?: string };

sw.addEventListener('install', () => sw.skipWaiting());
sw.addEventListener('activate', (event) => event.waitUntil(sw.clients.claim()));

sw.addEventListener('push', (event) => {
	let msg: Message = { title: 'Petrel' };
	try {
		msg = { ...msg, ...(event.data?.json() as Message) };
	} catch {
		// Not ours, or empty: a plain notice still beats none.
	}
	event.waitUntil(
		sw.registration.showNotification(msg.title, {
			body: msg.body,
			tag: msg.tag,
			icon: '/icons/icon-192.png',
			badge: '/icons/icon-192.png',
			data: { url: msg.url ?? '/mail' }
		})
	);
});

sw.addEventListener('notificationclick', (event) => {
	event.notification.close();
	const path = (event.notification.data?.url as string) || '/mail';
	const url = new URL(path, sw.location.origin);
	if (url.origin !== sw.location.origin) return;
	event.waitUntil(
		(async () => {
			const open = await sw.clients.matchAll({ type: 'window', includeUncontrolled: true });
			// An open Petrel goes to the message, so the app keeps its state.
			const tab = open.find((c) => new URL(c.url).pathname.startsWith('/mail')) ?? open[0];
			if (tab) {
				await tab.focus();
				tab.postMessage({ type: 'petrel:open', url: url.pathname + url.search });
				return;
			}
			await sw.clients.openWindow(url.href);
		})()
	);
});

// Push services renew subscriptions now and then: tell the server.
sw.addEventListener('pushsubscriptionchange', (event) => {
	const e = event as Event & { oldSubscription?: PushSubscription; newSubscription?: PushSubscription };
	event.waitUntil(
		(async () => {
			const sub = e.newSubscription ?? (await sw.registration.pushManager.getSubscription());
			if (e.oldSubscription)
				await fetch('/api/push/unsubscribe', {
					method: 'POST',
					headers: { 'content-type': 'application/json' },
					body: JSON.stringify({ endpoint: e.oldSubscription.endpoint })
				}).catch(() => {});
			if (sub)
				await fetch('/api/push/subscribe', {
					method: 'POST',
					headers: { 'content-type': 'application/json' },
					body: JSON.stringify(sub.toJSON())
				}).catch(() => {});
		})()
	);
});
