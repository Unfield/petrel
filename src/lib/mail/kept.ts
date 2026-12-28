// What's written but not on the server yet is kept in this browser: drafts
// whose save hasn't gone through, and messages waiting to be sent. Each goes
// once the server has it. Another window's are left alone while it's open.
import type { Compose } from './types';

export type Kept = {
	id: string;
	/** The window that keeps it. */
	tab: string;
	kind: 'draft' | 'send';
	c: Compose;
	html: string;
	text: string;
	/** Sending: the key the server knows it by, so it goes only once. */
	key?: string;
	archive?: boolean;
	at: number;
};

const PREFIX = 'petrel-kept-';
export const TAB = typeof crypto === 'undefined' ? '' : Array.from(crypto.getRandomValues(new Uint32Array(2)), (n) => n.toString(36)).join('');

/** Says this window is open, for as long as it is. */
export function holdTab() {
	void navigator.locks?.request('petrel-tab-' + TAB, () => new Promise(() => {}));
}

/** Keeps an entry; false when the browser has no room for it. */
export function keep(k: Kept): boolean {
	const c = { ...k.c, html: '', attachments: k.c.attachments.filter((a) => a.upload || a.message) };
	try {
		localStorage.setItem(PREFIX + k.id, JSON.stringify({ ...k, c }));
		return true;
	} catch {
		return false;
	}
}

export function unkeep(id: string) {
	localStorage.removeItem(PREFIX + id);
}

/** Entries of windows that are gone, for these mailboxes, now this window's. */
export async function takeOver(accounts: number[]): Promise<Kept[]> {
	const open = new Set((await navigator.locks?.query().catch(() => null))?.held?.map((l) => l.name));
	const out: Kept[] = [];
	const month = Date.now() - 30 * 864e5;
	for (const name of Object.keys(localStorage).filter((n) => n.startsWith(PREFIX))) {
		try {
			const k = JSON.parse(localStorage.getItem(name) ?? '') as Kept;
			if (k.at < month) localStorage.removeItem(name);
			else if (k.tab !== TAB && !open.has('petrel-tab-' + k.tab) && accounts.includes(k.c.accountId)) {
				k.tab = TAB;
				keep(k);
				out.push(k);
			}
		} catch {
			localStorage.removeItem(name);
		}
	}
	// Earlier versions kept drafts in one list, and never showed them again.
	try {
		const old = JSON.parse(localStorage.getItem('petrel-drafts') ?? '[]') as (Compose & { saved?: number })[];
		const rest = old.filter((c) => !accounts.includes(c.accountId));
		for (const c of old.filter((c) => accounts.includes(c.accountId))) {
			const text = new DOMParser().parseFromString(c.html, 'text/html').body.textContent ?? '';
			const k: Kept = { id: `${TAB}-old-${out.length}`, tab: TAB, kind: 'draft', c: { ...c, attachments: c.attachments ?? [] }, html: c.html, text, at: Date.now() };
			if (keep(k)) out.push(k);
			else rest.push(c);
		}
		if (rest.length) localStorage.setItem('petrel-drafts', JSON.stringify(rest));
		else localStorage.removeItem('petrel-drafts');
	} catch {
		localStorage.removeItem('petrel-drafts');
	}
	return out.sort((a, b) => a.at - b.at);
}
