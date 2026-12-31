<script lang="ts">
	import { dropTarget, mailFiles, startDrag } from './drag';
	import { t, type MessageKey } from '@ternkit/tern';
	import AwayBanner from './AwayBanner.svelte';
	import Avatar from './Avatar.svelte';
	import Icon from './Icon.svelte';
	import { ask } from './question.svelte';
	import { rest } from './warm';
	import SaveSearch from './SaveSearch.svelte';
	import { marked, markedWords } from './searchQuery';
	import LabelMenu from './LabelMenu.svelte';
	import MoveMenu from './MoveMenu.svelte';
	import RowMenu from './RowMenu.svelte';
	import { ICONS } from './icons';
	import { swipe } from './swipe';
	import SnoozeMenu from './SnoozeMenu.svelte';
	import { MailStore, ROLE_FOLDERS, SORTS } from './store.svelte';
	import type { Item, SwipeAction } from './types';
	import { dateGroup, display, first, fmtShort, fmtSize, locale } from './util';

	let { store }: { store: MailStore } = $props();

	const n = $derived(store.checked.size);
	const allChecked = $derived(n > 0 && store.items.every((i) => store.checked.has(i.id)));
	const unreadItems = $derived(store.items.filter((i) => i.msgs.some((m) => !m.seen)).length);
	const pickedUnread = $derived(store.items.some((i) => store.checked.has(i.id) && i.msgs.some((m) => !m.seen)));
	const words = $derived(markedWords(store.shown));
	/** The folder whose own words an empty list shows. */
	const empty = $derived((['starred', 'snoozed', 'drafts', 'sent', 'archive', 'all', 'junk', 'trash'] as const).find((f) => f === store.folder));
	const filtered = $derived(!!store.search.trim() || store.filters.size > 0);
	// What I sent alone is named by who it went to.
	// Mail from the desktop goes into the folder shown.
	const into = $derived(store.searching ? undefined : store.importBox(store.folder));
	let dropping = $state(false);
	const outgoing = (it: Item) => store.folder === 'sent' || store.folder === 'drafts' || it.msgs.every((m) => m.mailboxRole === 'sent');
	let spinning = $state(false);
	let bulkMenu = $state<'' | 'move' | 'label' | 'snooze' | 'sort' | 'save'>('');
	let rowMenu = $state<{ item: Item; x: number; y: number } | null>(null);
	$effect(() => {
		const close = () => (bulkMenu = '');
		const show = (e: Event) => store.checked.size && (bulkMenu = (e as CustomEvent<'move' | 'label' | 'snooze'>).detail);
		window.addEventListener('petrel:closemenus', close);
		window.addEventListener('petrel:menu', show);
		return () => (window.removeEventListener('petrel:closemenus', close), window.removeEventListener('petrel:menu', show));
	});

	function toggleAll() {
		if (allChecked) store.checked.clear();
		else for (const i of store.items) store.checked.add(i.id);
	}

	function toggle(e: Event, id: string) {
		e.stopPropagation();
		if ((e as MouseEvent).shiftKey) store.checkTo(id);
		else store.toggleChecked(id);
	}

	/** A click opens; with Shift it selects up to here, with Ctrl or ⌘ this one too. */
	function clicked(e: MouseEvent, id: string) {
		if (e.shiftKey) store.checkTo(id);
		else if (e.metaKey || e.ctrlKey) store.toggleChecked(id);
		else store.open(id);
	}

	/** The heading above a conversation: Pinned, Today, Yesterday … */
	const groupOf = (it: Item) => (store.folder === 'inbox' && !store.search.trim() && store.isPinned(it) ? t('m.g.pinned') : dateGroup(it.latest.date));
	const groups = $derived(store.sort === 'newest' || store.sort === 'oldest' ? store.items.map(groupOf) : []);

	// Swiping a row on a phone (Settings chooses what each way does).
	const swipeOf = (dir: 'left' | 'right'): SwipeAction => (dir === 'right' ? (store.prefs.swipeRight ?? 'archive') : (store.prefs.swipeLeft ?? 'trash'));
	const swiping = swipe({
		look(id, dir) {
			const it = store.item(id);
			const a = swipeOf(dir);
			if (!it || store.checked.size || a === 'none' || (store.inTrash && (a === 'archive' || a === 'trash')) || (a === 'archive' && store.folder === 'archive')) return null;
			const unread = it.msgs.some((m) => !m.seen);
			const [label, color, icon] = {
				archive: [t('m.a.archive'), '#2f7d4f', 'archive'] as const,
				trash: [t('m.a.delete'), '#c0392b', 'trash'] as const,
				read: [unread ? t('m.a.read') : t('m.a.unread'), '#2f6fd6', unread ? 'mailOpen' : 'mail'] as const,
				star: [it.msgs.some((m) => m.flagged) ? t('m.a.unstar') : t('m.a.star'), '#b7791f', 'star'] as const
			}[a];
			return { label, color, leaves: a === 'archive' || a === 'trash', icon: `<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${ICONS[icon]}</svg>` };
		},
		run(id, dir) {
			const it = store.item(id);
			const a = swipeOf(dir);
			if (!it) return;
			if (a === 'archive') store.archive([id]);
			else if (a === 'trash') store.trash([id]);
			else if (a === 'read') store.setSeen(ids(it), it.msgs.some((m) => !m.seen));
			else if (a === 'star') store.toggleFlag(id);
		}
	});

	/** Loads more as the list's end comes near. */
	function atEnd(el: HTMLElement) {
		$effect(() => {
			void store.messages; // ask again while the end is still in view
			const io = new IntersectionObserver((e) => e.some((x) => x.isIntersecting) && store.loadList({ more: true, silent: true }), { root: el.closest('.list'), rootMargin: '600px' });
			io.observe(el);
			return () => io.disconnect();
		});
	}

	function refresh() {
		spinning = true;
		Promise.all([store.loadAccounts(), store.loadList({ silent: true })]).finally(() => {
			spinning = false;
			store.notify(t('m.t.upToDate'));
		});
	}

	function names(it: Item): string {
		if (outgoing(it)) return t('m.toX', { x: it.latest.to.map(display).join(', ') || '—' });
		const list: string[] = [];
		for (const m of it.msgs) {
			const s = m.from[0];
			const me = store.isMe(s?.email);
			const nm = me ? t('m.me') : it.msgs.length > 1 ? first(s) : display(s);
			if (nm && !list.includes(nm)) list.push(nm);
		}
		return list.join(', ') || '—';
	}

	function who(it: Item) {
		if (outgoing(it)) return it.latest.to[0] ?? it.latest.from[0];
		const other = it.msgs.find((m) => !store.isMe(m.from[0]?.email));
		return (other ?? it.latest).from[0] ?? { email: '?' };
	}

	const bulk = (fn: (ids: string[]) => void) => () => fn([...store.checked]);
	const ids = (it: Item) => it.msgs.map((m) => m.id);
	const kwsOf = (it: Item) => [...new Set(it.msgs.flatMap((m) => m.keywords ?? []))].filter((k) => store.folder !== 'label:' + k);
	// As Gmail: the files of a conversation's messages, newest first, once each.
	function filesOf(it: { msgs: { files?: string[] }[] }): string[] {
		const out: string[] = [];
		for (const m of [...it.msgs].reverse()) for (const f of m.files ?? []) if (!out.includes(f)) out.push(f);
		return out;
	}
	// A row, not a distance: rows out of sight have only a guessed height.
	function keepPlace(el: HTMLElement) {
		if (store.stale) return;
		const box = el.getBoundingClientRect();
		const rowAt = (y: number) => document.elementFromPoint(box.left + box.width / 2, box.top + y)?.closest<HTMLElement>('.row[data-id]');
		const row = el.scrollTop > 0 && (rowAt(50) ?? rowAt(90)); // a date may stand at the first
		if (row) store.tops.set(store.listKey, { id: row.dataset.id!, y: row.getBoundingClientRect().top - box.top });
		else if (el.scrollTop === 0) store.tops.delete(store.listKey);
	}
	function place(el: HTMLElement, key: string) {
		const at = store.topOf(key);
		el.scrollTop = 0;
		if (!at) return;
		let frame = 0;
		let left = 3; // its neighbours get their heights once in sight
		const go = () => {
			const row = el.querySelector(`.row[data-id="${CSS.escape(at.id)}"]`);
			if (row) el.scrollTop += row.getBoundingClientRect().top - el.getBoundingClientRect().top - at.y;
			if (row && --left) frame = requestAnimationFrame(go);
		};
		go();
		return () => cancelAnimationFrame(frame);
	}
	function fileIcon(name: string): 'image' | 'file' | 'calendar' {
		if (/\.ics$/i.test(name)) return 'calendar';
		return /\.(png|jpe?g|gif|webp|heic|svg)$/i.test(name) ? 'image' : 'file';
	}
</script>

{#snippet found(text: string)}{#if words.length}{#each marked(text, words) as p, i (i)}{#if p.hit}<mark class="hit">{p.text}</mark>{:else}{p.text}{/if}{/each}{:else}{text}{/if}{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section
	class="pane list-pane"
	aria-label={store.folderName()}
	ondragover={(e) => into && !e.defaultPrevented && mailFiles(e) && (e.preventDefault(), (dropping = true))}
	ondragleave={(e) => !e.currentTarget.contains(e.relatedTarget as Node) && (dropping = false)}
	ondrop={(e) => {
		dropping = false;
		if (!into || e.defaultPrevented || !mailFiles(e)) return;
		e.preventDefault();
		void store.importMail([...(e.dataTransfer?.files ?? [])], into.id, into.account);
	}}
>
	{#if dropping && into}<div class="drop"><Icon name="mail" size={28} /><b>{t('m.io.drop', { x: into.name })}</b></div>{/if}
	<AwayBanner {store} />
	{#if store.focusUntil}
		<div class="focus-line" role="status" data-testid="focus-line"><Icon name="moon" size={15} /><span>{t('m.focus.until', { x: new Date(store.focusUntil).toLocaleTimeString(locale(), { hour: 'numeric', minute: '2-digit' }) })}</span></div>
	{/if}
	{#if n}
		<div class="list-head bulk">
			<button class="icon-btn sm" onclick={toggleAll} title={t('m.a.selectAll')}><Icon name={allChecked ? 'checkSquare' : 'square'} size={20} /></button>
			<span class="bulk-count hide-m">{t('m.selected', { n })}</span><span class="bulk-count only-m" aria-label={t('m.selected', { n })}>{n}</span><span class="spacer"></span>
			{#if !store.inTrash}<button class="tb" onclick={bulk((x) => store.archive(x))} title={t('m.a.archive')}><Icon name="archive" /></button>{/if}
			<button class="tb" onclick={bulk((x) => store.trash(x))} title={store.inTrash ? t('m.a.deleteForever') : t('m.a.delete')}><Icon name="trash" /></button>
			<button class="tb" onclick={bulk((x) => store.setSeen(store.idsOf(x).map((m) => m.id), pickedUnread))} title={pickedUnread ? t('m.a.read') : t('m.a.unread')}><Icon name={pickedUnread ? 'mailOpen' : 'mail'} /></button>
			<button class="tb" onclick={bulk((x) => store.junk(x))} title={store.folder === 'junk' ? t('m.a.notJunk') : t('m.a.junk')}><Icon name="spam" /></button>
			<div class="pop-wrap">
				<button class="tb" onclick={() => (bulkMenu = bulkMenu === 'move' ? '' : 'move')} title="{t('m.a.moveTo')} (V)" data-testid="bulk-move"><Icon name="folder" /></button>
				{#if bulkMenu === 'move'}<MoveMenu {store} items={[...store.checked]} onclose={() => (bulkMenu = '')} />{/if}
			</div>
			<div class="pop-wrap">
				<button class="tb" onclick={() => (bulkMenu = bulkMenu === 'label' ? '' : 'label')} title={t('m.a.label')}><Icon name="tag" /></button>
				{#if bulkMenu === 'label'}<LabelMenu {store} items={[...store.checked]} onclose={() => (bulkMenu = '')} />{/if}
			</div>
			<div class="pop-wrap">
				<button class="tb" onclick={() => (bulkMenu = bulkMenu === 'snooze' ? '' : 'snooze')} title={t('m.a.snooze')}><Icon name="clock" /></button>
				{#if bulkMenu === 'snooze'}<SnoozeMenu {store} items={[...store.checked]} onclose={() => (bulkMenu = '')} />{/if}
			</div>
			<button class="tb" onclick={() => store.checked.clear()} title={t('m.a.clear')}><Icon name="x" /></button>
		</div>
	{:else}
		<div class="list-head">
			<button class="icon-btn sm" onclick={toggleAll} title={t('m.a.selectAll')} disabled={!store.items.length}><Icon name="square" size={20} /></button>
			<div class="lh-title">
				<div class="list-title">{store.title}</div>
				<div class="list-sub">
					{t(store.prefs.threads ? 'm.convCount' : 'm.msgCount', { n: store.items.length })}{#if unreadItems}&nbsp;· {t('m.unreadCount', { n: unreadItems })}{/if}
				</div>
			</div>
			<span class="spacer"></span>
			{#if unreadItems && store.boxesHere().length}
				<button class="tb" onclick={() => store.folderHere('readAll')} title={t('m.fo.readAll')}><Icon name="mailOpen" /></button>
			{/if}
			{#if (store.folder === 'trash' || store.folder === 'junk' || store.boxRole(store.folder) === 'trash') && store.items.length}
				<button class="btn sm empty-btn" onclick={async () => (await ask(t('m.fo.emptyConfirm'), { yes: t('m.ask.empty'), danger: true })) && store.folderHere('empty')}>{store.folder === 'junk' ? t('m.fo.emptyJunk') : t('m.fo.emptyTrash')}</button>
			{/if}
			{#if store.shown}
				<div class="pop-wrap">
					<button class={['tb', { on: !!store.savedSearch }]} onclick={() => (bulkMenu = bulkMenu === 'save' ? '' : 'save')} title={store.savedSearch ? t('m.sv.edit') : t('m.sv.title')} aria-label={store.savedSearch ? t('m.sv.edit') : t('m.sv.title')} aria-expanded={bulkMenu === 'save'} data-testid="save-search"><Icon name="bookmark" filled={!!store.savedSearch} /></button>
					{#if bulkMenu === 'save'}<SaveSearch {store} onclose={() => (bulkMenu = '')} />{/if}
				</div>
			{/if}
			<div class="pop-wrap">
				<button class={['tb', { on: store.sort !== 'newest' }]} onclick={() => (bulkMenu = bulkMenu === 'sort' ? '' : 'sort')} title={t('m.order.title')} aria-expanded={bulkMenu === 'sort'} data-testid="sort"><Icon name="sort" /></button>
				{#if bulkMenu === 'sort'}
					<div class="pop end" role="menu">
						<div class="pop-title">{t('m.order.title')}</div>
						{#each SORTS as s (s)}
							<button class="lbl" role="menuitemradio" aria-checked={store.sort === s} onclick={() => ((bulkMenu = ''), store.setSort(s))}><span class="tick">{#if store.sort === s}<Icon name="check" size={16} />{/if}</span>{t(`m.order.${s}` as MessageKey)}</button>
						{/each}
					</div>
				{/if}
			</div>
			<button class={['tb', { spin: spinning || store.loading }]} onclick={refresh} title={t('m.a.refresh')}><Icon name="refresh" /></button>
		</div>
	{/if}
	{#if allChecked && store.hasMore && store.messages.length < MailStore.SELECT_MAX}
		<div class="all-bar" role="status">
			<span>{t('m.selAll.here', { n: store.items.length })}</span>
			<button class="link" onclick={() => store.checkEverything()} disabled={store.selectingAll} data-testid="select-everything"
				>{store.selectingAll ? t('m.selAll.loading') : store.filters.has('att') ? t('m.selAll.view') : store.total > MailStore.SELECT_MAX ? t('m.selAll.newest', { n: MailStore.SELECT_MAX.toLocaleString(locale()) }) : t('m.selAll.every', { n: store.total.toLocaleString(locale()) })}</button
			>
		</div>
	{/if}
	{#if store.tabbed}
		<div class="cat-tabs" role="tablist" aria-label={t('m.cat.label')}>
			{#each [['primary', 'inbox'], ['newsletters', 'tag'], ['notifications', 'bell']] as const as [c, icon] (c)}
				{const unread = $derived(store.tabUnread[c] ?? 0)}
				<button
					class={['cat-tab', { on: store.tab === c }]}
					role="tab"
					aria-selected={store.tab === c}
					data-testid="tab-{c}"
					{@attach rest(() => store.warmList({ tab: c }))}
					{@attach dropTarget({ store, target: `tab:${c}` })}
					onclick={() => {
						if (store.tab === c) return;
						store.tab = c;
						store.checked.clear();
						store.loadList();
					}}><Icon name={icon} size={16} /><span class="tab-t">{t(`m.cat.${c}` as MessageKey)}</span>{#if unread}<span class="tab-n" aria-label={t('m.cat.unread', { n: unread })}>{unread > 99 ? '99+' : unread}</span>{/if}</button
				>
			{/each}
		</div>
	{/if}
	<!-- A mouse has no other way to the chips past the edge. -->
	<div class="chips" onwheel={(e) => !e.deltaX && (e.currentTarget.scrollLeft += getComputedStyle(e.currentTarget).direction === 'rtl' ? -e.deltaY : e.deltaY)}>
		{#if store.tabbed && store.tab === 'newsletters'}
			<button class="chip" onclick={() => (store.ui.subscriptions = true)} data-testid="manage-subs"><Icon name="ban" size={14} />{t('m.sub.title')}</button>
		{/if}
		{#if store.search.trim() && !['trash', 'junk', 'drafts', 'scheduled'].includes(store.folder)}
			<button class={['chip', { on: store.searchHere }]} onclick={() => ((store.searchHere = !store.searchHere), store.loadList())} title={store.searchHere ? t('m.f.hereOn') : t('m.f.hereOff')}
				>{#if store.searchHere}<Icon name="check" size={14} />{/if}{t('m.f.here', { f: store.folderName() })}</button
			>
		{/if}
		{#each ['unread', 'tome', 'att', 'starred', 'week'] as f (f)}
			<button
				class={['chip', { on: store.filters.has(f) }]}
				onclick={() => {
					if (store.filters.has(f)) store.filters.delete(f);
					else store.filters.add(f);
					store.loadList();
				}}
				>{#if store.filters.has(f)}<Icon name="check" size={14} />{/if}{t(`m.f.${f}` as MessageKey)}</button
			>
		{/each}
	</div>
	{#each store.net === 'ok' ? [...new Set(store.errors)] : [] as e (e)}<div class="list-error" role="alert"><Icon name="alert" size={16} /><span>{e}</span><button class="btn sm" onclick={() => store.loadList()} disabled={store.loading}>{t('m.net.retry')}</button></div>{/each}
	<div class={['list', { selecting: n > 0, stale: store.stale }]} {@attach swiping} {@attach (el) => place(el, store.listKey)} onscroll={(e) => keepPlace(e.currentTarget)} role="listbox" aria-label={store.folderName()}>
		{#if store.loading && !store.items.length}
			{#each Array(8) as _, i (i)}
				<div class="row skeleton"><span class="av"></span><div class="r-main"><i style:width="{40 + ((i * 17) % 30)}%"></i><i style:width="{60 + ((i * 13) % 35)}%"></i></div></div>
			{/each}
		{:else if !store.items.length && store.net !== 'ok'}
			<div class="empty">
				<div class="big"><Icon name="alert" size={30} /></div>
				<b>{t('m.net.notHere')}</b>
				<span>{t('m.net.notHereSub')}</span>
			</div>
		{:else if !store.items.length && !store.errors.length}
			<div class="empty">
				<div class="big"><Icon name={filtered ? 'search' : empty ? ROLE_FOLDERS.find((f) => f.id === empty)!.icon : 'check'} size={30} /></div>
				<b>{filtered ? t('m.empty.search') : empty ? t(`m.empty.in.${empty}.title`) : t('m.empty.title')}</b>
				{#if !filtered}<span>{empty ? t(`m.empty.in.${empty}.sub`) : store.folder === 'inbox' ? t('m.empty.inbox') : t('m.empty.sub')}</span>{:else}
					<div class="ways" data-testid="search-ways">
						{#if store.filters.size}<button class="btn" onclick={() => (store.filters.clear(), store.loadList())}>{t('m.empty.unfilter')}</button>{/if}
						{#if store.shown && !/(^|\s)in:/i.test(store.shown)}
							{#if store.searchHere}<button class="btn" onclick={() => ((store.searchHere = false), store.loadList())}>{t('m.empty.everywhere')}</button>
							{:else if store.searchEverywhere}
								{#each ['trash', 'spam'] as const as f (f)}<button class="btn" onclick={() => ((store.search = `in:${f} ${store.shown}`), store.loadList())}>{t(`m.empty.${f}`)}</button>{/each}
							{/if}
						{/if}
					</div>
				{/if}
			</div>
		{:else}
			{#each store.items as it, i (it.id)}
				{#if groups[i] !== groups[i - 1]}<div class="l-group" role="presentation">{groups[i]}</div>{/if}
				{const unread = $derived(it.msgs.some((m) => !m.seen))}
				{const flagged = $derived(it.msgs.some((m) => m.flagged))}
				{const p = $derived(who(it))}
				{const account = $derived(store.accountById(it.latest.accountId))}
				{const tint = $derived(store.highlight(it))}
				{const where = $derived((store.search.trim() ? store.searchEverywhere && it.latest.mailboxRole !== 'inbox' : store.folder === 'all' && !it.msgs.some((m) => m.mailboxRole === 'inbox')) ? store.boxName(it.latest.mailboxId) : '')}
				<div
					class={['row', { unread, open: store.openId === it.id, cursor: store.cursorId === it.id && store.openId !== it.id, checked: store.checked.has(it.id), tinted: !!tint }]}
					style:--tint={tint}
					data-id={it.id}
					{@attach rest(() => store.warm(it.id))}
					role="option"
					aria-selected={store.openId === it.id}
					tabindex="-1"
					draggable="true"
					ondragstart={(e) => startDrag(e, store, it.id)}
					onmousedown={(e) => e.shiftKey && e.preventDefault()}
					onclick={(e) => clicked(e, it.id)}
					ondblclick={(e) => !(e.target as HTMLElement).closest('button') && store.openWindow(it.id)}
					oncontextmenu={(e) => {
						if (e.shiftKey) return; // the browser's own menu
						e.preventDefault();
						window.dispatchEvent(new CustomEvent('petrel:closemenus'));
						rowMenu = { item: it, x: e.clientX, y: e.clientY };
					}}
					onkeydown={(e) => e.key === 'Enter' && store.open(it.id)}
				>
					<button class="av-btn" onclick={(e) => toggle(e, it.id)} title={t('m.h.select')}>
						<Avatar {store} email={p.email} name={p.name} plain={it.latest.mailboxRole === 'junk'}><span class="chk"><Icon name="check" size={14} /></span></Avatar>
					</button>
					<div class="r-main">
						<div class="r-from">
							{#if unread}<span class="udot"></span>{/if}
							{#if it.latest.mailboxRole === 'drafts'}<span class="draft-tag">{t('m.draftTag')}</span>{/if}
							<span class="name">{@render found(names(it))}</span>
							{#if !outgoing(it) && it.msgs.some((m) => store.isVip(m.from[0]?.email))}<span class="vip" title={t('m.vip.title')}>VIP</span>{/if}
							{#if it.msgs.length > 1}<span class="r-count">{it.msgs.length}</span>{/if}
						</div>
						<div class="r-meta">
							{#if store.folder === 'inbox' && store.isPinned(it)}<span class="r-pin" title={t('m.a.pinnedHint')} aria-label={t('m.a.pinnedHint')} data-testid="row-pin"><Icon name="pushpin" size={14} /></span>{/if}
							{#if it.msgs.some((m) => m.important && m.mailboxRole !== 'sent')}<span class="r-imp" title={t('m.r.importantSub')} aria-label={t('m.r.important')}><Icon name="important" size={14} /></span>{/if}
							{#if it.msgs.some((m) => m.hasAttachment)}<Icon name="clip" size={14} />{/if}
							{#if store.account === 'all' && store.accounts.length > 1 && account}<span class="acc-dot" style:background={account.color} title={account.email}></span>{/if}
							{#if store.sort === 'size' && it.latest.size}<span>{fmtSize(it.latest.size)}</span>{/if}<time datetime={it.latest.date}>{fmtShort(it.latest.date)}</time>
							<button class={['r-star', { on: flagged }]} onclick={(e) => (e.stopPropagation(), store.toggleFlag(it.id))} title={flagged ? t('m.a.unstar') : t('m.a.star')}>
								<Icon name="star" size={16} filled={flagged} />
							</button>
						</div>
						<div class="r-text">
							<span class="r-subj">{@render labels(kwsOf(it), where)}{@render found(it.latest.subject || t('m.noSubject'))}</span>{#if it.latest.preview}<span class="r-sep"> — </span><span class="r-snip">{@render found(it.latest.preview)}</span>{/if}
						</div>
						{#if !store.shown && store.nudge(it)}<div class="r-nudge" data-testid="row-nudge"><Icon name="reply" size={13} />{t('m.nudge', { n: store.nudge(it) })}</div>{/if}
						{#if store.prefs.density !== 'compact' && filesOf(it).length}
							<div class="r-files" data-testid="row-files">
								{#each filesOf(it).slice(0, 2) as f, i (i)}<button class="fchip" title={f} onclick={(e) => (e.stopPropagation(), (store.wantFile = f), store.open(it.id))} data-testid="file-chip"><Icon name={fileIcon(f)} size={13} /><span>{fileIcon(f) === 'calendar' ? t('cal.event') : f}</span></button>{/each}
								{#if filesOf(it).length > 2}<span class="fchip more">+{filesOf(it).length - 2}</span>{/if}
							</div>
						{/if}
					</div>
					<div class="r-actions">
						{#if !store.inTrash}<button onclick={(e) => (e.stopPropagation(), store.archive([it.id]))} title={t('m.a.archive')}><Icon name="archive" size={17} /></button>{/if}
						<button onclick={(e) => (e.stopPropagation(), store.trash([it.id]))} title={store.inTrash ? t('m.a.deleteForever') : t('m.a.delete')}><Icon name="trash" size={17} /></button>
						<button onclick={(e) => (e.stopPropagation(), store.setSeen(ids(it), unread))} title={unread ? t('m.a.read') : t('m.a.unread')}><Icon name={unread ? 'mailOpen' : 'mail'} size={17} /></button>
					</div>
				</div>
			{/each}
			{#if store.hasMore}
				<div class="more" {@attach atEnd}><button class="btn" onclick={() => store.loadList({ more: true, silent: true })} disabled={store.loadingMore}>{store.loadingMore ? t('m.a.loadingMore') : t('m.a.loadMore')}</button></div>
			{/if}
		{/if}
	</div>
</section>


{#each rowMenu ? [rowMenu] : [] as m (m)}<RowMenu {store} item={m.item} x={m.x} y={m.y} close={() => (rowMenu = null)} />{/each}

<!-- Before the subject, as in Gmail: a line of their own would cost every such row its height. -->
{#snippet labels(kws: string[], where: string | undefined)}
	{const most = $derived(where ? 1 : 2)}
	{#if where}<span class="lchip box">{where}</span>{/if}{#each kws.slice(0, most) as k (k)}<span class="lchip" style:--c={store.labelColor(k)} title={store.labelName(k)}>{store.labelName(k)}</span>{/each}{#if kws.length > most}<span class="lchip box" title={kws.slice(most).map((k) => store.labelName(k)).join(', ')}>+{kws.length - most}</span>{/if}
{/snippet}

<style>
	/* The last list's messages, until this one's are here. */
	.list.stale {
		opacity: 0.45;
		pointer-events: none;
		transition: opacity 0.15s 0.12s;
	}
	.all-bar {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 2px 8px;
		padding: 8px 12px;
		font-size: 12.5px;
		color: var(--text-2);
		background: var(--accent-softer);
		border-bottom: 1px solid var(--border);
	}
	.all-bar .link {
		border: 0;
		padding: 0;
		background: none;
		color: var(--accent-ink);
		font-weight: 650;
		cursor: pointer;
	}
	.all-bar .link:hover {
		text-decoration: underline;
	}
	.ways {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 8px;
		margin-top: 10px;
	}
	.tick {
		width: 16px;
		display: grid;
		color: var(--accent-ink);
	}
	.l-group {
		padding: 14px 14px 6px;
		font-size: 12px;
		font-weight: 650;
		color: var(--text-3);
		border-bottom: 1px solid color-mix(in oklab, var(--border) 55%, transparent);
	}
	.empty-btn {
		height: 30px;
		padding-inline: 10px;
		font-size: 12.5px;
		margin-inline-end: 4px;
	}
</style>
