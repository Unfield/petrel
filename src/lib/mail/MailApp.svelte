<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { fromMailto } from './mailto';
	import { goto, t } from '@ternkit/tern';
	import { onMount } from 'svelte';
	import { pushState, signOutDevice } from '$lib/push';
	import CalendarView from './CalendarView.svelte';
	import FilesView from './FilesView.svelte';
	import Compose from './Compose.svelte';
	import Help from './Help.svelte';
	import ShareCalendar from './ShareCalendar.svelte';
	import ScheduledList from './ScheduledList.svelte';
	import FollowUpList from './FollowUpList.svelte';
	import TaskList from './TaskList.svelte';
	import SubscriptionList from './SubscriptionList.svelte';
	import SearchOptions from './SearchOptions.svelte';
	import Icon from './Icon.svelte';
	import MessageList from './MessageList.svelte';
	import Palette from './Palette.svelte';
	import Reader from './Reader.svelte';
	import Settings from './Settings.svelte';
	import Sidebar from './Sidebar.svelte';
	import { MailStore } from './store.svelte';
	import type { Account, CalEvent, Prefs } from './types';
	import { locale } from './util';
	import { accentFg, hue, initials, isMac } from './util';
	import { filePicker } from './filepicker.svelte';
	import { shared } from '$lib/shared.svelte';
	import './mail.css';

	let {
		user,
		accounts,
		prefs,
		apps = [],
		files = null
	}: {
		user: { name: string; email: string };
		accounts: Omit<Account, 'mailboxes'>[];
		prefs: Prefs;
		apps?: { name: string; url: string; icon?: string; self?: boolean }[];
		files?: { name: string; url: string; invoices?: boolean } | null;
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
	store.accounts = accounts.map((a) => ({ ...a, mailboxes: [] }));

	let mobile = $state(false);
	let width = $state(1440);
	let systemDark = $state(false);
	let resizing = $state<'' | 'cols' | 'rows'>('');
	let main = $state<HTMLElement>();
	let searchInput = $state<HTMLInputElement>();
	let userMenu = $state(false);
	let appMenu = $state(false);
	// Narrow windows collapse the sidebar, and below 900px show one pane at a time.
	const layout = $derived(mobile || width < 900 ? 'off' : store.prefs.layout);
	const rail = $derived(store.prefs.rail || (!mobile && width < 1100));
	const dark = $derived(store.prefs.mode === 'dark' || (store.prefs.mode === 'system' && systemDark));
	$effect(() => {
		store.dark = dark;
	});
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

		let events: EventSource | undefined;
		store.loadPgp();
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
				if (mailto) {
					const { html, ...m } = fromMailto(mailto);
					store.compose(m, html);
				} else if (to) store.compose({ to: to + ', ' });
			});
			store.loadList();
			store.fromURL(new URL(location.href));
			// New mail and changes from other devices arrive here.
			events = new EventSource('/api/mail/events');
			events.addEventListener('change', async () => {
				const before = store.unread('inbox', 'all');
				clearTimeout(liveTimer);
				liveTimer = setTimeout(async () => {
					await store.loadAccounts();
					await store.loadList({ silent: true });
					if (store.unread('inbox', 'all') > before) {
						store.notify(t('m.t.newMail'));
						desktop();
					}
				}, 400);
			});
		}
		// Back and forward show what their address asks for.
		const onPop = () => store.fromURL(new URL(location.href));
		addEventListener('popstate', onPop);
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
		return () => {
			removeEventListener('beforeunload', onLeave);
			removeEventListener('popstate', onPop);
			navigator.serviceWorker?.removeEventListener('message', onWorker);
			mq.removeEventListener('change', onMq);
			dq.removeEventListener('change', onDq);
			events?.close();
		};
	});
	let liveTimer: ReturnType<typeof setTimeout>;

	// As Gmail: the inbox's unread count in the tab, and on the icon of
	// the installed app.
	const inboxUnread = $derived(hasAccounts ? store.unread('inbox', 'all') : 0);
	const title = $derived((inboxUnread ? `(${inboxUnread}) ` : '') + (store.view === 'calendar' ? t('cal.title') : store.view === 'files' ? t('m.files.title') : store.folderName()));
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
	function desktop() {
		// With push on, the service worker shows it already.
		if (store.push === 'on' || !store.prefs.notify || typeof Notification === 'undefined' || Notification.permission !== 'granted' || !document.hidden) return;
		const m = store.folder === 'inbox' ? store.items.find((i) => !i.latest.seen)?.latest : undefined;
		const from = m?.from[0];
		const n = new Notification(m ? (from?.name || from?.email || t('m.t.newMail')) : t('m.t.newMail'), {
			body: m ? `${m.subject || t('m.noSubject')}\n${m.preview}`.slice(0, 180) : undefined,
			icon: '/favicon.svg',
			tag: 'petrel-new-mail'
		});
		n.onclick = () => {
			window.focus();
			if (m) store.open(store.items.find((i) => i.msgs.some((x) => x.id === m.id))?.id ?? m.id);
			n.close();
		};
	}

	// Event reminders while Petrel is open, as calendar apps give them:
	// the next day's events every ten minutes, checked each minute. Each
	// reminder shows once, in this tab or another (kept in localStorage).
	let upcoming: CalEvent[] = [];
	let upcomingAt = 0;
	async function remind() {
		if (!hasAccounts) return;
		const now = Date.now();
		if (now - upcomingAt > 10 * 60e3) {
			upcomingAt = now;
			upcoming = await store.loadEvents(new Date(now - 3600e3), new Date(now + 8 * 86400e3)).catch(() => upcoming);
		}
		let seen: Record<string, number> = {};
		try {
			seen = JSON.parse(localStorage.getItem('petrel-reminded') ?? '{}');
		} catch {}
		for (const [k, at] of Object.entries(seen)) if (at < now - 86400e3) delete seen[k];
		for (const e of upcoming) {
			if (e.reminder === undefined) continue;
			const start = +new Date(e.start);
			const key = `${e.uid}@${e.start}`;
			// Due, and not more than 15 minutes late (the event still to come or just begun).
			if (now < start - e.reminder * 60e3 || now > start + 15 * 60e3 || seen[key]) continue;
			seen[key] = now;
			const when = e.allDay ? t('cal.rem.today') : new Date(e.start).toLocaleTimeString(locale(), { hour: 'numeric', minute: '2-digit' });
			const title = e.title || t('cal.untitled');
			store.notify(e.allDay ? t('cal.rem.toastDay', { x: title }) : t('cal.rem.toast', { x: title, t: when }), undefined, false, 10000);
			if (typeof Notification !== 'undefined' && Notification.permission === 'granted' && document.hidden) {
				const n = new Notification(e.title || t('cal.untitled'), { body: [when, e.location].filter(Boolean).join(' · '), icon: '/favicon.svg', tag: 'petrel-reminder-' + key });
				n.onclick = () => {
					window.focus();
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
				store.notify(msg, undefined, false, 10000);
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
		const first = setTimeout(remind, 5000);
		const every = setInterval(remind, 60e3);
		return () => {
			clearTimeout(first);
			clearInterval(every);
		};
	});

	// Search as you type, a moment after the last key.
	let searchTimer: ReturnType<typeof setTimeout>;
	// Under an empty, focused search box: recent searches and search words.
	let searchFocus = $state(false);
	const searchHints = ['is:unread', 'has:attachment', 'is:starred', 'from:'];
	function searchFor(q: string, run = true) {
		store.search = q;
		searchInput?.focus();
		if (!run) return;
		store.checked.clear();
		store.loadList();
		store.rememberSearch();
	}
	function searched() {
		clearTimeout(searchTimer);
		searchTimer = setTimeout(() => {
			store.checked.clear();
			store.loadList();
		}, 300);
	}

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
			userMenu = false;
			appMenu = false;
		}
	}

	function scrollToCursor(id?: string) {
		if (!id) return;
		requestAnimationFrame(() => document.querySelector(`.row[data-id="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest' }));
	}

	/** The first key of a two-key shortcut (g i, * a), for a moment. */
	let prefix = '';
	let prefixTimer: ReturnType<typeof setTimeout> | undefined;

	function keydown(e: KeyboardEvent) {
		const mod = e.metaKey || e.ctrlKey;
		if (mod && e.key.toLowerCase() === 'k') {
			e.preventDefault();
			store.ui.palette = !store.ui.palette;
			return;
		}
		if (e.key === 'Escape') {
			// An open menu closes first.
			if (document.querySelector('.pop-wrap .pop')) return closeMenus();
			if (store.ui.help) return void (store.ui.help = false);
			if (store.ui.palette) return void (store.ui.palette = false);
			if (store.ui.settings) return void (store.ui.settings = false);
			if (userMenu) return void (userMenu = false);
			if (appMenu) return void (appMenu = false);
			if (store.ui.drawer) return void (store.ui.drawer = false);
			const max = store.composes.find((c) => c.max);
			if (max) return store.updateCompose(max.key, { max: false });
			if ((e.target as HTMLElement).closest?.('.compose')) return;
			if (store.checked.size) return store.checked.clear();
			if (store.openId && layout === 'off') return store.close();
			return;
		}
		if (store.ui.palette || store.ui.help) return;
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
		if (el.closest?.('input, textarea, select, [contenteditable="true"]') || mod || e.altKey) return;
		const cur = store.openId ?? store.cursorId;
		const target = store.replyTarget();
		const keys: Record<string, () => unknown> = {
			j: () => scrollToCursor(store.step(1)),
			k: () => scrollToCursor(store.step(-1)),
			ArrowDown: () => scrollToCursor(store.step(1)),
			ArrowUp: () => scrollToCursor(store.step(-1)),
			Enter: () => store.cursorId && !store.openId && store.open(store.cursorId),
			o: () => store.cursorId && store.open(store.cursorId),
			u: () => layout === 'off' && store.close(),
			e: () => cur && !store.inTrash && store.archive([cur]),
			'#': () => cur && store.trash([cur]),
			'!': () => cur && store.folder !== 'junk' && store.junk([cur]),
			z: () => {
				const u = store.toast?.undo;
				if (!u) return;
				store.toast = null;
				u();
			},
			Delete: () => cur && store.trash([cur]),
			s: () => cur && store.toggleFlag(cur),
			m: () => cur && (store.item(cur) && store.isMuted(store.item(cur)!) ? store.unmute([cur]) : store.mute([cur])),
			x: () => cur && (store.checked.has(cur) ? store.checked.delete(cur) : store.checked.add(cur)),
			r: () => target && store.reply(target, 'reply'),
			a: () => target && store.reply(target, 'replyAll'),
			f: () => target && store.reply(target, 'forward'),
			c: () => hasAccounts && store.compose(),
			'/': () => searchInput?.focus(),
			'?': () => (store.ui.help = true),
			I: () => cur && store.setSeen(store.idsOf([cur]).map((m) => m.id), true),
			U: () => cur && store.setSeen(store.idsOf([cur]).map((m) => m.id), false),
			';': () => store.expandAll(),
			':': () => store.collapseAll()
		};
		// Two-key shortcuts, as in Gmail: g then a folder, * then a selection.
		if (prefix) {
			const first = prefix;
			prefix = '';
			clearTimeout(prefixTimer);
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
		}
		if (e.key === 'g' || e.key === '*') {
			prefix = e.key;
			prefixTimer = setTimeout(() => (prefix = ''), 1500);
			return;
		}
		const fn = keys[e.key];
		if (fn) {
			e.preventDefault();
			fn();
		}
	}
</script>

<svelte:head><title>{title ? `${title} · ${brand.name}` : brand.name}</title></svelte:head>

<svelte:window onkeydown={keydown} onclick={clicked} bind:innerWidth={width} />

<div
	class="pm app"
	class:rail
	class:drawer-open={store.ui.drawer}
	class:resizing={!!resizing}
	class:rows={resizing === 'rows'}
	data-mode={store.prefs.mode}
	data-preset={store.prefs.preset}
	data-density={store.prefs.density}
	dir={store.prefs.rtl ? 'rtl' : 'ltr'}
	style:--accent={store.prefs.accent}
	style:--accent-fg={accentFg(store.prefs.accent)}
	style:--list-w="{store.prefs.listW}px"
	style:--list-h="{store.prefs.listH}%"
>
	<header class="topbar">
		<button class="icon-btn" onclick={() => (mobile ? (store.ui.drawer = !store.ui.drawer) : store.setPref('rail', !store.prefs.rail))} title={t('m.a.menu')} aria-label={t('m.a.menu')}><Icon name="menu" /></button>
		{#if apps.length}
			<div class="pop-wrap">
				<button class="icon-btn" onclick={() => (appMenu = !appMenu)} title={t('m.a.apps')} aria-label={t('m.a.apps')} aria-expanded={appMenu}><Icon name="apps" /></button>
				{#if appMenu}
					<div class="pop" role="menu">
						<div class="pop-title">{t('m.a.apps')}</div>
						{#each apps as a (a.self ? '' : a.url)}
							{#if a.self}
								<a role="menuitem" href="/mail" aria-current="page"><Icon name={a.icon || 'mail'} size={16} />{a.name || brand.name}</a>
							{:else}
								<a role="menuitem" href={a.url}><Icon name={a.icon || 'external'} size={16} />{a.name}</a>
							{/if}
						{/each}
					</div>
				{/if}
			</div>
		{/if}
		<a class="brand" href="/mail" onclick={(e) => (e.preventDefault(), store.go('inbox', 'all'))}>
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
			<span class="wordmark">{brand.name}</span>
		</a>
		<!-- Clicks on the box, outside its buttons and panels, go to the field. -->
		<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
		<div class="search" onclick={(e) => (e.target === e.currentTarget || (e.target as Element).closest('svg:not(button svg)')) && searchInput?.focus()}>
			<Icon name="search" />
			<input bind:this={searchInput} type="search" aria-label={t('m.search')} bind:value={store.search} oninput={searched} onfocus={() => (searchFocus = true)} onblur={() => (searchFocus = false)} onkeydown={(e) => (e.key === 'Escape' ? ((store.search = ''), store.loadList(), searchInput?.blur()) : e.key === 'Enter' && store.rememberSearch())} placeholder={t('m.search')} autocomplete="off" spellcheck="false" disabled={!hasAccounts} />
			{#if searchFocus && !store.search}
				<!-- svelte-ignore a11y_no_static_element_interactions -->
				<div class="pop search-pop" onmousedown={(e) => e.preventDefault()}>
					{#if store.prefs.recentSearches?.length}
						<div class="pop-title search-pop-head">{t('m.recent')}<button class="cc-toggle" onclick={() => store.setPref('recentSearches', [])}>{t('m.recentClear')}</button></div>
						{#each store.prefs.recentSearches as q (q)}
							<button role="menuitem" onclick={() => searchFor(q)}><Icon name="clock" size={16} /><span class="search-q">{q}</span></button>
						{/each}
					{/if}
					<div class="pop-title">{t('m.searchHints')}</div>
					<div class="search-hints">
						{#each searchHints as h (h)}<button class="chip" onclick={() => searchFor(h === 'from:' ? h : h + ' ', h !== 'from:')}>{h}</button>{/each}
					</div>
				</div>
			{/if}
			{#if store.search}<button class="icon-btn sm" onclick={() => ((store.search = ''), store.loadList())} aria-label={t('m.a.clear')}><Icon name="x" /></button>{/if}
			<kbd class="kbd">/</kbd>
			{#if hasAccounts}<SearchOptions query={store.search} onsearch={(q) => (q ? searchFor(q) : ((store.search = ''), store.loadList()))} />{/if}
		</div>
		<div class="top-actions">
			<button class="cmdk hide-m" onclick={() => (store.ui.palette = true)} title={t('m.a.palette')}><Icon name="command" /><span>{mod === '⌘' ? '⌘K' : 'Ctrl K'}</span></button>
			<button class="icon-btn hide-m" onclick={() => (store.ui.help = true)} title={t('m.a.help')} aria-label={t('m.a.help')}><Icon name="keyboard" /></button>
			<button class="icon-btn" onclick={() => store.setPref('mode', dark ? 'light' : 'dark')} title={t('m.a.theme')} aria-label={t('m.a.theme')}><Icon name={dark ? 'sun' : 'moon'} /></button>
			<button class="icon-btn" onclick={() => (store.ui.settings = true)} title={t('m.a.settings')} aria-label={t('m.a.settings')}><Icon name="sliders" /></button>
			<div class="pop-wrap">
				<button class="me-btn" onclick={() => (userMenu = !userMenu)} title={user.name || user.email} aria-expanded={userMenu}>
					<span class="av" style:--h={hue(user.email)} style:--avatar="34px">{initials(user.name || user.email)}</span>
				</button>
				{#if userMenu}
					<div class="pop end" role="menu">
						<div class="pop-title">{user.name || user.email}<span>{user.email}</span></div>
						<a role="menuitem" href="/settings"><Icon name="user" size={16} />{t('m.a.account')}</a>
						<a role="menuitem" href="/settings/mailboxes"><Icon name="inbox" size={16} />{t('m.a.mailboxes')}</a>
						<form method="POST" action="/logout" onsubmit={signOutDevice}><button role="menuitem" type="submit"><Icon name="logout" size={16} />{t('m.a.signOut')}</button></form>
					</div>
				{/if}
			</div>
		</div>
	</header>

	<div class="shell">
		<Sidebar {store} />
		{#if !hasAccounts}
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
				<main class="main" class:reading={!!store.openId && !!store.item(store.openId)} data-layout={layout} bind:this={main}>
					<MessageList {store} />
					<!-- svelte-ignore a11y_no_static_element_interactions -->
					<div class="divider" onpointerdown={startResize} ondblclick={() => (store.setPref('listW', 420), store.setPref('listH', 44))}></div>
					<Reader {store} mobile={layout === 'off'} />
				</main>
			{/if}
		{/if}
	</div>

	{#if hasAccounts}
		<button class="fab" onclick={() => store.compose()}><Icon name="pencil" /><span>{t('m.compose')}</span></button>
	{/if}

	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="scrim" class:show={store.ui.settings || store.ui.drawer} onclick={() => ((store.ui.settings = false), (store.ui.drawer = false))}></div>
	<Settings {store} {dark} />
	{#if store.ui.palette}<Palette {store} />{/if}
	{#if store.ui.help}<Help {store} />{/if}
	{#if store.ui.share}<ShareCalendar {store} />{/if}
	{#if store.ui.scheduled}<ScheduledList {store} />{/if}
	{#if store.ui.followUps}<FollowUpList {store} />{/if}
	{#if store.ui.tasks}<TaskList {store} />{/if}
	{#if store.ui.subscriptions}<SubscriptionList {store} />{/if}

	<div class="composes">
		{#each store.composes as c (c.key)}<Compose {store} {c} />{/each}
	</div>

	<div class="toast" class:show={!!store.toast} class:error={store.toast?.error} role="status" aria-live="polite">
		{#if store.toast}
			<span class="tmsg">{store.toast.msg}</span>
			{#if store.toast.undo}
				<button
					onclick={() => {
						const u = store.toast?.undo;
						store.toast = null;
						u?.();
					}}>{t('m.undo')}</button
				>
			{/if}
			<button class="x" onclick={() => (store.toast = null)} aria-label="Close"><Icon name="x" size={16} /></button>
		{/if}
	</div>
</div>
