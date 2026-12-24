// Web Push on this device: notifications of new mail while Petrel is
// closed. The server watches the mail; the service worker shows them.

export type PushState =
	| 'on' // this device gets notifications
	| 'off'
	| 'install' // iOS: only an app on the home screen can get them
	| 'unsupported' // no service worker or Web Push, such as in development
	| 'blocked'; // the user said no to notifications for this site

const ios = () => /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
const standalone = () => matchMedia('(display-mode: standalone)').matches || (navigator as Navigator & { standalone?: boolean }).standalone === true;

async function registration(): Promise<ServiceWorkerRegistration | undefined> {
	if (!('serviceWorker' in navigator)) return undefined;
	// Tern registers the worker in production; it may not be ready yet.
	return (await navigator.serviceWorker.getRegistration()) ?? undefined;
}

export async function pushState(): Promise<PushState> {
	if (typeof window === 'undefined') return 'unsupported';
	const supported = 'PushManager' in window && 'Notification' in window;
	if (!supported) return ios() && !standalone() ? 'install' : 'unsupported';
	const reg = await registration();
	if (!reg) return 'unsupported';
	if (Notification.permission === 'denied') return 'blocked';
	const sub = await reg.pushManager.getSubscription();
	return sub && Notification.permission === 'granted' ? 'on' : 'off';
}

function key(b64: string): Uint8Array<ArrayBuffer> {
	const s = atob(b64.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - (b64.length % 4)) % 4));
	const out = new Uint8Array(new ArrayBuffer(s.length));
	for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i);
	return out;
}

async function send(path: string, body: unknown) {
	const res = await fetch(path, { method: 'POST', headers: { accept: 'application/json', 'content-type': 'application/json' }, body: JSON.stringify(body) });
	if (!res.ok) {
		let msg = res.statusText;
		try {
			const b = await res.json();
			msg = b.message || b.error || msg;
		} catch {
			/* not JSON */
		}
		throw new Error(msg);
	}
}

/** Asks for permission, subscribes this device and tells the server. */
export async function enablePush(): Promise<PushState> {
	const reg = await registration();
	if (!reg) return pushState();
	if ((await Notification.requestPermission()) !== 'granted') return pushState();
	const res = await fetch('/api/push/key', { headers: { accept: 'application/json' } });
	if (!res.ok) throw new Error(res.statusText);
	const { key: vapid } = (await res.json()) as { key: string };
	let sub = await reg.pushManager.getSubscription();
	// A subscription made with another server key can't be used: renew it.
	const old = sub?.options.applicationServerKey;
	if (sub && old && btoa(String.fromCharCode(...new Uint8Array(old))) !== btoa(String.fromCharCode(...key(vapid)))) {
		await sub.unsubscribe();
		sub = null;
	}
	sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key(vapid) });
	await send('/api/push/subscribe', sub.toJSON());
	return 'on';
}

/** Stops notifications on this device. */
export async function disablePush(): Promise<PushState> {
	const reg = await registration();
	const sub = await reg?.pushManager.getSubscription();
	if (sub) {
		await send('/api/push/unsubscribe', { endpoint: sub.endpoint }).catch(() => {});
		await sub.unsubscribe();
	}
	return pushState();
}

const leaving = new WeakSet<HTMLFormElement>();

/** For sign-out forms: this device stops getting notifications of the
 * account's mail first, while the session still lets it tell the server. */
export async function signOutDevice(e: SubmitEvent) {
	const form = e.currentTarget as HTMLFormElement;
	if (leaving.has(form)) return;
	e.preventDefault();
	leaving.add(form);
	await Promise.race([disablePush().catch(() => {}), new Promise((r) => setTimeout(r, 3000))]);
	form.submit();
}

/** Signs out from a menu item: this device stops getting pushes first (at
 * most three seconds), then the session ends, as the sign-out form does. */
export async function signOut() {
	await Promise.race([disablePush().catch(() => {}), new Promise((r) => setTimeout(r, 3000))]);
	const form = document.createElement('form');
	form.method = 'POST';
	form.action = '/logout';
	form.hidden = true;
	document.body.append(form);
	form.submit();
}
