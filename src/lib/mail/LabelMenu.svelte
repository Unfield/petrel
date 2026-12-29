<script lang="ts">
	// Labels for conversations, with a field that finds one or makes a new one,
	// as in Gmail (L): type a few letters, Enter sets it.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import { keywordOf, type MailStore } from './store.svelte';

	let { store, items, onclose }: { store: MailStore; items: string[]; onclose: () => void } = $props();

	let q = $state('');
	let at = $state(-1);
	const msgs = $derived(store.idsOf(items));
	const has = (k: string) => msgs.length > 0 && msgs.every((m) => m.keywords.includes(k));
	const name = $derived(q.trim().replace(/\s+/g, ' '));
	const found = $derived(store.prefs.labels.filter((l) => l.name.toLowerCase().includes(name.toLowerCase())));
	const fresh = $derived(!!name && !store.prefs.labels.some((l) => keywordOf(l.name) === keywordOf(name)));
	// Typed letters choose the first one found; without any, none is chosen.
	const count = $derived(found.length + (fresh ? 1 : 0));
	const pick = $derived(at < 0 ? (name ? 0 : -1) : Math.min(at, count - 1));

	function toggle(l: { name: string }) {
		const k = keywordOf(l.name);
		store.label(items, k, !has(k));
	}
	function create() {
		const palette = ['#3b82f6', '#e64980', '#2f9e44', '#f59f00', '#7c5cff', '#0f9d8f', '#e8590c'];
		store.setPref('labels', [...store.prefs.labels, { name, color: palette[store.prefs.labels.length % palette.length] }]);
		store.label(items, keywordOf(name), true);
		onclose();
	}

	function key(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			const down = e.key === 'ArrowDown';
			at = pick < 0 ? (down ? 0 : count - 1) : (pick + (down ? 1 : -1) + count) % Math.max(1, count);
			(e.currentTarget as HTMLElement).closest('.pop')?.querySelectorAll('.lbl')[at]?.scrollIntoView({ block: 'nearest' });
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (pick < 0) return;
			if (pick < found.length) {
				toggle(found[pick]);
				onclose();
			} else if (fresh) create();
		}
	}

	// With a mouse, typing can start at once; on a phone the keyboard would cover the list.
	const focus = (el: HTMLInputElement) => matchMedia('(hover: hover)').matches && el.focus({ preventScroll: true });
</script>

<div class="pop" role="menu" data-testid="label-menu">
	<div class="pop-title">{t('m.a.label')}</div>
	<input class="newlabel" {@attach (el) => void focus(el)} bind:value={q} oninput={() => (at = -1)} onkeydown={key} placeholder={t('m.a.findLabel')} aria-label={t('m.a.findLabel')} maxlength="60" autocomplete="off" spellcheck="false" />
	{#each found as l, i (l.name)}
		{const on = $derived(has(keywordOf(l.name)))}
		<button class={['lbl', { at: i === pick }]} role="menuitemcheckbox" aria-checked={on} onclick={() => toggle(l)}>
			<span class={['box', { on }]} style:--c={l.color}>{#if on}<Icon name="check" size={12} />{/if}</span>{l.name}
		</button>
	{/each}
	{#if fresh}<button class={['lbl', { at: pick === found.length }]} role="menuitem" onclick={create} data-testid="label-create"><Icon name="plus" size={16} />{t('m.a.createLabel', { x: name })}</button>{/if}
</div>

<style>
	.at {
		background: var(--surface-2);
		color: var(--text);
	}
</style>
