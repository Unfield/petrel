<script lang="ts">
	import { t } from '@ternkit/tern';
	import { SvelteSet } from 'svelte/reactivity';
	import { anchored } from './anchored';
	import Icon from './Icon.svelte';
	import { ask } from './question.svelte';
	import { rest } from './warm';
	import MiniMonth from './MiniMonth.svelte';
	import { dropTarget } from './drag';
	import PointerMenu, { type MenuItem } from './PointerMenu.svelte';
	import { fmtSize, folderTree } from './util';
	import { CAL_COLORS, keywordOf, ROLE_FOLDERS, type MailStore } from './store.svelte';
	import type { Account, CalendarInfo, Favorite, Mailbox, SavedSearch } from './types';

	let { store }: { store: MailStore } = $props();

	// Where the list is: no folder while it shows a search of them all.
	const here = $derived(store.searching ? '' : store.folder);
	// The only mailbox there is counts as chosen, or its folders would show nowhere.
	const acc = $derived(store.accounts.length === 1 ? store.accounts[0] : store.account === 'all' ? undefined : store.accountById(store.account));
	// With one account chosen, only the roles it has, and its own folders too.
	const roles = $derived(
		ROLE_FOLDERS.filter(
			(f) =>
				f.id === 'starred' ||
				f.id === 'all' ||
				(f.id === 'snoozed' ? store.accounts.some((a) => (!acc || a.id === acc.id) && a.mailboxes.some((b) => b.role === 'snoozed')) : !acc || acc.mailboxes.some((b) => b.role === f.id))
		)
	);
	// Storage of the chosen account, or of each one in All inboxes.
	const quotas = $derived(store.accounts.filter((a) => a.quota && (!acc || a.id === acc.id)));
	const pct = (q: { used: number; limit: number }) => (q.limit ? Math.min(100, Math.round((q.used / q.limit) * 100)) : 0);
	const custom = $derived(acc ? folderTree(acc.mailboxes) : []);
	// Folders can be made in IMAP and JMAP mailboxes, not POP3.
	const canFolders = $derived(!!acc && acc.protocol !== 'pop3');
	// What is being named: '' for a new folder, ren: or sub: and a row's key
	// for a folder renamed or made inside another, or a calendar or search.
	let naming = $state<string | null>(null);
	let name = $state('');
	let menu = $state('');
	$effect(() => {
		const close = () => (menu = '');
		window.addEventListener('petrel:closemenus', close);
		return () => window.removeEventListener('petrel:closemenus', close);
	});

	function startNaming(id: string, current = '') {
		naming = id;
		name = current;
		menu = '';
	}
	async function finishNaming() {
		const n = name.trim();
		const id = naming;
		naming = null;
		if (!n || id === null) return;
		if (id === '') {
			if (acc) await makeFolder(id, n, acc);
			return;
		}
		const folder = id.slice('ren:c:'.length);
		const a = store.accounts.find((x) => x.mailboxes.some((b) => b.id === folder));
		if (!a) return;
		if (id.startsWith('ren:')) {
			if (a.mailboxes.find((b) => b.id === folder)?.name !== n && (await store.folderOp('rename', { folder, name: n })) === undefined) again(id, n);
		} else await makeFolder(id, n, a, folder);
	}
	/** Opens it once it's there, unless another list was opened meanwhile. */
	async function makeFolder(id: string, n: string, a: Account, parent?: string) {
		const at = () => [store.view, store.query(), store.openId].join();
		const from = at();
		const made = await store.folderOp('create', { account: a.id, name: n, parent });
		if (made === undefined) again(id, n);
		else if (made && at() === from) store.go(made, !parent || acc?.id === a.id ? store.account : a.id);
	}
	/** What was typed stays when the server doesn't take it, unless something
	 *  else is being written by now. */
	function again(id: string, n: string) {
		if (naming === null && !document.activeElement?.closest('input, textarea, [contenteditable]')) startNaming(id, n);
	}

	// ─── The user's own folders, as a tree ─────────────────

	const SHUT = 'petrel-shut-folders';
	const shut = new SvelteSet<string>(typeof localStorage === 'undefined' ? [] : JSON.parse(localStorage.getItem(SHUT) || '[]'));
	function toggleShut(id: string) {
		if (!shut.delete(id)) shut.add(id);
		localStorage.setItem(SHUT, JSON.stringify([...shut]));
	}
	/** Those in sight, a closed one with what is unread inside it. */
	const treeOf = (a: Account) => {
		const all = folderTree(a.mailboxes, true);
		const hidden = new Set(all.filter((x) => shut.has(x.box.id)).flatMap((x) => x.inside.map((b) => b.id)));
		return all.filter((x) => !hidden.has(x.box.id)).map((x) => ({ ...x, n: x.box.unread + (shut.has(x.box.id) ? x.inside.reduce((n, b) => n + b.unread, 0) : 0) }));
	};
	/** Where a folder can go: any other of its mailbox but what's inside it. */
	const goals = (a: Account, id: string) => {
		const all = folderTree(a.mailboxes);
		const me = all.find((x) => x.box.id === id);
		return me ? all.filter((x) => x.box.id !== id && x.box.id !== me.box.parent && !me.inside.includes(x.box)) : [];
	};
	const nested = (a: Account, id: string) => (folderTree(a.mailboxes).find((x) => x.box.id === id)?.depth ?? 0) > 0;
	let carried = $state.raw<{ id: string; a: Account } | null>(null);
	let onto = $state('');
	const takes = (a: Account, id: string) => !!carried && carried.a.id === a.id && (id ? goals(a, carried.id).some((x) => x.box.id === id) : nested(a, carried.id));
	/** What a row does with a folder dragged over it; '' is the top. */
	const intoFolder = (a: Account, id: string) => ({
		ondragover: (e: DragEvent) => takes(a, id) && (e.preventDefault(), (onto = id || 'top')),
		ondragleave: () => onto === (id || 'top') && (onto = ''),
		ondrop: (e: DragEvent) => {
			if (!takes(a, id)) return;
			e.preventDefault();
			void store.folderOp('move', { folder: carried!.id, parent: id });
			carried = null;
			onto = '';
		}
	});
	let moving = $state.raw<{ a: Account; id: string; x: number; y: number } | null>(null);
	function ownMenu(a: Account, x: ReturnType<typeof treeOf>[number], key: string): MenuItem[] {
		const b = x.box;
		const can = a.protocol !== 'pop3';
		return [
			favItem(b.id, a.id),
			!!b.unread && { icon: 'mailOpen', label: t('m.fo.readAll'), run: () => store.folderOp('readAll', { folder: b.id }) },
			can && 'line',
			can && { icon: 'plus', label: t('m.fo.sub'), run: () => (shut.has(b.id) && toggleShut(b.id), startNaming('sub:' + key)) },
			can && { icon: 'edit', label: t('m.fo.rename'), run: () => startNaming('ren:' + key, b.name) },
			can && (nested(a, b.id) || goals(a, b.id).length > 0) && {
				icon: 'folder',
				label: t('m.fo.move'),
				run: () => {
					const r = document.querySelector(`[data-folder="${CSS.escape(key)}"]`)?.getBoundingClientRect();
					// Once the click that chose this has closed its own menu.
					setTimeout(() => (moving = { a, id: b.id, x: r?.left ?? 20, y: r?.bottom ?? 80 }));
				}
			},
			can && 'line',
			can && { icon: 'trash', label: t('m.fo.delete'), danger: true, run: () => dropFolder(x) }
		];
	}
	const boxesOf = (role: string, a: 'all' | number) => store.accounts.filter((x) => a === 'all' || x.id === a).flatMap((x) => x.mailboxes.filter((b) => b.role === role));
	function roleMenu(role: string, a: 'all' | number): MenuItem[] {
		const boxes = boxesOf(role, a);
		const sum = (k: 'total' | 'unread') => boxes.reduce((n, b) => n + b[k], 0);
		const ids = (some: typeof boxes) => some.map((b) => b.id);
		return [
			favItem(role, a),
			sum('unread') > 0 && { icon: 'mailOpen', label: t('m.fo.readAll'), run: () => store.folderHere('readAll', ids(boxes.filter((b) => b.unread))) },
			(role === 'trash' || role === 'junk') && sum('total') > 0 && 'line',
			(role === 'trash' || role === 'junk') && sum('total') > 0 && {
				icon: 'trash',
				label: role === 'junk' ? t('m.fo.emptyJunk') : t('m.fo.emptyTrash'),
				danger: true,
				run: async () => (await ask(t('m.fo.emptyConfirm'), { yes: t('m.ask.empty'), danger: true })) && store.folderHere('empty', ids(boxes.filter((b) => b.total)))
			}
		];
	}
	function renameSearch(v: SavedSearch) {
		if (naming === null) return;
		naming = null;
		store.saveSearch(name, v);
	}
	const focus = (el: HTMLInputElement) => el.focus();
	/** The sidebar scrolls and would cut its menus off, so they float. */
	const beside = (el: HTMLElement) => anchored(() => el.parentElement?.querySelector<HTMLElement>('button') ?? undefined, () => (menu = ''))(el);

	// Calendars: a new one goes to a mailbox that has some of its own.
	const calAccounts = $derived(store.accounts.filter((a) => store.calendars.some((c) => c.account === a.id && !c.shared)));
	let calInto = $state(0);
	function newCalendar() {
		calInto = calAccounts.find((a) => a.id === store.defaultAccount())?.id ?? calAccounts[0].id;
		startNaming('cal:');
	}
	/** Leaving the field saves, but not on the way to the mailbox beside it. */
	function leaveCalendar(e: FocusEvent) {
		if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node)) void nameCalendar();
	}
	async function nameCalendar() {
		const id = naming;
		const n = name.trim();
		naming = null;
		if (!n || !id?.startsWith('cal:')) return;
		if (id === 'cal:') return void ((await store.addCalendar(calInto, n)) || again(id, n));
		const c = store.calendars.find((x) => 'cal:' + x.id === id);
		if (c && c.name !== n && !(await store.renameCalendar(c, n))) again(id, n);
	}
	async function dropCalendar(c: (typeof store.calendars)[number]) {
		menu = '';
		if (await ask(t('cal.manage.removeSure', { x: c.name }), { yes: t('cal.delete'), danger: true })) void store.deleteCalendar(c);
	}
	async function dropFolder({ box, inside }: { box: Mailbox; inside: Mailbox[] }) {
		const n = [box, ...inside].reduce((n, b) => n + b.total, 0);
		if (await ask(t(inside.length ? 'm.fo.deleteAll' : 'm.fo.deleteConfirm', { name: box.name, n }), { yes: t('cal.delete'), danger: true })) void store.folderOp('delete', { folder: box.id });
	}
	let subscribing = $state(false);
	/** What was typed stays when it isn't a calendar, to be put right. */
	async function addFeed() {
		if (subscribing || !name.trim()) return;
		subscribing = true;
		if (await store.saveFeed({ url: name.trim() })) naming = null;
		subscribing = false;
	}
	async function nameFeed() {
		const id = naming, n = name.trim();
		naming = null;
		if (n && id?.startsWith('feed:') && store.feeds.find((f) => f.id === id)?.name !== n && !(await store.saveFeed({ id, name: n }))) again(id, n);
	}
	const lastOwn = (c: CalendarInfo) => store.calendars.filter((x) => x.account === c.account && !x.shared).length < 2;
	const count = (role: string, account: 'all' | number = store.account) => (role === 'inbox' || role === 'junk' ? store.unread(role, account) : role === 'drafts' ? draftCount(account) : 0);
	function draftCount(account: 'all' | number) {
		let n = 0;
		for (const a of store.accounts) if (account === 'all' || a.id === account) for (const b of a.mailboxes) if (b.role === 'drafts') n += b.total;
		return n;
	}

	// ─── Favorites, the main mailbox, and each mailbox's folders ───

	function folderMenu(e: MouseEvent) {
		if (e.shiftKey) return;
		const more = (e.target as Element).closest('.folder-row')?.querySelector<HTMLButtonElement>('.fmore');
		if (!more) return;
		e.preventDefault();
		window.dispatchEvent(new CustomEvent('petrel:closemenus'));
		more.click();
		more.focus();
	}
	const favItem = (f: string, a: 'all' | number) => ({ icon: 'pushpin', label: store.isFavorite(f, a) ? t('m.fav.remove') : t('m.fav.add'), run: () => store.toggleFavorite(f, a) });

	/** A favorite as the sidebar shows it, or nothing once its folder,
	 * label or mailbox is gone. */
	type Shown = Favorite & { key: string; name: string; sub: string; icon: string; color?: string; n: number };
	function shown(v: Favorite): Shown | undefined {
		const acc = v.a === 'all' ? undefined : store.accountById(v.a);
		if (v.a !== 'all' && !acc) return;
		const key = v.f + '|' + v.a;
		// With one mailbox, which one goes without saying.
		const where = store.accounts.length < 2 ? '' : acc ? acc.email : t('m.allMailboxes');
		if (v.f.startsWith('label:')) {
			const l = store.prefs.labels.find((l) => 'label:' + keywordOf(l.name) === v.f);
			return l && { ...v, key, name: l.name, sub: where, icon: 'tag', color: l.color, n: 0 };
		}
		const role = ROLE_FOLDERS.find((r) => r.id === v.f);
		if (role) {
			if (acc && role.id !== 'starred' && role.id !== 'all' && !acc.mailboxes.some((b) => b.role === role.id)) return;
			if (!acc && role.id === 'inbox') return { ...v, key, name: t('m.allInboxes'), sub: '', icon: 'layers', n: store.unread('inbox', 'all') };
			return { ...v, key, name: t(`m.${role.id}`), sub: where, icon: role.icon, n: count(role.id, v.a) };
		}
		for (const a of acc ? [acc] : store.accounts) {
			const b = a.mailboxes.find((b) => b.id === v.f);
			if (b) return { ...v, key, name: b.name, sub: where, icon: 'folder', n: b.unread };
		}
	}
	const favs = $derived((store.prefs.favorites ?? []).map((v) => shown(v)).filter((x): x is Shown => !!x));
	// Where a favorite is in the saved list, which also keeps ones not shown.
	const indexOf = (v: Favorite) => (store.prefs.favorites ?? []).findIndex((x) => x.f === v.f && x.a === v.a);
	let dragging = $state<Favorite | null>(null);
	let dropAt = $state(-1);
	function drop(e: DragEvent, at: number) {
		e.preventDefault();
		if (dragging) store.moveFavorite(dragging, at);
		dragging = null;
		dropAt = -1;
	}

	// The main mailbox first, then the others as they were added.
	const ordered = $derived([...store.accounts].sort((x, y) => +(y.id === store.prefs.primary) - +(x.id === store.prefs.primary)));
	// Mailboxes whose folders are shown, kept on this device.
	const opened = new SvelteSet<number>(typeof localStorage === 'undefined' ? [] : JSON.parse(localStorage.getItem('petrel-open-mailboxes') || '[]'));
	function toggleOpen(id: number) {
		if (opened.has(id)) opened.delete(id);
		else opened.add(id);
		localStorage.setItem('petrel-open-mailboxes', JSON.stringify([...opened]));
	}
	/** A mailbox's folders by role. */
	const rolesOf = (a: Account) =>
		ROLE_FOLDERS.filter((r) => r.id === 'starred' || r.id === 'all' || a.mailboxes.some((b) => b.role === r.id)).map((r) => ({ id: r.id as string, name: t(`m.${r.id}`), icon: r.icon as string, n: count(r.id, a.id) }));

	/** Asks for a calendar file, whose events go in one calendar. */
	function importTo(calendar: string) {
		const pick = Object.assign(document.createElement('input'), { type: 'file', accept: '.ics,.ical,text/calendar' });
		pick.onchange = () => pick.files?.[0] && store.importEvents(pick.files[0], calendar);
		pick.click();
	}
</script>

<!-- Right-click on a folder opens its ⋯ menu, the same items. -->
<nav class="sidebar" aria-label={t('m.folders')} oncontextmenu={folderMenu}>
	<button class="compose-btn" onclick={(e) => (e.shiftKey ? store.composeApart() : store.compose())} title={t('m.compose')} disabled={!store.accounts.length}>
		<Icon name="pencil" size={17} /><span>{t('m.compose')}</span>
	</button>

	{#snippet more(key: string, items: MenuItem[])}
		<div class="pop-wrap fmenu">
			<button class={['fmore', { open: menu === key }]} onclick={(e) => (e.stopPropagation(), (menu = menu === key ? '' : key))} aria-label={t('m.a.more')} aria-expanded={menu === key}><Icon name="more" size={16} /></button>
			{#if menu === key}
				<div class="pop side-pop" popover="manual" role="menu" tabindex="-1" {@attach beside}>
					{#each items.filter((x) => !!x) as it, i (i)}
						{#if it === 'line'}<hr />{:else}<button role="menuitem" class={{ danger: it.danger }} onclick={() => ((menu = ''), it.run())}><Icon name={it.icon} size={16} />{it.label}</button>{/if}
					{/each}
				</div>
			{/if}
		</div>
	{/snippet}

	{#snippet nameForm(depth: number)}
		<form class="naming tree" style:--d={depth} onsubmit={(e) => (e.preventDefault(), finishNaming())}>
			<Icon name="folder" /><input {@attach focus} bind:value={name} placeholder={t('m.fo.name')} maxlength="200" onblur={finishNaming} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (naming = null))} aria-label={t('m.fo.name')} />
		</form>
	{/snippet}
	{#snippet own(a: Account, list: 'c:' | 'k:')}
		{#each treeOf(a) as x (x.box.id)}
			{const b = $derived(x.box)}
			{const key = $derived(list + b.id)}
			{const open = $derived(!shut.has(b.id))}
			{#if naming === 'ren:' + key}{@render nameForm(x.depth)}
			{:else}
				<!-- svelte-ignore a11y_no_static_element_interactions -->
				<div
					class={['folder-row tree', { onto: onto === b.id, making: b.making }]}
					aria-busy={b.making}
					style:--d={x.depth}
					data-folder={key}
					draggable={a.protocol !== 'pop3' && !b.making}
					ondragstart={(e) => ((carried = { id: b.id, a }), e.dataTransfer?.setData('text/plain', b.name))}
					ondragend={() => ((carried = null), (onto = ''))}
					{...intoFolder(a, b.id)}
				>
					{#if x.inside.length}<button class={['twisty', { open }]} onclick={() => toggleShut(b.id)} title={open ? t('m.hideFolders') : t('m.showFolders')} aria-label="{open ? t('m.hideFolders') : t('m.showFolders')}: {b.name}" aria-expanded={open}><Icon name="down" size={14} /></button>{/if}
					<button {@attach dropTarget({ store, target: b.id })} {@attach rest(() => !b.making && store.warmList({ folder: b.id, account: a.id }))} class={['nav-item', { kid: list === 'k:', active: store.view === 'mail' && here === b.id && (list === 'c:' || store.account === a.id), 'has-unread': x.n > 0 }]} title={x.path} disabled={b.making} onclick={() => store.go(b.id, list === 'c:' ? store.account : a.id)}>
						<Icon name="folder" size={list === 'k:' ? 16 : undefined} /><span class="label">{b.name}</span>{#if x.n}<span class="count">{x.n}</span>{/if}
					</button>
					{#if !b.making}{@render more(key, ownMenu(a, x, key))}{/if}
				</div>
			{/if}
			{#if naming === 'sub:' + key}{@render nameForm(x.depth + 1)}{/if}
		{/each}
	{/snippet}

	{#if favs.length}
		<div class="nav-section">{t('m.fav.title')}</div>
		<div role="list" aria-label={t('m.fav.list')}>
			{#each favs as v (v.key)}
				{const at = $derived(indexOf(v))}
				{const last = $derived((store.prefs.favorites?.length ?? 0) - 1)}
				<div
					class={['folder-row fav', { 'drop-at': dragging && dropAt === at }]}
					role="listitem"
					draggable="true"
					ondragstart={(e) => ((dragging = { f: v.f, a: v.a }), e.dataTransfer?.setData('text/plain', v.key))}
					ondragover={(e) => dragging && (e.preventDefault(), (dropAt = at))}
					ondrop={(e) => drop(e, at)}
					ondragend={() => ((dragging = null), (dropAt = -1))}
				>
					<button {@attach dropTarget({ store, target: v.f, account: v.a })} {@attach rest(() => store.warmList({ folder: v.f, account: v.a }))} class={['nav-item', { active: store.view === 'mail' && here === v.f && store.account === v.a, 'has-unread': v.n > 0 }]} title={v.sub ? `${v.name} · ${v.sub}` : v.name} onclick={() => store.go(v.f, v.a)}>
						{#if v.color}<span class="ldot" style:background={v.color} style:margin-inline="4px"></span>{:else}<Icon name={v.icon} />{/if}
						<span class="label">{v.name}{#if v.sub}<span class="sub">{v.sub}</span>{/if}</span>{#if v.n}<span class="count">{v.n}</span>{/if}
					</button>
					{@render more('fav:' + v.key, [
						...(at > 0 ? [{ icon: 'up', label: t('m.fav.up'), run: () => store.moveFavorite(v, at - 1) }] : []),
						...(at < last ? [{ icon: 'down', label: t('m.fav.down'), run: () => store.moveFavorite(v, at + 1) }] : []),
						favItem(v.f, v.a)
					])}
				</div>
			{/each}
		</div>
		<div class="nav-sep"></div>
	{/if}

	{#each roles as f (f.id)}
		{const n = $derived(count(f.id))}
		<div class="folder-row">
			<button {@attach dropTarget({ store, target: f.id })} {@attach rest(() => store.warmList({ folder: f.id }))} class={['nav-item', { active: store.view === 'mail' && here === f.id, 'has-unread': n > 0 }]} title={t(`m.${f.id}`)} onclick={() => store.go(f.id)}>
				<Icon name={f.icon} /><span class="label">{t(`m.${f.id}`)}</span>{#if n}<span class="count">{n}</span>{/if}
			</button>
			{@render more('role:' + f.id, roleMenu(f.id, store.account))}
		</div>
	{/each}

	{#if store.followUps.length}
		{const due = $derived(store.followUps.filter((f) => f.due).length)}
		<button class={['nav-item', { 'has-unread': due > 0 }]} title={t('m.fu.title')} onclick={() => ((store.ui.followUps = true), (store.ui.drawer = false))}>
			<Icon name="bell" /><span class="label">{t('m.fu.title')}</span>{#if due}<span class="count">{due}</span>{/if}
		</button>
	{/if}
	{#if store.tasks.length || store.canTask}
		{const open = $derived(store.tasks.filter((x) => !x.done && !store.stepOf(x) && !store.isRemoved(x)).length)}
		<button {@attach dropTarget({ store, target: 'tasks' })} class={['nav-item', { active: store.ui.tasks }]} aria-pressed={store.ui.tasks} title={t('m.tk.title')} onclick={() => ((store.ui.tasks = !store.ui.tasks), (store.ui.drawer = false))} data-testid="tasks-nav">
			<Icon name="checkSquare" /><span class="label">{t('m.tk.title')}</span>{#if open}<span class="count">{open}</span>{/if}
		</button>
	{/if}
	{#if store.scheduled.length}
		<button class={['nav-item', { 'has-unread': store.scheduled.some((x) => x.error) }]} title={t('m.sl.title')} onclick={() => (store.ui.scheduled = true, (store.ui.drawer = false))}>
			<Icon name="clock" /><span class="label">{t('m.sl.title')}</span><span class="count">{store.scheduled.length}</span>
		</button>
	{/if}

	<button class={['nav-item', { active: store.view === 'files' }]} title={t('m.files.title')} onclick={() => store.showFiles()} data-testid="nav-files">
		<Icon name="clip" /><span class="label">{t('m.files.title')}</span>
	</button>
	<button class={['nav-item', { active: store.view === 'contacts' }]} title={t('nav.contacts')} onclick={() => store.showContacts()} data-testid="nav-contacts">
		<Icon name="contacts" /><span class="label">{t('nav.contacts')}</span>
	</button>
	<button {@attach dropTarget({ store, target: 'calendar' })} class={['nav-item', { active: store.view === 'calendar' }]} title={t('cal.title')} onclick={() => store.showCalendar()}>
		<Icon name="calendar" /><span class="label">{t('cal.title')}</span>
	</button>
	{#if store.view === 'calendar'}<MiniMonth {store} />{/if}
	{#if store.view === 'calendar' && store.calendars.length}
		<button class="nav-item" onclick={() => ((store.ui.booking = true), (store.ui.drawer = false))} data-testid="open-booking"><Icon name="link" /><span class="label">{t('book.title')}</span></button>
	{/if}
	{#if store.view === 'calendar'}
		<div class="nav-section sec-row">
			<span>{t('cal.manage.section')}</span>
			<div class="pop-wrap">
				<button class="sec-add" onclick={(e) => (e.stopPropagation(), (menu = menu === 'cal+' ? '' : 'cal+'))} title={t('cal.feed.add')} aria-label={t('cal.feed.add')} aria-expanded={menu === 'cal+'}><Icon name="plus" size={14} /></button>
				{#if menu === 'cal+'}
					<div class="pop side-pop" popover="manual" role="menu" tabindex="-1" {@attach beside}>
						{#if calAccounts.length}<button role="menuitem" onclick={newCalendar}><Icon name="calendar" size={16} />{t('cal.manage.add')}</button>{/if}
						<button role="menuitem" onclick={() => startNaming('feed+')}><Icon name="link" size={16} />{t('cal.feed.subscribe')}</button>
						{#if !store.prefs.holidays}<button role="menuitem" onclick={() => ((menu = ''), (store.ui.settingsAt = 'calendar'), (store.ui.settings = true), (store.ui.drawer = false))}><Icon name="flag" size={16} />{t('cal.hol.show')}</button>{/if}
					</div>
				{/if}
			</div>
		</div>
	{/if}
	{#if store.view === 'calendar' && store.tasks.length}
		<button class="nav-item cal-item" onclick={() => store.toggleCalendar('tasks')} role="switch" aria-checked={!store.hiddenCalendars.has('tasks')} data-testid="cal-tasks">
			<span class={['cbox', { off: store.hiddenCalendars.has('tasks') }]} style:--c="var(--accent)"></span><span class="label">{t('m.tk.title')}</span>
		</button>
	{/if}
	{#if store.view === 'calendar' && store.prefs.holidays}
		<button class="nav-item cal-item" onclick={() => store.toggleCalendar('holidays')} role="switch" aria-checked={!store.hiddenCalendars.has('holidays')} data-testid="cal-holidays">
			<span class={['cbox', { off: store.hiddenCalendars.has('holidays') }]} style:--c="var(--danger)"></span><span class="label">{t('cal.hol.title')}</span>
		</button>
	{/if}
	{#if store.view === 'calendar' && store.people.some((c) => c.birthday)}
		<button class="nav-item cal-item" onclick={() => store.toggleCalendar('birthdays')} role="switch" aria-checked={!store.hiddenCalendars.has('birthdays')} data-testid="cal-birthdays">
			<span class={['cbox', { off: store.hiddenCalendars.has('birthdays') }]} style:--c="var(--accent)"></span><span class="label">{t('cal.birthdays')}</span>
		</button>
	{/if}
	{#if store.view === 'calendar' && store.calendars.length}
		{#each store.calendars as c (c.id)}
			{#if naming === 'cal:' + c.id}
				<form class="naming" onsubmit={(e) => (e.preventDefault(), nameCalendar())}>
					<span class="cbox" style:--c={c.color}></span><input {@attach focus} bind:value={name} maxlength="100" onblur={nameCalendar} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (naming = null))} aria-label={t('cal.manage.name')} />
				</form>
			{:else}
			<div class="folder-row">
				<button class="nav-item cal-item" title="{c.name} · {c.email}" onclick={() => store.toggleCalendar(c.id)} role="switch" aria-checked={!store.hiddenCalendars.has(c.id)}>
					<span class={['cbox', { off: store.hiddenCalendars.has(c.id) }]} style:--c={c.color}></span><span class="label">{c.name}<span class="sub">{c.shared ? t('cal.sharedRO') : c.email}</span></span>
				</button>
					<div class="pop-wrap fmenu">
						<button class={['fmore', { open: menu === 'cal:' + c.id }]} onclick={(e) => (e.stopPropagation(), (menu = menu === 'cal:' + c.id ? '' : 'cal:' + c.id))} aria-label={t('m.a.more')} aria-expanded={menu === 'cal:' + c.id}><Icon name="more" size={16} /></button>
						{#if menu === 'cal:' + c.id}
							<div class="pop side-pop" popover="manual" role="menu" tabindex="-1" {@attach beside}>
								<div class="cal-colors" role="group" aria-label={t('cal.manage.color')}>
									{#each CAL_COLORS as color (color)}<button class={{ on: c.color.toLowerCase() === color }} style:--c={color} onclick={() => ((menu = ''), store.colorCalendar(c, color))} aria-label="{t('cal.manage.color')} {color}" aria-pressed={c.color.toLowerCase() === color}></button>{/each}
								</div>
								<button role="menuitem" onclick={() => ((menu = ''), store.onlyCalendar(c.id))}><Icon name="calendar" size={16} />{store.calendars.every((x) => store.hiddenCalendars.has(x.id) === (x.id !== c.id)) && store.calendars.length > 1 ? t('cal.manage.every') : t('cal.manage.only')}</button>
								<button role="menuitem" onclick={() => startNaming('cal:' + c.id, c.name)}><Icon name="edit" size={16} />{t('cal.manage.rename')}</button>
								{#if !c.shared}
									<button role="menuitem" onclick={() => ((menu = ''), (store.ui.share = c.id))}><Icon name="user" size={16} />{t('cal.share.menu')}</button>
									<button role="menuitem" onclick={() => ((menu = ''), importTo(c.id))}><Icon name="upload" size={16} />{t('cal.import.menu')}</button>
									{#if !lastOwn(c)}
										<hr />
										<button role="menuitem" class="danger" onclick={() => dropCalendar(c)}><Icon name="trash" size={16} />{t('cal.manage.remove')}</button>
									{/if}
								{/if}
							</div>
						{/if}
					</div>
			</div>
			{/if}
		{/each}
		{#each store.calendarsNew as c (c.key)}
			<div class="folder-row making" aria-busy="true">
				<button class="nav-item cal-item" disabled><span class="cbox" style:--c={c.color}></span><span class="label">{c.name}<span class="sub">{store.accountById(c.account)?.email}</span></span></button>
			</div>
		{/each}
		{#if naming === 'cal:'}
			<form class="naming new-cal" onsubmit={(e) => (e.preventDefault(), nameCalendar())} onfocusout={leaveCalendar}>
				<Icon name="calendar" /><input {@attach focus} bind:value={name} maxlength="100" placeholder={t('cal.manage.name')} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (naming = null))} aria-label={t('cal.manage.name')} />
				{#if calAccounts.length > 1}<select bind:value={calInto} aria-label={t('cal.manage.into')}>{#each calAccounts as a (a.id)}<option value={a.id}>{a.email}</option>{/each}</select>{/if}
			</form>
		{/if}
	{/if}
	{#if store.view === 'calendar'}
		{#each store.feeds as f (f.id)}
			{#if naming === f.id}
				<form class="naming" onsubmit={(e) => (e.preventDefault(), nameFeed())}>
					<span class="cbox" style:--c={f.color}></span><input {@attach focus} bind:value={name} maxlength="100" onblur={nameFeed} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (naming = null))} aria-label={t('cal.manage.name')} />
				</form>
			{:else}
				<div class="folder-row">
					<button class="nav-item cal-item" title="{f.name} · {f.url}" onclick={() => store.toggleCalendar(f.id)} role="switch" aria-checked={!store.hiddenCalendars.has(f.id)}>
						<span class={['cbox', { off: store.hiddenCalendars.has(f.id) }]} style:--c={f.color}></span><span class="label">{f.name}<span class="sub">{store.feedsFailed.has(f.id) ? t('cal.feed.failed') : t('cal.feed.sub')}</span></span>
					</button>
					<div class="pop-wrap fmenu">
						<button class={['fmore', { open: menu === f.id }]} onclick={(e) => (e.stopPropagation(), (menu = menu === f.id ? '' : f.id))} aria-label={t('m.a.more')} aria-expanded={menu === f.id}><Icon name="more" size={16} /></button>
						{#if menu === f.id}
							<div class="pop side-pop" popover="manual" role="menu" tabindex="-1" {@attach beside}>
								<div class="cal-colors" role="group" aria-label={t('cal.manage.color')}>
									{#each CAL_COLORS as color (color)}<button class={{ on: f.color.toLowerCase() === color }} style:--c={color} onclick={() => ((menu = ''), store.saveFeed({ id: f.id, color }))} aria-label="{t('cal.manage.color')} {color}" aria-pressed={f.color.toLowerCase() === color}></button>{/each}
								</div>
								<button role="menuitem" onclick={() => startNaming(f.id, f.name)}><Icon name="edit" size={16} />{t('cal.manage.rename')}</button>
								<hr />
								<button role="menuitem" class="danger" onclick={() => ((menu = ''), store.saveFeed({ id: f.id, remove: true }))}><Icon name="trash" size={16} />{t('cal.feed.leave')}</button>
							</div>
						{/if}
					</div>
				</div>
			{/if}
		{/each}
		{#if naming === 'feed+'}
			<form class="naming new-feed" onsubmit={(e) => (e.preventDefault(), addFeed())}>
				<Icon name="link" /><input {@attach focus} bind:value={name} type="text" inputmode="url" autocomplete="off" spellcheck="false" maxlength="2000" placeholder="https://…/calendar.ics" disabled={subscribing} onblur={() => !name.trim() && (naming = null)} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (naming = null))} aria-label={t('cal.feed.url')} />
				<button class="btn primary sm" disabled={subscribing || !name.trim()}>{subscribing ? t('cal.feed.adding') : t('cal.feed.go')}</button>
			</form>
		{/if}
	{/if}
	{#if custom.length || canFolders}
		<div class="nav-sep"></div>
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div class={['nav-section sec-row', { onto: onto === 'top' }]} {...acc ? intoFolder(acc, '') : {}}>
			<span>{t('m.folders')}</span>
			{#if canFolders}<button class="sec-add" onclick={() => startNaming('')} title={t('m.fo.new')} aria-label={t('m.fo.new')}><Icon name="plus" size={14} /></button>{/if}
		</div>
		{#if acc}{@render own(acc, 'c:')}{/if}
		{#if naming === ''}
			{@render nameForm(0)}
		{/if}
	{/if}

	{#if store.prefs.vips?.length}
		<div class="nav-sep"></div>
		<div class="nav-section">{t('m.vip.section')}</div>
		{#each store.prefs.vips as v (v.email)}
			<div class="folder-row">
				<button class={['nav-item', { active: store.view === 'mail' && store.shown === store.vipQuery(v) }]} title={[v.name, v.email].filter(Boolean).join(' · ')} onclick={() => store.go('inbox', 'all', store.vipQuery(v))} data-testid="vip">
					<Icon name="crown" /><span class="label">{v.name || v.email}</span>
				</button>
				{@render more('vip:' + v.email, [
					{ icon: 'pencil', label: t('card.mail'), run: () => store.compose({ to: v.email }) },
					{ icon: 'trash', label: t('m.vip.remove'), run: () => store.toggleVip(v.email, v.name) }
				])}
			</div>
		{/each}
	{/if}

	{#if store.prefs.searches?.length}
		<div class="nav-sep"></div>
		<div class="nav-section">{t('m.sv.section')}</div>
		{#each store.prefs.searches as v, i (v.a + '|' + v.q)}
			{const key = $derived('search:' + v.a + '|' + v.q)}
			{const mail = $derived(v.a === 'all' ? '' : (store.accountById(v.a)?.email ?? ''))}
			{#if naming === key}
				<form class="naming" onsubmit={(e) => (e.preventDefault(), renameSearch(v))}>
					<Icon name="bookmark" /><input {@attach focus} bind:value={name} onblur={() => renameSearch(v)} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (naming = null))} aria-label={t('m.sv.name')} />
				</form>
			{:else}
				<div class="folder-row">
					<button class={['nav-item', { active: store.view === 'mail' && store.savedSearch === v }]} title={[v.name, v.q, mail].filter(Boolean).join(' · ')} onclick={() => store.go('inbox', v.a, v.q)} data-testid="saved-search">
						<Icon name="bookmark" /><span class="label">{v.name}{#if mail && store.accounts.length > 1}<span class="sub">{mail}</span>{/if}</span>
					</button>
					{@render more(key, [
						{ icon: 'edit', label: t('m.sv.rename'), run: () => startNaming(key, v.name) },
						...(i > 0 ? [{ icon: 'up', label: t('m.fav.up'), run: () => store.moveSearch(v, -1) }] : []),
						...(i < store.prefs.searches!.length - 1 ? [{ icon: 'down', label: t('m.fav.down'), run: () => store.moveSearch(v, 1) }] : []),
						{ icon: 'trash', label: t('m.sv.remove'), run: () => store.removeSearch(v) }
					])}
				</div>
			{/if}
		{/each}
	{/if}

	{#if store.prefs.labels.length}
		<div class="nav-sep"></div>
		<div class="nav-section">{t('m.labels')}</div>
		{#each store.prefs.labels as l (l.name)}
			{const id = $derived('label:' + keywordOf(l.name))}
			<div class="folder-row">
				<button {@attach dropTarget({ store, target: id })} class={['nav-item', { active: here === id }]} title={l.name} onclick={() => store.go(id)}>
					<span class="ldot" style:background={l.color} style:margin-inline="4px"></span><span class="label">{l.name}</span>
				</button>
				{@render more('label:' + id, [favItem(id, store.account)])}
			</div>
		{/each}
	{/if}

	{#if store.accounts.length > 1 || store.accounts.some((a) => a.error)}
		<div class="nav-sep"></div>
		<div class="nav-section">{t('m.accounts')}</div>
		{#if store.accounts.length > 1}
			{const n = $derived(store.unread('inbox', 'all'))}
			<div class="folder-row">
				<button class={['nav-item', { active: store.account === 'all' && !store.searching, 'has-unread': n > 0 }]} title={t('m.allInboxes')} onclick={() => store.go('inbox', 'all')}>
					<Icon name="layers" /><span class="label">{t('m.allInboxes')}</span>{#if n}<span class="count">{n}</span>{/if}
				</button>
				{@render more('acc:all', [favItem('inbox', 'all')])}
			</div>
		{/if}
		{#each ordered as a (a.id)}
			{const n = $derived(store.unread('inbox', a.id))}
			{const open = $derived(opened.has(a.id) && !a.error)}
			{const main = $derived(a.id === store.prefs.primary)}
			<div class="folder-row">
				{#if !a.error}
					<button class={['twisty', { open }]} onclick={() => toggleOpen(a.id)} title={open ? t('m.hideFolders') : t('m.showFolders')} aria-label={open ? t('m.hideFolders') : t('m.showFolders')} aria-expanded={open}><Icon name="down" size={14} /></button>
				{/if}
				<button
					class={['nav-item acct', { active: store.account === a.id && !open && !store.searching, 'has-unread': n > 0 }]}
					title={a.error ?? a.email}
					{@attach rest(() => store.warmList({ folder: 'inbox', account: a.id }))}
					onclick={() => store.go('inbox', a.id)}
				>
					{#if a.error}<span class="warn"><Icon name="alert" size={16} /></span>{:else}<span class="dot" style:background={a.color} style:margin-inline="4px"></span>{/if}
					<span class="label">{a.displayName || a.email.split('@')[0]}<span class="sub">{a.error ?? (a.shared ? t('m.sharedFrom', { owner: a.shared.owner }) : main ? `${t('m.main.tag')} · ${a.email}` : a.email)}</span></span>
					{#if n}<span class="count">{n}</span>{/if}
				</button>
				{@render more('acc:' + a.id, [
					main ? { icon: 'inbox', label: t('m.main.unset'), run: () => store.setPrimary(undefined) } : { icon: 'inbox', label: t('m.main.set'), run: () => store.setPrimary(a.id) },
					favItem('inbox', a.id)
				])}
			</div>
			{#if open}
				<div class="kids">
					{#each rolesOf(a) as k (k.id)}
						<div class="folder-row">
							<button {@attach dropTarget({ store, target: k.id })} {@attach rest(() => store.warmList({ folder: k.id, account: a.id }))} class={['nav-item kid', { active: store.view === 'mail' && here === k.id && store.account === a.id, 'has-unread': k.n > 0 }]} title="{k.name} · {a.email}" onclick={() => store.go(k.id, a.id)}>
								<Icon name={k.icon} size={16} /><span class="label">{k.name}</span>{#if k.n}<span class="count">{k.n}</span>{/if}
							</button>
							{@render more(`kid:${a.id}:${k.id}`, roleMenu(k.id, a.id))}
						</div>
					{/each}
					{@render own(a, 'k:')}
				</div>
			{/if}
		{/each}
	{/if}

	<div class="foot">
		{#each quotas as a (a.id)}
			{const q = $derived(a.quota!)}
			<div class="storage" title={a.email}>
				{#if q.limit}<div class="meter" role="meter" aria-valuenow={pct(q)} aria-valuemin={0} aria-valuemax={100} aria-label={t('m.storageOf', { email: a.email })}><i class={{ full: pct(q) >= 90 }} style:width="{pct(q)}%"></i></div>{/if}
				{q.limit ? t('m.storage', { used: fmtSize(q.used), total: fmtSize(q.limit) }) : t('m.storageUsed', { used: fmtSize(q.used) })}{#if !acc && store.accounts.length > 1}<span class="sub">{a.email}</span>{/if}
				<!-- As Gmail's Manage storage: the biggest messages, in all folders. -->
				<button class="free" onclick={() => store.go('inbox', a.id, 'larger:5M')} data-testid="large-mail">{t('m.largeMail')}</button>
			</div>
		{/each}
		<a class="nav-item manage" href="/settings/mailboxes" title={t('m.a.mailboxes')}><Icon name="plus" /><span class="label">{t('m.a.mailboxes')}</span></a>
	</div>
</nav>
{#if moving}
	{const m = $derived(moving)}
	<PointerMenu
		x={m.x}
		y={m.y}
		testid="folder-move"
		onclose={() => (moving = null)}
		items={[
			nested(m.a, m.id) && { icon: 'up', label: t('m.fo.top'), run: () => store.folderOp('move', { folder: m.id, parent: '' }) },
			nested(m.a, m.id) && 'line',
			...goals(m.a, m.id).map((x) => ({ icon: 'folder', label: x.path, run: () => store.folderOp('move', { folder: m.id, parent: x.box.id }) }))
		]}
	/>
{/if}

<style>
	.cal-colors { display: grid; grid-template-columns: repeat(5, 1fr); gap: 4px; padding: 6px 8px 8px; }
	.pop .cal-colors button { display: grid; place-items: center; width: 28px; height: 28px; padding: 0; border: 0; border-radius: 50%; background: none; cursor: pointer; justify-self: center; }
	.cal-colors button::before { content: ''; width: 18px; height: 18px; border-radius: 50%; background: var(--c); }
	.cal-colors button.on { box-shadow: inset 0 0 0 2px var(--c); }
	.new-cal, .new-feed { flex-wrap: wrap; }
	.new-feed .btn { margin-inline-start: auto; }
	.new-cal select { flex-basis: 100%; min-width: 0; height: 32px; border: 1px solid var(--border); border-radius: 8px; background: var(--surface); color: var(--text); font: inherit; font-size: 13px; }
	.foot {
		margin-top: auto;
		padding-top: 12px;
	}
	.foot .storage {
		margin-top: 0;
		padding-top: 0;
		padding-bottom: 12px;
	}
	.storage .sub {
		display: block;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.free {
		display: block;
		margin-top: 2px;
		padding: 0;
		border: 0;
		background: none;
		color: var(--accent-ink);
		font: inherit;
		cursor: pointer;
	}
	.free:hover {
		text-decoration: underline;
	}
	.meter i.full {
		background: var(--danger);
	}
	.manage {
		text-decoration: none;
		color: var(--text-3);
		font-size: 13px;
	}
	.warn {
		color: var(--danger);
		display: grid;
		place-items: center;
		width: 18px;
	}
	:global(.app.rail) .sec-add,
	:global(.app.rail) .fmenu,
	:global(.app.rail) .naming {
		display: none;
	}
	.cbox {
		width: 14px;
		height: 14px;
		border-radius: 4px;
		background: var(--c);
		border: 2px solid var(--c);
		flex: none;
		margin-inline: 2px;
	}
	.cbox.off {
		background: transparent;
	}
	.cal-item {
		min-height: 30px;
		font-size: 13px;
	}
	.sec-row {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}
	.sec-add {
		border: 0;
		background: none;
		color: var(--text-3);
		width: 22px;
		height: 22px;
		border-radius: 6px;
		display: grid;
		place-items: center;
		cursor: pointer;
		margin-inline-end: -6px;
	}
	.sec-add:hover {
		background: var(--surface-3);
		color: var(--text);
	}
	.folder-row {
		position: relative;
	}
	/* The row with its menu open over the rows after it. */
	.folder-row:has(.fmore.open) {
		z-index: 31;
	}
	.fmenu {
		position: absolute;
		inset-inline-end: 6px;
		top: 50%;
		transform: translateY(-50%);
	}
	.fmore {
		border: 0;
		background: var(--surface-3);
		color: var(--text-2);
		width: 26px;
		height: 26px;
		border-radius: 999px;
		display: grid;
		place-items: center;
		cursor: pointer;
		opacity: 0;
	}
	.folder-row:hover .fmore,
	.fmore:focus-visible,
	.fmore.open {
		opacity: 1;
	}
	.folder-row:hover :global(.count) {
		visibility: hidden;
	}
	/* No hover on touch screens: the menus show, beside the counts. */
	@media (hover: none) {
		.fmore {
			opacity: 1;
			background: none;
		}
		.folder-row .nav-item {
			padding-inline-end: 38px;
		}
		.folder-row:hover :global(.count) {
			visibility: visible;
		}
	}
	.fmenu .side-pop {
		position: fixed;
		inset: auto;
		margin: 0;
		color: inherit;
		max-height: calc(100dvh - 16px);
	}
	.danger {
		color: var(--danger) !important;
	}
	.naming {
		display: flex;
		align-items: center;
		gap: 14px;
		min-height: var(--side-item);
		padding-inline: 14px 8px;
		color: var(--text-2);
	}
	.naming input {
		flex: 1;
		min-width: 0;
		font: inherit;
		height: 28px;
		padding-inline: 8px;
		border-radius: 8px;
		border: 1px solid var(--accent);
		background: var(--surface);
		color: var(--text);
		outline: none;
	}
	.twisty {
		position: absolute;
		inset-inline-start: 0;
		top: 50%;
		transform: translateY(-50%);
		z-index: 1;
		width: 20px;
		height: 24px;
		display: grid;
		place-items: center;
		border: 0;
		border-radius: 6px;
		background: none;
		color: var(--text-3);
		cursor: pointer;
	}
	.twisty :global(.ic) {
		transform: rotate(-90deg);
		transition: transform 0.12s;
	}
	:global([dir='rtl']) .twisty :global(.ic) {
		transform: rotate(90deg);
	}
	.twisty.open :global(.ic) {
		transform: none;
	}
	.twisty:hover {
		color: var(--text);
		background: var(--surface-3);
	}
	.acct {
		padding-inline-start: 20px;
	}
	.kid {
		padding-inline-start: 34px;
		font-size: 13px;
		min-height: 30px;
	}
	.fav.drop-at {
		box-shadow: inset 0 2px 0 var(--accent);
		border-radius: 2px;
	}
	/* Folders inside others, each a step further in. */
	.making { opacity: 0.6; }
	.tree .nav-item, .naming.tree { padding-inline-start: calc(14px + var(--d) * 16px); }
	.kids .tree .nav-item, .kids .naming.tree { padding-inline-start: calc(34px + var(--d) * 16px); }
	.tree .twisty { inset-inline-start: calc(-6px + var(--d) * 16px); }
	.kids .tree .twisty { inset-inline-start: calc(14px + var(--d) * 16px); }
	.tree.onto, .sec-row.onto { border-radius: 999px; box-shadow: inset 0 0 0 2px var(--accent); }
	:global(.app.rail) .tree .nav-item { padding-inline-start: 0; }
	:global(.app.rail) .twisty,
	:global(.app.rail) .kids {
		display: none;
	}
	:global(.app.rail) .acct {
		padding-inline-start: 0;
	}
	.compose-btn:disabled {
		opacity: 0.5;
		cursor: default;
	}
</style>
