import { tick } from 'svelte';
import { emailsOn, formatAddresses, withCopy } from './addresses';
import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import { goto, t, type MessageKey } from '@ternkit/tern';
import { word } from './searchQuery';
import type { Mailbox, Invite, BookingPage, Signature, Vip, Contact, Account, Attachment, Busy, ProfileCard, CalEvent, EventFile, CalendarInfo, CalendarShare, Compose, Favorite, FollowUp, Identity, Item, Message, Person, Prefs, Room, SavedSearch, Scheduled, SeriesScope, WorkPlace, StandingSweep, Summary, Task, Template, Toast, Category, Subscription, QuickStep, SettingsSection, DraggedPart, RepeatRule, Proposal, Feed } from './types';
import { cidIn, dataURL, emlName, inText, display, escapeHTML, quoteHeader, signatureBlock, signatureOf, dressed, locale, writeStyle, ymd, folderTree, keywordOf, type OwnFolder } from './util';
import { unnamed } from './held';
import { findWhen } from './when';
import { desk, leave, openDesk, pickUp, type Fate, type Handed } from './apart';
import { holdTab, keep, takeOver, unkeep, TAB, type Kept } from './kept';
import type { PushState } from '$lib/push';
import { shareTheme } from '$lib/shared.svelte';
import { ask } from './question.svelte';

export const DEFAULT_PREFS: Prefs = {
	mode: 'system',
	preset: 'slate',
	accent: '#3b6cf6',
	density: 'comfortable',
	layout: 'right',
	threads: true,
	rtl: false,
	listW: 420,
	listH: 44,
	rail: false,
	notify: false,
	images: [],
	labels: [
		{ name: 'Work', color: '#3b82f6' },
		{ name: 'Personal', color: '#e64980' }
	]
};

/** A label's keyword on the server, as internal/… labelKeyword makes it. */
export { keywordOf } from './util';

export const ROLE_FOLDERS = [
	{ id: 'inbox', icon: 'inbox' },
	{ id: 'starred', icon: 'star' },
	{ id: 'snoozed', icon: 'clock' },
	{ id: 'drafts', icon: 'file' },
	{ id: 'sent', icon: 'send' },
	{ id: 'archive', icon: 'archive' },
	{ id: 'all', icon: 'mail' }, // every folder but Trash and Spam, as Gmail's All Mail
	{ id: 'junk', icon: 'spam' },
	{ id: 'trash', icon: 'trash' }
] as const;

/** Told when a request finds no connection, or no one signed in. */
let onTrouble: (net: 'offline' | 'signedout') => void = () => {};
/** The server wasn't reached, or didn't know who asked: worth another try. */
const unreached = (e: unknown) => [0, 401, 409].includes((e as { status?: number }).status ?? -1);

/** What went wrong, in words: the server's own, but not the bare name of an
 * HTTP status. */
export function serverSaid(status: number, own = ''): string {
	const bare = !own || /^(internal (server )?error|bad gateway|service unavailable|gateway time-?out|too many requests)$/i.test(own.trim());
	if (!bare) return own;
	return status === 429 ? t('m.net.busy') : status >= 500 ? t('m.net.server') : own || t('m.net.server');
}

/** Changes on their way to the server: a window waits for them to close. */
let underway = 0;
async function api<T>(url: string, init?: RequestInit, again = true): Promise<T> {
	const reads = (init?.method ?? 'GET') === 'GET';
	let res: Response;
	try {
		res = await fetch(url, {
			...init,
			// An answer that never comes counts as no connection. Changes are
			// left to finish: nobody knows whether they went through.
			...(reads && !init?.signal ? { signal: AbortSignal.timeout(60_000) } : {}),
			headers: { accept: 'application/json', ...(init?.body ? { 'content-type': 'application/json' } : {}) }
		});
	} catch (e) {
		if ((e as Error).name === 'AbortError') throw e;
		onTrouble('offline');
		throw Object.assign(new Error(t('m.net.offline')), { status: 0 });
	}
	if (res.status === 401) onTrouble('signedout');
	// The server is being restarted: a moment later it's back.
	if (reads && again && [502, 503, 504].includes(res.status)) {
		await new Promise((r) => setTimeout(r, 1200));
		return api<T>(url, init, false);
	}
	if (!res.ok) {
		let msg = res.statusText;
		try {
			const body = await res.json();
			msg = body.message || body.error || msg;
		} catch {
			/* not JSON */
		}
		throw Object.assign(new Error(serverSaid(res.status, msg)), { status: res.status });
	}
	return res.status === 204 ? (undefined as T) : res.json();
}

/** keepalive: also goes through when the page is closing. */
const post = <T>(url: string, body: unknown, keepalive = false) => (underway++, api<T>(url, { method: 'POST', body: JSON.stringify(body), keepalive }).finally(() => underway--));

/** The last change under way to each thing. */
const turns = new Map<string, Promise<unknown>>();
/** Runs a change once those before it to the same things are through: two at
 * once can arrive in the other order, and a star taken off again stays on.
 * A page that closes doesn't wait; closing is true then. Nor does anything
 * wait forever for an answer that never comes. */
function inTurn<T>(things: string[], run: (closing: boolean) => Promise<T>): Promise<T> {
	const before = new Set(things.flatMap((x) => turns.get(x) ?? []));
	const mine = (async () => {
		if (!before.size) return run(false);
		underway++;
		let hide = () => {};
		const closes = new Promise<boolean>((done) => addEventListener('pagehide', (hide = () => done(true))));
		let timer: ReturnType<typeof setTimeout> | undefined;
		const enough = new Promise<boolean>((done) => (timer = setTimeout(() => done(false), 20_000)));
		const closing = await Promise.race([Promise.allSettled(before).then(() => false), closes, enough]);
		clearTimeout(timer);
		removeEventListener('pagehide', hide);
		return run(closing).finally(() => underway--);
	})();
	for (const x of things) turns.set(x, mine);
	const over = () => {
		for (const x of things) if (turns.get(x) === mine) turns.delete(x);
	};
	mine.then(over, over);
	return mine;
}

/** The mail app's state: what's shown, and every action on it. */
/** Whether I may send from a mailbox: mine, or shared with send rights. */
export const canSend = (a: Account) => !a.shared || a.shared.send !== 'none';

/** How saving a draft went. */
export type Saved = 'saved' | 'here' | 'later';

/** The message list's orders. */
export const SORTS = ['newest', 'oldest', 'from', 'subject', 'size'] as const;
export type Sort = (typeof SORTS)[number];

/** The colours a calendar can have. */
/** Colours for a single event, by their CSS names, as calendar files keep
 * them (RFC 7986). */
export const EVENT_COLORS = ['crimson', 'darkorange', 'goldenrod', 'seagreen', 'lightseagreen', 'dodgerblue', 'mediumpurple', 'deeppink', 'sienna', 'slategray'] as const;

export const CAL_COLORS = ['#3b6cf6', '#0f9d8f', '#e8590c', '#7c5cff', '#2f9e44', '#e64980', '#1c7ed6', '#f08c00', '#e03131', '#868e96'];

/** What the server says about a change to messages. */
type Answer = { moved?: Record<string, string>; marked?: boolean };

/** Where one writes, above a quoted message. Lines in blocks of their own:
 * after a bare line break, Enter would pull the quote into the new line. */
const EMPTY_LINES = '<div><br></div><div><br></div>';

export class MailStore {
	accounts = $state<Account[]>([]);
	accountsLoaded = $state(false);
	account = $state<'all' | number>('all');
	folder = $state('inbox'); // a role, "starred", or a folder's ID
	/** The inbox tab shown, when the inbox is in tabs. */
	tab = $state<Category>('primary');
	/** The inbox is sorted into tabs: the setting is on and nothing is searched. */
	get tabbed() {
		return this.folder === 'inbox' && this.prefs.tabs !== false && !this.search.trim();
	}
	/** Unread messages in each tab, so new mail shows where it is. */
	tabUnread = $state<Partial<Record<Category, number>>>({});
	#tabsOf: 'all' | number | null = null;
	#tabsToken = 0;
	async loadTabs() {
		const token = ++this.#tabsToken;
		const account = this.account;
		if (this.#tabsOf !== account) this.tabUnread = {}; // another mailbox's
		this.#tabsOf = account;
		try {
			const counts = await api<Partial<Record<Category, number>>>(`/api/mail/tabs?account=${account}`);
			if (token === this.#tabsToken) this.tabUnread = { ...this.tabUnread, ...counts };
		} catch {
			// Keeps the last counts.
		}
	}
	/** Puts senders' mail in a tab of the inbox, now and from here on, as when
	 * a message is dragged to one in Gmail; '' lets Petrel sort it again. */
	sortSenders(emails: string[], tab: Category | '') {
		const before = this.prefs.senderTabs;
		const next = { ...before };
		for (const e of emails) {
			delete next[e]; // the newest last
			if (tab) next[e] = tab;
		}
		if (tab && this.tabbed && tab !== this.tab) this.messages = this.messages.filter((m) => !emails.includes(m.from[0]?.email.toLowerCase()));
		void this.#sorted(Object.fromEntries(Object.entries(next).slice(-200)));
		if (tab) this.notify(t('m.cat.sorted', { n: emails.length, x: emails[0], tab: t(`m.cat.${tab}`) }), () => void this.#sorted(before));
	}
	async #sorted(tabs: Prefs['senderTabs']) {
		this.setPref('senderTabs', tabs && Object.keys(tabs).length ? tabs : undefined);
		// The server sorts: it has to know before the list is asked for.
		clearTimeout(this.#prefsTimer);
		this.#prefsDue = false;
		try {
			await this.#sendPrefs();
		} catch {
			this.#prefsSoon(2000);
		}
		void this.loadTabs();
		await this.loadList({ silent: true });
	}
	messages = $state<Summary[]>([]);
	total = $state(0);
	loading = $state(false);
	/** More of the list is on its way, at its end. */
	loadingMore = $state(false);
	/** All of a long folder is being loaded to select it. */
	selectingAll = $state(false);
	errors = $state<string[]>([]);
	search = $state('');
	/** The search the list shows: what's typed, once it was looked up. */
	shown = $state('');
	/** Keeps a search to the folder shown, instead of all of them. */
	searchHere = $state(false);
	filters = new SvelteSet<string>();
	/** The list's order, kept for each folder on this device. */
	#sorts = $state<Record<string, Sort>>(typeof localStorage === 'undefined' ? {} : JSON.parse(localStorage.getItem('petrel-sort') || '{}'));
	get sort(): Sort {
		return this.#sorts[this.folder] ?? 'newest';
	}
	setSort(s: Sort) {
		if (s === this.sort) return;
		this.#leaveList();
		this.messages = [];
		const { [this.folder]: _, ...rest } = this.#sorts;
		this.#sorts = s === 'newest' ? rest : { ...rest, [this.folder]: s };
		localStorage.setItem('petrel-sort', JSON.stringify(this.#sorts));
		this.checked.clear();
		this.loadList();
	}
	/** Whether the server has more of the list. */
	hasMore = $state(false);
	/** Messages the server passed over in the pages so far (they count for the next offset). */
	#passed = 0;
	/** The IDs in the server's order, by when they came in: the list shows
	 * them by their date, which mail brought over or held up has older. */
	#served: string[] = [];
	checked = new SvelteSet<string>();
	openId = $state<string | null>(null);
	cursorId = $state<string | null>(null);
	/** The open item as it was when opened, so it stays while the list changes. */
	opened = $state<Item | null>(null);
	full = new SvelteMap<string, Message>();
	/** A file to show once its message is open: a file chip in the list was clicked. */
	wantFile = $state<string | null>(null);
	failed = new SvelteMap<string, string>();
	expanded = new SvelteSet<string>();
	shownImages = new SvelteSet<string>();
	composes = $state<Compose[]>([]);
	toast = $state<Toast | null>(null);
	/** The app is dark: HTML mail is shown dark too, unless asked not to. */
	dark = $state(false);
	ui = $state({ settings: false, settingsAt: '' as SettingsSection | '', palette: false, help: false, drawer: false, share: '', booking: false, scheduled: false, followUps: false, tasks: false, subscriptions: false });
	tasks = $state<Task[]>([]);
	scheduled = $state<Scheduled[]>([]);
	followUps = $state<FollowUp[]>([]);
	prefs = $state<Prefs>({ ...DEFAULT_PREFS });

	/** This window shows one conversation only, opened on its own. */
	solo = $state(false);
	/** A window to write one message in: what it was opened for. */
	apart = $state('');

	#seq = 0;
	#listToken = 0;
	/** The address last navigated to, and how the next change reaches history. */
	#url = '';
	#push = false;
	/** A message the address asks to open once the list has loaded. */
	#pendingOpen: string | null = null;
	#toastTimer: ReturnType<typeof setTimeout> | undefined;
	/** Pinned messages on top that the page itself didn't bring. */
	#pinnedExtra = 0;

	constructor(prefs: Prefs, accountsCount: number) {
		this.prefs = { ...DEFAULT_PREFS, ...prefs };
		this.#prefsSaved = this.#prefsNow();
		// Kept from when a label's keyword could have umlauts.
		const ascii = (k: string) => (/[^\x00-\x7f]/.test(k) ? keywordOf(k) : k);
		this.prefs.favorites = this.prefs.favorites?.map((f) => (f.f.startsWith('label:') ? { ...f, f: 'label:' + ascii(f.f.slice(6)) } : f));
		this.prefs.quickSteps = this.prefs.quickSteps?.map((s) => (s.label ? { ...s, label: ascii(s.label) } : s));
		this.accountsLoaded = accountsCount === 0;
	}

	// ─── Derived ───────────────────────────────────────────

	items = $derived.by<Item[]>(() => {
		if (!this.prefs.threads) return this.#pinnedFirst(this.messages.map((m) => ({ id: m.id, msgs: [m], latest: m })));
		const byThread = new Map<string, Summary[]>();
		for (const m of this.messages) {
			const list = byThread.get(m.threadId);
			if (list) list.push(m);
			else byThread.set(m.threadId, [m]);
		}
		const list = [...byThread.entries()].map(([id, msgs]) => {
			// The list has the newest first: turned around, those of the same
			// second are in order too.
			const sorted = (this.sort === 'oldest' ? [...msgs] : [...msgs].reverse()).sort((a, b) => +new Date(a.date) - +new Date(b.date));
			return { id, msgs: sorted, latest: sorted[sorted.length - 1] };
		});
		return this.#pinnedFirst(list);
	});

	/** In the inbox, pinned conversations come first, as Outlook shows them. */
	#pinnedFirst(list: Item[]): Item[] {
		if (this.folder !== 'inbox' || this.search.trim()) return list;
		const pinned = list.filter((it) => it.msgs.some((m) => m.pinned));
		return pinned.length ? [...pinned, ...list.filter((it) => !pinned.includes(it))] : list;
	}

	/** The folder's mailboxes in each account the view covers. */
	accountById = (id: number) => this.accounts.find((a) => a.id === id);

	unread(role: string, account: 'all' | number = this.account): number {
		let n = 0;
		for (const a of this.accounts) {
			if (account !== 'all' && a.id !== account) continue;
			for (const b of a.mailboxes) if (b.role === role) n += b.unread;
		}
		return n;
	}

	folderName(): string {
		if (this.folder.startsWith('label:')) return this.labelName(this.folder.slice(6));
		const role = ROLE_FOLDERS.find((f) => f.id === this.folder);
		if (role) {
			const name = t(`m.${role.id}`);
			const acc = this.account !== 'all' ? this.accountById(this.account) : undefined;
			return acc && this.folder === 'inbox' ? `${name} · ${acc.displayName || acc.email}` : name;
		}
		for (const a of this.accounts) for (const b of a.mailboxes) if (b.id === this.folder) return b.name;
		return '';
	}

	/** Whether the folder shown is where deleting is forever. */
	inTrash = $derived(this.folder === 'trash' || this.folder === 'junk' || this.boxRole(this.folder) === 'trash');

	/** Whether a search looks in all folders, or only the one shown. */
	get searchEverywhere(): boolean {
		return !this.searchHere && !['trash', 'junk', 'drafts', 'scheduled'].includes(this.folder) && !['trash', 'junk'].includes(this.boxRole(this.folder));
	}

	/** Whether the list shows results from all folders, not one folder. */
	get searching(): boolean {
		return !!this.shown && this.searchEverywhere;
	}

	/** The list's title: the folder, or the search when it goes beyond it. */
	get title(): string {
		return this.searching ? (this.savedSearch?.name ?? t('m.results')) : this.folderName();
	}

	/** The search shown, if it's one kept in the sidebar. */
	get savedSearch(): SavedSearch | undefined {
		return this.prefs.searches?.find((s) => s.q === this.shown && s.a === this.account);
	}

	/** Keeps the search shown in the sidebar, or gives it another name. */
	saveSearch(name: string, s: SavedSearch | undefined = this.savedSearch) {
		name = name.trim();
		const list = this.prefs.searches ?? [];
		if (!name) return;
		if (s) return this.setPref('searches', list.map((x) => (x.q === s.q && x.a === s.a ? { ...x, name } : x)));
		if (!this.shown) return;
		this.setPref('searches', [...list, { name, q: this.shown, a: this.account }]);
		this.notify(t('m.sv.saved', { x: name }));
	}

	removeSearch(s: SavedSearch) {
		const before = this.prefs.searches ?? [];
		this.setPref('searches', before.filter((x) => !(x.q === s.q && x.a === s.a)));
		this.notify(t('m.sv.removed', { x: s.name }), () => this.setPref('searches', before));
	}

	#vips = $derived(new Set((this.prefs.vips ?? []).map((v) => v.email.toLowerCase())));
	isVip(email?: string): boolean {
		return !!email && this.#vips.has(email.toLowerCase());
	}
	vipQuery = (v: Vip) => 'from:' + word(v.email);
	/** Makes someone a VIP, whose mail stands out, or no longer. */
	toggleVip(email: string, name = '') {
		const before = this.prefs.vips ?? [];
		const low = email.toLowerCase();
		const on = !this.isVip(email);
		this.setPref('vips', on ? [...before, { email: low, ...(name && name !== email ? { name } : {}) }] : before.filter((v) => v.email.toLowerCase() !== low));
		this.notify(t(on ? 'm.vip.added' : 'm.vip.removed', { x: name || email }), () => this.setPref('vips', before));
	}

	/** Moves a saved search up or down. */
	moveSearch(s: SavedSearch, by: number) {
		const list = [...(this.prefs.searches ?? [])];
		const i = list.findIndex((x) => x.q === s.q && x.a === s.a);
		if (i < 0) return;
		list.splice(Math.max(0, i + by), 0, ...list.splice(i, 1));
		this.setPref('searches', list);
	}

	/** The name of the folder a message is in, for search results. */
	boxName(id: string): string {
		for (const a of this.accounts)
			for (const b of a.mailboxes)
				if (b.id === id) {
					const role = ROLE_FOLDERS.find((f) => f.id === b.role);
					return role ? t(`m.${role.id}` as MessageKey) : b.name;
				}
		return '';
	}

	boxRole(id: string): string {
		for (const a of this.accounts) for (const b of a.mailboxes) if (b.id === id) return b.role;
		return '';
	}

	// ─── Loading ───────────────────────────────────────────

	/** Mailboxes whose vacation reply is on. */
	away = $state<{ account: number; from: string; until: string }[]>([]);
	async loadAway() {
		await this.#newest('away', () => api<typeof this.away>('/api/mail/away'), (l) => (this.away = l)).catch(() => {});
	}
	/** Turns a mailbox's vacation reply off or on; its text stays. */
	async setAway(account: number, enabled: boolean) {
		try {
			const { vacation: v } = await api<{ vacation: { from: string; until: string; subject: string; text: string } }>('/api/mail/vacation?account=' + account);
			await post('/api/mail/vacation', { account, enabled, from: v.from, until: v.until, subject: v.subject, text: v.text });
			await this.loadAway();
			this.notify(enabled ? t('acc.v.savedOn') : t('acc.v.savedOff'), enabled ? undefined : () => void this.setAway(account, true));
		} catch (e) {
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
		}
	}

	/** Lists are asked for often, and answers can overtake each other: only
	 * one asked for later than what is shown takes its place. */
	#asked = 0;
	#shown = new Map<string, number>();
	async #newest<T>(what: string, ask: () => Promise<T>, show: (got: T) => void) {
		const turn = ++this.#asked;
		const got = await ask();
		if (turn < (this.#shown.get(what) ?? 0)) return;
		this.#shown.set(what, turn);
		show(got);
	}

	/** Where the pictures of colleagues are, by their addresses. */
	#pictures = $state.raw(new Map<string, string>());
	picture(email: string): string {
		return this.#pictures.get(email.toLowerCase()) ?? '';
	}
	/** Asks which colleagues have a picture; without an answer it stays as it is. */
	async loadPictures() {
		const list = await api<{ url: string; addresses: string[] }[]>('/api/people/pictures').catch(() => null);
		if (list) this.#pictures = new Map(list.flatMap((p) => p.addresses.map((a) => [a.toLowerCase(), p.url] as const)));
	}

	async loadAccounts() {
		void this.loadAway();
		void this.loadScheduled();
		void this.loadMuted();
		void this.loadFollowUps();
		void this.loadTasks();
		try {
			await this.#newest('accounts', () => api<Account[]>('/api/mail/accounts'), (l) => this.#gotAccounts(l));
		} catch (e) {
			if (unreached(e)) return; // said above everything, once
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
		} finally {
			this.accountsLoaded = true;
		}
	}

	#refreshTimer: ReturnType<typeof setTimeout> | undefined;
	/** Refreshes counts and the list soon, once, after changes settle. */
	refreshSoon(delay = 1200) {
		clearTimeout(this.#refreshTimer);
		this.#refreshTimer = setTimeout(() => {
			this.loadAccounts();
			this.loadList({ silent: true });
		}, delay);
	}

	labelName(keyword: string): string {
		return this.prefs.labels.find((l) => keywordOf(l.name) === keyword)?.name ?? keyword;
	}

	labelColor(keyword: string): string {
		return this.prefs.labels.find((l) => keywordOf(l.name) === keyword)?.color ?? '#7d8798';
	}

	query(offset = 0, limit = 50, { folder, account, tab, search }: Partial<Pick<MailStore, 'folder' | 'account' | 'tab' | 'search'>> = this): string {
		folder ??= this.folder;
		account ??= this.account;
		tab ??= this.tab;
		search = (search ?? '').trim();
		const p = new URLSearchParams();
		const role = ROLE_FOLDERS.some((f) => f.id === folder) || folder.startsWith('label:');
		p.set('account', String(account));
		p.set('mailbox', folder);
		if (!role) p.set('account', 'all');
		if (search) {
			p.set('q', search);
			// A search looks in every folder but Trash and Spam, as Gmail's
			// does, unless it's kept to the folder shown.
			if (this.searchEverywhere) {
				p.set('mailbox', 'all');
				if (!role) p.set('account', String(this.accounts.find((a) => a.mailboxes.some((b) => b.id === folder))?.id ?? 'all'));
			}
		}
		if (this.filters.has('unread')) p.set('unread', 'true');
		if (this.filters.has('starred')) p.set('flagged', 'true');
		if (this.filters.has('att')) p.set('attachments', 'true');
		if (this.filters.has('week')) p.set('week', 'true');
		if (this.filters.has('tome')) p.set('tome', 'true');
		if (folder === 'inbox' && this.prefs.tabs !== false && !search) p.set('category', tab);
		const sort = this.#sorts[folder] ?? 'newest';
		if (sort !== 'newest') p.set('sort', sort);
		p.set('offset', String(offset));
		p.set('limit', String(limit));
		return p.toString();
	}

	/** The newest first, also where pages overlap; other orders are the server's. */
	#inOrder(list: Summary[]): Summary[] {
		if (this.sort !== 'newest') return list;
		return list.map((m) => [+new Date(m.date), m] as const).sort((a, b) => b[0] - a[0]).map((x) => x[1]);
	}

	#listQuery = $state('');
	/** Changes with the list shown: another folder, tab, filter or search. */
	get listKey() {
		return this.#listQuery;
	}

	/** The lists shown before, as they were left, by their query: coming
	 * back shows them at once, while the server is asked what's new. */
	/** The row each list was scrolled to and how far below the top it was,
	 * by the list's query: Back goes there again, a click on the folder to
	 * its start. */
	tops = new Map<string, { id: string; y: number }>();
	#back = false;
	topOf(query: string) {
		return this.#back ? this.tops.get(query) : undefined;
	}
	#lists = new Map<string, { messages: Summary[]; total: number; passed: number; extra: number; hasMore: boolean; served: string[] }>();
	#keepList(query: string, list: { messages: Summary[]; total: number; passed: number; extra: number; hasMore: boolean; served: string[] }) {
		this.#lists.delete(query);
		this.#lists.set(query, list);
		if (this.#lists.size > 24) this.#lists.delete(this.#lists.keys().next().value!);
	}
	/** Puts the list shown away, to come back to. */
	#leaveList() {
		if (this.#listQuery && this.#arrived) this.#keepList(this.#listQuery, { messages: this.messages, total: this.total, passed: this.#passed, extra: this.#pinnedExtra, hasMore: this.hasMore, served: this.#served });
		this.#listQuery = '';
		this.#arrived = false;
	}
	/** The list shown is the query's own, not what stood there before. */
	#arrived = false;
	/** The messages shown are still the last list's, while this one comes. */
	stale = $state(false);
	/** Messages moved away and back have new IDs. A refresh brings them for
	 * the first page only, so those further down get theirs here. */
	#renamed(query: string, ids: Map<string, string>) {
		const by = (id: string) => ids.get(id) ?? id;
		const now = (l: Summary[]) => l.map((m) => (by(m.id) === m.id ? m : { ...m, id: by(m.id) }));
		const kept = this.#lists.get(query);
		if (query === this.#listQuery) {
			this.messages = now(this.messages);
			this.#served = this.#served.map(by);
		} else if (kept) {
			kept.messages = now(kept.messages);
			kept.served = kept.served.map(by);
		}
	}
	/** The messages of the list about to go, each with its place in it. */
	#placed(gone: Set<string>): [number, Summary][] {
		return this.messages.map((m, i): [number, Summary] => [i, m]).filter(([, m]) => gone.has(m.id));
	}
	/** Puts messages back in the list they were taken from, shown or not. */
	#putBack(query: string, taken: [number, Summary][]) {
		// Only these, each in its place: what else came or went stays as it is.
		const into = (l: Summary[]) => {
			const all = [...l];
			for (const [at, m] of taken) if (!l.some((x) => x.id === m.id)) all.splice(at, 0, m);
			return this.#inOrder(all);
		};
		const kept = this.#lists.get(query);
		if (query === this.#listQuery) this.messages = into(this.messages);
		else if (kept) kept.messages = into(kept.messages);
	}
	async loadList({ silent = false, more = false, limit = 50 } = {}) {
		if (this.solo) return;
		if (!more) {
			const q = this.search.trim();
			// A search begun is a step of its own, so Back leaves it.
			if (q && !this.shown && !silent) this.#push = true;
			this.shown = q;
		}
		if (!this.accounts.length && this.accountsLoaded) {
			this.messages = [];
			return;
		}
		if (more && this.loadingMore) return;
		// Being emptied: what is still there on the server isn't shown again.
		if ((silent || more) && this.#emptying && this.#emptying === this.query()) return;
		// More of the same list doesn't cancel a refresh on its way.
		const token = more ? this.#listToken : ++this.#listToken;
		if (!more && this.tabbed) void this.loadTabs();
		const query = this.query();
		let back = false;
		if (!more && query !== this.#listQuery) {
			this.#leaveList();
			const kept = this.#lists.get(query);
			back = !!kept;
			// One not seen before takes the place of this one once it's here.
			if (kept) {
				this.messages = kept.messages;
				this.total = kept.total;
				this.#passed = kept.passed;
				this.#pinnedExtra = kept.extra;
				this.#served = kept.served;
				this.hasMore = kept.hasMore;
				this.#arrived = true;
			}
			this.#back = false;
			this.stale = !kept && this.messages.length > 0;
			this.#stepLater = false;
			this.#listQuery = query;
		}
		const same = query === this.#listQuery;
		let again = false;
		if (more && (!same || !this.#arrived)) return;
		if (more) this.loadingMore = true;
		if (!silent) this.loading = true;
		const offset = more ? this.messages.length - this.#pinnedExtra + this.#passed : 0;
		const asked = ++this.#clock;
		try {
			const res = await api<{ messages: Summary[]; pinned?: Summary[]; total: number; next: number; errors: string[] }>(
				'/api/mail/messages?' + this.query(offset, limit)
			);
			if (token !== this.#listToken) {
				// The list was refreshed meanwhile: the same page is asked for anew.
				again = more && query === this.#listQuery;
				return;
			}
			const wide = !!this.shown || this.folder === 'all';
			const served = res.messages.map((m) => m.id);
			res.messages = this.#current(res.messages, asked, wide);
			if (res.pinned) res.pinned = this.#current(res.pinned, asked, wide);
			if (more) {
				const have = new Set(this.messages.map((m) => m.id));
				const fresh = res.messages.filter((m) => !have.has(m.id));
				// Nothing further: the list stays as it is, so its end doesn't ask again.
				if (fresh.length || res.next > offset) this.messages = this.#inOrder([...this.messages, ...fresh]);
				this.#passed = res.next - (this.messages.length - this.#pinnedExtra);
				this.#served = [...new Set([...this.#served, ...served])];
				this.hasMore = res.next < res.total && res.next > offset;
			} else {
				// Pinned messages older than the first page come along on top.
				const extra = (res.pinned ?? []).filter((p) => !res.messages.some((m) => m.id === p.id));
				this.#pinnedExtra = extra.length;
				// A refresh in the background keeps the older messages already
				// scrolled to, instead of cutting the list back to one page.
				const end = served.at(-1);
				const first = new Set([...extra, ...res.messages].map((m) => m.id));
				const at = (silent || back) && same && end && res.total > res.next ? this.#served.indexOf(end) : -1;
				const after = new Set(at < 0 ? [] : this.#served.slice(at + 1).filter((id) => !first.has(id)));
				const older = this.messages.filter((m) => after.has(m.id));
				this.#served = [...served, ...after];
				this.messages = this.#inOrder([...extra, ...res.messages, ...older]);
				if (!older.length) this.#passed = res.next - res.messages.length;
				const reached = this.messages.length - extra.length + this.#passed;
				this.hasMore = reached < res.total && res.next > 0;
			}
			this.#arrived = true;
			this.stale = false;
			if (this.#stepLater && !more) {
				this.#stepLater = false;
				this.step(1);
			}
			this.total = res.total;
			this.errors = res.errors;
			// An answer just sent joins the conversation it belongs to.
			const reading = !more && silent ? this.item(this.openId) : null;
			if (reading) void this.#loadThread(reading);
			if (!more && this.#pendingOpen) {
				const id = this.#pendingOpen;
				this.#pendingOpen = null;
				const it = this.itemFor(id);
				if (it) this.open(it.id, false);
				else void this.openAlone([id], true).then((ok) => ok || this.syncURL()); // gone: the address drops it
			}
		} catch (e) {
			if (token === this.#listToken) {
				// Another list's messages aren't an answer to this one.
				if (this.stale) {
					this.messages = [];
					this.total = 0;
					this.hasMore = false;
					this.stale = false;
				}
				if (!unreached(e) || !this.messages.length) this.errors = [(e as Error).message];
				this.#pendingOpen = null;
			}
		} finally {
			if (more) this.loadingMore = false;
			if (token === this.#listToken && !more) this.loading = false;
			if (again) await this.loadList({ silent, more, limit });
		}
	}

	// ─── Selecting ─────────────────────────────────────────

	/** Where a range starts and ends: Shift selects from one to the other. */
	#anchor: string | null = null;
	#head: string | null = null;

	/** The most messages selected at once. */
	static readonly SELECT_MAX = 2000;

	/** Selects a conversation or takes it out; the next range starts here. */
	toggleChecked(id: string) {
		if (this.checked.has(id)) this.checked.delete(id);
		else this.checked.add(id);
		this.#anchor = this.#head = id;
	}

	/** Selects from the last one picked (else the open one) to this one. */
	checkTo(id: string) {
		const items = this.items;
		const at = (x: string | null) => items.findIndex((i) => i.id === x);
		if (!this.checked.size || at(this.#anchor) < 0) this.#anchor = this.#head = this.openId ?? this.cursorId;
		const to = at(id);
		if (to < 0) return;
		const from = at(this.#anchor) < 0 ? to : at(this.#anchor);
		const old = at(this.#head) < 0 ? from : at(this.#head);
		for (let i = Math.min(from, old); i <= Math.max(from, old); i++) this.checked.delete(items[i].id);
		for (let i = Math.min(from, to); i <= Math.max(from, to); i++) this.checked.add(items[i].id);
		this.#anchor = items[from].id;
		this.#head = id;
	}

	/** Makes the selection one longer or shorter: Shift with an arrow key. */
	extend(dir: number): string | undefined {
		const items = this.items;
		const cur = this.checked.size && this.#head ? this.#head : (this.openId ?? this.cursorId);
		const at = items.findIndex((i) => i.id === cur);
		const next = items[at < 0 ? 0 : Math.max(0, Math.min(items.length - 1, at + dir))];
		if (!next) return;
		this.checkTo(next.id);
		return next.id;
	}

	/** Selects the whole folder or search, not only what's loaded. */
	async checkEverything() {
		if (this.selectingAll) return;
		this.selectingAll = true;
		const query = this.query();
		try {
			while (this.hasMore && this.messages.length < MailStore.SELECT_MAX) {
				// More is on its way already, as from scrolling: that comes first.
				if (this.loadingMore || (!this.#arrived && this.loading)) await new Promise((done) => setTimeout(done, 50));
				else {
					const got = this.messages.length + this.#passed;
					await this.loadList({ more: true, silent: true, limit: 250 });
					// Nothing came, as without a connection: what is there is selected.
					if (query === this.query() && got === this.messages.length + this.#passed) break;
				}
				if (query !== this.query()) return; // went somewhere else
			}
			for (const i of this.items) this.checked.add(i.id);
		} finally {
			this.selectingAll = false;
		}
	}

	go(folder: string, account: 'all' | number = this.account, search = '', here = false) {
		this.#leaveList();
		this.messages = [];
		// Going to a folder leaves the search, as everywhere else.
		this.search = search;
		this.searchHere = here;
		this.#push = true;
		this.view = 'mail';
		this.folder = folder;
		this.account = account;
		this.openId = this.cursorId = null;
		this.opened = null;
		this.checked.clear();
		this.ui.drawer = false;
		this.loadList();
	}

	// ─── Address ───────────────────────────────────────────
	// Every view has its own address: /mail?folder=…&account=…&open=…, or
	// /mail?view=calendar&date=…. Going somewhere adds a history entry, so back,
	// forward and reload return to it; smaller changes, such as the next
	// message after archiving one, replace the entry.

	/** The address of what's shown. */
	href(): string {
		const p = new URLSearchParams();
		if (this.view === 'calendar') {
			p.set('view', 'calendar');
			if (ymd(this.calDate) !== ymd(new Date())) p.set('date', ymd(this.calDate));
		}
		else if (this.view === 'files') p.set('view', 'files');
		else if (this.view === 'contacts') {
			p.set('view', 'contacts');
			if (this.person) p.set('person', this.person);
		}
		else {
			if (this.folder !== 'inbox') p.set('folder', this.folder);
			// With a main mailbox, a bare /mail opens that one, so All inboxes
			// says so.
			if (this.account !== 'all' || this.home() !== 'all') p.set('account', String(this.account));
			if (this.shown) p.set('q', this.shown);
			if (this.shown && this.searchHere) p.set('here', '1');
			// Its newest message, which can be found again without the list.
			if (this.openId) p.set('open', this.opened?.latest.id ?? this.openId);
		}
		const q = p.toString();
		return '/mail' + (q ? '?' + q : '');
	}

	/** Brings the address up to date with what's shown. */
	syncURL() {
		if (this.solo) return;
		const href = this.href();
		if (this.#pendingOpen) return; // the address waits for the list
		const push = this.#push;
		this.#push = false;
		if (href === this.#url) return;
		this.#url = href;
		if (location.pathname + location.search + location.hash === href) return;
		// Only the address changes: the router would load the page again for
		// each folder and message, and leave for the browser's error page
		// without a connection. MailApp takes Back and Forward itself.
		// The step for what covered the page (MailApp) becomes the new page's.
		const { petrelCover, ...state } = history.state ?? {};
		if (push && !petrelCover) history.pushState(state, '', href);
		else if (!push && petrelCover) history.replaceState({ ...state, petrelCover }, '', href);
		else history.replaceState(state, '', href);
	}

	/** Shows what an address asks for: on load, and on back and forward. */
	fromURL(url: URL) {
		const q = url.searchParams;
		// A follow-up notification: the list of messages nobody answered.
		if (q.get('followups') === '1') this.ui.followUps = true;
		if (q.get('view') === 'files') {
			if (this.view !== 'files') this.showFiles();
		} else if (q.get('view') === 'contacts') {
			const person = q.get('person') ?? '';
			if (this.view !== 'contacts' || person !== this.person) this.showContacts(person, q.get('q') ?? '');
		} else if (q.get('view') === 'calendar' || url.hash === '#calendar') {
			if (this.view !== 'calendar') this.showCalendar();
			// A day, or the moment something starts, by the clock here.
			const at = q.get('date') ?? '';
			const day = /^\d{4}-\d{2}-\d{2}$/.test(at) ? new Date(at + 'T00:00') : /^\d{4}-\d{2}-\d{2}T/.test(at) ? new Date(at) : null;
			if (day && !isNaN(+day)) this.calDate = new Date(day.getFullYear(), day.getMonth(), day.getDate());
			// A new event asked for from elsewhere, such as keel Chat:
			// ?view=calendar&new=1&title=…&attendees=a@x,b@y&chat_room=!id
			if (q.get('new') === '1') {
				this.newEvent = {
					title: (q.get('title') ?? '').slice(0, 200),
					attendees: (q.get('attendees') ?? '')
						.split(',')
						.map((s) => s.trim().toLowerCase())
						.filter((s) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(s))
						.slice(0, 100),
					room: (q.get('chat_room') ?? '').slice(0, 255)
				};
			}
		} else {
			const folder = q.get('folder') || 'inbox';
			const a = q.get('account');
			const open = q.get('open');
			const search = (q.get('q') ?? '').trim();
			const here = !!search && q.get('here') === '1';
			// No mailbox named: the main one, unless a message is to open,
			// such as a notification's, which may be in any mailbox.
			const account = a && /^\d+$/.test(a) ? Number(a) : a === 'all' || open ? 'all' : this.home();
			if (this.view !== 'mail' || folder !== this.folder || account !== this.account || search !== this.shown || (!!search && here !== this.searchHere)) {
				this.go(folder, account, search, here);
				this.#back = true;
				this.#pendingOpen = open;
			} else if (open !== this.openId && (!open || !this.openId || this.itemFor(open)?.id !== this.openId)) {
				if (!open) this.close();
				else if (this.itemFor(open)) this.open(this.itemFor(open)!.id);
				else this.#pendingOpen = open;
			}
		}
		this.#push = false;
		this.#url = this.href();
		// An address that asks for a message still loading keeps asking.
		if (this.#pendingOpen) this.#url = url.pathname + url.search;
	}

	// ─── Opening ───────────────────────────────────────────

	item(id: string | null): Item | null {
		if (!id) return null;
		return this.items.find((i) => i.id === id) ?? (this.opened?.id === id ? this.opened : null);
	}

	/** Conversations as they are across folders, by their ID. */
	#threads = new SvelteMap<string, Summary[]>();

	/** A conversation to read: with its messages from other folders, above
	 * all my answers in Sent, and those the list doesn't have: a search
	 * lists only what it found, a long folder only its newest. What acts on it (archive, delete) goes by
	 * item(), the messages of the folder shown. */
	conversation(id: string | null = this.openId): Item | null {
		const it = this.item(id);
		if (!it || !this.prefs.threads) return it;
		const have = new Set(it.msgs.map((m) => m.id));
		const more = (this.#threads.get(it.id) ?? []).filter((m) => !have.has(m.id));
		if (!more.length) return it;
		const msgs = [...it.msgs, ...more].sort((a, b) => +new Date(a.date) - +new Date(b.date));
		return { id: it.id, msgs, latest: it.latest };
	}

	/** The conversation that shows only the messages of its folder, as the
	 * rest of it couldn't be loaded. */
	partial = $state('');
	/** Asks for the rest of the open conversation again. */
	async restOfThread() {
		const it = this.item(this.openId);
		if (it) await this.#loadThread(it);
	}
	async #loadThread(it: Item) {
		if (!this.prefs.threads) return;
		try {
			const asked = ++this.#clock;
			const res = await api<{ messages: Summary[] }>('/api/mail/thread?id=' + encodeURIComponent(it.latest.id));
			if (this.partial === it.id) this.partial = '';
			if (this.openId !== it.id) return;
			// What's being read stays open when something newer joins it.
			this.expanded.add(it.latest.id);
			this.#threads.set(it.id, this.#current(res.messages ?? [], asked, true));
			const last = this.conversation(it.id)?.msgs.at(-1);
			if (last) void this.load(last.id);
		} catch {
			// The folder's own messages are shown, or what was loaded before.
			if (this.openId === it.id && !this.#threads.has(it.id)) this.partial = it.id;
		}
	}

	/** Puts the messages of a conversation in the trash that a later one
	 * quotes completely, as Outlook's Clean Up Conversation. */
	async cleanUp(id: string) {
		const own = (this.conversation(id)?.msgs ?? []).filter((m) => !['drafts', 'trash', 'junk'].includes(m.mailboxRole));
		await Promise.all(own.map((m) => this.load(m.id)));
		const { redundant } = await import('./cleanup');
		const gone = redundant(own.map((m) => ({ ...this.full.get(m.id), ...m })).filter((m): m is Message => 'body' in m && !!m.body));
		if (!gone.length) return this.notify(t('m.t.cleanNone'));
		const ids = new Set(gone.map((m) => m.id));
		const thread = this.#threads.get(id);
		const without = (l: Summary[]) => l.filter((m) => !ids.has(m.id));
		this.messages = without(this.messages);
		if (thread) this.#threads.set(id, without(thread));
		try {
			const moved = await this.#act([...ids], 'trash');
			this.notify(t('m.t.cleaned', { n: ids.size }), async () => {
				const byBox = new Map<string, string[]>();
				for (const m of gone) byBox.set(m.mailboxId, [...(byBox.get(m.mailboxId) ?? []), moved[m.id] ?? m.id]);
				try {
					await Promise.all([...byBox].map(([box, list]) => this.#act(list, 'move', box)));
				} catch (e) {
					this.#failed(e);
				}
				this.#reread(id);
			});
		} catch (e) {
			this.#failed(e);
		}
		this.#reread(id);
	}
	/** The list anew, and the open conversation with it. */
	#reread(id: string) {
		this.refreshSoon(400);
		const it = this.openId === id ? this.item(id) : null;
		if (it) void this.#loadThread(it);
	}

	/** The conversation with this ID, or with a message of this ID: a
	 * notification of new mail names the message. */
	itemFor(id: string): Item | null {
		return this.item(id) ?? this.items.find((i) => i.msgs.some((m) => m.id === id)) ?? null;
	}

	/** Opens a conversation. Opening one from the list adds a history entry;
	 * switching from one to the next replaces it. */
	/** Keeps the search in the box among the recent ones, newest first. */
	rememberSearch() {
		const q = this.search.trim();
		if (!q) return;
		const list = [q, ...(this.prefs.recentSearches ?? []).filter((x) => x !== q)].slice(0, 8);
		if (list.join('\n') !== (this.prefs.recentSearches ?? []).join('\n')) this.setPref('recentSearches', list);
	}

	/** Opens messages that aren't in the list, by their IDs: further back
	 * than it has loaded, or in a window of their own. */
	async openAlone(ids: string[], quiet = false): Promise<boolean> {
		const where = this.folder + this.account + this.view;
		const got = await Promise.allSettled(ids.map((id) => this.fetchMessage(id)));
		const msgs = got.flatMap((r) => (r.status === 'fulfilled' ? [r.value as Summary] : [])).sort((a, b) => +new Date(a.date) - +new Date(b.date));
		if (!msgs.length || (quiet && (this.openId || where !== this.folder + this.account + this.view))) return !!this.openId;
		const latest = msgs[msgs.length - 1];
		const id = this.prefs.threads ? latest.threadId : latest.id;
		this.opened = { id, msgs, latest };
		this.open(id, false);
		return true;
	}

	/** Opens a conversation in a window of its own, as Outlook does. */
	openWindow(id: string) {
		const it = this.item(id);
		if (!it || it.latest.mailboxRole === 'drafts') return;
		const q = new URLSearchParams({ window: '1' });
		for (const m of it.msgs.slice(-20)) q.append('open', m.id);
		const w = Math.min(900, screen.availWidth);
		const h = Math.min(820, screen.availHeight);
		window.open('/mail?' + q, '_blank', `popup,width=${w},height=${h},left=${Math.round((screen.availWidth - w) / 2)},top=${Math.round((screen.availHeight - h) / 3)}`);
	}

	open(id: string, push = !this.openId) {
		const it = this.item(id);
		if (!it) return;
		this.rememberSearch();
		// A draft opens in the compose window, to finish writing it.
		if (it.latest.mailboxRole === 'drafts') {
			this.editDraft(it.latest);
			return;
		}
		this.#push ||= push;
		this.openId = this.cursorId = id;
		this.opened = it;
		const unseen = it.msgs.filter((m) => !m.seen);
		// What was unread stays open while it's read.
		if (it.msgs.length > 1) for (const m of unseen) this.expanded.add(m.id);
		// What a search found opens, wherever in its conversation it is.
		if (this.shown) for (const m of it.msgs.slice(-10)) this.expanded.add(m.id);
		// The newest message, and unread ones, open expanded: load them.
		for (const m of it.msgs) if (m === it.latest || !m.seen || this.expanded.has(m.id)) this.load(m.id);
		// The rest of the conversation comes once the message itself is here.
		void this.load(it.latest.id).then(() => {
			if (this.openId === id) void this.#loadThread(it);
			// The ones above and below are likely next; the one below first.
			const i = this.items.findIndex((x) => x.id === id);
			if (i > 0) this.warm(this.items[i - 1].id);
			if (i >= 0) this.warm(this.items[i + 1]?.id);
		});
		// Read at once, after a few seconds of reading (if it's still open), or never, as set.
		clearTimeout(this.#readTimer);
		const wait = this.prefs.markRead ?? 0;
		const ids = unseen.map((m) => m.id);
		if (ids.length && wait === 0) this.setSeen(ids, true, false);
		else if (ids.length && wait > 0) this.#readTimer = setTimeout(() => this.openId === id && this.setSeen(ids, true, false), wait * 1000);
	}
	#readTimer: ReturnType<typeof setTimeout> | undefined;

	// ─── Calendar ──────────────────────────────────────────

	/** Mail, or the calendar. */
	view = $state<'mail' | 'calendar' | 'files' | 'contacts'>('mail');
	/** A new event to open in the calendar, prefilled from the address. */
	newEvent = $state<{ title: string; attendees: string[]; room: string; description?: string; start?: Date; allDay?: boolean } | null>(null);
	/** Push notifications on this device (Settings). */
	push = $state<PushState>('unsupported');
	calendars = $state<CalendarInfo[]>([]);
	/** The day the calendar is at. */
	calDate = $state(new Date(new Date().setHours(0, 0, 0, 0)));
	/** The open calendar's keyboard shortcuts. */
	calKeys: ((e: KeyboardEvent) => void) | null = null;
	/** Events on their way out, which Undo still brings back. */
	removing = $state<{ id: string; occurrence?: string; scope: SeriesScope; done?: boolean; steps?: string[] }[]>([]);
	/** Calendars the user switched off, kept on this device. */
	hiddenCalendars = new SvelteSet<string>(typeof localStorage === 'undefined' ? [] : JSON.parse(localStorage.getItem('petrel-hidden-calendars') || '[]'));

	/** The colour conditional formatting gives a conversation, if any: the
	 * first rule one of its messages matches. */
	highlight(it: { msgs: Summary[] }): string | undefined {
		const rules = this.prefs.highlights;
		if (!rules?.length) return undefined;
		const mine = this.mine;
		for (const r of rules) {
			const from = r.from?.trim().toLowerCase(), subject = r.subject?.trim().toLowerCase();
			if (!from && !subject && !r.toMe) continue;
			const hit = it.msgs.some(
				(m) =>
					(!from || m.from.some((a) => a.email.toLowerCase().includes(from) || (a.name ?? '').toLowerCase().includes(from))) &&
					(!subject || m.subject.toLowerCase().includes(subject)) &&
					(!r.toMe || m.to.some((a) => mine.has(a.email.toLowerCase())))
			);
			if (hit) return r.color;
		}
		return undefined;
	}

	/** My addresses: every mailbox's and every identity's. */
	get mine(): Set<string> {
		return new Set([...this.accounts.map((a) => a.email.toLowerCase()), ...this.identities.map((i) => i.email.toLowerCase())]);
	}

	/**
	 * "Create event" from a message, as in Gmail and Outlook: its subject,
	 * everyone on it but me, its text with a link back to it, and the first
	 * date (and time) its subject or text names.
	 */
	eventFrom(m: Summary) {
		const mine = new Set([...this.accounts.map((a) => a.email.toLowerCase()), ...this.identities.map((i) => i.email.toLowerCase())]);
		const people = [...m.from, ...m.to, ...m.cc].map((a) => a.email.toLowerCase()).filter((e, i, all) => e && !mine.has(e) && all.indexOf(e) === i);
		const html = this.full.get(m.id)?.body.html ?? '';
		let text = m.preview;
		if (html) {
			const doc = new DOMParser().parseFromString(html, 'text/html');
			doc.querySelectorAll('style, script, blockquote').forEach((n) => n.remove());
			doc.querySelectorAll('br').forEach((n) => n.replaceWith('\n'));
			doc.querySelectorAll('p, div, li, tr, h1, h2, h3, h4').forEach((n) => n.append('\n'));
			text = doc.body.textContent ?? '';
		}
		const when = findWhen(`${m.subject}\n${text}`);
		const body = text.replace(/[ \t]+/g, ' ').replace(/ ?\n ?/g, '\n').replace(/\n{3,}/g, '\n\n').trim();
		this.newEvent = {
			title: m.subject.replace(/^((re|fwd?|aw|wg)\s*:\s*)+/i, '').slice(0, 200),
			attendees: people.slice(0, 100),
			room: '',
			description: `${body.length > 2000 ? body.slice(0, 2000) + '…' : body}\n\n${t('m.r.fromMail')}: ${location.origin}/mail?open=${encodeURIComponent(m.id)}`.trim(),
			start: when?.start,
			allDay: !!when && !when.timed
		};
		if (this.view !== 'calendar') this.showCalendar();
	}

	/** Every attachment, as Outlook's Files. */
	showFiles() {
		this.#push = true;
		this.view = 'files';
		this.openId = null;
		this.ui.drawer = false;
	}

	// ─── Contacts ──────────────────────────────────────────

	/** The person open in Contacts, by address. */
	person = $state('');
	/** What Contacts is searched for. */
	peopleSearch = $state('');
	people = $state<Contact[]>([]);
	peopleLoaded = $state(false);
	/** Contacts on their way out, which Undo still brings back. */
	leaving = new SvelteSet<string>();
	/** The open view's own keyboard shortcuts; true when it used the key. */
	viewKeys: ((e: KeyboardEvent) => boolean) | null = null;

	showContacts(person = '', search = '') {
		this.#push = true;
		this.view = 'contacts';
		this.person = person;
		this.peopleSearch = search;
		this.openId = null;
		this.ui.drawer = false;
	}

	/** Opens someone in Contacts, or closes them with ''. */
	openPerson(email: string, push = true) {
		if (email === this.person) return;
		this.#push = push;
		this.person = email;
	}

	/** The saved contacts, and the people learned from mail. */
	async loadPeople() {
		try {
			const r = await this.findPeople('');
			this.people = [...r.saved, ...r.learned];
			this.peopleLoaded = true;
		} catch (err) {
			this.#failed(err);
		}
	}

	findPeople(q: string) {
		return api<{ saved: Contact[]; learned: Contact[]; directory: { name?: string; email: string }[] }>('/api/contacts/list?q=' + encodeURIComponent(q));
	}

	/** Another contact has one of these addresses: the server says whose. */
	taken(c: Contact, was = ''): boolean {
		return this.holders(c, was).length > 0;
	}
	/** The other contacts that have one of these addresses. */
	holders(c: Contact, was = ''): Contact[] {
		const mine = [c.email, ...(c.others ?? [])].map((e) => e.trim().toLowerCase());
		return this.people.filter((p) => p.saved && p.email !== was && [p.email, ...(p.others ?? [])].some((e) => mine.includes(e.toLowerCase())));
	}
	#peopleSaves: Promise<unknown> = Promise.resolve();
	/** Saves a contact, shown at once; was is their address before, when it
	 * changed. It throws what's wrong with it, and all is as it was. */
	async savePerson(c: Contact, was = '', isNew = false) {
		const { email, name, phone, company, notes, groups, others = [], birthday = '', more = { phones: [], title: '', address: '', website: '' } } = c;
		const main = email.trim().toLowerCase();
		const now: Contact = { ...c, email: main, name: name.trim(), saved: true };
		const those = new Set([main, was, ...others.map((e) => e.toLowerCase())]);
		const gone = this.people.filter((p) => those.has(p.email));
		const sure = !this.taken(c, was);
		if (sure) this.people = [now, ...this.people.filter((p) => !those.has(p.email))];
		try {
			const save = this.#peopleSaves.then(() => post('/api/contacts/list', { was, email, name, phone, company, notes, groups, others, birthday, more, isNew }));
			this.#peopleSaves = save.catch(() => {});
			await save;
		} catch (err) {
			if (sure) this.people = [...gone, ...this.people.filter((p) => !those.has(p.email))];
			throw err;
		}
		for (const key of [...this.#cards.keys()]) if ([email, ...others].some((e) => key.endsWith(' ' + e.toLowerCase()))) this.#cards.delete(key);
		await this.loadPeople();
	}

	/** Makes one contact of several, the first one's address staying the
	 * main one. Undo puts each back as it was. */
	async mergePeople(list: Contact[]) {
		const before = $state.snapshot(list) as Contact[];
		try {
			await post('/api/contacts/merge', { emails: before.map((c) => c.email) });
			this.#cards.clear();
			await this.loadPeople();
			this.notify(t('acc.c.merged', { n: before.length }), async () => {
				try {
					// The first gives the others' addresses back.
					for (const c of before) await this.savePerson(c);
				} catch (err) {
					this.#failed(err);
					void this.loadPeople();
				}
			});
			return true;
		} catch (err) {
			this.#failed(err);
			return false;
		}
	}

	removePeople(emails: string[], said: string) {
		for (const e of emails) this.leaving.add(e);
		const back = () => emails.forEach((e) => this.leaving.delete(e));
		this.#later(
			said,
			async () => {
				await post('/api/contacts/change', { emails, remove: true }, true);
				for (const key of [...this.#cards.keys()]) if (emails.some((e) => key.endsWith(' ' + e))) this.#cards.delete(key);
				this.people = this.people.filter((p) => !emails.includes(p.email));
				back();
			},
			back
		);
	}

	/** Puts people in a group, or takes them out of it. */
	async groupPeople(emails: string[], group: string, on: boolean) {
		const those = new Set(emails);
		const others = (p: Contact) => (p.groups ?? []).filter((g) => g.toLowerCase() !== group.toLowerCase());
		this.people = this.people.map((p) => (those.has(p.email) ? { ...p, groups: on ? [...others(p), group] : others(p) } : p));
		try {
			await post('/api/contacts/change', on ? { emails, add: group } : { emails, drop: group });
			await this.loadPeople();
		} catch (err) {
			await this.loadPeople();
			this.#failed(err);
		}
	}

	/** Renames a contact group, or removes it, its people staying. */
	async renameGroup(name: string, to: string): Promise<boolean> {
		const is = (g: string, x: string) => g.toLowerCase() === x.toLowerCase();
		this.people = this.people.map((p) => (p.groups?.some((g) => is(g, name)) ? { ...p, groups: [...p.groups.filter((g) => !is(g, name) && !is(g, to)), ...(to ? [to] : [])] } : p));
		try {
			await post('/api/contacts/group', { name, to });
			await this.loadPeople();
			return true;
		} catch (err) {
			await this.loadPeople();
			this.#failed(err);
			return false;
		}
	}

	/** Adds the people in a file: vCards, or Gmail's or Outlook's CSV. */
	async importPeople(file: File) {
		const body = new FormData();
		body.append('file', file);
		try {
			const res = await fetch('/api/contacts/import', { method: 'POST', body, headers: { accept: 'application/json' } });
			const r = await res.json().catch(() => ({}));
			if (!res.ok) throw new Error(r.message || r.error || res.statusText);
			this.notify(t('acc.c.imported', { n: r.n }));
			await this.loadPeople();
		} catch (err) {
			this.notify((err as Error).message, undefined, true);
		}
	}

	/** The latest mail from and to someone, in every folder. */
	async mailWith(emails: string[]): Promise<Summary[]> {
		const ask = (q: string) => api<{ messages: Summary[] }>('/api/mail/messages?' + new URLSearchParams({ mailbox: 'all', account: 'all', limit: '8', q }));
		const found = (await Promise.all(emails.slice(0, 4).flatMap((e) => [ask(`from:${e}`), ask(`to:${e}`)]))).flatMap((r) => r.messages);
		const byId = new Map(found.filter((m) => m.mailboxRole !== 'trash' && m.mailboxRole !== 'junk').map((m) => [m.id, m]));
		return [...byId.values()].sort((a, b) => +new Date(b.date) - +new Date(a.date)).slice(0, 8);
	}

	/** Goes to a message, in its folder. */
	async showMessage(m: Summary) {
		const folder = ['inbox', 'sent', 'archive', 'drafts'].includes(m.mailboxRole) ? m.mailboxRole : m.mailboxId;
		await goto(`/mail?folder=${encodeURIComponent(folder)}&account=${m.accountId}&open=${encodeURIComponent(m.id)}`);
		this.fromURL(new URL(location.href));
	}

	/** After a reload: what the page before did as it closed may have reached
	 * the server only after the lists shown now were read. */
	afterClosing() {
		const at = Number(sessionStorage.getItem('petrel-closing'));
		sessionStorage.removeItem('petrel-closing');
		if (Date.now() - at > 10_000) return;
		setTimeout(() => {
			if (this.peopleLoaded) void this.loadPeople();
			if (!this.accounts.length) return;
			this.eventsChanged++;
			void this.loadTasks();
		}, 1500);
	}

	/** Does something once the time to undo it has passed, or the page closes. */
	#later(said: string, run: () => Promise<unknown>, undo: () => void) {
		let settled = false;
		const go = async () => {
			if (settled) return;
			settled = true;
			clearTimeout(timer);
			removeEventListener('pagehide', closing);
			try {
				await run();
			} catch (err) {
				undo();
				this.#failed(err);
			}
		};
		const closing = () => {
			sessionStorage.setItem('petrel-closing', String(Date.now()));
			void go();
		};
		const timer = setTimeout(go, 6500);
		addEventListener('pagehide', closing);
		this.notify(said, () => {
			if (settled) return;
			settled = true;
			clearTimeout(timer);
			removeEventListener('pagehide', closing);
			undo();
		});
	}

	/** Messages with attachments in every folder, newest first, for Files. */
	attachmentMessages(offset = 0) {
		const p = new URLSearchParams({ mailbox: 'all', attachments: 'true', limit: '100', offset: String(offset), account: String(this.account) });
		return api<{ messages: Summary[]; total: number; errors: string[] }>('/api/mail/messages?' + p);
	}

	/** A whole message, without opening it. */
	async fetchMessage(id: string): Promise<Message> {
		return this.full.get(id) ?? this.#fetch(id, true);
	}

	// Messages on their way, and those fetched but not opened yet.
	#coming = new Map<string, Promise<Message>>();
	#peeked = new Set<string>();
	#fetch(id: string, peek: boolean): Promise<Message> {
		let p = this.#coming.get(id);
		if (!p) {
			if (peek) this.#peeked.add(id);
			p = api<Message>('/api/mail/message?id=' + encodeURIComponent(id) + (peek ? '&peek=true' : ''))
				.then((m) => {
					this.full.set(id, m);
					return m;
				})
				.catch((e) => {
					this.#peeked.delete(id);
					throw e;
				})
				.finally(() => this.#coming.delete(id));
			this.#coming.set(id, p);
		}
		return p;
	}

	// ─── Ahead of the reader ───────────────────────────────

	// Lists and messages likely to be opened next are fetched before they
	// are, one at a time: a mail server answers one question after another,
	// and the reader's own shouldn't have to wait for more than one.
	#ahead: (() => Promise<unknown>)[] = [];
	#aheadBusy = false;
	#next(job: () => Promise<unknown>) {
		if (typeof navigator !== 'undefined' && (navigator as { connection?: { saveData?: boolean } }).connection?.saveData) return;
		this.#ahead = [job, ...this.#ahead].slice(0, 4);
		if (!this.#aheadBusy) void this.#runAhead();
	}
	async #runAhead() {
		this.#aheadBusy = true;
		for (let job = this.#ahead.shift(); job; job = this.#ahead.shift()) await job().catch(() => {});
		this.#aheadBusy = false;
	}

	/** Fetches a conversation's newest message, likely to be opened next. */
	warm(id: string | null | undefined) {
		const m = this.item(id ?? null)?.latest;
		if (!m || m.mailboxRole === 'drafts' || (m.size ?? 0) > 1_000_000) return;
		this.#next(async () => {
			if (this.full.has(m.id) || this.#coming.has(m.id)) return;
			await this.#fetch(m.id, true);
			// The oldest of those nobody opened make room.
			if (this.#peeked.size > 150) {
				const old = this.#peeked.values().next().value!;
				this.#peeked.delete(old);
				this.full.delete(old);
			}
		});
	}

	/** Fetches the list of a folder or tab the pointer rests on. */
	warmList(at: { folder?: string; account?: 'all' | number; tab?: Category }) {
		const query = this.query(0, 50, { ...at, search: '' });
		if (query === this.#listQuery || this.#lists.has(query)) return;
		this.#next(async () => {
			if (query === this.#listQuery || this.#lists.has(query)) return;
			const asked = ++this.#clock;
			const res = await api<{ messages: Summary[]; pinned?: Summary[]; total: number; next: number; errors: string[] }>('/api/mail/messages?' + query);
			res.messages = this.#current(res.messages, asked);
			if (query === this.#listQuery || this.#lists.has(query) || res.errors.length) return;
			const extra = (res.pinned ?? []).filter((p) => !res.messages.some((m) => m.id === p.id));
			this.#keepList(query, { messages: [...extra, ...res.messages], total: res.total, passed: res.next - res.messages.length, extra: extra.length, hasMore: res.next < res.total && res.next > 0, served: res.messages.map((m) => m.id) });
		});
	}

	showCalendar() {
		this.#push = true;
		this.view = 'calendar';
		this.openId = null;
		this.ui.drawer = false;
	}

	toggleCalendar(id: string) {
		if (this.hiddenCalendars.has(id)) this.hiddenCalendars.delete(id);
		else this.hiddenCalendars.add(id);
		localStorage.setItem('petrel-hidden-calendars', JSON.stringify([...this.hiddenCalendars]));
	}

	/** How a calendar looks here: its colour, and its name where the server
	 * doesn't take a new one. Nothing left of it is no look at all. */
	#look(id: string, patch: { name?: string; color?: string } | null) {
		const { [id]: was, ...rest } = this.prefs.calendars ?? {};
		const look = patch && Object.fromEntries(Object.entries({ ...was, ...patch }).filter(([, v]) => v));
		this.setPref('calendars', look && Object.keys(look).length ? { ...rest, [id]: look } : rest);
		// The server gives events their calendar's colour, so it has to know.
		return this.#sendPrefs();
	}

	/** Fixes the colours calendars have now, before their order changes. */
	#keepColors(more: Record<string, string> = {}) {
		const looks = { ...this.prefs.calendars };
		for (const [id, color] of [...this.#calServed.filter((c) => !c.kept).map((c) => [c.id, c.color]), ...Object.entries(more)]) looks[id] = { ...looks[id], color };
		this.setPref('calendars', looks);
		return this.#sendPrefs();
	}

	/** The calendars as the server last had them, and what is being done to
	 * them: that shows at once, also in a list from before. */
	#calServed: CalendarInfo[] = [];
	#calEdits = new Map<number, (l: CalendarInfo[]) => CalendarInfo[]>();
	#calEdit = 0;
	/** Calendars being made: there to see, but not to use yet. */
	calendarsNew = $state<{ key: number; account: number; name: string; color: string }[]>([]);
	/** Calendars deleted or left: their events and tasks are gone at once. */
	calendarsGone = new SvelteSet<string>();
	#gotCalendars(list: CalendarInfo[]) {
		this.#calServed = list;
		this.calendars = [...this.#calEdits.values()].reduce((l, edit) => edit(l), list);
		// One that is there after all, such as one made anew.
		for (const c of this.calendars) this.calendarsGone.delete(c.id);
	}
	/** Changes the calendars, one after the other. It shows at once, and goes
	 * back if the server says no. Answers whether it worked. */
	async #calendarOp(edit: (l: CalendarInfo[]) => CalendarInfo[], run: (closing: boolean) => Promise<void>): Promise<boolean> {
		const n = ++this.#calEdit;
		this.#calEdits.set(n, edit);
		this.calendars = edit(this.calendars);
		try {
			await inTurn(['calendars'], async (closing) => {
				await run(closing);
				// It's done, also when the new list doesn't come.
				await this.loadCalendars().catch(() => (this.#calServed = edit(this.#calServed)));
				this.#calEdits.delete(n);
				this.#gotCalendars(this.#calServed);
			});
			return true;
		} catch (e) {
			this.#calEdits.delete(n);
			this.#gotCalendars(this.#calServed);
			this.#failed(e);
			return false;
		}
	}
	#freeColor() {
		const used = [...this.calendars, ...this.calendarsNew, ...this.feeds].map((c) => c.color.toLowerCase());
		return CAL_COLORS.find((c) => !used.includes(c)) ?? CAL_COLORS[0];
	}

	async addCalendar(account: number, name: string): Promise<boolean> {
		// Colours not chosen go by the order of the calendars: the others
		// keep theirs, and the new one gets one that's free.
		const color = this.#freeColor();
		const key = ++this.#calEdit;
		this.calendarsNew = [...this.calendarsNew, { key, account, name, color }];
		try {
			return await this.#calendarOp((l) => l, async (closing) => {
				const { id, kept } = await post<{ id: string; kept: boolean }>('/api/cal/calendars', { account, name, color }, closing);
				this.calendarsGone.delete(id);
				await this.#keepColors(kept ? {} : { [id]: color });
			});
		} finally {
			this.calendarsNew = this.calendarsNew.filter((c) => c.key !== key);
		}
	}

	renameCalendar(c: CalendarInfo, name: string): Promise<boolean> {
		return this.#calendarOp((l) => l.map((x) => (x.id === c.id ? { ...x, name } : x)), async (closing) => {
			const { kept } = await post<{ kept: boolean }>('/api/cal/calendars', { calendar: c.id, name }, closing);
			await this.#keepColors();
			await this.#look(c.id, { name: kept ? '' : name });
		});
	}

	async colorCalendar(c: CalendarInfo, color: string) {
		const done = await this.#calendarOp((l) => l.map((x) => (x.id === c.id ? { ...x, color } : x)), async (closing) => {
			// On the server other apps see it too; else it is Petrel's.
			const { kept } = await post<{ kept: boolean }>('/api/cal/calendars', { calendar: c.id, color }, closing);
			await this.#look(c.id, { color: kept ? '' : color });
		});
		if (done) this.calendarTurn++;
	}

	async deleteCalendar(c: CalendarInfo) {
		this.calendarsGone.add(c.id);
		const done = await this.#calendarOp((l) => l.filter((x) => x.id !== c.id), async (closing) => {
			await post('/api/cal/calendars', { calendar: c.id, remove: true }, closing);
			await this.#keepColors();
			await this.#look(c.id, null);
		});
		if (!done) return;
		if (this.hiddenCalendars.has(c.id)) this.toggleCalendar(c.id);
		this.calendarTurn++;
		void this.loadTasks();
		this.notify(t('cal.manage.removed', { x: c.name }));
	}

	/** Events in the colours their calendars have now: the server may have
	 * sent them before those changed. One with a colour of its own keeps it. */
	inColor(list: CalEvent[]): CalEvent[] {
		const colors = new Map([...this.calendars, ...this.feeds].map((c) => [c.id, c.color]));
		return list.map((e) => {
			const color = e.tint ? undefined : colors.get(e.calendar);
			return color && color !== e.color ? { ...e, color } : e;
		});
	}

	/** Shows one calendar and hides the others, or shows them all again. */
	onlyCalendar(id: string) {
		const all = [...this.calendars.map((c) => c.id), ...this.feeds.map((f) => f.id), 'birthdays', 'holidays', 'tasks'];
		const alone = all.every((x) => this.hiddenCalendars.has(x) === (x !== id));
		for (const x of all) if (this.hiddenCalendars.has(x) !== (!alone && x !== id)) this.toggleCalendar(x);
	}

	/** Calendars subscribed to by address, and those out of reach now. */
	feeds = $state<Feed[]>([]);
	feedsFailed = new SvelteSet<string>();

	#feedsServed: Feed[] = [];
	#feedEdits = new Map<number, (l: Feed[]) => Feed[]>();
	#gotFeeds(list: Feed[]) {
		this.#feedsServed = list;
		this.feeds = [...this.#feedEdits.values()].reduce((l, edit) => edit(l), list);
		for (const f of this.feeds) this.calendarsGone.delete(f.id);
	}

	/** Subscribes to a calendar, changes how it looks, or leaves it: the last
	 * two show at once. */
	async saveFeed(f: { id?: string; url?: string; name?: string; color?: string; remove?: boolean }): Promise<boolean> {
		if (!f.id) f = { ...f, color: this.#freeColor() };
		const n = ++this.#calEdit;
		const was = this.feeds.find((x) => x.id === f.id)?.name ?? '';
		if (f.id) {
			const look = { ...(f.name && { name: f.name }), ...(f.color && { color: f.color }) };
			const edit = (l: Feed[]) => (f.remove ? l.filter((x) => x.id !== f.id) : l.map((x) => (x.id === f.id ? { ...x, ...look } : x)));
			if (f.remove) this.calendarsGone.add(f.id);
			this.#feedEdits.set(n, edit);
			this.feeds = edit(this.feeds);
		}
		try {
			await inTurn(['feeds'], async (closing) => {
				const before = this.#feedsServed;
				const list = await post<Feed[]>('/api/cal/feeds', f, closing);
				this.#feedEdits.delete(n);
				this.#gotFeeds(list);
				const now = f.id ? undefined : list.find((x) => !before.some((y) => y.id === x.id));
				if (now) this.notify(t('cal.feed.added', { x: now.name }));
			});
			if (f.remove && this.hiddenCalendars.has(f.id!)) this.toggleCalendar(f.id!);
			this.calendarTurn++;
			if (f.remove) this.notify(t('cal.feed.removed', { x: was }));
			return true;
		} catch (e) {
			this.#feedEdits.delete(n);
			this.#gotFeeds(this.#feedsServed);
			this.#failed(e);
			return false;
		}
	}

	async loadFeedEvents(from: Date, to: Date): Promise<CalEvent[]> {
		if (!this.feeds.length) return [];
		const res = await api<{ events: CalEvent[]; failed: string[] }>(`/api/cal/feeds/events?from=${encodeURIComponent(from.toISOString())}&to=${encodeURIComponent(to.toISOString())}`);
		this.feedsFailed.clear();
		for (const id of res.failed) this.feedsFailed.add(id);
		return this.#localDays(res.events);
	}

	async loadCalendars() {
		void api<Feed[]>('/api/cal/feeds').then(
			(f) => {
				const first = !this.feeds.length && f.length;
				this.#gotFeeds(f);
				if (first) this.calendarTurn++; // their events, too
			},
			() => {}
		);
		await this.#newest('calendars', () => api<CalendarInfo[]>('/api/cal/calendars'), (l) => this.#gotCalendars(l));
	}

	/** Who one of my calendars is shared with (keel). */
	calendarShares(calendar: string) {
		return api<CalendarShare[]>(`/api/cal/shares?calendar=${encodeURIComponent(calendar)}`);
	}

	/** Shares a calendar, changes what they may do, or ends the share. */
	shareCalendar(calendar: string, email: string, write: boolean, remove = false) {
		return post<{ ok: boolean }>('/api/cal/shares', { calendar, email, write, remove });
	}

	/** Profile cards from keel's company directory, per account and address (one request each). */
	#cards = new Map<string, Promise<ProfileCard>>();
	/** Saves someone from a message to the address book. */
	async addContact(c: { email: string; name: string; company?: string; phone?: string }): Promise<boolean> {
		try {
			await post('/api/mail/contacts', c);
			for (const [key, p] of this.#cards) if (key.endsWith(' ' + c.email.toLowerCase())) this.#cards.set(key, p.then((x) => ({ ...x, saved: true, contact: { email: c.email, name: c.name, phone: c.phone ?? '', company: c.company ?? '', notes: '', groups: [], saved: true, uses: 0 } })));
			this.notify(t('card.added', { x: c.name || c.email }));
			return true;
		} catch (err) {
			this.#failed(err);
			return false;
		}
	}

	card(accountId: number, address: string): Promise<ProfileCard> {
		const key = accountId + ' ' + address.toLowerCase();
		let p = this.#cards.get(key);
		if (!p) {
			p = post<ProfileCard>('/api/people', { account: accountId, address }).catch(() => {
				this.#cards.delete(key);
				return { found: false };
			});
			this.#cards.set(key, p);
		}
		return p;
	}

	/** The video call of an event in keel Chat (made once per event). */
	async meeting(m: { calendar: string; uid: string; title: string; start: string; end: string; attendees: string[]; room?: string }): Promise<{ callUrl: string; chatUrl: string } | null> {
		try {
			return await post<{ callUrl: string; chatUrl: string }>('/api/cal/meeting', m);
		} catch (err) {
			// No keel Chat in the workspace: its calendars stop offering calls.
			if ((err as { status?: number }).status === 409) {
				const account = this.calendars.find((c) => c.id === m.calendar)?.account;
				this.#gotCalendars(this.#calServed.map((c) => (c.account === account ? { ...c, meetings: false } : c)));
			}
			this.#failed(err);
			return null;
		}
	}

	/** Rooms and equipment the calendar's account can book. */
	rooms(calendar: string) {
		return api<Room[]>(`/api/cal/rooms?calendar=${encodeURIComponent(calendar)}`).catch(() => [] as Room[]);
	}

	/** When colleagues and rooms are busy (keel and other servers with RFC 6638). */
	freeBusy(calendar: string, emails: string[], from: Date, to: Date) {
		return post<Record<string, Busy[]>>('/api/cal/freebusy', { calendar, emails, from: from.toISOString(), to: to.toISOString() });
	}

	/** What takes up my own time: not what others share with me, nor what I
	 * declined. */
	async myEvents(from: Date, to: Date) {
		if (!this.calendars.length) await this.loadCalendars();
		const theirs = new Set(this.calendars.filter((c) => c.shared).map((c) => c.id));
		return (await this.loadEvents(from, to)).filter((e) => !e.cancelled && !theirs.has(e.calendar) && !e.attendees?.some((a) => a.status === 'DECLINED' && this.isMe(a.email)));
	}

	async loadEvents(from: Date, to: Date) {
		const list = await api<CalEvent[]>(`/api/cal/events?from=${encodeURIComponent(from.toISOString())}&to=${encodeURIComponent(to.toISOString())}`);
		return this.#localDays(list);
	}

	#localDays(list: CalEvent[]): CalEvent[] {
		// All-day events come as midnight UTC of their dates: here they are
		// those dates' local midnights.
		const local = (s: string) => {
			const d = new Date(s);
			return new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()).toISOString();
		};
		return list.map((e) => ({
			...e,
			...(e.tint && CSS.supports('color', e.tint) ? { color: e.tint } : {}),
			...(e.allDay ? { start: local(e.start), end: local(e.end) } : {})
		}));
	}

	/** Counts what this window changed in the calendars. */
	eventsChanged = $state(0);
	/** When the focus time that is on now ends, or 0. */
	focusUntil = $state(0);

	async saveEvent(e: { id: string; calendar: string; title: string; start: string; end: string; allDay: boolean; location: string; description: string; repeat: string; rule?: RepeatRule; away: boolean; focus?: boolean; show?: 'busy' | 'free'; private?: boolean; tint?: string; reminder?: number; uid?: string; url?: string; files?: EventFile[]; invite?: boolean; attendees?: Person[]; occurrence?: string; scope?: SeriesScope }, undo?: () => void, /** One of several: told its id, it says nothing itself. */ each?: (id: string) => void): Promise<boolean> {
		this.#supersede();
		try {
			const { id, before } = await inTurn(e.id ? ['event ' + e.id] : [], (closing) => post<{ id: string; before?: string }>('/api/cal/event', { ...e, zone: Intl.DateTimeFormat().resolvedOptions().timeZone }, closing));
			if (each) return (each(id), true);
			if (e.uid) this.#made = { uid: e.uid, id };
			// A series is put back as it was, with what differs in it.
			this.notify(t('cal.saved'), undo ?? (before ? () => void this.#restoreSeries(e.id, before, id === e.id ? '' : id) : undefined));
			this.eventsChanged++;
			// A colleague's calendar says nothing about which mailbox is mine.
			const cal = this.calendars.find((c) => c.id === e.calendar);
			if (cal) this.#used(cal.shared ? this.defaultAccount() : cal.account, cal.id);
			return true;
		} catch (err) {
			this.#failed(err);
			return false;
		}
	}

	async #restoreSeries(id: string, before: string, split: string) {
		try {
			await api('/api/cal/event', { method: 'PUT', body: JSON.stringify({ id, before, split }) });
			this.notify(t('cal.undone'));
		} catch (err) {
			this.#failed(err);
		}
		this.eventsChanged++;
		this.calendarTurn++;
	}

	/** The event made last, for Undo. */
	#made: { uid: string; id: string } | null = null;
	async dropEvent(uid: string) {
		if (this.#made?.uid !== uid) return;
		const { id } = this.#made;
		this.#made = null;
		try {
			await post('/api/cal/delete', { id });
			this.notify(t('cal.deleted'));
		} catch (err) {
			this.#failed(err);
		}
		this.eventsChanged++;
		this.calendarTurn++;
	}

	/** Answers an invitation in my calendar; the organizer hears by mail. */
	async answerEvent(id: string, status: 'accepted' | 'tentative' | 'declined', other?: Proposal, note = ''): Promise<boolean> {
		try {
			await post('/api/cal/answer', { id, status, note, other });
			this.notify(other ? t('cal.proposeSent') : note ? t('cal.note.sent') : t(`cal.sent.${status}`));
			return true;
		} catch (err) {
			this.#failed(err);
			return false;
		}
	}

	/** Deletes an event, or some of a series, once Undo has had its time:
	 * invitations are only called off then. */
	removeEvent(e: { id: string; occurrence?: string }, scope: SeriesScope = '', said = t('cal.deleted'), steps: string[] = []) {
		const r = { id: e.id, occurrence: e.occurrence, scope, steps };
		this.removing.push(r);
		const same = (x: { id: string; occurrence?: string; scope: string }) => x.id === r.id && x.occurrence === r.occurrence && x.scope === r.scope;
		const forget = () => (this.removing = this.removing.filter((x) => !same(x)));
		this.#later(
			said,
			async () => {
				// All at once: the page may be closing. A step gone already is fine.
				const rest = Promise.allSettled(steps.map((id) => post('/api/cal/delete', { id }, true)));
				await post('/api/cal/delete', { id: r.id, occurrence: r.occurrence, scope }, true);
				await rest;
				this.eventsChanged++;
				const mine = this.removing.find(same);
				if (mine) mine.done = true;
			},
			forget
		);
	}

	/** Deletes several events as removeEvent does one; of a series only the
	 * ones given. */
	removeEvents(list: { id: string; occurrence?: string; scope?: SeriesScope }[], said: string) {
		const mine: MailStore['removing'] = list.map((e) => ({ id: e.id, occurrence: e.occurrence, scope: e.scope ?? (e.occurrence ? 'this' : ''), steps: [] }));
		this.removing.push(...mine);
		const same = (x: { id: string; occurrence?: string }, y: { id: string; occurrence?: string }) => x.id === y.id && x.occurrence === y.occurrence;
		const waiting = new Set(mine);
		this.#later(
			said,
			async () => {
				// Those of one series are one file on the server: one after the other.
				const files = Map.groupBy(mine, (x) => x.id);
				const all = await Promise.allSettled(
					[...files.values()].map(async (rs) => {
						for (const r of rs) {
							await post('/api/cal/delete', { id: r.id, occurrence: r.occurrence, scope: r.scope }, true);
							waiting.delete(r);
							const x = this.removing.find((y) => same(y, r));
							if (x) x.done = true;
						}
					})
				);
				this.eventsChanged++;
				const no = all.find((x) => x.status === 'rejected');
				if (no) throw no.reason;
			},
			() => (this.removing = this.removing.filter((x) => ![...waiting].some((y) => same(x, y))))
		);
	}

	/** Says where I work on some days, in place of what they said: only then,
	 * or every week from then on. */
	async setWorkplace(list: { day: Date; was?: CalEvent }[], place: WorkPlace, title: string, weekly: boolean) {
		const usual = this.defaultCalendar();
		const own = usual && !usual.shared ? usual : this.calendars.find((c) => !c.shared);
		if (!own) return this.notify(t('cal.noCalendars'), undefined, true);
		const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
		const base = { allDay: true, show: 'free' as const, reminder: -1, zone };
		const back: (() => Promise<unknown>)[] = [];
		try {
			for (const { day, was } of list) {
				const until = new Date(day);
				until.setDate(until.getDate() + 1);
				const scope: SeriesScope = !was?.occurrence ? '' : weekly ? 'following' : 'this';
				const { id, before } = await post<{ id: string; before?: string }>('/api/cal/event', {
					...base, id: was?.id ?? '', calendar: was?.calendar ?? own.id, title, place, scope, occurrence: was?.occurrence,
					start: was?.start ?? day.toISOString(), end: was?.end ?? until.toISOString(),
					location: was?.location ?? '', description: was?.description ?? '', url: was?.url ?? '',
					repeat: weekly ? 'weekly' : (was?.repeat ?? ''), rule: weekly ? undefined : was?.rule
				});
				back.push(() =>
					!was ? post('/api/cal/delete', { id })
					: before ? api('/api/cal/event', { method: 'PUT', body: JSON.stringify({ id: was.id, before, split: id === was.id ? '' : id }) })
					: post('/api/cal/event', { ...base, id, occurrence: was.occurrence, scope, calendar: was.calendar, title: was.title, place: was.place, start: was.start, end: was.end, location: was.location ?? '', description: was.description ?? '', url: was.url ?? '', repeat: was.repeat ?? '', rule: was.rule })
				);
			}
		} catch (err) {
			this.#failed(err);
		}
		const turned = () => (this.eventsChanged++, this.calendarTurn++);
		if (back.length === list.length)
			this.notify(t('cal.wp.saved'), async () => {
				try {
					for (const f of back.reverse()) await f();
					this.notify(t('cal.undone'));
				} catch (err) {
					this.#failed(err);
				}
				turned();
			});
		turned();
	}

	/** Takes copies just made away again. */
	async dropEvents(ids: string[]) {
		try {
			for (const id of ids) await post('/api/cal/delete', { id });
			this.notify(t('cal.undone'));
		} catch (err) {
			this.#failed(err);
		}
		this.eventsChanged++;
		this.calendarTurn++;
	}

	/** Whether an event is one of those being deleted. */
	isRemoved(e: { id: string; calendar?: string; occurrence?: string }) {
		return this.calendarsGone.has(e.calendar ?? '') || this.removing.some((r) => r.steps?.includes(e.id) || r.id === e.id && (!r.scope || !e.occurrence || !r.occurrence || +new Date(e.occurrence) === +new Date(r.occurrence) || (r.scope === 'following' && +new Date(e.occurrence) > +new Date(r.occurrence))));
	}


	/** Events that couldn't be saved, to go on with in the calendar. */
	unsavedEvents = $state.raw<{ ed: unknown; before: string }[]>([]);

	/** Counts what changed the calendars from outside the calendar's view. */
	calendarTurn = $state(0);

	/** Adds the events of a calendar file, or of one attached to a message,
	 * to a calendar. */
	async importEvents(from: Blob | { id: string; part: string }, calendar?: string): Promise<boolean> {
		try {
			if (!this.calendars.length) await this.loadCalendars();
			const own = this.calendars.filter((c) => !c.shared);
			const to = calendar ?? (own.find((c) => c.id === this.defaultCalendar()?.id) ?? own[0])?.id;
			if (!to) throw new Error(t('cal.noCalendars'));
			const q = new URLSearchParams({ calendar: to });
			let body = '';
			if (from instanceof Blob) {
				if (from.size > 10 * 2 ** 20) throw new Error(t('cal.import.big'));
				body = await from.text();
			} else {
				q.set('id', from.id);
				q.set('part', from.part);
			}
			this.notify(t('cal.import.working'), undefined, false, 60_000);
			const r = await api<{ added: number; known: number; failed: number }>(`/api/cal/import?${q}`, { method: 'POST', body });
			this.notify([t('cal.import.done', { n: r.added }), r.known ? t('cal.import.known', { n: r.known }) : '', r.failed ? t('cal.import.failed', { n: r.failed }) : ''].filter(Boolean).join(', '));
			if (r.added) this.calendarTurn++;
			return true;
		} catch (err) {
			this.#failed(err);
			return false;
		}
	}

	/** Shows an invitation changed before the server has answered; what it
	 * returns puts it back. */
	#onInvite(id: string, now: Partial<Invite>): () => void {
		const set = (x: Partial<Invite>) => {
			const m = this.full.get(id);
			if (m?.invite) this.full.set(id, { ...m, invite: { ...m.invite, ...x } });
		};
		const inv = this.full.get(id)?.invite;
		const was = Object.fromEntries((Object.keys(now) as (keyof Invite)[]).map((k) => [k, inv?.[k]])) as Partial<Invite>;
		set(now);
		return () => set(was);
	}

	/** Moves my meeting to the time a guest proposed. */
	async takeProposal(id: string, part: string) {
		const back = this.#onInvite(id, { status: 'ACCEPTED' });
		try {
			await post('/api/cal/proposal', { id, part });
			this.notify(t('cal.takenSaid'));
			this.calendarTurn++;
		} catch (err) {
			back();
			this.#failed(err);
		}
	}

	#taking = new Set<string>();
	/** Brings the calendar up to date with a changed invitation; by itself
	 * when it surely is the organizer's. */
	async takeUpdate(id: string, part: string, asked = false) {
		if (this.#taking.has(id)) return;
		this.#taking.add(id);
		try {
			const { status } = await post<{ status: string }>('/api/cal/update', { id, part });
			this.calendarTurn++;
			const m = this.full.get(id);
			if (m?.invite) this.full.set(id, { ...m, invite: { ...m.invite, taken: true, status: status || m.invite.status } });
		} catch (err) {
			// Not asked for: the card still offers it.
			const m = this.full.get(id);
			if (m?.invite) this.full.set(id, { ...m, invite: { ...m.invite, trusted: false } });
			if (asked) this.#failed(err);
		} finally {
			this.#taking.delete(id);
		}
	}

	/** Takes an event called off in a message out of the calendar. */
	async dropCancelled(id: string, part: string) {
		const back = this.#onInvite(id, { held: false });
		try {
			await post('/api/cal/cancelled', { id, part });
			this.notify(t('cal.dropped'));
			this.calendarTurn++;
		} catch (err) {
			back();
			this.#failed(err);
		}
	}

	/** Answers go out one after the other: the last one given counts. */
	#answers: Promise<unknown> = Promise.resolve();
	/** By message, the answer being sent and the one that surely stands. */
	#answering = new Map<string, { status: string; stands?: string }>();
	/** Answers an invitation in a message, or proposes another time. An answer
	 * shows at once, and goes back if it can't be sent. */
	async respond(id: string, part: string, status: 'accepted' | 'tentative' | 'declined', other?: Proposal, note = ''): Promise<boolean> {
		const set = (x: Partial<Invite>) => {
			const m = this.full.get(id);
			if (m?.invite) this.full.set(id, { ...m, invite: { ...m.invite, ...x } });
		};
		const before = this.#answering.get(id);
		if (!other && !note && before?.status === status) return true; // a double click
		const mine = { status, stands: before ? before.stands : this.full.get(id)?.invite?.status };
		this.#answering.set(id, mine);
		const last = () => this.#answering.get(id) === mine;
		if (!other) set({ status: status.toUpperCase() });
		try {
			const sent = this.#answers.then(() => post('/api/cal/respond', { id, part, status, note, other }));
			this.#answers = sent.catch(() => {});
			await sent;
			this.calendarTurn++;
			const now = this.#answering.get(id);
			if (now) now.stands = status.toUpperCase();
			if (last()) {
				this.notify(other ? t('cal.proposeSent') : note ? t('cal.note.sent') : t(`cal.sent.${status}`));
				set({ status: status.toUpperCase() });
			}
			const inv = this.full.get(id)?.invite;
			set({ taken: inv?.change === 'new' || inv?.taken });
			return true;
		} catch (err) {
			if (last()) set({ status: mine.stands });
			this.#failed(err);
			return false;
		} finally {
			if (last()) this.#answering.delete(id);
		}
	}

	// ─── OpenPGP ───────────────────────────────────────────

	/** The addresses with keys, and whether they're unlocked. */
	pgp = $state<{ keys: string[]; unlocked: boolean }>({ keys: [], unlocked: false });

	async loadPgp() {
		try {
			this.pgp = await api<{ keys: string[]; unlocked: boolean }>('/api/pgp/status');
		} catch {
			/* no keys */
		}
	}

	/** Opens the user's keys, and reads again the messages that needed them. */
	async unlock(passphrase: string): Promise<boolean> {
		try {
			await post('/api/pgp/unlock', { passphrase });
			this.pgp = { ...this.pgp, unlocked: true };
			for (const [id, m] of this.full) if (m.pgp?.locked) (this.full.delete(id), this.load(id));
			return true;
		} catch (e) {
			this.notify((e as Error).message, undefined, true);
			return false;
		}
	}

	/** Which of these addresses Petrel can encrypt to, looking the rest up. */
	recipientKeys(emails: string[]): Promise<Record<string, boolean>> {
		return api<Record<string, boolean>>('/api/pgp/recipients?lookup=1&emails=' + encodeURIComponent(emails.join(',')));
	}

	/** Saves the people in an attached vCard to the address book. */
	async importContacts(id: string, part: string) {
		try {
			const res = await post<{ added: number }>('/api/mail/contacts/attached', { id, part });
			this.notify(res.added ? t('m.r.contactsAdded', { n: res.added }) : t('m.r.contactsNone'));
		} catch (e) {
			this.#failed(e);
		}
	}

	async importKey(id: string, part: string) {
		try {
			const res = await post<{ emails: string[] }>('/api/pgp/keyfile', { id, part });
			this.notify(t('m.pgp.imported', { emails: res.emails.join(', ') }));
		} catch (e) {
			this.#failed(e);
		}
	}

	async load(id: string) {
		try {
			if (!this.full.has(id)) await this.#fetch(id, false);
			// Fetched ahead: the server hears that it's being read now.
			if (this.#peeked.delete(id)) post('/api/mail/opened', { id }).catch(() => {});
			this.failed.delete(id);
		} catch (e) {
			this.failed.set(id, (e as Error).message);
		}
	}
	/** Another try at a message that didn't load. */
	reload(id: string) {
		this.failed.delete(id);
		return this.load(id);
	}

	/** Closes the open conversation; a close the reader asked for adds a
	 * history entry, one that follows from another action replaces it. */
	close(push = true) {
		if (this.solo) return window.close();
		if (this.openId) this.#push ||= push;
		this.openId = null;
		this.opened = null;
	}

	// ─── Actions ───────────────────────────────────────────

	/** Shows a message at the bottom; one with Undo stays a little longer,
	 * or for `ms` when given. */
	notify(msg: string, undo?: () => void, error = false, ms?: number) {
		clearTimeout(this.#toastTimer);
		this.toast = { id: ++this.#seq, msg, undo, error };
		this.#toastTimer = setTimeout(() => (this.toast = null), ms ?? (undo ? 6500 : error ? 7000 : 3500));
	}

	/** Something else is on its way: until its own note comes, the one before
	 * must not offer to undo what isn't the last thing done any more. */
	#supersede() {
		if (this.toast?.undo) this.toast = null;
	}

	/** What was moved lately, the last at the end, each to be undone in turn. */
	#undos: { undo: () => void; said: string; at: number }[] = [];
	/** The IDs messages have since an undo moved them, by those before. */
	#ids = new Map<string, string>();
	#idNow(id: string): string {
		for (let i = 0; i < 20 && this.#ids.has(id); i++) id = this.#ids.get(id)!;
		return id;
	}

	/** Undoes what the note at the bottom offers; without one, the move
	 * before it, up to five minutes back, as Outlook's Ctrl Z does. */
	undoLast() {
		const undo = this.toast?.undo;
		if (undo) {
			this.#undos = this.#undos.filter((u) => u.undo !== undo);
			this.toast = null;
			return undo();
		}
		const last = this.#undos.pop();
		if (!last || last.at < Date.now() - 5 * 60e3) return void (this.#undos = []);
		last.undo();
		this.notify(t('m.t.undone', { x: last.said }));
	}

	/** Says something nobody asked for, such as a reminder: when what is
	 * shown now, an Undo above all, has had its time. */
	announce(msg: string, ms: number) {
		this.#announced.push([msg, ms]);
		if (this.#announced.length === 1) this.#sayNext();
	}
	#announced: [string, number][] = [];
	#sayNext() {
		if (this.toast) return void setTimeout(() => this.#sayNext(), 400);
		const next = this.#announced.shift();
		if (next) this.notify(next[0], undefined, false, next[1]);
		if (this.#announced.length) setTimeout(() => this.#sayNext(), 400);
	}

	/** Says that mail came, n messages, the newest first in list. */
	notifyNews(n: number, list: Summary[]) {
		const m = list[0];
		// It is being read already.
		if (n === 1 && m && this.opened?.msgs.some((x) => x.id === m.id)) return;
		if (n === 1 && m) this.notify(m.subject || t('m.noSubject'), undefined, false, 6500);
		else this.notify(t('m.t.newMails', { n }), undefined, false, 6500);
		if (this.toast) this.toast.news = n === 1 && m ? { who: display(m.from[0]), open: () => void this.showMessage(m) } : { who: '', open: () => this.go('inbox', 'all') };
	}

	idsOf(itemIds: string[]): Summary[] {
		const out: Summary[] = [];
		const byId = new Map(itemIds.length > 1 ? this.items.map((i) => [i.id, i]) : []);
		for (const id of itemIds) {
			const it = byId.get(id) ?? this.item(id);
			if (it) out.push(...it.msgs);
		}
		return out;
	}

	/** Patches messages in the list and in loaded messages. */
	#patch(ids: string[], patch: Partial<Summary>) {
		const set = new Set(ids);
		this.messages = this.messages.map((m) => (set.has(m.id) ? { ...m, ...patch } : m));
		for (const l of this.#lists.values()) l.messages = l.messages.map((m) => (set.has(m.id) ? { ...m, ...patch } : m));
		if (this.opened) this.opened = { ...this.opened, msgs: this.opened.msgs.map((m) => (set.has(m.id) ? { ...m, ...patch } : m)) };
		for (const id of ids) {
			const f = this.full.get(id);
			if (f) this.full.set(id, { ...f, ...patch });
		}
	}

	/** Changes on their way to the server or just there. A list asked for
	 * before they were through still has things as they were: it gets them too,
	 * or a star just set would go out again. */
	#changes: { ids: Map<string, string | undefined>; fix: (m: Summary) => Summary | null; over: number }[] = [];
	#clock = 0;
	/** The folder each message came in: by the time it moves, it has left the
	 * lists. */
	#boxOf = new Map<string, string>();
	#change(ids: string[], action: string, extra: Record<string, unknown>) {
		const k = String(extra.label ?? '');
		const fixes: Record<string, (m: Summary) => Summary> = {
			read: (m) => ({ ...m, seen: true }),
			unread: (m) => ({ ...m, seen: false }),
			flag: (m) => ({ ...m, flagged: true }),
			unflag: (m) => ({ ...m, flagged: false }),
			label: (m) => ({ ...m, keywords: [...new Set([...m.keywords, k])] }),
			unlabel: (m) => ({ ...m, keywords: m.keywords.filter((x) => x !== k) }),
			pin: (m) => ({ ...m, pinned: true }),
			unpin: (m) => ({ ...m, pinned: false })
		};
		const c = { ids: new Map<string, string | undefined>(), fix: fixes[action] ?? (() => null), over: Infinity };
		for (const id of ids) c.ids.set(id, this.#boxOf.get(id));
		if (!fixes[action]) for (const o of this.#changes) if (o.fix({ keywords: [] } as unknown as Summary) === null) for (const id of ids) o.ids.delete(id);
		this.#changes.push(c);
		return c;
	}
	/** An answer asked for at a time, with the changes made since. */
	#current(list: Summary[], asked: number, everywhere = false): Summary[] {
		for (const m of list) this.#boxOf.set(m.id, m.mailboxId);
		const since = this.#changes.filter((c) => c.over > asked);
		if (!since.length) return list;
		return list.flatMap((m) => {
			let now: Summary = m;
			for (const c of since) {
				if (!c.ids.has(m.id)) continue;
				const next = c.fix(now);
				if (next) now = next;
				else if (!everywhere && (c.ids.get(m.id) ?? m.mailboxId) === m.mailboxId) return [];
			}
			return [now];
		});
	}

	async #act(ids: string[], action: string, mailbox?: string, extra: Record<string, unknown> = {}, answer?: (r: Answer) => void): Promise<Record<string, string>> {
		const change = this.#change(ids, action, extra);
		const drop = () => (this.#changes = this.#changes.filter((c) => c !== change));
		try {
			const moved = await this.#send(ids, action, mailbox, extra, answer);
			change.over = ++this.#clock;
			setTimeout(drop, 60_000);
			return moved;
		} catch (e) {
			drop();
			throw e;
		}
	}
	async #send(ids: string[], action: string, mailbox?: string, extra: Record<string, unknown> = {}, answer?: (r: Answer) => void): Promise<Record<string, string>> {
		// What moves leaves the lists kept for later, too.
		if (['archive', 'trash', 'junk', 'inbox', 'delete', 'move', 'snooze', 'report'].includes(action)) {
			const gone = new Set(ids);
			for (const l of this.#lists.values()) l.messages = l.messages.filter((m) => !gone.has(m.id));
		}
		return inTurn(ids, async (closing) => {
			// Mail servers take a few hundred messages at a time.
			const moved: Record<string, string> = {};
			for (let i = 0; i < ids.length; i += 250) {
				const res = await post<Answer>('/api/mail/actions', { ids: ids.slice(i, i + 250), action, mailbox, ...extra }, closing);
				answer?.(res);
				Object.assign(moved, res?.moved);
			}
			return moved;
		});
	}

	setSeen(ids: string[], seen: boolean, refresh = true) {
		const which = new Set(ids);
		const changed = this.messages.filter((m) => which.has(m.id) && m.seen !== seen);
		this.#patch(ids, { seen });
		// Keep the sidebar's counts right until the server's arrive.
		this.accounts = this.accounts.map((a) => ({
			...a,
			mailboxes: a.mailboxes.map((b) => {
				const n = changed.filter((m) => m.mailboxId === b.id).length;
				return n ? { ...b, unread: Math.max(0, b.unread + (seen ? -n : n)) } : b;
			})
		}));
		const counts = { ...this.tabUnread };
		for (const m of changed) {
			const c = (m.category || 'primary') as Category;
			if (m.mailboxRole === 'inbox' && counts[c] !== undefined) counts[c] = Math.max(0, counts[c] + (seen ? -1 : 1));
		}
		this.#tabsToken++; // counts on their way are from before
		this.tabUnread = counts;
		this.#act(ids, seen ? 'read' : 'unread')
			.then(() => refresh && this.refreshSoon(4000))
			.catch((e) => this.#failed(e));
	}

	setFlag(ids: string[], flagged: boolean) {
		this.#patch(ids, { flagged });
		this.#act(ids, flagged ? 'flag' : 'unflag').catch((e) => this.#failed(e));
	}

	/** Stars every conversation, or takes the stars off when all have one. */
	toggleFlags(itemIds: string[]) {
		if (itemIds.length === 1) return this.toggleFlag(itemIds[0]);
		const its = itemIds.map((id) => this.item(id)).filter((i): i is Item => !!i);
		const plain = its.filter((i) => !i.msgs.some((m) => m.flagged));
		if (plain.length) this.setFlag(plain.map((i) => i.latest.id), true);
		else this.setFlag(its.flatMap((i) => i.msgs.filter((m) => m.flagged).map((m) => m.id)), false);
	}

	toggleFlag(itemId: string) {
		const msgs = this.idsOf([itemId]);
		const on = !msgs.some((m) => m.flagged);
		// In a conversation, starring stars the newest message.
		const target = on ? [msgs[msgs.length - 1]] : msgs.filter((m) => m.flagged);
		this.setFlag(target.map((m) => m.id), on);
	}

	/** Leaves a message's mailing list: with one click, by email, or on
	 * the list's own page. */
	/** Sends the read receipt a message asks for, or ignores it: either
	 * way Petrel doesn't ask again. */
	async answerReceipt(id: string, send: boolean) {
		const f = this.full.get(id);
		if (f) this.full.set(id, { ...f, receipt: undefined });
		try {
			await post('/api/mail/receipt', { id, send });
			if (send) this.notify(t('m.r.receiptSent'));
		} catch (e) {
			if (f) this.full.set(id, f);
			this.#failed(e);
		}
	}

	/** The newsletters in the inbox by sender, for Manage subscriptions. */
	subscriptions() {
		return api<Subscription[]>('/api/mail/subscriptions');
	}

	/** Messages whose list is being left, or was. */
	leftList = $state.raw<ReadonlySet<string>>(new Set());

	/** Leaves a message's list; says whether it went (or its page opened). */
	async unsubscribe(m: { id: string; email: string }): Promise<boolean> {
		if (this.leftList.has(m.id)) return true;
		this.leftList = new Set([...this.leftList, m.id]);
		const back = () => (this.leftList = new Set([...this.leftList].filter((x) => x !== m.id)));
		try {
			const res = await post<{ done: boolean; url?: string }>('/api/mail/unsubscribe', { id: m.id });
			if (!res.done) back();
			if (res.done) this.notify(t('m.r.unsubscribed'));
			else if (res.url) {
				// Without noopener here, to tell when the browser blocked it.
				const w = window.open('about:blank', '_blank');
				if (!w) {
					this.notify(t('m.c.popupBlocked'), undefined, true);
					return false;
				}
				w.opener = null;
				w.location.replace(res.url);
				this.notify(t('m.r.unsubPage'));
			}
			const email = m.email.toLowerCase();
			this.setPref('unsubscribed', [email, ...(this.prefs.unsubscribed ?? []).filter((e) => e !== email)].slice(0, 500));
			return true;
		} catch (e) {
			back();
			this.#failed(e);
			return false;
		}
	}

	/** The sender whose mail is about to be swept: the dialog is open. */
	sweeping = $state.raw<{ email: string; name: string; account: number } | null>(null);

	/** What one sender has in the inboxes, newest first. */
	async inboxFrom(email: string): Promise<Summary[]> {
		const found = new Map<string, Summary>();
		for (let from = 0; from < 5000; ) {
			const res = await api<{ messages: Summary[]; total: number; next: number }>(`/api/mail/messages?account=all&mailbox=inbox&limit=250&offset=${from}&q=` + encodeURIComponent('from:' + email));
			for (const m of res.messages ?? []) if (m.from.some((a) => a.email.toLowerCase() === email.toLowerCase())) found.set(m.id, m);
			if (res.next <= from || res.next >= res.total) break;
			from = res.next;
		}
		return [...found.values()].sort((a, b) => +new Date(b.date) - +new Date(a.date));
	}
	/** Whether a mailbox's server runs filters. */
	runsFilters(account: number): Promise<boolean> {
		return api<{ supported: boolean }>('/api/mail/rules?account=' + account).then(
			(r) => r.supported,
			() => false
		);
	}

	/** Sweep, as Outlook has it: mail from one sender leaves the inbox (each
	 * mailbox's), archived or in the trash; all of it, or the messages given.
	 * With later, a filter does it for what is to come; with on, Petrel goes on
	 * with the same sweep. Undo takes it all back. */
	async sweep(email: string, action: 'archive' | 'trash', list?: Summary[], later?: { email: string; name: string; account: number }, on?: StandingSweep) {
		try {
			const found = list ?? (await this.inboxFrom(email));
			if (!found.length && !later && !on) return this.notify(t('m.t.sweptNone'));
			// The filter first: without it, nothing is done by halves.
			const rule = later ? await this.#sweepRule(later, action) : '';
			const was = on && (await this.loadSweeps()).find((s) => s.accountId === on.accountId && s.email === on.email.toLowerCase());
			if (on) await this.#setSweep(on);
			const ids = found.map((m) => m.id);
			const gone = new Set(ids);
			const reading = this.openId;
			const left = (l?: Summary[]) => l?.filter((m) => !gone.has(m.id)) ?? [];
			const open = this.item(reading);
			if (open?.msgs.some((m) => gone.has(m.id))) {
				if (left(open.msgs).length) this.#threads.set(open.id, left(this.#threads.get(open.id)));
				else this.close(false);
			}
			this.messages = left(this.messages);
			const moved = ids.length ? await this.#act(ids, action) : {};
			const text = !ids.length ? t(on ? 'm.t.sweptOn' : 'm.t.sweptLater', { email }) : t(action === 'archive' ? 'm.t.sweptArchive' : 'm.t.sweptTrash', { n: ids.length, email }) + (later ? ' ' + t('m.t.sweptToo') : on ? ' ' + t('m.t.sweptGoesOn') : '');
			this.notify(text, async () => {
				try {
					// Off first, or it would take them again.
					if (on) await this.#setSweep(was || on, !was);
					// Back into the inbox each came from.
					if (ids.length) await this.#act(ids.map((id) => moved[id] ?? id), 'inbox');
					if (rule) await this.#dropRule(later!.account, rule);
				} catch (e) {
					this.#failed(e);
				}
				this.#reread(reading ?? '');
			});
			this.refreshSoon(800);
		} catch (e) {
			this.#failed(e);
			this.refreshSoon(400);
		}
	}
	/** Senders whose mail Petrel goes on sweeping; null until loaded. */
	sweeps = $state.raw<StandingSweep[] | null>(null);
	async loadSweeps(): Promise<StandingSweep[]> {
		await this.#newest('sweeps', () => api<StandingSweep[]>('/api/mail/sweeps'), (l) => (this.sweeps = l));
		return this.sweeps ?? [];
	}
	async #setSweep(s: StandingSweep, off = false) {
		await post('/api/mail/sweeps', { ...s, off });
		await this.loadSweeps();
	}
	async stopSweep(s: StandingSweep) {
		this.sweeps = this.sweeps?.filter((x) => x.accountId !== s.accountId || x.email !== s.email) ?? null;
		try {
			await this.#setSweep(s, true);
			this.notify(t('m.t.sweepOff', { email: s.email }), () => void this.#setSweep(s).catch((e) => this.#failed(e)));
		} catch (e) {
			void this.loadSweeps().catch(() => {});
			this.#failed(e);
		}
	}
	/** What a standing sweep does, in words. */
	sweepSays(s: StandingSweep): string {
		return t(`m.sw.says.${s.keep}.${s.action}` as MessageKey, { n: s.days });
	}

	/** Adds the filter that sweeps a sender's mail as it comes; answers its ID,
	 * or '' if there was one like it. */
	async #sweepRule(who: { email: string; name: string; account: number }, action: 'archive' | 'trash'): Promise<string> {
		const box = this.accounts.find((a) => a.id === who.account)?.mailboxes.find((b) => b.role === 'archive');
		// In the sender's address, whole: "bob@…" is not "jimbob@…".
		const rule = {
			name: t(action === 'archive' ? 'm.sw.ruleArchive' : 'm.sw.ruleTrash', { x: who.name || who.email }),
			any: true,
			if: [{ field: 'from', op: 'contains', value: `<${who.email}>` }, { field: 'from', op: 'is', value: who.email }],
			then: action === 'archive' ? [{ type: 'move', value: box?.path || box?.name || 'Archive' }] : [{ type: 'delete', value: '' }]
		};
		type Kept = { id: string; enabled: boolean; if: unknown; then: { type: string; value: string }[] };
		const at = '/api/mail/rules?account=' + who.account;
		const same = (r: Kept) => r.enabled && JSON.stringify(r.if) === JSON.stringify(rule.if) && r.then.length === 1 && r.then[0].type === rule.then[0].type && (r.then[0].value ?? '') === rule.then[0].value;
		if ((await api<{ rules: Kept[] | null }>(at)).rules?.some(same)) return '';
		const res = await post<{ rules: Kept[] }>('/api/mail/rules', { account: who.account, rule });
		return res.rules.at(-1)?.id ?? '';
	}
	async #dropRule(account: number, id: string) {
		const { rules } = await api<{ rules: { id: string }[] | null }>('/api/mail/rules?account=' + account);
		await post('/api/mail/rules', { account, replace: true, rules: (rules ?? []).filter((r) => r.id !== id) });
	}

	/** Sends a sender's mail to the trash from now on, and this message too. */
	async block(m: Summary) {
		// What is open now: another one may be by the time the server answers.
		const at = this.item(this.openId)?.id ?? m.id;
		this.#supersede();
		try {
			const { email, known } = await post<{ email: string; known?: boolean }>('/api/mail/block', { id: m.id });
			// Undo lets the sender through again, unless they were blocked before.
			const off = known ? undefined : () => void post('/api/mail/blocked', { accountId: m.accountId, email }).catch((e) => this.#failed(e));
			if (this.inTrash || !this.item(at)) this.notify(t('m.r.blocked', { email }), off);
			else this.move([at], 'trash', 'm.r.blocked', undefined, { email }, off);
		} catch (e) {
			this.#failed(e);
		}
	}

	/** Senders whose mail goes to the trash; null until loaded. */
	blocked = $state<{ accountId: number; account: string; email: string }[] | null>(null);
	async loadBlocked() {
		try {
			this.blocked = await api('/api/mail/blocked');
		} catch (e) {
			this.#failed(e);
		}
	}
	async unblock(b: { accountId: number; email: string }) {
		const before = this.blocked;
		this.blocked = (before ?? []).filter((x) => !(x.accountId === b.accountId && x.email === b.email));
		try {
			await post('/api/mail/blocked', { accountId: b.accountId, email: b.email });
			this.notify(t('m.s.unblocked', { email: b.email }));
		} catch (e) {
			if (before) void this.loadBlocked();
			this.#failed(e);
		}
	}

	/** The mailboxes the open folder shows: one, or a role's in each
	 * account in view (all inboxes). None for Starred and labels. */
	boxesHere(): string[] {
		if (this.folder.includes('~')) return [this.folder];
		return this.accounts
			.filter((a) => this.account === 'all' || a.id === this.account)
			.flatMap((a) => a.mailboxes.filter((b) => b.role === this.folder).map((b) => b.id));
	}

	/** The list on screen that is being emptied. */
	#emptying = '';
	/** Empties Trash or Spam, or marks a folder as read: the open one, or
	 * those given. */
	async folderHere(op: 'empty' | 'readAll', boxes = this.boxesHere()) {
		const here = this.boxesHere();
		const query = this.query();
		const shown = op === 'empty' && here.length > 0 && here.every((b) => boxes.includes(b));
		const { messages, total, hasMore } = this;
		const clear = () => {
			this.messages = [];
			this.total = 0;
			this.hasMore = false;
		};
		if (shown) {
			this.checked.clear();
			if (this.openId) this.close(false);
			// A refresh on its way still has what is being deleted.
			this.#listToken++;
			this.loading = false;
			clear();
		}
		let failed = false;
		if (shown) this.#emptying = query;
		for (const folder of boxes) if ((await this.folderOp(op, { folder })) === undefined) failed = true;
		if (this.#emptying === query) this.#emptying = '';
		// Another list may be on screen by now: that one stays.
		if (!shown || query !== this.query()) return;
		if (!failed) return clear();
		Object.assign(this, { messages, total, hasMore });
		void this.loadList({ silent: true });
	}

	/** The mailboxes as the server last had them, and what is being done to
	 * their folders: that shows at once, also in a list from before. */
	#asServed: Account[] = [];
	#folderEdits = new Map<number, (l: Account[]) => Account[]>();
	#folderEdit = 0;
	/** The IDs that renamed and moved folders have by now. */
	#folderIds = new Map<string, string>();
	#folderNow(id: string): string {
		for (let n = 0; n < 50 && this.#folderIds.has(id); n++) id = this.#folderIds.get(id)!;
		return id;
	}
	#gotAccounts(list: Account[]) {
		this.#asServed = list;
		// An ID that is there is that folder's, also if another had it once.
		for (const a of list) for (const b of a.mailboxes) this.#folderIds.delete(b.id);
		this.accounts = [...this.#folderEdits.values()].reduce((l, edit) => edit(l), list);
	}

	/** What an operation makes of the folders. Done twice, it's the same. */
	#edited(op: 'create' | 'rename' | 'move' | 'delete' | 'empty' | 'readAll', args: { folder?: string; parent?: string; name?: string }, account: number, n: number) {
		const is = (b: Mailbox, id = '') => !!id && (b.id === id || b.id === this.#folderNow(id));
		const boxes = (all: Mailbox[]): Mailbox[] => {
			const parent = all.find((b) => is(b, args.parent))?.id;
			const name = args.name ?? '';
			if (op === 'create') {
				const there = all.some((b) => !b.role && b.name === name && (parent ? b.parent === parent : !all.some((x) => !x.role && x.id === b.parent)));
				return there ? all : [...all, { id: `${account}~new-${n}`, name, role: '', total: 0, unread: 0, parent, making: true }];
			}
			if (op === 'delete') {
				const gone = folderTree(all, true).find((x) => is(x.box, args.folder));
				return gone ? all.filter((b) => b !== gone.box && !gone.inside.includes(b)) : all;
			}
			const change = { rename: { name }, move: { parent }, empty: { total: 0, unread: 0 }, readAll: { unread: 0 } }[op];
			return all.map((b) => (is(b, args.folder) ? { ...b, ...change } : b));
		};
		return (l: Account[]) => l.map((a) => (a.id === account ? { ...a, mailboxes: boxes(a.mailboxes) } : a));
	}

	/** Makes, renames, moves, deletes, empties or marks a folder as read. It
	 * shows at once, and goes back if the server says no.
	 * Answers the folder's ID, if it has a new one; undefined if it failed. */
	async folderOp(op: 'create' | 'rename' | 'move' | 'delete' | 'empty' | 'readAll', args: { account?: number; folder?: string; parent?: string; name?: string }): Promise<string | undefined> {
		const of = args.account ? this.accountById(args.account) : this.accounts.find((a) => a.mailboxes.some((b) => b.id === args.folder));
		const n = ++this.#folderEdit;
		const edit = this.#edited(op, args, of?.id ?? 0, n);
		const tree = folderTree(of?.mailboxes ?? []).find((x) => x.box.id === args.folder);
		this.#folderEdits.set(n, edit);
		this.accounts = edit(this.accounts);
		if (op === 'delete' && tree && [tree.box, ...tree.inside].some((b) => b.id === this.folder)) this.go('inbox');
		if (op === 'readAll') this.#patch(this.messages.filter((m) => m.mailboxId === args.folder && !m.seen).map((m) => m.id), { seen: true });
		try {
			// One after the other: the next may be about what this one changes.
			return await inTurn(['folders ' + of?.id], async (closing) => {
				const folder = args.folder && this.#folderNow(args.folder);
				// With another name or place, it and what's inside may have other IDs.
				const was = folderTree(this.#asServed.find((a) => a.id === of?.id)?.mailboxes ?? []).find((x) => x.box.id === folder);
				const res = await post<{ folder?: string; changed: number; filters?: number; filtersFailed?: boolean }>('/api/mail/folders', { op, ...args, folder, parent: args.parent && this.#folderNow(args.parent) }, closing);
				if ((op === 'rename' || op === 'move') && folder && res.folder && res.folder !== folder) {
					this.#folderIds.delete(res.folder);
					this.#folderIds.set(folder, res.folder);
				}
				// The folder list first, so the new name is there to go to.
				if (op === 'create' || op === 'rename' || op === 'move' || op === 'delete') await this.loadAccounts();
				this.#folderEdits.delete(n);
				if ((op === 'rename' || op === 'move') && was && res.folder) this.#moved(was, res.folder);
				const said = t(`m.fo.done.${op}` as MessageKey, { n: res.changed });
				if (res.filtersFailed) this.notify(`${said}. ${t('m.fo.filtersFailed')}`, undefined, true);
				else if (op === 'delete' && res.filters) this.notify(`${said}. ${t('m.fo.filtersOff', { n: res.filters })}`, undefined, false, 8000);
				else this.notify(said);
				this.refreshSoon(200);
				return res.folder ?? '';
			});
		} catch (e) {
			this.#folderEdits.delete(n);
			this.#gotAccounts(this.#asServed);
			this.#failed(e);
		}
	}

	/** Favorites, quick steps and the open folder follow a folder that got
	 * another ID, and those inside it. */
	#moved(was: OwnFolder, id: string) {
		const all = this.accounts.flatMap((a) => (a.mailboxes.some((b) => b.id === id) ? a.mailboxes : []));
		const top = all.find((b) => b.id === id)?.path ?? '';
		const now = new Map([[was.box.id, id]]);
		for (const b of was.inside) {
			const to = all.find((x) => x.path === top + (b.path ?? '').slice((was.box.path ?? '').length));
			if (to) now.set(b.id, to.id);
		}
		for (const [from, to] of now)
			if (from !== to) {
				this.#folderIds.delete(to);
				this.#folderIds.set(from, to);
			}
		const { favorites, quickSteps } = this.prefs;
		if (favorites?.some((f) => (now.get(f.f) ?? f.f) !== f.f) || quickSteps?.some((s) => s.move && (now.get(s.move) ?? s.move) !== s.move)) {
			this.prefs = {
				...this.prefs,
				favorites: favorites?.map((f) => ({ ...f, f: now.get(f.f) ?? f.f })),
				quickSteps: quickSteps?.map((s) => (s.move ? { ...s, move: now.get(s.move) ?? s.move } : s))
			};
			this.savePrefs();
		}
		const open = now.get(this.folder);
		if (!open || open === this.folder) return;
		if (this.openId || this.view !== 'mail') return this.go(open);
		// The same list, still there: only its messages have other IDs.
		this.folder = open;
		this.checked.clear();
		void this.loadList({ silent: true });
	}

	#failed(e: unknown) {
		this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
		this.refreshSoon(300);
	}

	/** What moving conversations moves. The one being read shows messages
	 * the list doesn't have, as after a search: those in the same folders go
	 * along, or half of it would stay behind. */
	/** Of conversations in All Mail, what an action moves: not what is there
	 * already, nor what was sent, which stays in Sent. */
	#movable(msgs: Summary[], action: string, mailbox?: string): Summary[] {
		const rest = msgs.filter((m) => !['sent', 'drafts', 'scheduled', action].includes(m.mailboxRole) && m.mailboxId !== mailbox);
		return rest.length || action !== 'move' ? rest : msgs.filter((m) => m.mailboxId !== mailbox);
	}

	#moving(itemIds: string[], action: string): Summary[] {
		const msgs = this.idsOf(itemIds);
		if (action === 'report' || itemIds.length !== 1 || itemIds[0] !== this.openId || !this.prefs.threads) return msgs;
		const all = [...msgs, ...this.#along(msgs, this.#threads.get(itemIds[0]) ?? [], action)];
		// Archiving takes it out of the inbox: an answer found in Sent stays there.
		const rest = action === 'archive' && this.shown ? all.filter((m) => m.mailboxRole !== 'sent') : [];
		return rest.length ? rest : all;
	}

	/** Those of a conversation that go where some of its messages go. */
	#along(msgs: Summary[], thread: Summary[], action: string): Summary[] {
		const have = new Set(msgs.map((m) => m.id));
		const boxes = new Set(msgs.map((m) => m.mailboxId));
		return thread.filter((m) => !have.has(m.id) && (boxes.has(m.mailboxId) || (action === 'archive' && m.mailboxRole === 'inbox')));
	}

	/** The same for conversations chosen in search results without opening
	 * them: the server knows what else is in each. */
	async #unlisted(items: Item[], action: string): Promise<Summary[]> {
		const lists = await Promise.all(
			items.map((it) =>
				api<{ messages: Summary[] }>('/api/mail/thread?id=' + encodeURIComponent(it.latest.id))
					.then((r) => this.#along(it.msgs, r.messages ?? [], action))
					.catch(() => []) // at least what was found moves
			)
		);
		return lists.flat();
	}

	/** Removes items from the view, moves their messages, and offers undo. */
	move(itemIds: string[], action: 'archive' | 'trash' | 'junk' | 'inbox' | 'delete' | 'move' | 'snooze' | 'report', toast: MessageKey, mailbox?: string, extra: Record<string, unknown> = {}, alsoUndo?: () => void, answered?: (r: Answer) => MessageKey) {
		const all = this.#moving(itemIds, action);
		if (!all.length) return;
		// All Mail goes on showing what only changes its folder.
		const stays = this.folder === 'all' && !this.shown && ['archive', 'inbox', 'move'].includes(action) && !['trash', 'junk'].includes(this.boxRole(mailbox ?? ''));
		const msgs = stays ? this.#movable(all, action, mailbox) : all;
		if (!msgs.length) return this.notify(t(toast, { x: mailbox ? this.boxName(mailbox) : '', n: itemIds.length, when: '' }));
		let ids = msgs.map((m) => m.id);
		// A draft open in a window: the window closes, and its newest copy
		// goes once its saves are done (the list may show an older one).
		if (action === 'trash' || action === 'delete') {
			const own = this.#dropDrafts(ids, action);
			ids = ids.filter((id) => !own.has(id));
		}
		const others = this.shown && this.prefs.threads && action !== 'delete' ? itemIds.filter((id) => id !== this.openId || itemIds.length > 1).map((id) => this.item(id)).filter((i): i is Item => !!i) : [];
		const next = this.#neighbour(itemIds);
		const from = this.#listQuery;
		const gone = new Set([...ids, ...this.idsOf(itemIds).map((m) => m.id)]);
		const taken = stays ? [] : this.#placed(gone);
		if (!stays) this.messages = this.messages.filter((m) => !gone.has(m.id));
		this.checked.clear();
		// A window of its own closes once the server has done it.
		const leave = this.solo && !!this.openId && itemIds.includes(this.openId);
		if (!leave && this.openId && itemIds.includes(this.openId)) {
			if (next && this.prefs.layout !== 'off') this.open(next, false);
			else this.close(false);
		}
		const go = async (): Promise<Record<string, string>> => {
			if (others.length) {
				const more = await this.#unlisted(others, action);
				msgs.push(...more);
				ids.push(...more.map((m) => m.id));
			}
			return ids.length ? this.#act(ids, action, mailbox, extra, (r) => (toast = answered?.(r) ?? toast)) : {};
		};
		const done = go();
		done.then((moved) => {
			if (leave) return window.close();
			if (stays) this.#renamed(from, new Map(Object.entries(moved)));
			this.refreshSoon(stays ? 0 : undefined);
		}).catch((e) => {
			this.#putBack(from, taken);
			this.#failed(e);
		});
		const undo =
			action === 'delete'
				? undefined
				: async () => {
						alsoUndo?.();
						// They show again at once, whatever the server still has to do.
						this.#putBack(from, taken);
						const moved = await done.catch(() => ({}) as Record<string, string>);
						const now = (id: string) => this.#idNow(moved[id] ?? id);
						// Put each message back where it was, by its ID where it is now.
						const byBox = new Map<string, string[]>();
						for (const m of msgs) byBox.set(m.mailboxId, [...(byBox.get(m.mailboxId) ?? []), now(m.id)]);
						try {
							const back = Object.assign({}, ...(await Promise.all([...byBox].map(([box, list]) => this.#act(list, action === 'report' ? 'unreport' : 'move', box)))));
							const ids = new Map(msgs.map((m) => [m.id, (back[now(m.id)] ?? now(m.id)) as string]));
							if (stays) for (const m of msgs) ids.set(now(m.id), ids.get(m.id)!);
							this.#renamed(from, ids);
							for (const [was, is] of ids) if (was !== is) this.#ids.set(was, is);
						} catch (e) {
							this.#failed(e);
						}
						this.refreshSoon(400);
					};
		const say = () => {
			const said = t(toast, { x: mailbox ? this.boxName(mailbox) : '', n: itemIds.length, when: String(extra.when ?? ''), email: String(extra.email ?? '') });
			this.notify(said, undo);
			if (undo) this.#undos = [...this.#undos.slice(-19), { undo, said, at: Date.now() }];
		};
		// What to say depends on the server's answer.
		if (answered) done.then(say, () => {});
		else say();
	}

	/** The folder that mail from files goes to, for one named by its role or
	 * ID; none for drafts, labels and views that aren't a folder. */
	importBox(target: string, account: 'all' | number = this.account): { account: number; id: string; name: string } | undefined {
		if (['inbox', 'archive', 'sent', 'junk', 'trash'].includes(target)) {
			const home = this.home();
			const id = account !== 'all' ? account : home !== 'all' ? home : this.defaultAccount();
			const b = this.accountById(id)?.mailboxes.find((x) => x.role === target);
			return b && { account: id, id: b.id, name: t(`m.${target}` as 'm.inbox') };
		}
		for (const a of this.accounts) for (const b of a.mailboxes) if (b.id === target) return { account: a.id, id: b.id, name: b.role ? t(`m.${b.role}` as 'm.inbox') : b.name };
	}
	/** Puts the messages of .eml and .mbox files into a folder. Those picked
	 * for it may be named otherwise, as Thunderbird's are. */
	async importMail(files: File[], target: string, account?: 'all' | number, picked = false) {
		const box = this.importBox(target, account);
		const mail = picked ? files : files.filter((f) => /\.(eml|mbox|mbx)$/i.test(f.name) || ['message/rfc822', 'application/mbox'].includes(f.type));
		if (!box || !mail.length) return this.notify(t('m.io.notMail'), undefined, true);
		const form = new FormData();
		for (const f of mail) form.append('file', f);
		this.notify(t('m.io.importing'), undefined, false, 600_000);
		try {
			const res = await fetch(`/api/mail/import?account=${box.account}&mailbox=${encodeURIComponent(box.id)}`, { method: 'POST', body: form });
			const out = (await res.json().catch(() => ({}))) as { imported: number; failed: number; message?: string };
			if (!res.ok) throw new Error(serverSaid(res.status, out.message ?? res.statusText));
			this.notify(t('m.io.doneTo', { n: out.imported, failed: out.failed, x: box.name }), undefined, out.failed > 0);
			void this.loadAccounts();
			void this.loadList({ silent: true });
		} catch (e) {
			this.notify(t('m.io.failed', { x: e instanceof TypeError ? t('m.net.offline') : (e as Error).message }), undefined, true);
		}
	}

	/** Messages dropped on a sidebar item: a folder, Starred or a label. */
	dropOn(itemIds: string[], target: string) {
		itemIds = itemIds.filter((id) => this.item(id));
		if (!itemIds.length || target === this.folder) return;
		if (target === 'tasks') return void this.addTasks(itemIds);
		if (target === 'calendar') {
			// Its whole text says when, and goes into the notes.
			const m = this.item(itemIds[0])!.latest;
			return void this.fetchMessage(m.id).catch(() => {}).then(() => this.eventFrom(m));
		}
		if (target === 'starred') {
			this.setFlag(this.idsOf(itemIds).map((m) => m.id), true);
			return this.notify(t('m.dnd.starred', { n: itemIds.length }));
		}
		if (target.startsWith('label:')) {
			const kw = target.slice(6);
			this.label(itemIds, kw, true);
			const name = this.prefs.labels.find((l) => keywordOf(l.name) === kw)?.name ?? kw;
			return this.notify(t('m.dnd.labeled', { n: itemIds.length, x: name }));
		}
		if (target.startsWith('tab:')) {
			const tab = target.slice(4) as Category;
			const from = this.idsOf(itemIds).filter((m) => m.mailboxRole === 'inbox' && (m.category || 'primary') !== tab).map((m) => m.from[0]?.email.toLowerCase());
			const senders = [...new Set(from)].filter((e) => e && !this.isMe(e));
			return senders.length ? this.sortSenders(senders, tab) : undefined;
		}
		if (target === 'inbox') return this.move(itemIds, 'inbox', 'm.t.restored');
		if (target === 'archive') return this.move(itemIds, 'archive', 'm.t.archived');
		if (target === 'trash') return this.move(itemIds, 'trash', 'm.t.trashed');
		if (target === 'junk') return this.move(itemIds, 'junk', 'm.t.junked');
		// A folder of one mailbox takes that mailbox's messages only.
		const owner = this.accounts.find((a) => a.mailboxes.some((b) => b.id === target));
		if (!owner) return;
		const fits = itemIds.filter((id) => this.idsOf([id]).every((m) => m.accountId === owner.id));
		if (fits.length < itemIds.length) this.notify(t('m.dnd.otherMailbox'), undefined, true);
		if (fits.length) this.move(fits, 'move', 'm.t.movedTo', target);
	}

	/** Runs a Quick Step on conversations: what it marks first, then where it moves them. */
	quickStep(itemIds: string[], s: QuickStep) {
		itemIds = itemIds.filter((id) => this.item(id));
		if (!itemIds.length) return;
		const ids = this.idsOf(itemIds).map((m) => m.id);
		if (s.read) this.setSeen(ids, true);
		if (s.star) this.setFlag(ids, true);
		if (s.label) this.label(itemIds, s.label, true);
		// Moving says so itself, with Undo.
		if (s.move && s.move !== this.folder) this.dropOn(itemIds, s.move);
		else this.notify(t('m.qs.done', { x: s.name, n: itemIds.length }));
	}

	/** Every message of the open conversation shown in full, as Gmail's Expand all (;). */
	expandAll() {
		const it = this.conversation();
		if (!it) return;
		this.expanded.add(it.id + ':all');
		for (const m of it.msgs) {
			this.expanded.add(m.id);
			this.load(m.id);
		}
	}

	/** Back to the newest one open, as Gmail's Collapse all (:). */
	collapseAll() {
		const it = this.conversation();
		if (!it) return;
		this.expanded.delete(it.id + ':all');
		for (const m of it.msgs) this.expanded.delete(m.id);
	}

	label(itemIds: string[], keyword: string, on: boolean) {
		const msgs = this.idsOf(itemIds);
		const ids = msgs.map((m) => m.id);
		this.messages = this.messages.map((m) =>
			ids.includes(m.id) ? { ...m, keywords: on ? [...new Set([...m.keywords, keyword])] : m.keywords.filter((k) => k !== keyword) } : m
		);
		if (this.opened) this.opened = this.item(this.opened.id) ?? this.opened;
		this.#act(ids, on ? 'label' : 'unlabel', undefined, { label: keyword }).catch((e) => this.#failed(e));
		if (!on && this.folder === 'label:' + keyword) this.messages = this.messages.filter((m) => !ids.includes(m.id));
	}

	/** Pins conversations to the top of the inbox, or unpins them. */
	pin(itemIds: string[], on: boolean) {
		const ids = this.idsOf(itemIds).map((m) => m.id);
		this.messages = this.messages.map((m) => (ids.includes(m.id) ? { ...m, pinned: on } : m));
		if (this.opened) this.opened = this.item(this.opened.id) ?? this.opened;
		this.#act(ids, on ? 'pin' : 'unpin').catch((e) => this.#failed(e));
		this.notify(t(on ? 'm.t.pinned' : 'm.t.unpinned'));
	}

	/** Gmail's nudge: how many days ago a conversation that seems to wait
	 * for an answer came in, if it is still unanswered after two days (up
	 * to two weeks), from a person, in the inbox; else 0. */
	nudge(it: Item): number {
		if (this.prefs.nudges === false || this.folder !== 'inbox') return 0;
		const m = it.latest;
		if (m.category || m.mailboxRole === 'sent' || m.mailboxRole === 'drafts' || it.msgs.some((x) => x.answered || x.mailboxRole === 'sent' || this.isMe(x.from[0]?.email))) return 0;
		const from = m.from[0]?.email?.toLowerCase() ?? '';
		if (!from || /^(no-?reply|do-?not-?reply|mailer-daemon|postmaster|notifications?|info|news(letter)?)@/.test(from)) return 0;
		const start = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
		const days = Math.round((start(new Date()) - start(new Date(m.date))) / 86400000);
		if (days < 2 || days > 14) return 0;
		// Something asked: a question, or a request in the words people use.
		const text = `${m.subject} ${m.preview}`;
		return /\?|\b(please|could you|can you|let me know|bitte|kannst du|könntest du|können sie|könnten sie|gib mir bescheid|sag mir|rückmeldung)\b/i.test(text) ? days : 0;
	}

	isPinned(it: Item): boolean {
		return it.msgs.some((m) => m.pinned);
	}

	snooze(itemIds: string[], until: Date) {
		const fmt = until.toLocaleString(locale(), { weekday: 'short', hour: 'numeric', minute: '2-digit' });
		this.move(itemIds, 'snooze', 'm.t.snoozed', undefined, { until: +until, when: fmt });
	}

	archive(ids: string[]) {
		this.move(ids, 'archive', 'm.t.archived');
	}

	// ─── Mute ──────────────────────────────────────────────

	/** Muted conversations, by thread ID: their new mail skips the inbox. */
	muted = $state<string[]>([]);

	async loadMuted() {
		try {
			this.muted = await api<string[]>('/api/mail/mute');
		} catch {
			// Keeps the last list.
		}
	}

	#threadsOf(itemIds: string[]): string[] {
		return [...new Set(this.idsOf(itemIds).map((m) => m.threadId).filter(Boolean))];
	}

	isMuted(it: Item): boolean {
		return it.msgs.some((m) => this.muted.includes(m.threadId));
	}

	async #setMuted(threads: string[], mute: boolean) {
		const before = this.muted;
		this.muted = mute ? [...new Set([...this.muted, ...threads])] : this.muted.filter((x) => !threads.includes(x));
		try {
			await post('/api/mail/mute', { threads, mute });
		} catch (e) {
			this.muted = before;
			this.#failed(e);
		}
	}

	/** Mutes conversations and archives them, as Gmail does; Undo unmutes too. */
	mute(itemIds: string[]) {
		const threads = this.#threadsOf(itemIds);
		if (!threads.length) return;
		void this.#setMuted(threads, true);
		if (this.inTrash || this.folder === 'archive' || this.folder === 'junk') {
			this.notify(t('m.t.muted', { n: itemIds.length }), () => void this.#setMuted(threads, false));
			return;
		}
		this.move(itemIds, 'archive', 'm.t.muted', undefined, {}, () => void this.#setMuted(threads, false));
	}

	unmute(itemIds: string[]) {
		const threads = this.#threadsOf(itemIds).filter((x) => this.muted.includes(x));
		if (!threads.length) return;
		void this.#setMuted(threads, false);
		this.notify(t('m.t.unmuted', { n: itemIds.length }));
	}
	trash(ids: string[]) {
		if (this.inTrash) this.move(ids, 'delete', 'm.t.deleted');
		else this.move(ids, 'trash', 'm.t.trashed');
	}
	/** Moves one message of a conversation to the trash, not all of it. */
	trashMessage(m: Summary) {
		this.#moveOne(m, 'trash', 'm.t.trashedMessage');
	}

	/** Whether a message can be reported as suspicious: one that came in. */
	reportable(m: Summary): boolean {
		return !['junk', 'sent', 'drafts', 'scheduled'].includes(m.mailboxRole) && this.accountById(m.accountId)?.protocol !== 'pop3';
	}

	/** Reports one message as fraud, never its whole conversation, which can
	 * hold real answers: marked, and moved to Spam. */
	async report(m: Summary) {
		const tells = !!this.accountById(m.accountId)?.tellsAdmins;
		if (!(await ask(t('m.rp.ask'), { note: t(tells ? 'm.rp.noteAdmins' : 'm.rp.note'), yes: t('m.rp.yes'), danger: true }))) return;
		this.#moveOne(m, 'report', 'm.rp.moved', (r) => (!r.marked ? 'm.rp.moved' : tells ? 'm.rp.told' : 'm.rp.marked'));
	}

	#moveOne(m: Summary, action: 'trash' | 'report', toast: MessageKey, answered?: (r: Answer) => MessageKey) {
		const conv = this.conversation();
		const own = this.item(this.openId);
		if (!conv || !own || conv.msgs.length < 2 || (own.msgs.length === 1 && own.msgs[0].id === m.id)) {
			const id = own?.id ?? m.id;
			return action === 'trash' ? this.trash([id]) : this.move([id], action, toast, undefined, {}, undefined, answered);
		}
		const taken = this.#placed(new Set([m.id]));
		const from = this.#listQuery;
		const thread = this.#threads.get(own.id);
		if (thread) this.#threads.set(own.id, thread.filter((x) => x.id !== m.id));
		if (own.msgs.some((x) => x.id === m.id)) {
			const msgs = own.msgs.filter((x) => x.id !== m.id);
			this.messages = this.messages.filter((x) => x.id !== m.id);
			this.opened = this.item(own.id) ?? { ...own, msgs, latest: msgs[msgs.length - 1] };
			if (this.opened.msgs.length === own.msgs.length) this.opened = { ...own, msgs, latest: msgs[msgs.length - 1] };
		}
		const last = this.conversation()?.msgs.at(-1);
		if (last) void this.load(last.id);
		const done = this.#act([m.id], action, undefined, {}, (r) => (toast = answered?.(r) ?? toast));
		const back = () => {
			this.#putBack(from, taken);
			this.opened = own;
			if (thread) this.#threads.set(own.id, thread);
		};
		done.then(() => this.refreshSoon()).catch((e) => (back(), this.#failed(e)));
		const undo = async () => {
			back();
			const moved = await done.catch(() => ({}) as Record<string, string>);
			await this.#act([moved[m.id] ?? m.id], action === 'report' ? 'unreport' : 'move', m.mailboxId).catch((e) => this.#failed(e));
			this.refreshSoon(400);
		};
		if (answered) done.then(() => this.notify(t(toast), undo), () => {});
		else this.notify(t(toast), undo);
	}

	/** Takes files out of a message, as Outlook's "Remove attachment": a copy
	 * without them takes its place, and the original goes to the trash. */
	async strip(m: Summary, files: Attachment[]) {
		if (!files.length || this.stripping) return;
		if (!(await ask(files.length === 1 ? t('m.st.ask', { name: files[0].name }) : t('m.st.askAll', { n: files.length }), { note: t('m.st.note'), yes: t('m.st.yes'), danger: true }))) return;
		this.stripping = m.id;
		// Some servers put the copy in a conversation of its own: a message
		// that was alone in the open one stays open there. The list may have
		// been refreshed by then, so what is open is noted now.
		const conv = this.conversation();
		let open = this.prefs.threads && conv?.msgs.length === 1 && conv.msgs[0].id === m.id ? conv.id : '';
		const follow = (now: Summary) => {
			if (!open || this.openId !== open || open === now.threadId) return;
			this.opened = { id: now.threadId, msgs: [now], latest: now };
			this.openId = open = now.threadId;
		};
		const change = this.#change([m.id], 'trash', {});
		const drop = () => (this.#changes = this.#changes.filter((c) => c !== change));
		try {
			const res = await post<{ id: string; original: string }>('/api/mail/strip', { id: m.id, files: files.map((f) => f.id) });
			change.over = ++this.#clock;
			setTimeout(drop, 60_000);
			await this.load(res.id);
			const full = this.full.get(res.id);
			// What is left counts, not what the message's structure suggests.
			const left = full?.attachments.filter((x) => !x.inline) ?? [];
			const copy: Summary = { ...m, threadId: full?.threadId ?? m.threadId, hasAttachment: left.length > 0, files: left.map((x) => x.name), id: res.id };
			this.#swap(m.id, copy);
			follow(copy);
			this.notify(t('m.st.done', { n: files.length }), async () => {
				try {
					const moved = await this.#act([res.original], 'move', m.mailboxId);
					const id = moved[res.original] ?? res.original;
					await this.load(id);
					this.#swap(res.id, { ...m, id });
					follow({ ...m, id });
					await this.#act([res.id], 'delete');
				} catch (e) {
					this.#failed(e);
				}
				this.refreshSoon(400);
			});
		} catch (e) {
			drop();
			this.#failed(e);
		} finally {
			this.stripping = '';
			this.refreshSoon(400);
		}
	}
	/** The message whose files are being taken out. */
	stripping = $state('');
	/** One message takes the place of another, also in what is open. */
	#swap(old: string, now: Summary) {
		const put = (l: Summary[]) => l.filter((x) => x.id !== now.id).map((x) => (x.id === old ? now : x));
		const has = (l: Summary[]) => l.some((x) => x.id === old);
		if (this.expanded.has(old)) this.expanded.add(now.id);
		if (has(this.messages)) this.messages = put(this.messages);
		for (const l of this.#lists.values()) if (has(l.messages)) l.messages = put(l.messages);
		for (const [k, l] of [...this.#threads]) if (has(l)) this.#threads.set(k, put(l));
		if (this.opened && has(this.opened.msgs)) {
			const msgs = put(this.opened.msgs);
			this.opened = { id: this.opened.id === old ? now.id : this.opened.id, msgs, latest: this.opened.latest.id === old ? now : this.opened.latest };
		}
		if (this.openId === old) this.openId = now.id; // no conversations: one is its message
	}

	/** My votes, by message, as sent from here. */
	votes = new SvelteMap<string, string>();

	/** Votes on a message: a reply whose subject is the choice, as Outlook's. */
	async vote(m: Message, choice: string) {
		const to = m.replyTo?.[0]?.email || m.from[0]?.email;
		const before = this.votes.get(m.id);
		if (!to || before === choice) return;
		this.votes.set(m.id, choice);
		try {
			await post('/api/mail/send', {
				accountId: m.accountId, identityId: this.answersAs(m) ?? 0, to, cc: '', bcc: '', subject: `${choice}: ${m.subject.trim()}`,
				html: `<p>${escapeHTML(choice)}</p>`, text: choice, replyTo: m.id, attachments: [], draftId: ''
			});
			this.notify(t('m.vote.sent', { x: choice }));
		} catch (e) {
			if (this.votes.get(m.id) === choice) {
				if (before) this.votes.set(m.id, before);
				else this.votes.delete(m.id);
			}
			this.#failed(e);
		}
	}

	junk(ids: string[]) {
		if (this.folder === 'junk') this.move(ids, 'inbox', 'm.t.restored');
		else this.move(ids, 'junk', 'm.t.junked');
	}
	restore(ids: string[]) {
		this.move(ids, 'inbox', 'm.t.restored');
	}

	/** The conversation to show once the open one goes (Settings: After
	 * archiving): the older one, the newer one, or none, back to the list. */
	#neighbour(removed: string[]): string | null {
		const items = this.items;
		const idx = items.findIndex((i) => i.id === this.openId);
		const advance = this.prefs.advance ?? 'older';
		if (advance === 'list' || idx < 0) return null;
		const older = () => {
			for (let j = idx + 1; j < items.length; j++) if (!removed.includes(items[j].id)) return items[j].id;
			return null;
		};
		const newer = () => {
			for (let j = idx - 1; j >= 0; j--) if (!removed.includes(items[j].id)) return items[j].id;
			return null;
		};
		return advance === 'newer' ? (newer() ?? older()) : (older() ?? newer());
	}

	/** Moves the selection: in the list, or between open conversations. */
	/** J or K was pressed while another list was still on its way. */
	#stepLater = false;
	step(dir: number) {
		// Not into the list on its way out.
		if (this.stale) return void (this.#stepLater = true);
		const items = this.items;
		if (!items.length) return;
		const reading = !!this.openId;
		const off = this.prefs.layout === 'off';
		const cur = off && !reading ? this.cursorId : this.openId;
		let idx = items.findIndex((i) => i.id === cur);
		idx = idx < 0 ? 0 : Math.max(0, Math.min(items.length - 1, idx + dir));
		if (off && !reading) this.cursorId = items[idx].id;
		else this.open(items[idx].id);
		return items[idx].id;
	}

	// ─── Compose ───────────────────────────────────────────

	/** The mailbox a new message is from: the one last written from, else
	 * the one being looked at, else the first. */
	defaultAccount(): number {
		const sendable = this.accounts.filter(canSend);
		const last = this.prefs.lastAccount;
		if (last && sendable.some((a) => a.id === last)) return last;
		if (this.account !== 'all' && sendable.some((a) => a.id === this.account)) return this.account;
		return sendable[0]?.id ?? this.accounts[0]?.id ?? 0;
	}

	/** The calendar a new event goes in: the one last used, else one of the
	 * mailbox last written from, else the first one shown. Never a hidden one. */
	defaultCalendar(): CalendarInfo | undefined {
		const shown = this.calendars.filter((c) => !this.hiddenCalendars.has(c.id));
		const last = this.prefs.lastCalendar;
		return (
			shown.find((c) => c.id === last) ??
			shown.find((c) => !c.shared && c.account === this.prefs.lastAccount) ??
			shown[0] ??
			this.calendars[0]
		);
	}

	/** Where Petrel opens: the main mailbox, if it's still there. */
	home(): 'all' | number {
		const p = this.prefs.primary;
		return p && (!this.accounts.length || this.accountById(p)) ? p : 'all';
	}

	setPrimary(id: number | undefined) {
		this.prefs = { ...this.prefs, primary: id };
		this.savePrefs();
	}

	/** Renames a label; its messages get the new name on the server too,
	 * and a favorite of it follows. */
	async renameLabel(i: number, name: string) {
		const old = this.prefs.labels[i];
		name = name.trim();
		if (!old || !name || name === old.name) return;
		const from = keywordOf(old.name), to = keywordOf(name);
		this.prefs = {
			...this.prefs,
			labels: this.prefs.labels.map((x, j) => (j === i ? { ...x, name } : x)),
			favorites: this.prefs.favorites?.map((f) => (f.f === 'label:' + from ? { ...f, f: 'label:' + to } : f))
		};
		this.savePrefs();
		if (from === to) return;
		try {
			const r = await post<{ changed: number }>('/api/mail/labels', { from: old.name, to: name });
			if (r.changed) {
				this.notify(t('m.s.labelRenamed', { n: r.changed }));
				this.refreshSoon(300);
			}
		} catch (e) {
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
		}
	}

	isFavorite(f: string, a: 'all' | number): boolean {
		return !!this.prefs.favorites?.some((x) => x.f === f && x.a === a);
	}

	toggleFavorite(f: string, a: 'all' | number) {
		const list = this.prefs.favorites ?? [];
		this.prefs = { ...this.prefs, favorites: this.isFavorite(f, a) ? list.filter((x) => !(x.f === f && x.a === a)) : [...list, { f, a }] };
		this.savePrefs();
	}

	/** Moves a favorite to another place in the list. */
	moveFavorite(from: Favorite, to: number) {
		const list = (this.prefs.favorites ?? []).filter((x) => !(x.f === from.f && x.a === from.a));
		list.splice(Math.max(0, Math.min(to, list.length)), 0, from);
		this.prefs = { ...this.prefs, favorites: list };
		this.savePrefs();
	}

	/** Remembers the mailbox, and the calendar, last used, on every device. */
	#used(account: number, calendar?: string) {
		if (this.prefs.lastAccount === account && (!calendar || this.prefs.lastCalendar === calendar)) return;
		this.prefs = { ...this.prefs, lastAccount: account, ...(calendar ? { lastCalendar: calendar } : {}) };
		this.savePrefs();
	}

	/** above: text of the user's own to start with, such as a mailto:
	 * link's body, which goes above the signature. */
	compose(c: Partial<Compose> = {}, above = '', signed = false) {
		let accountId = c.accountId ?? this.defaultAccount();
		// A shared mailbox I may only read: answer from my own.
		const acc = this.accountById(accountId);
		if (acc && !canSend(acc)) accountId = this.defaultAccount();
		const id = this.identity(accountId, c.identityId);
		let html = c.html ?? '';
		// A new message, reply or forward starts with the sender's signature,
		// above any quoted text; a reopened draft has it already.
		const sig = signatureOf(id, !!(c.mode || c.replyTo));
		if (!c.draftId && !signed && sig) html = '<div><br></div>' + signatureBlock(sig) + html;
		html = above + html;
		const key = ++this.#seq;
		// Typed while this was on its way: in its first line. It's there also
		// when one went elsewhere meanwhile, and no field has the cursor.
		const start = this.starting;
		if (start?.typed && c.to) {
			html = `<div>${escapeHTML(start.typed)}</div>` + html.replace(/^<div><br><\/div>/, '');
			start.typed = '';
			this.unsaved.add(key);
		}
		// A copy for myself, on new messages and answers.
		const me = this.prefs.copyMe && !c.draftId && !signed ? id?.email.toLowerCase() : undefined;
		if (me && ![c.to, c.cc, c.bcc].flatMap((l) => emailsOn(l ?? '')).includes(me)) c = { ...c, ...withCopy(c, this.prefs.copyMe!, me) };
		this.composes = [
			...this.composes.map((x) => ({ ...x, min: true, max: false })),
			{ key, to: '', cc: '', bcc: '', subject: '', attachments: [], min: false, max: false, showCc: false, draftKey: crypto.randomUUID(), ...c, accountId, identityId: id?.id, html }
		];
	}

	/** The identity to send as: the one asked for, else the mailbox's default. */
	identity(accountId: number, id?: number): Identity | undefined {
		const ids = this.accountById(accountId)?.identities ?? [];
		return ids.find((i) => i.id === id) ?? ids.find((i) => i.default) ?? ids[0];
	}

	/** What an answer to a message is sent as, as in Gmail and Outlook: the
	 * address it was written to, or the one it was sent from. */
	answersAs(m: Summary): number | undefined {
		const ids = this.accountById(m.accountId)?.identities ?? [];
		const on = [...(this.isMe(m.from[0]?.email) ? m.from : []), ...m.to, ...m.cc].map((a) => a.email.toLowerCase());
		const first = on.find((e) => ids.some((i) => i.email.toLowerCase() === e));
		return this.identity(m.accountId, ids.find((i) => i.default && i.email.toLowerCase() === first)?.id ?? ids.find((i) => i.email.toLowerCase() === first)?.id)?.id;
	}

	/** Every identity of every mailbox, for the From menu. */
	get identities(): Identity[] {
		return this.accounts.flatMap((a) => a.identities ?? []);
	}

	/** Whether an address is mine: a mailbox's, or another I write from. */
	isMe = (email?: string) => {
		const e = email?.toLowerCase();
		return !!e && (this.accounts.some((a) => a.email === e) || this.identities.some((i) => i.email.toLowerCase() === e));
	};

	/** Opens a reply, reply-all or forward of a message, quoting it. */
	/** `above` is HTML put first in the reply, above the signature: a Smart Reply. */
	async reply(m: Summary, mode: 'reply' | 'replyAll' | 'forward', above = '') {
		// Begun already: go on with that one.
		const begun = above ? undefined : this.composes.find((c) => c.at === m.id && c.mode === mode);
		if (begun) {
			if (begun.min) this.updateCompose(begun.key, { min: false });
			dispatchEvent(new CustomEvent('petrel:focuscompose', { detail: begun.key }));
			return;
		}
		// Written under the conversation while that is open.
		const at = this.inline && this.conversation()?.msgs.some((x) => x.id === m.id) ? m.id : undefined;
		await this.#begin(`${mode} ${m.id} ${above}`, () => this.#answer(m, mode, above, at));
	}
	/** Opens a message to write, once however often it is asked for meanwhile. */
	async #begin(what: string, open: () => Promise<unknown>) {
		if (this.#opening.has(what)) return;
		this.#opening.add(what);
		const start = (this.starting = { typed: '' });
		try {
			await open();
			await tick();
			const el = document.activeElement as HTMLElement | null;
			if (start.typed && el?.closest('.compose') && el.matches('input, textarea, [contenteditable="true"]')) document.execCommand('insertText', false, start.typed);
		} finally {
			this.#opening.delete(what);
			if (this.starting === start) this.starting = null;
		}
	}
	#opening = new Set<string>();
	/** A whole message, or word that it can't be had. */
	async #whole(id: string): Promise<Message | undefined> {
		await this.load(id);
		const full = this.full.get(id);
		if (!full) this.notify(t('m.t.notLoaded', { x: this.failed.get(id) ?? '' }), undefined, true);
		return full;
	}
	/** An answer on its way, whose text is still being fetched: what is typed
	 * meanwhile is meant for it, and no shortcut. */
	starting: { typed: string } | null = null;
	async #answer(m: Summary, mode: 'reply' | 'replyAll' | 'forward', above: string, at?: string) {
		// Forwarded, it needs all of it: the preview is not the message.
		const full = mode === 'forward' ? await this.#whole(m.id) : (await this.load(m.id), this.full.get(m.id));
		if (!full && mode === 'forward') return;
		const shown = full && (await this.#withImages(m.id, full.body.html, full.attachments));
		const body = shown ? unnamed(shown.html) : escapeHTML(m.preview);
		const images = this.shownImages.has(m.id) || this.prefs.images.includes(m.from[0]?.email ?? '');
		const subj = (m.subject || '').replace(/^((re|fwd?|aw|wg)\s*:\s*)+/i, '');
		const from = m.from[0];
		if (mode === 'forward') {
			const people = (l: Summary['from']) => l.map((a) => (a.name && a.name !== a.email ? `${escapeHTML(a.name)} &lt;${escapeHTML(a.email)}&gt;` : escapeHTML(a.email))).join(', ');
			const head = [
				t('m.forwarded'),
				`${escapeHTML(t('m.c.from'))}: ${people(from ? [from] : [])}`,
				`${escapeHTML(t('m.c.date'))}: ${escapeHTML(new Date(m.date).toLocaleString(locale(), { dateStyle: 'full', timeStyle: 'short' }))}`,
				`${escapeHTML(t('m.c.subject'))}: ${escapeHTML(m.subject)}`,
				...(m.to.length ? [`${escapeHTML(t('m.c.to'))}: ${people(m.to)}`] : []),
				...(m.cc.length ? [`${escapeHTML(t('m.c.cc'))}: ${people(m.cc)}`] : [])
			].join('<br>');
			const attachments = this.#filesOf(full!, shown!.left);
			this.compose({ at, mode, images, accountId: m.accountId, identityId: this.answersAs(m), subject: 'Fwd: ' + subj, html: `${EMPTY_LINES}<div>${head}<br><br>${body}</div>`, attachments });
			return;
		}
		const replyTo = full?.replyTo?.length ? full.replyTo : m.from;
		const to = this.isMe(from?.email) ? m.to : replyTo;
		// Everyone once, and nobody who is on To already.
		const seen = new Set(to.map((a) => a.email.toLowerCase()));
		const cc = mode === 'replyAll' ? [...m.to, ...m.cc].filter((a) => !this.isMe(a.email) && !seen.has(a.email.toLowerCase()) && seen.add(a.email.toLowerCase())) : [];
		// Got as a blind copy: an answer to all tells everyone. On a list, one's
		// own address is never there.
		const hidden = mode === 'replyAll' && !this.isMe(from?.email) && !full?.unsubscribe && ![...m.to, ...m.cc].some((a) => this.isMe(a.email));
		this.compose({
			at,
			mode,
			hidden,
			images,
			accountId: m.accountId,
			identityId: this.answersAs(m),
			to: formatAddresses(to),
			cc: formatAddresses(cc),
			showCc: cc.length > 0,
			subject: 'Re: ' + subj,
			replyTo: m.id,
			html: `${EMPTY_LINES}<blockquote>${escapeHTML(quoteHeader(m.date, display(from)))}<br>${body}</blockquote>`
		}, above);
	}

	/** Puts a marked part of a message in the answer: the one begun in this
	 * conversation, or a new one to that message. */
	quote(m: Summary, part: string) {
		const ids = new Set(this.conversation()?.msgs.map((x) => x.id) ?? [m.id]);
		const c = this.composes.findLast((x) => (x.at && ids.has(x.at)) || (x.replyTo && ids.has(x.replyTo)));
		// In a box of its own: the whole message below folds, this part doesn't.
		const box = (head = '') => `<div><blockquote>${head}${part}</blockquote></div><div><br></div>`;
		if (!c) return this.reply(m, this.prefs.replyAll ? 'replyAll' : 'reply', box());
		if (c.min) this.updateCompose(c.key, { min: false });
		const head = c.replyTo === m.id ? '' : escapeHTML(quoteHeader(m.date, display(m.from[0]))) + '<br>';
		requestAnimationFrame(() => dispatchEvent(new CustomEvent('petrel:quote', { detail: { key: c.key, html: box(head) } })));
	}

	#asFile = (m: Summary) => ({ key: ++this.#seq, name: emlName(m.subject || ''), size: 0, type: 'message/rfc822', message: m.id, part: 'raw' });
	/** Attaches conversations dragged from the list to a message being
	 * written, each by its newest message; those it has already stay once. */
	attachItems(key: number, itemIds: string[]): boolean {
		const c = this.composes.find((x) => x.key === key);
		const ms = itemIds.flatMap((id) => this.item(id)?.latest ?? []).filter((m) => m.mailboxRole !== 'drafts' && !c?.attachments.some((a) => a.message === m.id && a.part === 'raw'));
		if (!c || !ms.length) return false;
		this.updateCompose(key, { attachments: [...c.attachments, ...ms.map((m) => this.#asFile(m))] });
		return true;
	}

	/** Forwards messages as attachments (.eml), as Outlook and Gmail do:
	 * the recipient gets them whole, with their own attachments and headers. */
	forwardAsAttachment(ms: Summary[]) {
		if (!ms.length) return;
		const strip = (s: string) => (s || '').replace(/^((re|fwd?|aw|wg)\s*:\s*)+/i, '');
		const subject = ms.length === 1 ? 'Fwd: ' + strip(ms[0].subject) : t('m.fwdAtt.subject', { n: ms.length });
		const attachments = ms.map((m) => this.#asFile(m));
		this.compose({ accountId: ms[0].accountId, subject, html: '', attachments });
	}

	/** Reactions shown until the messages carrying them are here. */
	reacting = $state.raw<{ to: string; emoji: string; at: number }[]>([]);

	/** Reacts to a message with an emoji, as Gmail does: a short reply to
	 * everyone on it that Gmail and Petrel show as a reaction, and other
	 * mail programs as its text. */
	async react(m: Summary, emoji: string) {
		await this.load(m.id);
		const full = this.full.get(m.id);
		const from = m.from[0];
		const replyTo = full?.replyTo?.length ? full.replyTo : m.from;
		const to = (this.isMe(from?.email) ? m.to : replyTo).map((a) => a.email);
		const cc = [...m.to, ...m.cc].map((a) => a.email).filter((e) => !this.isMe(e) && !to.includes(e));
		const me = this.accountById(m.accountId);
		const who = me?.displayName || me?.email || '';
		const text = t('m.react.text', { name: who, emoji });
		const shown = { to: m.id, emoji, at: Date.now() };
		this.reacting = [...this.reacting, shown];
		const run = async () => {
			await post('/api/mail/send', {
				accountId: m.accountId, identityId: this.answersAs(m) ?? 0, to: to.join(', '), cc: cc.join(', '), bcc: '',
				subject: 'Re: ' + (m.subject || '').replace(/^((re|aw)\s*:\s*)+/i, ''),
				html: `<p>${escapeHTML(text)}</p>`, text, replyTo: m.id, reaction: emoji, attachments: [], draftId: ''
			}, true);
			this.refreshSoon(800);
		};
		// Once Undo has had its time: a message sent can't be called back.
		this.#later(t('m.react.sent', { emoji }), run, () => (this.reacting = this.reacting.filter((x) => x !== shown)));
	}

	/** The message replies go to: the conversation's newest that isn't a reaction or read receipt. */
	replyTarget(it: Item | null = this.conversation()): Summary | undefined {
		const msgs = it?.msgs ?? [];
		// Not an emoji reaction: what it reacts to is what's being answered.
		return msgs.findLast((m) => !this.full.get(m.id)?.reaction && !this.full.get(m.id)?.readReceipt) ?? msgs[msgs.length - 1];
	}

	/** What a window's text is, asked of its editor: a message moves between
	 * the conversation and a window of its own without losing a letter. */
	editors = new Map<number, () => string>();
	/** Windows that went before their last changes were saved as a draft. */
	unsaved = new Set<number>();

	/** The answer written under a conversation, as in Gmail and Outlook. Its
	 * others, and those of conversations not open, are windows. */
	inlineReply(it: Item | null | undefined): Compose | undefined {
		if (!it || !this.inline) return undefined;
		const ids = new Set(it.msgs.map((m) => m.id));
		return this.composes.findLast((c) => c.at && ids.has(c.at));
	}
	/** Phones write on the whole screen. */
	inline = $state(true);

	// ─── A window of its own to write in ───────────────────

	#handed = new Map<string, { ready: Promise<Handed>; key: number; c: Handed }>();

	/** Moves a message being written to a window of its own. */
	popOut(key: number) {
		const c = this.composes.find((x) => x.key === key);
		if (!c || this.apart) return;
		if (c.attachments.some((a) => a.progress !== undefined)) return this.notify(t('m.c.uploading'));
		const lost = c.attachments.find((a) => a.error);
		if (lost) return this.notify(t('m.c.notUploaded', { x: lost.name }), undefined, true);
		const id = crypto.randomUUID();
		const width = Math.min(760, screen.availWidth), height = Math.min(760, screen.availHeight);
		const w = window.open(`/mail?window=1&write=${id}`, '_blank', `popup,width=${width},height=${height},left=${Math.round((screen.availWidth - width) / 2)},top=${Math.round((screen.availHeight - height) / 3)}`);
		if (!w) return this.notify(t('m.c.popupBlocked'), undefined, true);
		const now = { c: { ...$state.snapshot(c), html: this.editors.get(key)?.() ?? c.html, at: undefined, min: false, max: false }, unsaved: this.unsaved.has(key) };
		this.closeCompose(key);
		// Its last save first, so the window goes on with that draft.
		const ready = this.#settled(c).then((draftId) => ({ ...now, c: { ...now.c, draftId } }));
		this.#handed.set(id, { ready, key, c: now });
		const watch = setInterval(() => {
			if (!w.closed) return;
			clearInterval(watch);
			const left = this.#handed.get(id);
			this.#handed.delete(id);
			// Closed before it was there: the message is here still.
			if (left) this.#open(left.c);
			// What it hadn't saved yet is kept in this browser.
			else setTimeout(() => void this.recover(), 500);
		}, 700);
	}
	/** Begins a message in a window of its own. */
	composeApart() {
		const others = this.composes;
		this.compose();
		const c = this.composes.at(-1)!;
		this.composes = [...others, c];
		this.popOut(c.key);
	}
	#open({ c, unsaved }: Handed) {
		const key = ++this.#seq;
		const files = c.attachments.map((a) => ({ ...a, key: ++this.#seq }));
		if (unsaved) this.unsaved.add(key);
		this.composes = [...this.composes, { ...c, key, attachments: files, identityId: c.identityId ?? this.identity(c.accountId)?.id }];
		return this.composes.at(-1)!;
	}

	/** Lets windows opened from here take their message, and give it back. */
	openDesk(): () => void {
		return openDesk({
			take: async (id) => {
				const it = this.#handed.get(id);
				if (!it) return null;
				const out = JSON.stringify(await it.ready);
				this.#handed.delete(id);
				this.release(it.key);
				return out;
			},
			give: (what, handed, text, at) => {
				const back = JSON.parse(handed) as Handed;
				if (!this.accountById(back.c.accountId)) return false;
				const c = this.#open(back);
				if (what === 'back') window.focus();
				else if (what === 'draft') void this.putAway(c, c.html, text);
				else if (what === 'discard') this.throwAway(c);
				else if (what === 'schedule') void this.schedule(c, c.html, text, new Date(at!));
				else this.send(c, c.html, text, what === 'archive');
				return true;
			}
		});
	}
	/** Whether the page this window was opened from can have the message back. */
	hasDesk = () => !!this.apart && !!desk();

	/** In a window of its own: gives the message back to where it came from,
	 * and closes. False when that page is gone, and this one has to do it. */
	giveBack(what: Fate, c: Compose, html: string, text: string, at?: Date): boolean {
		if (!this.hasDesk()) return false;
		const unsaved = this.unsaved.has(c.key);
		void this.#settled(c).then((draftId) => {
			const was = { ...$state.snapshot(c), draftId, html };
			this.release(c.key);
			this.closeCompose(c.key);
			let taken = false;
			try {
				taken = !!desk()?.give(what, JSON.stringify({ c: was, unsaved: unsaved || what === 'back' }), text, at?.toISOString());
			} catch {
				/* that page went just now */
			}
			if (taken) {
				this.apart = '';
				window.close();
			} else this.#open({ c: was, unsaved: true });
		});
		return true;
	}

	/** Shows the message this window was opened for; false when it's gone. */
	async takeApart(): Promise<boolean> {
		const left = pickUp(this.apart);
		if (left) unkeep(left.kept);
		const handed = left ?? (JSON.parse((await desk()?.take(this.apart).catch(() => null)) ?? 'null') as Handed | null);
		if (!handed) return false;
		this.#open(handed);
		// Reloading goes on with it.
		addEventListener('pagehide', () => {
			const c = this.composes[0];
			if (c && this.apart) leave({ id: this.apart, kept: `${TAB}-${c.key}`, unsaved: this.unsaved.has(c.key), c: { ...$state.snapshot(c), draftId: this.#draftOf(c), html: this.editors.get(c.key)?.() ?? c.html } });
		});
		// Sent or put away from here: it closes once that is done.
		let idle = 0;
		setInterval(() => {
			idle = this.composes.length || this.toast || this.sending || underway || this.waiting.length || this.onlyHere.length ? 0 : idle + 1;
			if (idle > 1) window.close();
		}, 400);
		return true;
	}

	/** Closed windows whose draft is still being saved, as they were. */
	#closing = new Map<number, Compose>();
	/** Closes a message being written, and keeps it as a draft. */
	async putAway(c: Compose, html: string, text: string) {
		if (this.giveBack('draft', c, html, text)) return;
		this.closeCompose(c.key);
		const again = { ...c, html, min: false, at: undefined };
		const held = this.keepDraft(c, html, text);
		this.#closing.set(c.key, again);
		const how = await this.saveDraft(c, html, text);
		// Opened again meanwhile: the window has it.
		if (!this.#closing.delete(c.key)) return void (how === 'saved' && this.release(c.key));
		if (how === 'saved') {
			this.release(c.key);
			this.notify(t('m.t.draftSaved'), () => (this.composes = [...this.composes, again]));
			this.refreshSoon(600);
		} else if (held) {
			// No connection, or an account that can't keep drafts (POP3):
			// it's on this device, and the bar says so.
			this.onlyHere = [...this.onlyHere, held];
			this.notify(t('m.t.saved'));
		} else {
			this.composes = [...this.composes, { ...c, html }];
			this.notify(t('m.net.notKept'), undefined, true);
		}
	}
	/** Closes a message being written, and deletes its draft. */
	throwAway(c: Compose) {
		if (this.giveBack('discard', c, c.html, '')) return;
		this.closeCompose(c.key);
		void this.discardDraft(c);
		this.notify(t('m.t.discarded'), () => (this.composes = [...this.composes, { ...c, draftId: undefined, min: false }]));
	}

	closeCompose(key: number) {
		this.editors.delete(key);
		this.unsaved.delete(key);
		this.composes = this.composes.filter((c) => c.key !== key);
	}

	updateCompose(key: number, patch: Partial<Compose>) {
		this.composes = this.composes.map((c) => (c.key === key ? { ...c, ...patch } : c));
	}

	#payload(c: Compose, html: string, text: string) {
		return {
			accountId: c.accountId, identityId: c.identityId ?? 0, followUp: c.followUp ?? 0, important: !!c.important, receipt: !!c.receipt, separately: !!c.separately, vote: (c.vote ?? '').split(';').map((x) => x.trim()).filter(Boolean), encrypt: !!c.encrypt, sign: !!c.sign, to: c.to, cc: c.cc, bcc: c.bcc, subject: c.subject, html, text, replyTo: c.replyTo ?? '', draftId: c.draftId ?? '', draftKey: c.draftKey ?? '',
			attachments: c.attachments.filter((a) => a.upload || a.message).map((a) => ({ upload: a.upload, message: a.message, part: a.part, name: a.renamed ? a.name : undefined }))
		};
	}

	// ─── Connection, and what waits for it ─────────────────

	/** No connection or signed out, once a second look confirmed it. */
	net = $state<'ok' | 'offline' | 'signedout'>('ok');
	/** Counts up each time the server is back, for what has to catch up. */
	back = $state(0);
	#probing: ReturnType<typeof setTimeout> | undefined;
	#probes = 0;
	#troubled = false;

	/** Watches the connection, and takes over what closed windows left. */
	watchNet(): () => void {
		onTrouble = (net) => {
			// It may be a hiccup: looked at again before it's said.
			this.#troubled = true;
			if (!this.#probing) this.#probing = setTimeout(() => this.probe(), net === 'offline' ? 700 : 0);
		};
		const now = () => (this.net !== 'ok' || this.#troubled) && void this.probe();
		const lost = () => onTrouble('offline');
		const seen = () => document.visibilityState === 'visible' && now();
		addEventListener('online', now);
		addEventListener('offline', lost);
		addEventListener('focus', now);
		document.addEventListener('visibilitychange', seen);
		holdTab();
		return () => {
			onTrouble = () => {};
			clearTimeout(this.#probing);
			removeEventListener('online', now);
			removeEventListener('offline', lost);
			removeEventListener('focus', now);
			document.removeEventListener('visibilitychange', seen);
		};
	}

	/** Asks whether the server is there and knows me, until it does. */
	async probe() {
		clearTimeout(this.#probing);
		this.#probing = undefined;
		this.#troubled = true;
		let net: 'ok' | 'offline' | 'signedout' = 'offline';
		try {
			const res = await fetch('/api/mail/accounts', { headers: { accept: 'application/json' }, signal: AbortSignal.timeout(20_000) });
			if (res.ok) {
				net = 'ok';
				const list = (await res.json()) as Account[];
				// Someone else signed in: their mail, from the start.
				if (this.net === 'signedout' && this.accounts.length && !list.some((a) => this.accountById(a.id))) return location.reload();
				this.#gotAccounts(list);
			} else if (res.status === 401) net = 'signedout';
		} catch {
			/* still offline */
		}
		clearTimeout(this.#probing);
		this.#probing = undefined;
		this.net = net;
		if (net !== 'ok') {
			this.#probing = setTimeout(() => this.probe(), Math.min(30_000, 3000 * 1.5 ** this.#probes++));
			return;
		}
		this.#probes = 0;
		this.#troubled = false;
		this.back++;
		this.refreshSoon(0);
		await this.#catchUp();
	}

	/** Messages sent without a connection: they go once it's back. */
	waiting = $state<Kept[]>([]);
	/** Drafts closed that only this browser has. */
	onlyHere = $state<Kept[]>([]);

	/** Keeps what a window holds in this browser until the server has it.
	 * Encrypted messages aren't: their text stays out of the browser's store. */
	keepDraft(c: Compose, html: string, text: string): Kept | null {
		if (c.encrypt) return null;
		const k: Kept = { id: `${TAB}-${c.key}`, tab: TAB, kind: 'draft', c: { ...c, draftId: this.#draftOf(c) }, html, text, at: Date.now() };
		return keep(k) ? k : null;
	}
	release(key: number) {
		unkeep(`${TAB}-${key}`);
	}

	/** Takes over what windows closed or crashed left in this browser. */
	async recover() {
		const old = Date.now() - 864e5;
		for (const k of await takeOver(this.accounts.map((a) => a.id))) {
			// Ids of this window's own, which no open one has.
			k.c = { ...k.c, key: ++this.#seq, html: k.html };
			// A message a day late may no longer be meant: it's a draft again.
			if (k.kind === 'send' && k.at > old) this.waiting = [...this.waiting, k];
			else this.onlyHere = [...this.onlyHere, k];
		}
		await this.#catchUp(true);
	}

	#catching = false;
	/** Sends and saves what waited. */
	async #catchUp(recovered = false) {
		if (this.#catching) return;
		this.#catching = true;
		try {
			let saved = 0;
			for (const k of [...this.onlyHere]) {
				const how = await this.saveDraft(k.c, k.html, k.text);
				if (how === 'later') break;
				if (how !== 'saved') continue; // POP3 keeps no drafts: it stays here
				saved++;
				unkeep(k.id);
				this.onlyHere = this.onlyHere.filter((x) => x.id !== k.id);
			}
			for (const k of [...this.waiting]) {
				if (!this.waiting.some((x) => x.id === k.id)) continue; // taken back to edit
				if ((await this.#deliver(k)) === 'later') break;
			}
			if (saved) {
				this.refreshSoon(600);
				if (recovered) this.notify(t(saved === 1 ? 'm.net.recoveredOne' : 'm.net.recovered', { n: saved }), undefined, false, 8000);
			}
		} finally {
			this.#catching = false;
		}
		// Another window is still sending one: ask how that went.
		if (this.net === 'ok' && this.waiting.length) setTimeout(() => this.#catchUp(), 15_000);
	}

	/** Opens drafts only this browser has. */
	openOnlyHere() {
		for (const k of this.onlyHere) this.#reopen(k);
		this.onlyHere = [];
	}
	/** Takes back the newest message waiting to be sent, to change it. */
	editWaiting() {
		const k = this.waiting.at(-1);
		if (!k) return;
		this.waiting = this.waiting.filter((x) => x !== k);
		this.#reopen(k);
	}
	#reopen(k: Kept) {
		unkeep(k.id);
		const c = { ...k.c, draftId: this.#draftOf(k.c), html: k.html, min: false };
		this.composes = [...this.composes, c];
		this.keepDraft(c, k.html, k.text);
	}

	/** Sends a message, once: 'later' when the server wasn't reached. */
	async #deliver(k: Kept): Promise<'done' | 'later'> {
		const { c, html, text } = k;
		try {
			// Sending deletes the draft: the one the last save made.
			const draftId = await this.#settled(c);
			const res = await post<{ copies?: number }>('/api/mail/send', { ...this.#payload({ ...c, draftId }, dressed(html, writeStyle(this.prefs)), text), key: k.key });
			this.waiting = this.waiting.filter((x) => x.id !== k.id);
			unkeep(k.id);
			this.#saved.delete(c.key);
			this.notify((res.copies ?? 1) > 1 ? t('m.t.sentSeparately', { n: res.copies! }) : t('m.t.sent'));
			this.#used(c.accountId);
			if (c.followUp) void this.loadFollowUps();
			if (c.replyTo) this.#patch([c.replyTo], { answered: true });
			// Send and archive: the conversation answered leaves the inbox.
			const it = k.archive && c.replyTo ? this.itemFor(c.replyTo) : null;
			if (it && it.msgs.some((m) => m.mailboxRole === 'inbox')) this.move([it.id], 'archive', 'm.t.sentArchived');
			this.refreshSoon(800);
			return 'done';
		} catch (e) {
			if (unreached(e)) {
				if (!this.waiting.some((x) => x.id === k.id)) {
					this.waiting = [...this.waiting, k];
					this.toast = null;
				}
				if ((e as { status?: number }).status === 409 && !this.#catching) setTimeout(() => this.#catchUp(), 5000);
				return 'later';
			}
			this.waiting = this.waiting.filter((x) => x.id !== k.id);
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
			this.#reopen(k);
			return 'done';
		}
	}

	// Saves of one compose window run one after another, each replacing the
	// draft the last one made. Two at once, such as typing's autosave and
	// closing, both replaced the same old draft and left two new ones; a
	// save still running when the message was sent left one behind.
	#saving = new Map<number, Promise<Saved>>();
	#saved = new Map<number, string>(); // the newest draft of each window, also once closed

	/** The draft a window's next save replaces: only one in its account. */
	#draftOf(c: Compose): string | undefined {
		const id = this.#saved.get(c.key) ?? c.draftId;
		return id?.startsWith(c.accountId + '~') ? id : undefined;
	}

	/** Waits for a window's saves, and returns its draft. */
	async #settled(c: Compose): Promise<string | undefined> {
		await this.#saving.get(c.key);
		return this.#draftOf(c);
	}

	/** Saves a draft to the account's Drafts, replacing the last save.
	 * 'here': the account can't keep it, 'later': the server wasn't reached. */
	saveDraft(c: Compose, html: string, text: string): Promise<Saved> {
		const run = (this.#saving.get(c.key) ?? Promise.resolve('saved')).then(async (): Promise<Saved> => {
			if (this.#dropped.has(c.key)) return 'saved';
			if (c.draftId) this.#idsOf(c.key).add(c.draftId);
			try {
				const res = await post<{ id: string }>('/api/mail/draft', this.#payload({ ...c, draftId: this.#draftOf(c) }, html, text));
				if (!res.id) return 'here';
				this.#saved.set(c.key, res.id);
				this.#idsOf(c.key).add(res.id);
				if (this.#dropped.has(c.key)) return 'saved'; // deleted meanwhile: #dropDrafts takes this copy
				this.updateCompose(c.key, { draftId: res.id });
				return 'saved';
			} catch (e) {
				const status = (e as { status?: number }).status ?? 0;
				return unreached(e) || status >= 500 ? 'later' : 'here';
			}
		});
		this.#saving.set(c.key, run);
		void run.finally(() => this.#saving.get(c.key) === run && this.#saving.delete(c.key));
		return run;
	}

	// Windows whose draft was deleted from the list: they close, and their
	// saves stop, so the draft doesn't come back. Each save replaces the
	// draft with a new copy, so a window knows every ID its draft had.
	#dropped = new Set<number>();
	#draftIds = new Map<number, Set<string>>();
	#idsOf(key: number): Set<string> {
		let set = this.#draftIds.get(key);
		if (!set) this.#draftIds.set(key, (set = new Set()));
		return set;
	}
	/** Closes the windows of drafts among ids; returns the IDs they had. */
	#dropDrafts(ids: string[], action: 'trash' | 'delete'): Set<string> {
		const own = new Set<string>();
		for (const c of this.composes) {
			const had = new Set([...this.#idsOf(c.key), ...(c.draftId ? [c.draftId] : [])]);
			if (!ids.some((id) => had.has(id))) continue;
			for (const id of had) own.add(id);
			this.#dropped.add(c.key);
			this.release(c.key);
			this.closeCompose(c.key);
			void this.#settled(c).then(async (last) => {
				this.#saved.delete(c.key);
				this.#draftIds.delete(c.key);
				if (last) await this.#act([last], action).catch((e) => this.#failed(e));
				this.refreshSoon(400);
			});
		}
		return own;
	}

	async discardDraft(c: Compose) {
		this.release(c.key);
		const id = await this.#settled(c);
		this.#saved.delete(c.key);
		if (id) await this.#act([id], 'delete').catch((e) => this.#failed(e));
		this.refreshSoon(800);
	}

	/** A message sent before as a new one, to change and send again: what
	 * Outlook calls Resend. It carries its own signature already. With
	 * only, it goes just to those: the ones it didn't reach. A wrong
	 * address stands there without its name, to see and correct it. */
	async editAsNew(m: Pick<Summary, 'id' | 'accountId'>, only?: { email: string; why?: string }[]) {
		await this.#begin('again ' + m.id, () => this.#asNew(m, only));
	}
	async #asNew(m: Pick<Summary, 'id' | 'accountId'>, only?: { email: string; why?: string }[]) {
		const full = await this.#whole(m.id);
		if (!full) return;
		const { html, left } = await this.#withImages(m.id, full.body.html, full.attachments);
		const everyone = [...full.to, ...full.cc, ...full.bcc];
		const people = only
			? { to: formatAddresses(only.map(({ email, why }) => (why !== 'unknown' && why !== 'domain' && everyone.find((p) => p.email.toLowerCase() === email.toLowerCase())) || { email, name: '' })), cc: '', bcc: '', showCc: false }
			: { to: formatAddresses(full.to), cc: formatAddresses(full.cc), bcc: formatAddresses(full.bcc), showCc: full.cc.length + full.bcc.length > 0 };
		this.compose(
			{
				accountId: m.accountId, ...people,
				subject: full.subject, html: full.body.plain ? html.replace(/^<div class="petrel-plain">|<\/div>$/g, '') : html, important: !!full.important,
				identityId: this.accountById(m.accountId)?.identities?.find((i) => i.email === full.from[0]?.email.toLowerCase())?.id,
				attachments: this.#filesOf(full, left)
			},
			'',
			true
		);
	}

	/** Opens the message a delivery report is about, to send it again to
	 * whom it didn't reach. */
	async sendAgain(report: Message) {
		try {
			const { id } = await api<{ id: string }>('/api/mail/original?id=' + encodeURIComponent(report.id));
			await this.editAsNew({ id, accountId: report.accountId }, report.bounce?.to);
		} catch (e) {
			this.#failed(e);
		}
	}

	/** Everything a person sent me, in the mailbox shown. */
	mailFrom(email: string) {
		this.go('inbox', this.account, 'from:' + word(email));
	}

	/** Attaches a file of another message, dragged over from it. */
	attachPart(key: number, f: DraggedPart) {
		const c = this.composes.find((x) => x.key === key);
		if (!c || c.attachments.some((a) => a.message === f.message && a.part === f.part)) return;
		this.updateCompose(key, { attachments: [...c.attachments, { key: ++this.#seq, name: f.name, size: f.size, type: f.type, message: f.message, part: f.part }] });
	}

	/** Opens a saved draft in the compose window. */
	async editDraft(m: Pick<Summary, 'id' | 'accountId'>) {
		const open = this.composes.find((c) => c.draftId === m.id || this.#idsOf(c.key).has(m.id));
		if (open) return this.updateCompose(open.key, { min: false, at: undefined });
		// The list may still show a draft as it was before the last save. Each
		// save makes a new one: the window just closed has it, or its newest.
		const key = [...this.#draftIds].find(([, ids]) => ids.has(m.id))?.[0];
		const closing = key === undefined ? undefined : this.#closing.get(key);
		if (closing) {
			this.#closing.delete(closing.key);
			this.composes = [...this.composes, closing];
			return;
		}
		const id = (key !== undefined && this.#saved.get(key)) || m.id;
		await this.#begin('draft ' + id, () => this.#openDraft({ id, accountId: m.accountId }));
	}
	async #openDraft(m: Pick<Summary, 'id' | 'accountId'>) {
		const full = await this.#whole(m.id);
		if (!full) return;
		// Its images in the text stay there, not as attachments.
		const { html, left } = await this.#withImages(m.id, full.body.html, full.attachments);
		this.compose({
			accountId: m.accountId, to: formatAddresses(full.to), cc: formatAddresses(full.cc), bcc: formatAddresses(full.bcc), showCc: full.cc.length + full.bcc.length > 0,
			subject: full.subject, html: full.body.plain ? html.replace(/^<div class="petrel-plain">|<\/div>$/g, '') : html, draftId: m.id,
			important: !!full.important,
			identityId: this.accountById(m.accountId)?.identities?.find((i) => i.email === full.from[0]?.email.toLowerCase())?.id,
			attachments: this.#filesOf(full, left)
		});
	}

	/** A message's HTML with its images (cid:) as data: URLs, so a reply,
	 * forward or reopened draft shows them, and sending takes them along.
	 * Left are those that couldn't be had. */
	async #withImages(id: string, html: string, atts: Attachment[]): Promise<{ html: string; left: Set<string> }> {
		const left = new Set<string>();
		const got = await Promise.all(
			atts.map(async (a) => {
				if (!a.cid || !cidIn(a.cid).test(html)) return;
				try {
					if (!a.type.startsWith('image/')) throw new Error(a.type);
					const res = await fetch(`/api/mail/attachment?id=${encodeURIComponent(id)}&part=${encodeURIComponent('cid:' + a.cid)}`);
					if (!res.ok) throw new Error(res.statusText);
					return { a, url: await dataURL(await res.blob()) };
				} catch {
					left.add(a.id);
					return { a, url: '' };
				}
			})
		);
		for (const x of got) {
			if (!x) continue;
			// Its place in the text would only show a broken picture.
			if (!x.url) html = html.replace(/<img\b[^>]*>/gi, (tag) => (cidIn(x.a.cid!).test(tag) ? '' : tag));
			else html = html.replace(cidIn(x.a.cid!), () => x.url);
		}
		return { html, left };
	}
	/** The files of a message to send on, or of a draft. A picture that
	 * couldn't be put in the text goes along as one, rather than be lost. */
	#filesOf(m: Message, left: Set<string>) {
		const files = m.attachments.filter((a) => !inText(m.body.html, a) || left.has(a.id));
		if (left.size) this.notify(t('m.t.picturesAttached'), undefined, true);
		return files.map((a) => ({ key: ++this.#seq, name: a.name, size: a.size, type: a.type, message: m.id, part: a.id }));
	}

	/** Messages waiting out their Undo time: each sends now when called. */
	#outbox = new Set<() => void>();

	/** Whether a message is still waiting to go: leaving the page sends it
	 * at once, and asks to stay until it has. */
	get sending() {
		return this.#outbox.size > 0;
	}

	/** Sends every waiting message now, as the page is about to close. */
	flushOutbox() {
		for (const go of [...this.#outbox]) go();
	}

	/** Sends after a few seconds (Settings: Undo send), so "Undo" can still stop it. */
	send(c: Compose, html: string, text: string, archive = false) {
		if (this.giveBack(archive ? 'archive' : 'send', c, html, text)) return;
		this.closeCompose(c.key);
		let cancelled = false;
		const wait = Math.min(30, Math.max(5, this.prefs.undoSend ?? 5)) * 1000;
		const go = () => {
			clearTimeout(timer);
			this.#outbox.delete(go);
			void deliver();
		};
		const timer = setTimeout(() => go(), wait);
		this.#outbox.add(go);
		// Kept until it's gone, so a crash or a reload doesn't lose it.
		this.release(c.key);
		const k: Kept = { id: `${TAB}-${c.key}`, tab: TAB, kind: 'send', c: { ...c, draftId: this.#draftOf(c) }, html, text, key: Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) => n.toString(36)).join('-'), archive, at: Date.now() };
		if (!c.encrypt) keep(k);
		const deliver = async () => {
			if (cancelled) return;
			cancelled = true; // once only
			await this.#deliver(k);
		};
		this.notify(
			t('m.t.sending'),
			() => {
				if (cancelled) return;
				cancelled = true;
				clearTimeout(timer);
				this.#outbox.delete(go);
				this.#reopen(k);
			},
			false,
			wait
		);
	}

	// ─── Signatures ────────────────────────────────────────

	/** Those kept by name, to pick while writing. */
	signatures = $state.raw<Signature[]>([]);
	#signaturesAsked = false;
	async loadSignatures() {
		if (this.#signaturesAsked) return;
		this.#signaturesAsked = true;
		try {
			this.signatures = await api<Signature[]>('/api/mail/signatures');
		} catch {
			this.#signaturesAsked = false; // the address's own is there; asked again next time
		}
	}

	// ─── Booking pages ─────────────────────────────────────

	bookings = $state.raw<BookingPage[] | null>(null); // null: not loaded yet
	bookingsFailed = $state('');
	async loadBookings() {
		try {
			this.bookings = await api<BookingPage[]>('/api/cal/booking');
			this.bookingsFailed = '';
		} catch (e) {
			this.bookingsFailed = (e as Error).message;
		}
	}
	/** Makes or changes a page; throws what went wrong. */
	async saveBooking(b: BookingPage) {
		const now = await post<BookingPage>('/api/cal/booking', b);
		const list = this.bookings ?? [];
		this.bookings = b.id ? list.map((x) => (x.id === b.id ? now : x)) : [...list, now];
	}
	async dropBooking(id: number) {
		await post('/api/cal/booking', { id, delete: true });
		this.bookings = (this.bookings ?? []).filter((x) => x.id !== id);
	}
	bookingURL = (b: BookingPage) => `${location.origin}/book/${b.slug}`;
	async copyBooking(b: BookingPage) {
		try {
			await navigator.clipboard.writeText(this.bookingURL(b));
			this.notify(t('book.copied'));
		} catch {
			this.notify(this.bookingURL(b)); // no clipboard: to copy by hand
		}
	}

	// ─── Templates ─────────────────────────────────────────

	templates = $state<Template[] | null>(null); // null: not loaded yet

	async loadTemplates() {
		try {
			this.templates = await api<Template[]>('/api/mail/templates');
		} catch (e) {
			this.templates ??= [];
			this.#failed(e);
		}
	}

	async saveTemplate(name: string, subject: string, html: string): Promise<boolean> {
		try {
			const saved = await post<Template>('/api/mail/templates', { name, subject, html });
			this.templates = [...(this.templates ?? []).filter((x) => x.id !== saved.id), saved].sort((a, b) => a.name.localeCompare(b.name));
			this.notify(t('m.tpl.saved', { name: saved.name }));
			return true;
		} catch (e) {
			this.#failed(e);
			return false;
		}
	}

	async deleteTemplate(id: number) {
		const before = this.templates;
		this.templates = (this.templates ?? []).filter((x) => x.id !== id);
		try {
			await post('/api/mail/templates', { id, delete: true });
			this.notify(t('m.tpl.deleted'));
		} catch (e) {
			this.templates = before;
			this.#failed(e);
		}
	}

	// ─── Send later ────────────────────────────────────────

	async loadScheduled() {
		try {
			await this.#newest('scheduled', () => api<Scheduled[]>('/api/mail/scheduled'), (l) => (this.scheduled = l));
		} catch {
			// Keeps the last list; the next refresh tries again.
		}
	}

	/** Keeps a message to send at a time; it waits on the server. */
	async schedule(c: Compose, html: string, text: string, at: Date) {
		if (this.giveBack('schedule', c, html, text, at)) return;
		this.closeCompose(c.key);
		this.#supersede();
		try {
			const draftId = await this.#settled(c);
			const res = await post<{ id: number }>('/api/mail/schedule', { ...this.#payload({ ...c, draftId }, dressed(html, writeStyle(this.prefs)), text), sendAt: at.toISOString() });
			this.#saved.delete(c.key);
			this.#used(c.accountId);
			// Undo: back to Drafts, and the window opens again on it.
			this.notify(t('m.sl.scheduled', { when: this.when(at) }), async () => {
				try {
					const back = await post<{ draftId: string }>('/api/mail/scheduled', { id: res.id, action: 'cancel' });
					if (back.draftId) await this.editDraft({ id: back.draftId, accountId: c.accountId });
				} catch (e) {
					this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
				}
				await this.loadScheduled();
				this.refreshSoon(400);
			});
			await this.loadScheduled();
			if (c.followUp) void this.loadFollowUps();
			this.refreshSoon(800);
		} catch (e) {
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
			this.composes = [...this.composes, { ...c, draftId: this.#draftOf(c), html, min: false }];
		}
	}

	/** A day and time, as "tomorrow, 08:00" or "Mon, 5 Jan, 08:00". */
	when(at: Date): string {
		const day = new Date(at), now = new Date();
		day.setHours(0, 0, 0, 0);
		now.setHours(0, 0, 0, 0);
		const days = Math.round((+day - +now) / 864e5);
		const time = at.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit' });
		if (days === 0 || days === 1) {
			const rel = new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' }).format(days, 'day');
			return `${rel}, ${time}`;
		}
		return at.toLocaleString(locale(), { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
	}

	// ─── Follow-ups ────────────────────────────────────────

	// ─── Tasks ─────────────────────────────────────────────
	// To-dos in the user's calendars (VTODO), as Gmail's and Outlook's tasks:
	// keel keeps them beside the events, for the whole suite to see.

	/** Some mailbox has a calendar of its own, to keep tasks in. */
	canTask = $state(false);

	async loadTasks() {
		try {
			// A list asked for before a change doesn't know of it: it would tick
			// a task on again. Asked for once more, when that is saved.
			for (let again = true, tries = 0; again && tries < 5; tries++) {
				await this.#taskSaves;
				const turn = this.#taskTurn;
				again = false;
				await this.#newest('tasks', () => api<Task[]>('/api/cal/tasks'), (l) => (turn === this.#taskTurn ? (this.tasks = l) : (again = true)));
			}
			if (!this.canTask && !this.tasks.length) {
				if (!this.calendars.length) await this.loadCalendars();
				this.canTask = this.calendars.some((c) => !c.shared);
			}
			if (this.tasks.length) this.canTask = true;
		} catch {
			// Keeps the last list.
		}
	}

	/** Tasks by calendar and UID, which is how a step names its task. */
	#taskAt = $derived(new Map(this.tasks.map((x) => [x.calendar + ' ' + x.uid, x])));
	/** The task this is a step of. One level, as Google and Outlook have:
	 * deeper ones, from other apps, stand on their own. */
	stepOf(x: Task): Task | undefined {
		const up = x.parent ? this.#taskAt.get(x.calendar + ' ' + x.parent) : undefined;
		return up && !(up.parent && this.#taskAt.has(up.calendar + ' ' + up.parent)) ? up : undefined;
	}
	/** A task's steps, in the order they were added. */
	steps(task: Task): Task[] {
		return this.tasks.filter((x) => x.parent === task.uid && this.stepOf(x) === task && !this.isRemoved(x)).sort((a, b) => a.created.localeCompare(b.created) || a.id.localeCompare(b.id));
	}
	/** Adds a step to a task, shown at once. */
	async addStep(task: Task, title: string): Promise<boolean> {
		const id = 'new:' + crypto.randomUUID();
		this.#taskTurn++;
		this.tasks = [...this.tasks, { id, uid: id, parent: task.uid, calendar: task.calendar, account: task.account, title, done: false, created: new Date().toISOString() }];
		try {
			const save = this.#taskSaves.then(() => post('/api/cal/tasks', { calendar: task.calendar, parent: task.uid, title }));
			this.#taskSaves = save.catch(() => {});
			await save;
			await this.loadTasks();
			return true;
		} catch (e) {
			this.tasks = this.tasks.filter((x) => x.id !== id);
			this.#failed(e);
			return false;
		}
	}

	/** The task that is open in the list, to its note and dates. */
	taskOpen = $state('');

	/** Makes a task of a message: its subject, linking back to it. */
	async addTask(m: Summary) {
		await this.#addTasks([m]);
	}

	/** Makes tasks of conversations, one each. */
	async addTasks(ids: string[]) {
		await this.#addTasks(ids.map((id) => this.item(id)?.latest).filter((m) => !!m));
	}

	async #addTasks(list: Summary[]) {
		if (!list.length) return;
		// Shown and said at once, until the server has them.
		const soon: Task[] = list.map((m) => {
			const id = 'new:' + crypto.randomUUID();
			const title = m.subject.replace(/^((re|fwd?|aw|wg)\s*:\s*)+/i, '').trim() || t('m.noSubject');
			return { id, uid: id, calendar: '', account: m.accountId, title, message: m.id, done: false, created: new Date().toISOString() };
		});
		const ids = new Set(soon.map((x) => x.id));
		const hide = () => (this.tasks = this.tasks.filter((x) => !ids.has(x.id)));
		const made: string[] = [];
		let undone = false;
		this.#taskTurn++;
		this.tasks = [...soon, ...this.tasks];
		const save = this.#taskSaves.then(async () => {
			for (const [back, x] of soon.entries()) {
				if (undone) return;
				const { id } = await post<{ id: string }>('/api/cal/tasks', { account: x.account, title: x.title, message: x.message, note: '', back });
				made.push(id);
				ids.add(id);
			}
		});
		this.#taskSaves = save.catch(() => {});
		this.notify(t('m.tk.added'), () => {
			undone = true;
			this.#taskTurn++;
			hide();
			const gone = this.#taskSaves.then(async () => {
				for (const id of made) await post('/api/cal/delete', { id });
			});
			this.#taskSaves = gone.catch((e) => this.#failed(e));
			void this.#taskSaves.then(() => this.loadTasks());
		});
		try {
			await save;
		} catch (e) {
			hide();
			if (!undone) this.#failed(e);
		}
		await this.loadTasks();
	}

	/** Adds a task typed in, due on a day or not. */
	async newTask(title: string, due?: string): Promise<boolean> {
		return !!title.trim() && this.newTasks([{ title, due }]);
	}
	/** Several at once, the first on top. */
	async newTasks(list: { title: string; due?: string }[]): Promise<boolean> {
		// Shown at once, until the server has them.
		const soon: Task[] = list.map((x) => {
			const id = 'new:' + crypto.randomUUID();
			return { id, uid: id, calendar: '', account: 0, title: x.title, due: x.due, done: false, created: new Date().toISOString() };
		});
		this.#taskTurn++;
		this.tasks = [...soon, ...this.tasks];
		try {
			// Where the mailbox last used has a calendar, else the first that does.
			if (!this.calendars.length) await this.loadCalendars();
			const own = this.calendars.filter((c) => !c.shared);
			const at = own.find((c) => c.account === this.defaultAccount()) ?? own[0];
			const account = at?.account ?? this.defaultAccount();
			const save = this.#taskSaves.then(async () => {
				for (const [back, x] of list.entries()) await post('/api/cal/tasks', { account, title: x.title, due: x.due ?? null, back });
			});
			this.#taskSaves = save.catch(() => {});
			await save;
			await this.loadTasks();
			return true;
		} catch (e) {
			this.tasks = this.tasks.filter((x) => !soon.some((y) => y.id === x.id));
			this.#failed(e);
			// Some may be there.
			if (list.length > 1) await this.loadTasks();
			return false;
		}
	}

	/** Ticks a task off, or on again. */
	async checkTask(task: Task) {
		const done = !task.done;
		if (done && this.taskOpen === task.id) this.taskOpen = '';
		const saving = this.saveTask(task, { done });
		// Said at once: the note before it would offer to undo something else.
		if (done && !task.repeat) this.notify(t('m.tk.checked'), () => void this.saveTask(this.tasks.find((x) => x.id === task.id) ?? task, { done: false }));
		else if (done) this.#supersede();
		await saving;
		const next = done && task.repeat ? this.tasks.find((x) => x.id === task.id && !x.done && x.due) : undefined;
		if (next) {
			const day = new Intl.DateTimeFormat(locale(), { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' }).format(new Date(next.due!));
			// Its steps are there to be done again.
			const again = this.steps(next).filter((x) => x.done);
			for (const x of again) void this.saveTask(x, { done: false });
			this.notify(t('m.tk.rep.next', { x: day }), () => {
				void this.saveTask(next, { due: task.due });
				for (const x of again) void this.saveTask({ ...x, done: false }, { done: true });
			});
		} else if (done && task.repeat) this.notify(t('m.tk.checked'), () => void this.saveTask(this.tasks.find((x) => x.id === task.id) ?? task, { done: false }));
	}

	/** Counts the changes made here to tasks. */
	#taskTurn = 0;
	/** Saves wait for each other: a note and then a date, in that order. */
	#taskSaves: Promise<unknown> = Promise.resolve();

	async saveTask(task: Task, patch: Partial<Pick<Task, 'title' | 'done' | 'due' | 'note' | 'repeat'>>) {
		const next = { ...task, ...patch };
		// Repeating counts from a day.
		if (patch.repeat && !next.due) next.due = ymd(new Date()) + 'T00:00:00Z';
		if (!next.due) next.repeat = '';
		this.#taskTurn++;
		this.tasks = this.tasks.map((x) => (x.id === task.id ? next : x));
		try {
			const save = this.#taskSaves.then(() => post('/api/cal/tasks', { id: task.id, title: next.title, note: next.note ?? '', due: next.due || null, done: next.done, repeat: next.repeat ?? '', today: ymd(new Date()) }));
			const mine = (this.#taskSaves = save.catch(() => {}));
			await save;
			// Done, it is back for its next day; open again or on another day,
			// it goes to its place in the list, once nothing else is on its way.
			if ((patch.done && next.repeat) || ((patch.done === false || 'due' in patch) && this.#taskSaves === mine)) await this.loadTasks();
		} catch (e) {
			this.#failed(e);
			await this.loadTasks();
		}
	}

	deleteTask(task: Task) {
		this.taskOpen = '';
		this.removeEvent(task, '', t('m.tk.deleted'), this.steps(task).map((x) => x.id));
	}


	/** Sent messages waiting for a reply; recheck looks again for replies to due ones. */
	async loadFollowUps(recheck = false) {
		try {
			await this.#newest('followUps', () => api<FollowUp[]>('/api/mail/followups' + (recheck ? '?recheck=1' : '')), (l) => (this.followUps = l));
		} catch {
			// Keeps the last list.
		}
	}

	async dismissFollowUp(id: number) {
		this.followUps = this.followUps.filter((f) => f.id !== id);
		try {
			await post('/api/mail/followups', { id });
		} catch (e) {
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
			await this.loadFollowUps();
		}
	}

	/** Calls the sending off and opens the message to write on. */
	async editScheduled(s: Scheduled): Promise<boolean> {
		try {
			const { draftId } = await post<{ draftId: string }>('/api/mail/scheduled', { id: s.id, action: 'cancel' });
			await this.editDraft({ id: draftId, accountId: s.accountId });
			this.notify(t('m.sl.editing'));
			return true;
		} catch (e) {
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
			return false;
		} finally {
			void this.loadScheduled();
			this.refreshSoon(400);
		}
	}

	/** Another time to send a waiting message at. */
	async reschedule(s: Scheduled, at: Date, undo = true) {
		this.scheduled = this.scheduled.map((x) => (x.id === s.id ? { ...x, sendAt: at.toISOString() } : x));
		try {
			await post('/api/mail/scheduled', { id: s.id, action: 'move', sendAt: at.toISOString() });
			const was = new Date(s.sendAt);
			this.notify(t('m.sl.scheduled', { when: this.when(at) }), undo && was > new Date() ? () => void this.reschedule(s, was, false) : undefined);
		} catch (e) {
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
		}
		await this.loadScheduled();
		void this.loadFollowUps();
	}

	async scheduledAction(id: number, action: 'cancel' | 'now') {
		this.scheduled = this.scheduled.filter((x) => x.id !== id);
		try {
			await post('/api/mail/scheduled', { id, action });
			this.notify(t(action === 'cancel' ? 'm.sl.cancelled' : 'm.sl.sentNow'));
		} catch (e) {
			this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true);
		}
		await this.loadScheduled();
		this.refreshSoon(400);
	}

	// ─── Preferences ───────────────────────────────────────

	/** Opens the settings, at a category if given. */
	openSettings(at: SettingsSection | '' = '') {
		this.ui.settingsAt = at;
		this.ui.settings = true;
	}
	setPref<K extends keyof Prefs>(k: K, v: Prefs[K]) {
		if (k === 'threads' && this.openId) {
			const it = this.item(this.openId);
			this.close(false);
			if (it) queueMicrotask(() => this.open(v ? it.latest.threadId : it.latest.id, false));
		}
		this.prefs = { ...this.prefs, [k]: v };
		this.savePrefs();
		// Other apps on the parent domain take the theme too.
		if (k === 'mode') shareTheme(v as 'light' | 'dark' | 'system');
	}

	#prefsTimer: ReturnType<typeof setTimeout> | undefined;
	/** Keeps preferences in a cookie (for the first paint) and on the server
	 * (to follow the user to other browsers). */
	savePrefs() {
		const { images: _images, labels: _labels, lastAccount: _account, lastCalendar: _calendar, primary: _primary, favorites: _favorites, vips: _vips, vipOnly: _vipOnly, recentSearches: _searches, searches: _saved, unsubscribed: _left, apart: _apart, calendars: _calendars, highlights: _highlights, senderTabs: _senders, keys: _keys, ...look } = this.prefs;
		document.cookie = `petrel_prefs=${encodeURIComponent(JSON.stringify(look))}; path=/; max-age=31536000; samesite=lax`;
		this.#prefsSoon(800);
	}
	/** The settings as the server has them, each as JSON. */
	#prefsSaved: Record<string, string> = {};
	#prefsNow(): Record<string, string> {
		return Object.fromEntries(Object.entries(this.prefs).flatMap(([k, v]) => (v === undefined || v === null ? [] : [[k, JSON.stringify(v)]])));
	}
	/** Nothing is saved yet: the first change saves them all. */
	prefsAreNew() {
		this.#prefsSaved = {};
	}
	/** Sends what changed and nothing else, so what another device or tab
	 * changed meanwhile stays. */
	async #sendPrefs(closing = false) {
		const now = this.#prefsNow();
		const changed = [...new Set([...Object.keys(now), ...Object.keys(this.#prefsSaved)])].filter((k) => now[k] !== this.#prefsSaved[k]);
		if (!changed.length) return;
		const body = Object.fromEntries(changed.map((k) => [k, now[k] === undefined ? null : JSON.parse(now[k])]));
		await api('/api/mail/prefs', { method: 'PATCH', body: JSON.stringify(body), keepalive: closing });
		const saved = { ...this.#prefsSaved };
		for (const k of changed) {
			if (now[k] === undefined) delete saved[k];
			else saved[k] = now[k];
		}
		this.#prefsSaved = saved;
	}
	/** Saved in a moment, and tried again until the server has them. */
	#prefsSoon(wait: number) {
		clearTimeout(this.#prefsTimer);
		this.#prefsDue = true;
		this.#prefsTimer = setTimeout(async () => {
			this.#prefsDue = false;
			try {
				await inTurn(['prefs'], async () => {
					this.#prefsGoing = true;
					await this.#sendPrefs().finally(() => (this.#prefsGoing = false));
				});
			} catch (e) {
				const status = (e as { status?: number }).status ?? 0;
				if ((unreached(e) || status >= 500) && !this.#prefsDue) this.#prefsSoon(Math.min(Math.max(wait, 2000) * 2, 60_000));
			}
		}, wait);
	}
	#prefsDue = false;
	#prefsGoing = false;
	/** The page is closing: settings just changed go now, also those on their
	 * way, which the browser may call off. */
	flushPrefs() {
		if (!this.#prefsDue && !this.#prefsGoing) return;
		clearTimeout(this.#prefsTimer);
		this.#prefsDue = false;
		this.#sendPrefs(true).catch(() => {});
	}

	/** People and contact groups (with members, and no email of their own) matching q. */
	/** Never suggests an address again that was only learned from messages. */
	forget(email: string) {
		return post('/api/mail/contacts/forget', { email }).catch((e) => this.notify(t('m.t.error', { x: (e as Error).message }), undefined, true));
	}

	async suggest(q: string): Promise<{ name?: string; email: string; learned?: boolean; members?: { name?: string; email: string }[] }[]> {
		try {
			return await api('/api/mail/contacts?q=' + encodeURIComponent(q));
		} catch {
			return [];
		}
	}
}
