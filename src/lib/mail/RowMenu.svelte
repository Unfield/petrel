<script lang="ts">
	// Right-click on a row, as in Gmail and Outlook: the usual actions for
	// that conversation, or for all checked ones when it is one of them.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import LabelMenu from './LabelMenu.svelte';
	import MoveMenu from './MoveMenu.svelte';
	import SnoozeMenu from './SnoozeMenu.svelte';
	import type { MailStore } from './store.svelte';
	import type { Item } from './types';
	import { display } from './util';

	let { store, item, x, y, close }: { store: MailStore; item: Item; x: number; y: number; close: () => void } = $props();

	const ids = $derived(store.checked.has(item.id) ? [...store.checked] : [item.id]);
	const many = $derived(ids.length > 1);
	const items = $derived(ids.map((id) => store.item(id)).filter((i): i is Item => !!i));
	const unread = $derived(items.some((i) => i.msgs.some((m) => !m.seen)));
	const flagged = $derived(items.some((i) => i.msgs.some((m) => m.flagged)));
	const muted = $derived(items.some((i) => store.isMuted(i)));
	const pinned = $derived(items.some((i) => store.isPinned(i)));
	const inInbox = $derived(items.some((i) => i.msgs.some((m) => m.mailboxRole === 'inbox')));
	/** The last one in it who isn't me. */
	const who = $derived([...item.msgs].reverse().map((m) => m.from[0]).find((a) => a?.email && !store.isMe(a.email)));
	const draft = $derived(item.latest.mailboxRole === 'drafts');
	let sub = $state<'' | 'move' | 'label' | 'snooze'>('');
	let el = $state<HTMLDivElement>();
	let pos = $state({ left: 0, top: 0 });

	// Inside the window, flipped up or left where it would run out.
	$effect(() => {
		void sub;
		if (!el) return;
		const r = el.getBoundingClientRect();
		pos = { left: Math.max(8, Math.min(x, innerWidth - r.width - 8)), top: Math.max(8, y + r.height > innerHeight - 8 ? y - r.height : y) };
	});
	$effect(() => {
		const off = () => close();
		const key = (e: KeyboardEvent) => e.key === 'Escape' && (e.stopPropagation(), close());
		window.addEventListener('petrel:closemenus', off);
		window.addEventListener('blur', off);
		window.addEventListener('resize', off);
		window.addEventListener('keydown', key, true);
		const scroller = document.querySelector('.list[role=listbox]');
		// Scrolled by hand, that is: new mail moves the rows too.
		scroller?.addEventListener('wheel', off, { passive: true });
		scroller?.addEventListener('touchmove', off, { passive: true });
		return () => {
			window.removeEventListener('petrel:closemenus', off);
			window.removeEventListener('blur', off);
			window.removeEventListener('resize', off);
			window.removeEventListener('keydown', key, true);
			scroller?.removeEventListener('wheel', off);
			scroller?.removeEventListener('touchmove', off);
		};
	});

	const run = (fn: () => void) => () => {
		close();
		fn();
	};
	// After this click is done: swapped out now, the button would be gone
	// when the click reaches the window, which takes that for outside.
	const open = (which: 'move' | 'label' | 'snooze') => setTimeout(() => (sub = which));
	const msgIds = () => store.idsOf(ids).map((m) => m.id);
</script>

<div class="pop-wrap row-menu" bind:this={el} style:left="{pos.left}px" style:top="{pos.top}px" data-testid="row-menu">
	{#if sub === 'label'}
		<LabelMenu {store} items={ids} onclose={close} />
	{:else if sub === 'move'}
		<MoveMenu {store} items={ids} onclose={close} />
	{:else if sub === 'snooze'}
		<SnoozeMenu {store} items={ids} onclose={close} />
	{:else}
		<div class="pop" role="menu">
			{#if many}<div class="pop-title">{t('m.selected', { n: ids.length })}</div>{/if}
			{#if !many && !draft}
				<button role="menuitem" onclick={run(() => store.reply(item.latest, 'reply'))}><Icon name="reply" size={16} />{t('m.a.reply')}</button>
				<button role="menuitem" onclick={run(() => store.reply(item.latest, 'replyAll'))}><Icon name="replyAll" size={16} />{t('m.a.replyAll')}</button>
				<button role="menuitem" onclick={run(() => store.reply(item.latest, 'forward'))}><Icon name="forward" size={16} />{t('m.a.forward')}</button>
				<button role="menuitem" onclick={run(() => store.forwardAsAttachment([item.latest]))} data-testid="rm-fwd-att"><Icon name="clip" size={16} />{t('m.a.forwardAtt')}</button>
				<button role="menuitem" onclick={run(() => store.openWindow(item.id))} data-testid="rm-window"><Icon name="external" size={16} />{t('m.a.window')}</button>
				{#if who}<button role="menuitem" onclick={run(() => store.mailFrom(who.email))} data-testid="rm-from"><Icon name="search" size={16} /><span class="ell">{t('m.a.mailFrom', { x: display(who) })}</span></button>{/if}
				{#if who && !store.inTrash}<button role="menuitem" onclick={run(() => (store.sweeping = { email: who.email, name: who.name ?? '', account: item.latest.accountId }))} data-testid="rm-sweep"><Icon name="sparkles" size={16} /><span class="ell">{t('m.r.sweep', { x: display(who) })}</span></button>{/if}
				<hr />
			{/if}
			{#if many}<button role="menuitem" onclick={run(() => store.forwardAsAttachment(items.map((i) => i.latest)))} data-testid="rm-fwd-att"><Icon name="clip" size={16} />{t('m.a.forwardAtt')}</button>{/if}
			{#if !store.inTrash && store.folder !== 'archive'}<button role="menuitem" onclick={run(() => store.archive(ids))} data-testid="rm-archive"><Icon name="archive" size={16} />{t('m.a.archive')}</button>{/if}
			<button role="menuitem" onclick={run(() => store.setSeen(msgIds(), unread))} data-testid="rm-read"><Icon name={unread ? 'mailOpen' : 'mail'} size={16} />{unread ? t('m.a.read') : t('m.a.unread')}</button>
			<button role="menuitem" onclick={run(() => store.setFlag(msgIds(), !flagged))}><Icon name="star" size={16} />{flagged ? t('m.a.unstar') : t('m.a.star')}</button>
			<hr />
			{#each store.prefs.quickSteps ?? [] as s, i (i)}
				<button role="menuitem" onclick={run(() => store.quickStep(ids, s))}><Icon name="bolt" size={16} />{s.name}</button>
			{/each}
			{#if store.prefs.quickSteps?.length}<hr />{/if}
			{#if !draft}<button role="menuitem" onclick={() => open('move')} data-testid="rm-move"><Icon name="folder" size={16} />{t('m.a.moveTo')}<span class="sub">›</span></button>{/if}
			<button role="menuitem" onclick={() => open('label')} data-testid="rm-label"><Icon name="tag" size={16} />{t('m.a.label')}<span class="sub">›</span></button>
			{#if !draft}<button role="menuitem" onclick={() => open('snooze')}><Icon name="clock" size={16} />{t('m.a.snooze')}<span class="sub">›</span></button>{/if}
			{#if !draft && store.canTask}<button role="menuitem" onclick={run(() => store.addTasks(ids))} data-testid="rm-task"><Icon name="checkSquare" size={16} />{t('m.tk.add')}</button>{/if}
			{#if inInbox || pinned}<button role="menuitem" onclick={run(() => store.pin(ids, !pinned))} data-testid="rm-pin"><Icon name="pushpin" size={16} />{pinned ? t('m.a.unpin') : t('m.a.pin')}</button>{/if}
			{#if !draft}<button role="menuitem" onclick={run(() => (muted ? store.unmute(ids) : store.mute(ids)))}><Icon name={muted ? 'bell' : 'bellOff'} size={16} />{muted ? t('m.a.unmute') : t('m.a.mute')}</button>{/if}
			<button role="menuitem" onclick={run(() => store.junk(ids))}><Icon name="spam" size={16} />{store.folder === 'junk' ? t('m.a.notJunk') : t('m.a.junk')}</button>
			<hr />
			<button role="menuitem" class="danger" onclick={run(() => store.trash(ids))}><Icon name="trash" size={16} />{store.inTrash ? t('m.a.deleteForever') : t('m.a.delete')}</button>
		</div>
	{/if}
</div>

<style>
	.row-menu { position: fixed; z-index: 60; }
	.row-menu :global(.pop) { position: static; max-height: calc(100vh - 16px); }
	hr { border: 0; border-top: 1px solid var(--border); margin: 5px 4px; }
	.ell { max-width: 240px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.sub { margin-inline-start: auto; color: var(--text-3); }
	.danger, .danger:hover { color: var(--danger); }
</style>
