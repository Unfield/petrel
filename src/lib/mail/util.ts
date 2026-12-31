import { i18n, t } from '@ternkit/tern';
import type { Holiday } from './holidays';
import { region } from './region.svelte';
import type { Address, Attachment, Identity, Mailbox, Prefs } from './types';

/** The first day of a week, 0 Sunday to 6 Saturday, as the settings say;
 * else Monday, as in most of the world, or Sunday, as in the US. */
export const weekStartsOn = (lang: string): number => region.weekStart ?? (lang === 'en' && !/GB|IE|AU|NZ/.test(typeof navigator === 'undefined' ? '' : navigator.language) ? 0 : 1);

/** A local day as the calendar writes it: 2026-12-28. */
export const ymd = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

/** The language to write dates and times in, with the clock of the settings. */
export const locale = () => (i18n.locale === 'de' ? 'de-DE' : 'en-US') + (region.clock ? `-u-hc-${region.clock === '24' ? 'h23' : 'h12'}` : '');

/** How a whole hour is written: "9 AM" and "09 Uhr", but never "09" alone. */
export const wholeHour = (): Intl.DateTimeFormatOptions => (region.clock === '24' && i18n.locale !== 'de' ? { hour: '2-digit', minute: '2-digit' } : { hour: 'numeric' });

const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString();

/** A date for the list: the time today, "Yesterday", the weekday, or the date. */
export function fmtShort(iso: string): string {
	const d = new Date(iso);
	const now = new Date();
	const L = locale();
	if (sameDay(d, now)) return d.toLocaleTimeString(L, { hour: 'numeric', minute: '2-digit' });
	const y = new Date(now);
	y.setDate(now.getDate() - 1);
	if (sameDay(d, y)) {
		const s = new Intl.RelativeTimeFormat(L, { numeric: 'auto' }).format(-1, 'day');
		return s.charAt(0).toUpperCase() + s.slice(1);
	}
	if (+now - +d < 6 * 864e5) return d.toLocaleDateString(L, { weekday: 'short' });
	if (d.getFullYear() === now.getFullYear()) return d.toLocaleDateString(L, { month: 'short', day: 'numeric' });
	return d.toLocaleDateString(L, { year: 'numeric', month: 'short', day: 'numeric' });
}

/** The heading a date falls under in the list, as in Outlook: today,
 * yesterday, this week, last week, then its month. */
export function dateGroup(iso: string, now = new Date()): string {
	const d = new Date(iso);
	const day = (back: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - back);
	if (d >= day(0)) return t('m.g.today');
	if (d >= day(1)) return t('m.g.yesterday');
	const began = (now.getDay() - weekStartsOn(i18n.locale) + 7) % 7;
	if (d >= day(began)) return t('m.g.week');
	if (d >= day(began + 7)) return t('m.g.lastWeek');
	const s = d.toLocaleDateString(locale(), d.getFullYear() === now.getFullYear() ? { month: 'long' } : { month: 'long', year: 'numeric' });
	return s.charAt(0).toUpperCase() + s.slice(1);
}

/** A date for the reading pane, with how long ago when it's recent. */
export function fmtLong(iso: string): string {
	const rel = fmtAgo(iso);
	return rel ? `${fmtDay(iso)} (${rel})` : fmtDay(iso);
}

/** Its day and time, with the year unless it's this one. */
export function fmtDay(iso: string): string {
	const d = new Date(iso);
	return d.toLocaleString(locale(), { ...(d.getFullYear() !== new Date().getFullYear() ? { year: 'numeric' } : {}), weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
}

/** How long ago it was, within a week. */
export function fmtAgo(iso: string): string {
	const diff = (Date.now() - +new Date(iso)) / 60000;
	const rtf = new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' });
	let rel = '';
	if (diff < 60) rel = rtf.format(-Math.max(1, Math.round(diff)), 'minute');
	else if (diff < 1440) rel = rtf.format(-Math.round(diff / 60), 'hour');
	else if (diff < 10080) rel = rtf.format(-Math.round(diff / 1440), 'day');
	return rel;
}

export function fmtSize(n: number): string {
	const f = new Intl.NumberFormat(locale(), { maximumFractionDigits: 1 });
	if (n < 1024) return `${n} B`;
	if (n < 1024 * 1024) return `${f.format(n / 1024)} KB`;
	if (n < 1024 ** 3) return `${f.format(n / 1024 / 1024)} MB`;
	return `${f.format(n / 1024 ** 3)} GB`;
}

export function hue(s: string): number {
	let h = 0;
	for (const c of s) h = (h * 31 + c.charCodeAt(0)) % 360;
	return h;
}

export function initials(name: string): string {
	const words = name.split(/[\s.@_-]+/).filter((w) => /\p{L}/u.test(w[0] ?? ''));
	return (
		words
			.map((w) => w[0])
			.slice(0, 2)
			.join('')
			.toUpperCase() || '?'
	);
}

/** What a file's badge says: its ending, or nothing without one. */
export const fileExt = (name: string): string => (/\.([a-z0-9]{1,6})$/i.exec(name)?.[1] ?? '').toUpperCase().slice(0, 4);

export const display = (a: Address | undefined): string => (a ? a.name || a.email.split('@')[0] : '');
export const first = (a: Address | undefined): string => display(a).split(' ')[0];

/** Accent text color: dark on light accents, white on dark ones. */
export function accentFg(hex: string): string {
	const n = parseInt(hex.slice(1), 16);
	const lum = (0.2126 * ((n >> 16) & 255) + 0.7152 * ((n >> 8) & 255) + 0.0722 * (n & 255)) / 255;
	return lum > 0.62 ? '#111418' : '#ffffff';
}

/** The accent under white text: darker where white couldn't be read on it. */
export function accentFill(hex: string): string {
	if (accentFg(hex) !== '#ffffff') return hex;
	const n = parseInt(hex.slice(1), 16);
	let rgb = [(n >> 16) & 255, (n >> 8) & 255, n & 255];
	const lin = (v: number) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4);
	const contrast = () => 1.05 / (0.2126 * lin(rgb[0]) + 0.7152 * lin(rgb[1]) + 0.0722 * lin(rgb[2]) + 0.05);
	while (contrast() < 4.55) rgb = rgb.map((v) => Math.floor(v * 0.98));
	return '#' + rgb.map((v) => v.toString(16).padStart(2, '0')).join('');
}

/** The fonts to write in, as every mail program has them. */
export const FONTS = { sans: 'Arial, Helvetica, sans-serif', serif: "Georgia, 'Times New Roman', serif", mono: "'Courier New', Courier, monospace" } as const;
export const WRITE_SIZES = { small: 13, large: 18 } as const;
/** How much larger messages are shown than they are. */
export const READ_SIZES = { small: 0.9, large: 1.2, huge: 1.45 } as const;

/** The style messages are written in, as CSS; empty for the reader's own. */
export function writeStyle(p: Pick<Prefs, 'writeFont' | 'writeSize'>): string {
	return [p.writeFont && FONTS[p.writeFont] && `font-family:${FONTS[p.writeFont]}`, p.writeSize && WRITE_SIZES[p.writeSize] && `font-size:${WRITE_SIZES[p.writeSize]}px`].filter(Boolean).join(';');
}

/** A message in that style: what was written, not its signature or the
 * message it quotes. */
export function dressed(html: string, css: string): string {
	if (!css) return html;
	const body = new DOMParser().parseFromString(html, 'text/html').body;
	let box: HTMLElement | null = null;
	for (const n of [...body.childNodes]) {
		if (n instanceof Element && (n.matches('blockquote, [data-signature]') || n.querySelector('[data-signature]'))) {
			box = null;
			continue;
		}
		if (!box) {
			box = body.ownerDocument.createElement('div');
			box.setAttribute('style', css);
			n.before(box);
		}
		box.append(n);
	}
	return body.innerHTML;
}

export const isMac = () => typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

export function quoteHeader(date: string, name: string) {
	return t('m.onWrote', { date: new Date(date).toLocaleString(locale(), { dateStyle: 'medium', timeStyle: 'short' }), name });
}

export const escapeHTML = (s: string) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);

/** What a message from this identity ends with: replies and forwards can have
 * a signature of their own, or none. */
export function signatureOf(id: Identity | undefined, answer: boolean): string {
	if (!id || (answer && id.replyUse === 'none')) return '';
	return answer && id.replyUse === 'own' ? (id.replySignature ?? '') : id.signature;
}

/** A signature in a message being written, marked so switching the sender
 * can swap it. The HTML was sanitized by the server. */
export const signatureBlock = (html: string) => `<div data-signature>${html}</div>`;

/** A file as a data: URL. */
export function dataURL(b: Blob): Promise<string> {
	return new Promise((resolve, reject) => {
		const r = new FileReader();
		r.onload = () => resolve(String(r.result));
		r.onerror = () => reject(r.error);
		r.readAsDataURL(b);
	});
}

/** Pictures that can go in a message's text. */
export const isPicture = (f: File) => /^image\/(png|jpe?g|gif|webp)$/i.test(f.type);

/**
 * A picture for a message's text, as a data: URL: large photos are made
 * smaller, as Gmail and Outlook do; animations stay as they are.
 */
export async function pictureURL(f: File, max = 1600): Promise<string> {
	if (/gif$/i.test(f.type)) return dataURL(f);
	const url = URL.createObjectURL(f);
	try {
		const img = new Image();
		img.src = url;
		await img.decode();
		const scale = Math.min(1, max / Math.max(img.naturalWidth, img.naturalHeight));
		if (scale === 1 && f.size < 1_500_000) return dataURL(f);
		const canvas = document.createElement('canvas');
		canvas.width = Math.round(img.naturalWidth * scale);
		canvas.height = Math.round(img.naturalHeight * scale);
		canvas.getContext('2d')?.drawImage(img, 0, 0, canvas.width, canvas.height);
		return canvas.toDataURL(/png$/i.test(f.type) && f.size < 1_500_000 ? 'image/png' : 'image/jpeg', 0.85);
	} finally {
		URL.revokeObjectURL(url);
	}
}

/**
 * A photo made smaller, to send as a file: 2048 pixels at most, which fills
 * a screen. Null when that wouldn't save much.
 */
export async function smallerPicture(f: File, max = 2048): Promise<File | null> {
	if (!/^image\/(png|jpe?g|webp)$/i.test(f.type)) return null;
	const url = URL.createObjectURL(f);
	try {
		const img = new Image();
		img.src = url;
		await img.decode();
		const scale = Math.min(1, max / Math.max(img.naturalWidth, img.naturalHeight));
		const canvas = document.createElement('canvas');
		canvas.width = Math.max(1, Math.round(img.naturalWidth * scale));
		canvas.height = Math.max(1, Math.round(img.naturalHeight * scale));
		const g = canvas.getContext('2d', { willReadFrequently: true });
		if (!g) return null;
		g.drawImage(img, 0, 0, canvas.width, canvas.height);
		// What shows through would turn black as a JPEG.
		let clear = false;
		if (!/jpe?g$/i.test(f.type)) {
			const d = g.getImageData(0, 0, canvas.width, canvas.height).data;
			for (let i = 3; i < d.length && !clear; i += 4) clear = d[i] < 255;
		}
		const type = clear ? 'image/png' : 'image/jpeg';
		const b = await new Promise<Blob | null>((ok) => canvas.toBlob(ok, type, 0.85));
		if (!b || b.size > f.size * 0.8) return null;
		return new File([b], clear ? f.name.replace(/\.\w+$/, '.png') : /\.jpe?g$/i.test(f.name) ? f.name : f.name.replace(/(\.\w+)?$/, '.jpg'), { type });
	} catch {
		return null;
	} finally {
		URL.revokeObjectURL(url);
	}
}

// Endings a link's text must have to count as a web address, so a file
// name such as report.docx is not taken for one.
const WEB_TLDS = new Set('com net org de io run at ch uk eu fr it nl es be pl dk se no fi cz info biz app dev co me us online shop store email cloud ai tv xyz'.split(' '));
const SECOND_LEVEL = new Set(['co', 'com', 'net', 'org', 'gov', 'ac', 'edu', 'ne', 'or']);

/** A host's registrable part: example.com for mail.example.com, example.co.uk for www.example.co.uk. */
export function siteOf(host: string): string {
	const labels = host.toLowerCase().replace(/\.$/, '').split('.');
	const n = labels.length >= 3 && SECOND_LEVEL.has(labels.at(-2)!) && labels.at(-1)!.length === 2 ? 3 : 2;
	return labels.slice(-n).join('.');
}

/**
 * The web address a link's text shows when the link goes to another site
 * (text "paypal.com", target evil.example), as Thunderbird and Outlook
 * warn; null when it shows no address or the same site.
 */
export function deceptiveLink(text: string, href: string): string | null {
	const shown = text.trim().replace(/[.,;:!)\]]+$/, '');
	if (!shown || shown.length > 200) return null;
	const m = /^(https?:\/\/)?((?:[\p{L}\p{N}-]+\.)+([\p{L}]{2,}))(?::\d+)?(?:[/?#]\S*)?$/iu.exec(shown);
	if (!m) return null;
	if (!m[1] && !/^www\./i.test(m[2]) && !WEB_TLDS.has(m[3].toLowerCase())) return null;
	let real: URL;
	try {
		real = new URL(href);
	} catch {
		return null;
	}
	if (real.protocol !== 'http:' && real.protocol !== 'https:') return null;
	let shownHost = m[2].toLowerCase();
	try {
		shownHost = new URL('http://' + shownHost).hostname; // the same punycode as the target
	} catch {
		return null;
	}
	return siteOf(shownHost) === siteOf(real.hostname) ? null : m[2].toLowerCase().replace(/^www\./, '');
}

/** "Thursday, December 31, 2026 at 10:00 AM – 11:00 AM", naming the second
 * day only if it is another. */
export function timeSpan(from: Date, to: Date): string {
	const full = new Intl.DateTimeFormat(locale(), { dateStyle: 'full', timeStyle: 'short' });
	return `${full.format(from)} – ${from.toDateString() === to.toDateString() ? new Intl.DateTimeFormat(locale(), { timeStyle: 'short' }).format(to) : full.format(to)}`;
}

/** Text in pieces, its web addresses to click apart. */
export const linkParts = (s: string) => s.split(/(https?:\/\/[^\s<>"]+)/).map((x, i) => ({ x, link: i % 2 === 1 }));

/** Whether an event's link is a video call. */
export const isCall = (url: string) => /^https?:\/\/(chat\.|meet\.|teams\.(microsoft|live)\.com|([\w-]+\.)*(zoom\.us|webex\.com|whereby\.com|jitsi\.\w+)\/)/i.test(url);

/** What a message is called as a file. */
export const emlName = (subject: string) =>
	(subject.replace(/^((re|fwd?|aw|wg)\s*:\s*)+/i, '').replace(/[\\/:*?"<>|\u0000-\u001f]/g, ' ').replace(/\s+/g, ' ').trim() || t('m.noSubject')).slice(0, 120) + '.eml';

/** Files let go where nothing takes them: without this the browser leaves
 * Petrel to show them. */
export function keepFiles(e: DragEvent) {
	if (e.defaultPrevented || !e.dataTransfer?.types.includes('Files') || (e.target as Element | null)?.closest?.('input[type=file]')) return;
	e.preventDefault();
	e.dataTransfer.dropEffect = 'none';
}

/** One of the user's own folders, how deep it is in others, and its name
 * with theirs, as Clients / 2026. */
export type OwnFolder = { box: Mailbox; depth: number; path: string; inside: Mailbox[] };

/** The user's own folders as a tree, each followed by what's inside it.
 * What is in a standard folder stands at the top. One still being made can
 * only be looked at. */
export function folderTree(boxes: Mailbox[], making = false): OwnFolder[] {
	const own = boxes.filter((b) => !b.role && (making || !b.making));
	const ids = new Set(own.map((b) => b.id));
	const by = (a: Mailbox, b: Mailbox) => a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' });
	const walk = (list: Mailbox[], depth: number, path: string): OwnFolder[] =>
		list.sort(by).flatMap((box) => {
			const p = path ? `${path} / ${box.name}` : box.name;
			const below = depth < 20 ? walk(own.filter((b) => b.parent === box.id), depth + 1, p) : [];
			return [{ box, depth, path: p, inside: below.map((x) => x.box) }, ...below];
		});
	return walk(own.filter((b) => !b.parent || !ids.has(b.parent)), 0, '');
}

const UMLAUTS: Record<string, string> = { ä: 'ae', ö: 'oe', ü: 'ue', ß: 'ss', ς: '_3c3_' };

/** A label's name as mail servers keep it, a keyword; labelKeyword in
 * internal/mail does the same on the server. Keywords are ASCII: umlauts are
 * written out, and any other letter becomes its number. */
export const keywordOf = (name: string) =>
	name
		.trim()
		.normalize('NFC')
		.replace(/İ/g, 'i')
		.toLowerCase()
		.replace(/ /g, '-')
		.replace(/[^\x00-\x7f]/gu, (c) => UMLAUTS[c] ?? `_${c.codePointAt(0)!.toString(16)}_`)
		.replace(/[^a-z0-9\-_.]/g, '');

/** A public holiday's name, with what sets it apart. */
export function holidayName(h: Holiday): string {
	const name = t(`cal.hol.${h.name}`);
	return h.part ? t('cal.hol.part', { x: name }) : h.instead ? t('cal.hol.instead', { x: name }) : name;
}

const literal = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
/** Where the HTML of a message shows one of its files, as cid:…, which some
 * programs write encoded. */
export const cidIn = (cid: string) => new RegExp(`cid:(?:${literal(cid)}|${literal(encodeURIComponent(cid))})(?=["'\\s>)&]|$)`, 'gi');
/** The ID in a cid: address of a message's HTML. */
export function plainCid(s: string): string {
	try {
		return decodeURIComponent(s);
	} catch {
		return s;
	}
}
/** A file that the text itself shows. Others are listed below it, also those
 * their sender's program marked as part of the text. */
export const inText = (html: string, a: Pick<Attachment, 'inline' | 'cid'>): boolean => a.inline && !!a.cid && cidIn(a.cid).test(html);

export const readSize = (p: Pick<Prefs, 'readSize'>): number => (p.readSize ? (READ_SIZES[p.readSize] ?? 1) : 1);
