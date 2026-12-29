// Mail quoted in an answer goes into the page itself, where its pictures
// would load at once and tell the sender it was opened. Until the reader has
// allowed them they are held: their address waits in a data attribute, and
// goes back before the message is saved or sent.

const REMOTE = /^\s*(?:https?:)?[\\/]{2}/i;
const LOADS = /url\(|image-set\(|src\(/i;
const HELD = ['src', 'background', 'style'];
const BLANK = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7';

// A parsed document loads nothing, unlike elements made in the page.
const inert = (html: string) => new DOMParser().parseFromString(`<body>${html}`, 'text/html').body;

/** This HTML with what it would load from elsewhere held back. The user's
 * own pictures, those in `mine` (their signatures), stay. */
export function hold(html: string, mine = ''): string {
	if (!/(?:https?:|[\\/]{2}|\\)/i.test(html)) return html;
	const own = new Set([...inert(mine).querySelectorAll('img')].map((x) => x.getAttribute('src')));
	const body = inert(html);
	let n = 0;
	for (const el of body.querySelectorAll<HTMLElement>('[src], [background], [style]')) {
		for (const name of ['src', 'background']) {
			const url = el.getAttribute(name);
			if (!url || !REMOTE.test(url) || url.startsWith(location.origin + '/') || own.has(url)) continue;
			el.setAttribute('data-held-' + name, url);
			if (name === 'src') el.setAttribute('src', BLANK);
			else el.removeAttribute(name);
			n++;
		}
		const css = el.getAttribute('style');
		const bad = css ? [...el.style].filter((p) => LOADS.test(el.style.getPropertyValue(p)) && !/^url\("?data:[^)]*\)$/i.test(el.style.getPropertyValue(p))) : [];
		if (!bad.length) continue;
		el.setAttribute('data-held-style', css!);
		for (const p of bad) el.style.removeProperty(p);
		n++;
	}
	return n ? body.innerHTML : html;
}

function put(el: Element) {
	for (const name of HELD) {
		const v = el.getAttribute('data-held-' + name);
		if (v === null) continue;
		el.setAttribute(name, v);
		el.removeAttribute('data-held-' + name);
	}
}

const ANY = HELD.map((n) => `[data-held-${n}]`).join();

/** The HTML as it came, to save or send. */
export function release(html: string): string {
	if (!html.includes('data-held-')) return html;
	const body = inert(html);
	body.querySelectorAll(ANY).forEach(put);
	return body.innerHTML;
}

/** Loads what is held in the page. */
export const showHeld = (box: Element) => box.querySelectorAll(ANY).forEach(put);

export const countHeld = (box: Element) => box.querySelectorAll(ANY).length;

/** Someone's mail without its class names and ids, which would take on the
 * looks of the page it's quoted in. */
export function unnamed(html: string): string {
	if (!/\s(?:class|id)=/i.test(html)) return html;
	const body = inert(html);
	for (const el of body.querySelectorAll('[class], [id]')) (el.removeAttribute('class'), el.removeAttribute('id'));
	return body.innerHTML;
}
