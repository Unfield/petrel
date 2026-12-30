<script lang="ts">
	// "Move to…" with a field to find the folder, as in Gmail (V): type a
	// few letters, Enter moves.
	import { t, type MessageKey } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import { folderTree } from './util';

	let { store, items, onclose }: { store: MailStore; items: string[]; onclose: () => void } = $props();

	const ICONS = { inbox: 'inbox', trash: 'trash', archive: 'archive', junk: 'spam', sent: 'send', drafts: 'file' } as const;
	type Target = { id: string; icon: (typeof ICONS)[keyof typeof ICONS] | 'folder' | 'tag' | 'bell'; name: string };
	const TABS = [['primary', 'inbox'], ['newsletters', 'tag'], ['notifications', 'bell']] as const;

	let q = $state('');
	let at = $state(0);
	const msgs = $derived(store.idsOf(items));
	const folders = $derived.by<Target[]>(() => {
		const ids = new Set(msgs.map((m) => m.accountId));
		// Mail of several mailboxes only shares the usual folders.
		if (ids.size !== 1) return (['inbox', 'archive', 'junk', 'trash'] as const).filter((r) => r !== store.folder).map((r) => ({ id: r, icon: ICONS[r], name: t(`m.${r}` as MessageKey) }));
		const boxes = store.accountById([...ids][0])?.mailboxes ?? [];
		const all: Target[] = [
			...boxes.filter((b) => b.role && b.role !== 'drafts').map((b) => ({ id: b.id, icon: ICONS[b.role as keyof typeof ICONS] ?? 'folder', name: t(`m.${b.role}` as MessageKey) })),
			...folderTree(boxes).map((x) => ({ id: x.box.id, icon: 'folder' as const, name: x.path }))
		];
		return all.filter((f) => !msgs.every((m) => m.mailboxId === f.id));
	});
	/** The inbox's other tabs, for all mail from who wrote these. */
	const tabs = $derived<Target[]>(store.tabbed ? TABS.filter(([c]) => c !== store.tab).map(([c, icon]) => ({ id: `tab:${c}`, icon, name: t(`m.cat.${c}`) })) : []);
	const found = $derived([...folders, ...tabs].filter((f) => f.name.toLowerCase().includes(q.trim().toLowerCase())));
	const pick = $derived(Math.min(at, found.length - 1));

	function go(f: Target | undefined) {
		if (!f) return;
		const which = items;
		onclose();
		store.dropOn(which, f.id);
	}

	function key(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			at = (pick + (e.key === 'ArrowDown' ? 1 : -1) + found.length) % Math.max(1, found.length);
			(e.currentTarget as HTMLElement).closest('.pop')?.querySelectorAll('.lbl')[at]?.scrollIntoView({ block: 'nearest' });
		} else if (e.key === 'Enter') {
			e.preventDefault();
			go(found[pick]);
		}
	}

	// With a mouse, typing can start at once; on a phone the keyboard would cover the list.
	const focus = (el: HTMLInputElement) => matchMedia('(hover: hover)').matches && el.focus({ preventScroll: true });
</script>

<div class="pop" role="menu" data-testid="move-menu">
	<div class="pop-title">{t('m.a.moveTo')}</div>
	<input class="newlabel" {@attach (el) => void focus(el)} bind:value={q} oninput={() => (at = 0)} onkeydown={key} placeholder={t('m.a.findFolder')} aria-label={t('m.a.findFolder')} autocomplete="off" spellcheck="false" />
	{#each found as f, i (f.id)}
		{#if f.id.startsWith('tab:') && !found[i - 1]?.id.startsWith('tab:')}<div class="pop-title">{t('m.cat.always')}</div>{/if}
		<button class={['lbl', { at: i === pick }]} role="menuitem" onclick={() => go(f)}><Icon name={f.icon} size={16} />{f.name}</button>
	{:else}
		<div class="none">{t('m.a.noFolder')}</div>
	{/each}
</div>

<style>
	.at {
		background: var(--surface-2);
		color: var(--text);
	}
	.none {
		padding: 6px 12px 10px;
		font-size: 13px;
		color: var(--text-3);
	}
</style>
