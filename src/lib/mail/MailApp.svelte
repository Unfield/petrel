<script lang="ts">
	import { plainKey } from './keymap';
	import { brand as brandName } from '$lib/brand.svelte';
	import { fromMailto } from './mailto';
	import { goto, i18n, t } from '@ternkit/tern';
	import { AppBar, type AppBarApp } from '@ternkit/tern/ui';
	import type { MenuItem } from '@ternkit/tern/ui';
	import { icon } from './iconSnippet';
	import { onMount, tick, untrack } from 'svelte';
	import { pushState, signOut } from '$lib/push';
	import CalendarView from './CalendarView.svelte';
	import ContactsView from './ContactsView.svelte';
	import FilesView from './FilesView.svelte';
	import Compose from './Compose.svelte';
	import Help from './Help.svelte';
	import Booking from './Booking.svelte';
	import ShareCalendar from './ShareCalendar.svelte';
	import ScheduledList from './ScheduledList.svelte';
	import FollowUpList from './FollowUpList.svelte';
	import TaskList from './TaskList.svelte';
	import SubscriptionList from './SubscriptionList.svelte';
	import Sweep from './Sweep.svelte';
	import SearchBox from './SearchBox.svelte';
	import Ask from './Ask.svelte';
	import { menuDone, menuKeys } from './focus';
	import Icon from './Icon.svelte';
	import MessageList from './MessageList.svelte';
	import NetBar from './NetBar.svelte';
	import Palette from './Palette.svelte';
	import Reader from './Reader.svelte';
	import Settings from './Settings.svelte';
	import Sidebar from './Sidebar.svelte';
	import { MailStore } from './store.svelte';
	import type { Account, CalEvent, Prefs, Summary } from './types';
	import { locale } from './util';
	import { setRegion } from './region.svelte';
	import { accentFill, accentFg, hue, initials, isMac, keepFiles } from './util';
	import { filePicker } from './filepicker.svelte';
	import { chooseLocale, shared } from '$lib/shared.svelte';
	import './mail.css';

	let {
		user,
		accounts,
		prefs,
		newPrefs = false,
		apps = [],
		files = null,
		solo = false,
		write = ''
	}: {
		user: { name: string; email: string };
		accounts: Omit<Account, 'mailboxes'>[];
		prefs: Prefs;
		newPrefs?: boolean;
		apps?: { name: string; url: string; icon?: string; self?: boolean }[];
		files?: { name: string; url: string; invoices?: boolean } | null;
		/** A window with one conversation (?window=1). */
		solo?: boolean;
		/** Of a message being written instead (&write=…). */
		write?: string;
	} = $props();

	// The provider's file picker for Compose and the reader (PETREL_FILES).
	$effect.pre(() => {
		filePicker.name = files?.name ?? '';
		filePicker.url = files?.url ?? '';
		filePicker.invoices = !!files?.invoices;
	});

	// svelte-ignore state_referenced_locally
	const store = new MailStore(prefs, accounts.length);
	// svelte-ignore state_referenced_locally
	store.solo = solo;
	// A window to write in (?window=1&write=…).
	// svelte-ignore state_referenced_locally
	store.apart = solo ? write : '';
	const writing = untrack(() => !!store.apart);
	// Before anything is drawn with a time in it.
	$effect.pre(() => setRegion(store.prefs));
	// svelte-ignore state_referenced_locally
	if (newPrefs) store.prefsAreNew();
	// svelte-ignore state_referenced_locally
	store.accounts = accounts.map((a) => ({ ...a, mailboxes: [] }));

	let mobile = $state(false);
	let width = $state(1440);
	let systemDark = $state(false);
	let resizing = $state<'' | 'cols' | 'rows'>('');
	let main = $state<HTMLElement>();
	let searchInput = $state<HTMLInputElement>();
	const LANGS: Record<string, string> = { en: 'English', de: 'Deutsch' };
	// The app switcher (PETREL_APPS), Petrel in its place.
	const switcher = $derived<AppBarApp[]>(apps.map((a) => ({ id: a.self ? 'petrel' : a.url, label: a.name || brandName.name, href: a.self ? '/mail' : a.url, icon: icon(a.icon || (a.self ? 'mail' : 'external')) })));
	const accountItems = $derived<MenuItem[]>([
		{ label: t('m.a.account'), href: '/settings', icon: icon('user') },
		{ label: t('m.a.mailboxes'), href: '/settings/mailboxes', icon: icon('inbox') },
		{ label: t('m.a.help'), icon: icon('keyboard'), onselect: () => (store.ui.help = true) }
	]);
	// Narrow windows collapse the sidebar, and below 900px show one pane at a time.
	// The answer under the open conversation; the others are windows.
	const inlined = $derived(store.inlineReply(store.conversation()));
	$effect(() => {
		store.inline = !mobile;
	});
	// Tasks sit beside everything else where there's room, and over it else.
	const TASKS = 350;
	const docked = $derived(!solo && !mobile && width >= 1240);
	const room = $derived(width - (store.ui.tasks && docked ? TASKS : 0));
	const layout = $derived(solo || mobile || room < 860 ? 'off' : store.prefs.layout);
	const rail = $derived(store.prefs.rail || (!mobile && room < (store.view === 'calendar' ? 1060 : 1100)));
	// They stay open on this device, beside the rest.
	let restored = $state(false);
	$effect(() => {
		if (docked && restored) localStorage.setItem('petrel-tasks-open', store.ui.tasks ? '1' : '');
	});
	const dark = $derived(store.prefs.mode === 'dark' || (store.prefs.mode === 'system' && systemDark));
	$effect(() => {
		store.dark = dark;
	});
	// On a phone, Back closes what covers the page, as in an app: writing (it
	// is kept as a draft), the settings or the menu. Those get a step of their
	// own in the history, taken back when they're closed another way.
	const covered = $derived(mobile && !writing && (store.ui.settings || store.ui.drawer || store.composes.some((c) => !c.min)));
	let uncover: ReturnType<typeof setTimeout> | undefined;
	let returning = false;
	const cover = () => history.state?.petrelCover || history.pushState({ ...history.state, petrelCover: true }, '', location.href);
	$effect(() => {
		if (!covered) return;
		clearTimeout(uncover);
		untrack(cover);
		// A new page may have taken the step over by then.
		return () => (uncover = setTimeout(() => {
			if (location.pathname !== '/mail' || !history.state?.petrelCover) return;
			returning = true;
			history.back();
		}));
	});
	/** Takes Back for what covers the page; false when nothing does. */
	function closeCover(): boolean {
		if (returning) {
			// Closed already. What it changed meanwhile stays, such as an
			// answered conversation now archived.
			returning = false;
			history.replaceState(history.state, '', store.href());
			return true;
		}
		if (!covered || history.state?.petrelCover) return false;
		if (store.ui.settings) store.ui.settings = false;
		else if (store.ui.drawer) store.ui.drawer = false;
		else window.dispatchEvent(new CustomEvent('petrel:closecompose', { detail: store.composes.findLast((c) => !c.min)?.key }));
		// Another window below.
		void tick().then(() => covered && cover());
		return true;
	}
	const mod = isMac() ? '⌘' : 'Ctrl';
	const hasAccounts = $derived(store.accounts.length > 0);

	// A theme changed in another app (the shared cookie) shows here too.
	$effect(() => {
		const v = shared.theme;
		if (v && v !== store.prefs.mode) store.prefs = { ...store.prefs, mode: v };
	});

	onMount(() => {
		const mq = matchMedia('(max-width: 720px)');
		const dq = matchMedia('(prefers-color-scheme: dark)');
		mobile = mq.matches;
		systemDark = dq.matches;
		const onMq = () => (mobile = mq.matches);
		const onDq = () => (systemDark = dq.matches);
		mq.addEventListener('change', onMq);
		dq.addEventListener('change', onDq);

		if (innerWidth >= 1240 && !solo && localStorage.getItem('petrel-tasks-open')) store.ui.tasks = true;
		restored = true;
		let events: EventSource | undefined;
		const unwatch = store.watchNet();
		store.loadPgp();
		store.afterClosing();
		if (accounts.length) {
			// /mail?to=… opens a message to someone, as from the address book.
			const q = new URLSearchParams(location.search);
			const to = q.get('to');
			// /mail?mailto=… is a mailto: link the browser handed over, with
			// Petrel as its mail handler (Settings).
			const mailto = q.get('mailto');
			if (to || mailto) history.replaceState(history.state, '', location.pathname);
			// Once the mailboxes are known, so it has its sender.
			store.loadAccounts().then(() => {
				// Again a little later: a reload's old page may still be closing.
				if (!solo) void store.recover().then(() => (again2 = setTimeout(() => void store.recover(), 5000)));
				if (mailto) {
					const { html, ...m } = fromMailto(mailto);
					store.compose(m, html);
				} else if (to) store.compose({ to: to + ', ' });
			});
			if (writing) void store.loadAccounts().then(() => store.takeApart()).then((ok) => ok || (gone = true));
			else if (solo) void store.openAlone(q.getAll('open')).then((ok) => ok || (gone = true));
			else {
				store.loadList();
				store.fromURL(new URL(location.href));
			}
			// New mail and changes from other devices arrive here.
			const listen = () => {
				events?.close();
				let ready = false;
				events = new EventSource('/api/mail/events');
				// Connected again, such as after sleep: what came meanwhile
				// is told of like any other.
				events.addEventListener('ready', () => (ready ? change() : (ready = true)));
				// Given up on for good (signed out, or an update of Petrel): it's
				// opened again once the server answers.
				events.addEventListener('error', () => {
					if (events?.readyState !== EventSource.CLOSED) return;
					clearTimeout(again);
					again = setTimeout(() => void store.probe(), 4000);
				});
				events.addEventListener('change', change);
			};
			reopen = () => events?.readyState !== EventSource.OPEN && listen();
			const change = async () => {
				// Not counted yet, just after opening: nothing to compare with.
				const before = store.accounts.some((a) => a.mailboxes.length) ? store.unread('inbox', 'all') : Infinity;
				clearTimeout(liveTimer);
				liveTimer = setTimeout(async () => {
					await store.loadAccounts();
					await store.loadList({ silent: true });
					let n = store.unread('inbox', 'all') - before;
					const list = await arrived();
					// The count stays the same when one is read elsewhere just as
					// another comes: what came since then is new all the same.
					// A message sent just before Petrel was opened may arrive after.
					const since = Math.max(opened - 5 * 60e3, Date.now() - 10 * 60e3);
					const fresh = list.filter((m) => !known.has(same(m)) && +new Date(m.date) > since);
					// Only now: the list can have a message before word of it comes.
					for (const m of [...list, ...store.messages]) known.add(same(m));
					if (n <= 0) n = fresh.length;
					if (n > 0) {
						// Not over a note that is showing: its Undo would be gone.
						// One about earlier mail gives way.
						// What just came first, whenever it was sent.
						const news = [...fresh, ...list.filter((m) => !fresh.includes(m))];
						if (!store.toast || store.toast.news) store.notifyNews(n, news.slice(0, n));
						desktop(news);
					}
				}, 400);
			};
			if (writing) reopen = () => {};
			else listen();
			if (!writing) void arrived().then((l) => l.forEach((m) => known.add(same(m))));
		} else if (new URLSearchParams(location.search).get('view') === 'contacts') store.fromURL(new URL(location.href));
		// Back and forward show what their address asks for.
		// The router needn't load anything for them.
		const onPop = (e: PopStateEvent) => {
			if (location.pathname !== '/mail') return;
			e.stopImmediatePropagation();
			if (closeCover()) return;
			store.fromURL(new URL(location.href));
		};
		addEventListener('popstate', onPop, true);
		// A tapped notification of new mail opens its message here.
		pushState().then((s) => (store.push = s));
		const onWorker = async (e: MessageEvent) => {
			if (e.data?.type !== 'petrel:open' || typeof e.data.url !== 'string' || !e.data.url.startsWith('/mail')) return;
			await goto(e.data.url, { noScroll: true, keepFocus: true });
			store.fromURL(new URL(location.href));
		};
		navigator.serviceWorker?.addEventListener('message', onWorker);
		// Closing the tab while a message waits out its Undo time sends it
		// now, and asks to stay until the request has gone.
		const onLeave = (e: BeforeUnloadEvent) => {
			if (!store.sending) return;
			store.flushOutbox();
			e.preventDefault();
		};
		addEventListener('beforeunload', onLeave);
		const shut = store.openDesk();
		const onHide = () => store.flushPrefs();
		addEventListener('pagehide', onHide);
		return () => {
			shut();
			removeEventListener('beforeunload', onLeave);
			removeEventListener('pagehide', onHide);
			store.flushPrefs();
			removeEventListener('popstate', onPop, true);
			navigator.serviceWorker?.removeEventListener('message', onWorker);
			mq.removeEventListener('change', onMq);
			dq.removeEventListener('change', onDq);
			events?.close();
			clearTimeout(again);
			clearTimeout(again2);
			unwatch();
		};
	});
	/** The window's conversation is no longer there. */
	let gone = $state(false);
	let liveTimer: ReturnType<typeof setTimeout>;
	let again: ReturnType<typeof setTimeout>;
	let again2: ReturnType<typeof setTimeout>;
	let reopen: () => void = () => {};
	$effect(() => {
		if (store.back) reopen();
	});

	// As Gmail: the inbox's unread count in the tab, and on the icon of
	// the installed app.
	const inboxUnread = $derived(hasAccounts ? store.unread('inbox', 'all') : 0);
	const title = $derived(writing ? store.composes[0]?.subject || t('m.c.new') : solo ? store.opened?.latest.subject || t('m.noSubject') : (inboxUnread ? `(${inboxUnread}) ` : '') + (store.view === 'calendar' ? t('cal.title') : store.view === 'files' ? t('m.files.title') : store.view === 'contacts' ? t('nav.contacts') : store.title));
	$effect(() => {
		const n = navigator as Navigator & { setAppBadge?: (n: number) => Promise<void>; clearAppBadge?: () => Promise<void> };
		if (inboxUnread) n.setAppBadge?.(inboxUnread).catch(() => {});
		else n.clearAppBadge?.().catch(() => {});
	});
	// Each change of view, folder or open message gets its own address.
	$effect(() => {
		store.href();
		if (hasAccounts) store.syncURL();
	});

	// A desktop notification, while Petrel is in the background, for the
	// newest unread message when the inbox is open.
	let toldAt = Date.now();
	const opened = Date.now();
	/** Mail seen here already; its ID changes with its folder. */
	const known = new Set<string>();
	const same = (m: Summary) => [m.accountId, m.date, m.from[0]?.email, m.subject].join(' ');
	/** The unread mail in the inboxes, the newest first, whatever is shown. */
	const arrived = () =>
		fetch('/api/mail/messages?account=all&mailbox=inbox&unread=true&limit=20')
			.then((r) => (r.ok ? (r.json() as Promise<{ messages: Summary[] }>) : null))
			.then((r) => (r?.messages ?? []).filter((x) => !x.seen), () => [] as Summary[]);
	function desktop(list: Summary[]) {
		// With push on, the service worker shows it already.
		if (store.push === 'on' || !store.prefs.notify || typeof Notification === 'undefined' || Notification.permission !== 'granted' || !document.hidden) return;
		focus();
		if (store.focusUntil) return void (held = true);
		held = false;
		let m: Summary | undefined = list[0];
		if (store.prefs.vipOnly && store.prefs.vips?.length) {
			m = list.find((x) => store.isVip(x.from[0]?.email) && +new Date(x.date) > toldAt);
			if (!m) return;
			toldAt = +new Date(m.date);
		}
		const from = m?.from[0];
		const n = new Notification(m ? (from?.name || from?.email || t('m.t.newMail')) : t('m.t.newMail'), {
			body: m ? `${m.subject || t('m.noSubject')}\n${m.preview}`.slice(0, 180) : undefined,
			icon: '/favicon.svg',
			tag: 'petrel-new-mail'
		});
		n.onclick = () => {
			window.focus();
			if (m) void store.showMessage(m);
			n.close();
		};
	}

	// Event reminders while Petrel is open, as calendar apps give them:
	// the next day's events every ten minutes, checked each minute. Each
	// reminder shows once, in this tab or another (kept in localStorage).
	let upcoming: CalEvent[] = [];
	// Focus time in my own calendars: mail's notifications wait for its end.
	let held = false;
	function focus() {
		const now = Date.now();
		const theirs = new Set(store.calendars.filter((c) => c.shared).map((c) => c.id));
		store.focusUntil = Math.max(0, ...upcoming.filter((e) => e.focus && !e.allDay && !theirs.has(e.calendar) && +new Date(e.start) <= now && +new Date(e.end) > now).map((e) => +new Date(e.end)));
	}
	$effect(() => {
		if (!store.eventsChanged) return;
		upcomingAt = 0;
		untrack(() => void remind());
	});
	let upcomingAt = 0;
	async function remind() {
		if (!hasAccounts) return;
		const now = Date.now();
		if (now - upcomingAt > 10 * 60e3) {
			upcomingAt = now;
			upcoming = await store.loadEvents(new Date(now - 3600e3), new Date(now + 8 * 86400e3)).catch(() => upcoming);
		}
		if (upcoming.some((e) => e.focus) && !store.calendars.length) await store.loadCalendars().catch(() => {});
		focus();
		if (held && !store.focusUntil) {
			const list = await arrived();
			held = false;
			if (list.length) desktop(list); // else all of it is read by now
		}
		let seen: Record<string, number> = {};
		try {
			seen = JSON.parse(localStorage.getItem('petrel-reminded') ?? '{}');
		} catch {}
		for (const [k, at] of Object.entries(seen)) if (at < now - 86400e3) delete seen[k];
		for (const e of upcoming) {
			if (e.reminder === undefined || e.cancelled) continue;
			const start = +new Date(e.start);
			const key = `${e.uid}@${e.start}`;
			// Due, and not more than 15 minutes late (the event still to come or just begun).
			if (now < start - e.reminder * 60e3 || now > start + 15 * 60e3 || seen[key]) continue;
			seen[key] = now;
			const when = e.allDay ? t('cal.rem.today') : new Date(e.start).toLocaleTimeString(locale(), { hour: 'numeric', minute: '2-digit' });
			const title = e.title || t('cal.untitled');
			store.announce(e.allDay ? t('cal.rem.toastDay', { x: title }) : t('cal.rem.toast', { x: title, t: when }), 10000);
			if (typeof Notification !== 'undefined' && Notification.permission === 'granted' && document.hidden) {
				const n = new Notification(e.title || t('cal.untitled'), { body: [when, e.location].filter(Boolean).join(' · '), icon: '/favicon.svg', tag: 'petrel-reminder-' + key });
				n.onclick = () => {
					window.focus();
					const s = new Date(e.start);
					store.calDate = new Date(s.getFullYear(), s.getMonth(), s.getDate());
					store.showCalendar();
					n.close();
				};
			}
		}
		localStorage.setItem('petrel-reminded', JSON.stringify(seen));
		// Open tasks due today: one notice a day, as Outlook's task reminders.
		const local = `${new Date().getFullYear()}-${String(new Date().getMonth() + 1).padStart(2, '0')}-${String(new Date().getDate()).padStart(2, '0')}`;
		if (localStorage.getItem('petrel-tasks-due') !== local) {
			const due = store.tasks.filter((x) => !x.done && x.due?.slice(0, 10) === local);
			if (due.length) {
				localStorage.setItem('petrel-tasks-due', local);
				const msg = due.length === 1 ? t('m.tk.dueOne', { x: due[0].title }) : t('m.tk.dueMany', { n: due.length });
				store.announce(msg, 10000);
				if (typeof Notification !== 'undefined' && Notification.permission === 'granted' && document.hidden) {
					const n = new Notification(msg, { icon: '/favicon.svg', tag: 'petrel-tasks-due' });
					n.onclick = () => {
						window.focus();
						store.ui.tasks = true;
						n.close();
					};
				}
			}
		}
	}
	onMount(() => {
		void store.loadPictures();
		const every = setInterval(() => !document.hidden && store.loadPictures(), 30 * 60e3);
		return () => clearInterval(every);
	});
	onMount(() => {
		const first = setTimeout(remind, 5000);
		const every = setInterval(remind, 60e3);
		return () => {
			clearTimeout(first);
			clearInterval(every);
		};
	});

	function startResize(e: PointerEvent) {
		if (layout === 'off' || !main) return;
		const div = e.currentTarget as HTMLElement;
		div.setPointerCapture(e.pointerId);
		resizing = layout === 'below' ? 'rows' : 'cols';
		const mainRect = main.getBoundingClientRect();
		const listRect = (main.firstElementChild as HTMLElement).getBoundingClientRect();
		const move = (ev: PointerEvent) => {
			if (layout === 'right') {
				const w = store.prefs.rtl ? listRect.right - ev.clientX : ev.clientX - listRect.left;
				store.prefs = { ...store.prefs, listW: Math.round(Math.max(300, Math.min(w, mainRect.width - 380))) };
			} else {
				const h = ((ev.clientY - mainRect.top) / mainRect.height) * 100;
				store.prefs = { ...store.prefs, listH: Math.round(Math.max(22, Math.min(h, 75))) };
			}
		};
		const up = () => {
			div.removeEventListener('pointermove', move);
			div.removeEventListener('pointerup', up);
			resizing = '';
			store.savePrefs();
		};
		div.addEventListener('pointermove', move);
		div.addEventListener('pointerup', up);
	}

	const closeMenus = () => window.dispatchEvent(new CustomEvent('petrel:closemenus'));
	// A click outside a menu closes it.
	function clicked(e: MouseEvent) {
		if (!(e.target as HTMLElement).closest?.('.pop-wrap')) {
			closeMenus();
		}
	}

	function scrollToCursor(id?: string) {
		if (!id) return;
		requestAnimationFrame(() => document.querySelector(`.row[data-id="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest' }));
	}

	/** Space and the paging keys scroll the open message, or the list; Space
	 * at a message's end goes on to the next, as in Gmail and Outlook. */
	function page(e: KeyboardEvent): boolean {
		const by = { ' ': e.shiftKey ? -1 : 1, PageDown: 1, PageUp: -1, Home: -Infinity, End: Infinity }[e.key];
		if (!by || (e.target as HTMLElement).closest?.('button, a, summary, audio, video, [role=button], [role=menu]') || document.querySelector('.pop-wrap .pop, [popover]:popover-open')) return false;
		const box = document.querySelector<HTMLElement>(store.openId ? '.reader-scroll' : '.list');
		if (!box) return false;
		e.preventDefault();
		const end = box.scrollHeight - box.clientHeight;
		if (e.key === ' ' && by > 0 && store.openId && box.scrollTop >= end - 2) {
			// Held down, it stops here.
			if (!e.repeat) scrollToCursor(store.step(1));
			return true;
		}
		// By hand: what keeps the place while a message loads lets go.
		box.dispatchEvent(new WheelEvent('wheel', { bubbles: true }));
		const top = Number.isFinite(by) ? box.scrollTop + by * Math.max(80, box.clientHeight - 60) : by > 0 ? end : 0;
		box.scrollTo({ top, behavior: e.repeat || matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' });
		return true;
	}

	/** Scrolling down a list, the button to write gets out of its way. */
	let goingDown = $state(false);
	let listTop = 0;
	function listScrolled(e: Event) {
		const el = e.target as HTMLElement;
		if (!el.classList?.contains('list')) return;
		const by = el.scrollTop - listTop;
		if (Math.abs(by) < 6 && el.scrollTop > 6) return;
		goingDown = by > 0 && el.scrollTop > 6;
		listTop = el.scrollTop;
	}
	/** The first key of a two-key shortcut (g i, * a), for a moment. */
	let prefix = '';
	let prefixTimer: ReturnType<typeof setTimeout> | undefined;

	function keydown(e: KeyboardEvent) {
		if (writing) return; // there's only the message
		const mod = e.metaKey || e.ctrlKey;
		if (mod && e.key.toLowerCase() === 'k') {
			e.preventDefault();
			store.ui.palette = !store.ui.palette;
			return;
		}
		if (e.key === 'Escape') {
			// Tern's menus (top bar, ⋯, right-click) close themselves.
			if (document.querySelector('[popover]:popover-open')) return;
			// An open menu closes first.
			if (document.querySelector('.pop-wrap .pop')) return closeMenus();
			if (store.ui.help) return void (store.ui.help = false);
			if (store.ui.palette) return void (store.ui.palette = false);
			if (store.ui.settings) return void (store.ui.settings = false);
			if (store.ui.drawer) return void (store.ui.drawer = false);
			const max = store.composes.find((c) => c.max);
			if (max) return store.updateCompose(max.key, { max: false });
			if ((e.target as HTMLElement).closest?.('.compose')) return;
			// A task that moved to another day took the focus with it.
			if (store.taskOpen) return void (store.taskOpen = '');
			if (store.ui.tasks && !docked) return void (store.ui.tasks = false);
			if (store.view === 'calendar') return store.calKeys?.(e);
			if (store.viewKeys?.(e)) return;
			if (document.querySelector('.findbar')) return void window.dispatchEvent(new CustomEvent('petrel:findend'));
			if (store.checked.size) return store.checked.clear();
			if (store.openId && layout === 'off') return store.close();
			if (store.search && store.view === 'mail') {
				store.search = '';
				void store.loadList();
			}
			return;
		}
		// Not for what's behind an open dialog.
		if (store.ui.palette || store.ui.help || store.ui.settings || document.querySelector('.modal-wrap [aria-modal=true]')) return;
		// Quick Steps, as in Outlook: Ctrl+Shift+1 to 9.
		if (e.ctrlKey && e.shiftKey && !e.altKey && /^Digit[1-9]$/.test(e.code)) {
			const s = store.prefs.quickSteps?.[+e.code.slice(5) - 1];
			const on = store.checked.size ? [...store.checked] : [store.openId ?? store.cursorId].filter((x): x is string => !!x);
			if (s && on.length) {
				e.preventDefault();
				store.quickStep(on, s);
			}
			return;
		}
		const el = e.target as HTMLElement;
		if (el.closest?.('input, textarea, select, [contenteditable="true"]')) return;
		const start = store.starting;
		if (start && !mod && (e.key.length === 1 || e.key === 'Backspace')) {
			e.preventDefault(); // nor does Space press the button again
			if (e.repeat && e.key !== 'Backspace') return; // the shortcut, held down
			start.typed = e.key === 'Backspace' ? start.typed.slice(0, -1) : start.typed + e.key;
			return;
		}
		if (e.altKey) return;
		// In the conversation; pressed again in its bar it's the browser's.
		if (mod && !e.shiftKey && e.key.toLowerCase() === 'f' && store.view === 'mail' && store.openId) {
			e.preventDefault();
			window.dispatchEvent(new CustomEvent('petrel:find'));
			return;
		}
		// Ctrl+A is for the list, as in Outlook; in a message it's for its text.
		if (mod && !e.shiftKey && e.key.toLowerCase() === 'a' && store.view === 'mail' && store.items.length && !store.stale && !el.closest?.('.reader-scroll') && !(layout === 'off' && store.openId)) {
			e.preventDefault();
			store.items.forEach((i) => store.checked.add(i.id));
			return;
		}
		if (mod && (store.view === 'contacts' || store.view === 'files')) return void store.viewKeys?.(e);
		if (mod) return;
		// Turned off in the settings: letters and signs do nothing, while
		// arrows, Enter, Delete and Space still work.
		if (store.prefs.keysOff && e.key.length === 1 && e.key !== ' ') return;
		// By the user's own keys, what Petrel calls it.
		const key = plainKey(store.prefs.keys, e.key);
		// The calendar has its own; g and ? work everywhere.
		if (store.view === 'calendar' && !prefix && e.key !== 'g' && e.key !== '?') return store.calKeys?.(e);
		// Contacts have theirs, and files none for a message out of sight.
		if ((store.view === 'contacts' || store.view === 'files') && !prefix && e.key !== 'g' && (store.viewKeys?.(e) || !['c', 'z', '/', '?'].includes(key))) return;
		// Enter on a button presses it.
		if (e.key === 'Enter' && el.closest?.('button, a, summary, [role=button]')) return;
		if (!prefix && page(e)) return;
		const cur = store.openId ?? store.cursorId;
		const target = store.replyTarget();
		// With conversations selected, a shortcut is for all of them.
		const on = store.checked.size ? [...store.checked] : cur ? [cur] : [];
		if (e.shiftKey && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
			e.preventDefault();
			scrollToCursor(store.extend(e.key === 'ArrowDown' ? 1 : -1));
			return;
		}
		const menu = (which: 'move' | 'label' | 'snooze') => {
			if (!on.length) return;
			// With the list alone on screen, the row the cursor is on.
			if (!store.checked.size && !store.openId) store.toggleChecked(on[0]);
			setTimeout(() => window.dispatchEvent(new CustomEvent('petrel:menu', { detail: which })));
		};
		const keys: Record<string, () => unknown> = {
			j: () => scrollToCursor(store.step(1)),
			k: () => scrollToCursor(store.step(-1)),
			ArrowDown: () => scrollToCursor(store.step(1)),
			ArrowUp: () => scrollToCursor(store.step(-1)),
			Enter: () => store.cursorId && !store.openId && store.open(store.cursorId),
			o: () => store.cursorId && store.open(store.cursorId),
			u: () => layout === 'off' && store.close(),
			e: () => on.length && !store.inTrash && store.archive(on),
			'#': () => on.length && store.trash(on),
			'!': () => on.length && store.folder !== 'junk' && store.junk(on),
			z: () => {
				store.undoLast();
			},
			Delete: () => on.length && store.trash(on),
			s: () => on.length && store.toggleFlags(on),
			m: () => on.length && (on.every((id) => store.item(id) && store.isMuted(store.item(id)!)) ? store.unmute(on) : store.mute(on)),
			x: () => cur && store.toggleChecked(cur),
			v: () => menu('move'),
			l: () => menu('label'),
			b: () => menu('snooze'),
			r: () => target && store.reply(target, 'reply'),
			a: () => target && store.reply(target, 'replyAll'),
			f: () => target && store.reply(target, 'forward'),
			c: () => hasAccounts && store.compose(),
			C: () => hasAccounts && store.composeApart(),
			'/': () => searchInput?.focus(),
			'?': () => (store.ui.help = true),
			I: () => on.length && store.setSeen(store.idsOf(on).map((m) => m.id), true),
			U: () => on.length && store.setSeen(store.idsOf(on).map((m) => m.id), false),
			T: () => on.length && store.addTasks(on),
			n: () => store.openId && window.dispatchEvent(new CustomEvent('petrel:message', { detail: 1 })),
			p: () => store.openId && window.dispatchEvent(new CustomEvent('petrel:message', { detail: -1 })),
			';': () => store.expandAll(),
			':': () => store.collapseAll()
		};
		// Two-key shortcuts, as in Gmail: g then a folder, * then a selection.
		if (prefix) {
			const first = prefix;
			prefix = '';
			clearTimeout(prefixTimer);
			if (first === 'g' && e.key === 'k') {
				e.preventDefault();
				store.ui.tasks = !store.ui.tasks;
				return;
			}
			if (first === 'g' && e.key === 'c') {
				e.preventDefault();
				store.showContacts();
				return;
			}
			const go: Record<string, string> = { i: 'inbox', s: 'starred', t: 'sent', d: 'drafts', a: 'archive' };
			const pick: Record<string, () => void> = {
				a: () => store.items.forEach((i) => store.checked.add(i.id)),
				n: () => store.checked.clear(),
				r: () => store.items.forEach((i) => i.msgs.every((m) => m.seen) && store.checked.add(i.id)),
				u: () => store.items.forEach((i) => i.msgs.some((m) => !m.seen) && store.checked.add(i.id))
			};
			const two = first === 'g' ? go[e.key] && (() => store.go(go[e.key])) : pick[e.key];
			if (two) {
				e.preventDefault();
				two();
				return;
			}
			if (store.view !== 'mail') return;
		}
		if (e.key === 'g' || e.key === '*') {
			prefix = e.key;
			prefixTimer = setTimeout(() => (prefix = ''), 1500);
			return;
		}
		const fn = keys[key];
		if (fn) {
			e.preventDefault();
			fn();
		}
	}
</script>

<svelte:head><title>{title ? `${title} · ${brandName.name}` : brandName.name}</title></svelte:head>

<svelte:window onscrollcapture={listScrolled} ondragover={keepFiles} ondrop={keepFiles} onkeydowncapture={(e) => menuKeys(e) && e.stopPropagation()} onkeyup={menuDone} onkeydown={keydown} onclick={clicked} bind:innerWidth={width} />

<div
	class={['pm app', { solo, writing, rail, 'tasks-on': store.ui.tasks && docked, 'drawer-open': store.ui.drawer, resizing: !!resizing, rows: resizing === 'rows' }]}
	data-mode={store.prefs.mode}
	data-preset={store.prefs.preset}
	data-density={store.prefs.density}
	data-preview={store.prefs.previewLines}
	dir={store.prefs.rtl ? 'rtl' : 'ltr'}
	style:--accent={store.prefs.accent}
	style:--accent-fg={accentFg(store.prefs.accent)}
	style:--accent-fill={accentFill(store.prefs.accent)}
	style:--list-w="{store.prefs.listW}px"
	style:--list-h="{store.prefs.listH}%"
>
	{#if !solo}
	<AppBar
		apps={switcher}
		current="petrel"
		home="/mail"
		menu="always"
		menuOpen={mobile ? store.ui.drawer : !store.prefs.rail}
		onmenu={() => (mobile ? (store.ui.drawer = !store.ui.drawer) : store.setPref('rail', !store.prefs.rail))}
		user={{ name: user.name, email: user.email, image: store.picture(user.email) || null }}
		account={accountItems}
		signOut={signOut}
		theme={{ value: store.prefs.mode, onchange: (v) => store.setPref('mode', v) }}
		locale={{ value: i18n.locale, options: i18n.locales.map((l) => ({ value: l, label: LANGS[l] ?? l })), onchange: chooseLocale }}
	>
		{#snippet brand()}
			<span class="mbrand">
				<svg class="logo" width="32" height="32" viewBox="0 0 64 64" aria-hidden="true"
					><rect width="64" height="64" rx="17" fill="var(--accent)" /><g transform="translate(9 4.6) scale(.72)"
						><path d="M6 31c8.5-7.5 17.5-7 26 3.5C40.5 24 49.5 23.5 58 31c-8.6-2.4-17 .8-26 10.8C23 31.8 14.6 28.6 6 31z" fill="var(--accent-fg)" /><path
							d="M14 50c3-2.6 6-2.6 9 0s6 2.6 9 0 6-2.6 9 0 6 2.6 9 0"
							fill="none"
							stroke="var(--accent-fg)"
							stroke-width="4"
							stroke-linecap="round"
							opacity=".6"
						/></g
					></svg
				>
				<span class="wordmark">{brandName.name}</span>
			</span>
		{/snippet}
		{#snippet search()}
			<SearchBox {store} disabled={!hasAccounts} bind:input={searchInput} />
		{/snippet}
		{#snippet actions()}
			<div class="top-actions">
				<button class="cmdk hide-m" onclick={() => (store.ui.palette = true)} title={t('m.a.palette')}><Icon name="command" /><span>{mod === '⌘' ? '⌘K' : 'Ctrl K'}</span></button>
				<button class="icon-btn" onclick={() => store.openSettings()} title={t('m.a.settings')} aria-label={t('m.a.settings')}><Icon name="gear" /></button>
			</div>
		{/snippet}
	</AppBar>
	{/if}

	<div class="shell">
		{#if !solo}<Sidebar {store} />{/if}
		{#if store.view === 'contacts'}
			<main class="main" data-layout="off"><ContactsView {store} /></main>
		{:else if !hasAccounts}
			<main class="main" data-layout="off">
				<section class="pane welcome">
					<div class="mark">
						<svg width="64" height="64" viewBox="0 0 64 64" aria-hidden="true"
							><path d="M6 31c8.5-7.5 17.5-7 26 3.5C40.5 24 49.5 23.5 58 31c-8.6-2.4-17 .8-26 10.8C23 31.8 14.6 28.6 6 31z" fill="var(--accent)" /><path
								d="M14 50c3-2.6 6-2.6 9 0s6 2.6 9 0 6-2.6 9 0 6 2.6 9 0"
								fill="none"
								stroke="var(--accent)"
								stroke-width="3.6"
								stroke-linecap="round"
								opacity=".55"
							/></svg
						>
					</div>
					<h1>{t('m.empty.noAccounts')}</h1>
					<p>{t('m.empty.noAccountsSub')}</p>
					<div class="protocols"><span>JMAP</span><span>IMAP</span><span>POP3</span><span>SMTP</span></div>
					<a class="btn primary" href="/settings/mailboxes"><Icon name="plus" size={16} />{t('m.empty.connect')}</a>
				</section>
			</main>
		{:else}
			{#if store.view === 'calendar'}
				<main class="main" data-layout="off"><CalendarView {store} /></main>
			{:else if store.view === 'files'}
				<main class="main" data-layout="off"><FilesView {store} /></main>
			{:else}
				<main class={['main', { reading: !!store.openId && !!store.item(store.openId) }]} data-layout={layout} bind:this={main}>
					{#if solo}
						{#if gone}<section class="pane list-pane"><div class="empty"><b>{t(writing ? 'm.solo.written' : 'm.solo.gone')}</b></div></section>{/if}
					{:else}<MessageList {store} />{/if}
					<!-- svelte-ignore a11y_no_static_element_interactions -->
					<div class="divider" onpointerdown={startResize} ondblclick={() => (store.setPref('listW', 420), store.setPref('listH', 44))}></div>
					{#if !writing}<Reader {store} mobile={layout === 'off'} />{/if}
				</main>
			{/if}
		{/if}
		{#if store.ui.tasks && hasAccounts && !solo}<TaskList {store} {docked} />{/if}
	</div>

	{#if hasAccounts && !solo && store.view !== 'calendar' && store.view !== 'contacts'}
		<button class={['fab', { small: goingDown }]} onclick={() => store.compose()} aria-label={t('m.compose')}><Icon name="pencil" /><span>{t('m.compose')}</span></button>
	{/if}

	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class={['scrim', { show: store.ui.drawer }]} onclick={() => (store.ui.drawer = false)}></div>
	{#if store.ui.settings}<Settings {store} {dark} />{/if}
	{#if store.ui.palette}<Palette {store} />{/if}
	{#if store.ui.help}<Help {store} />{/if}
	{#if store.ui.share}<ShareCalendar {store} />{/if}
	{#if store.ui.booking}<Booking {store} />{/if}
	{#if store.ui.scheduled}<ScheduledList {store} />{/if}
	{#if store.ui.followUps}<FollowUpList {store} />{/if}
	{#if store.ui.subscriptions}<SubscriptionList {store} />{/if}
	{#if store.sweeping}<Sweep {store} who={store.sweeping} />{/if}

	<div class="composes">
		{#each store.composes.filter((c) => c !== inlined) as c (c.key)}<Compose {store} {c} />{/each}
	</div>

	<NetBar {store} />
	<div class={['toast', { show: !!store.toast, error: store.toast?.error, news: store.toast?.news }]} role="status" aria-live="polite">
		{#if store.toast}
			{#if store.toast.news}
				{const news = $derived(store.toast.news)}
				<span class="tmsg"><span class="sr">{t('m.t.newMail')}: </span>{#if news.who}<b>{news.who}</b>{/if}<span>{store.toast.msg}</span></span>
				{#if news.who || store.view !== 'mail' || store.folder !== 'inbox' || store.shown || store.openId}
					<button onclick={() => {
							const go = news.open;
							store.toast = null;
							go();
						}}>{t('m.t.openNew')}</button>
				{/if}
			{:else}<span class="tmsg">{store.toast.msg}</span>{/if}
			{#if store.toast.undo}
				<button
					onclick={() => store.undoLast()}>{t('m.undo')}</button
				>
			{/if}
			<button class="x" onclick={() => (store.toast = null)} aria-label="Close"><Icon name="x" size={16} /></button>
		{/if}
	</div>
	<Ask />
</div>
