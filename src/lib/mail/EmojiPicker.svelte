<script lang="ts">
	// Emoji while writing, as Gmail and Outlook have it: the recently used
	// first, then by kind. Picks go in where the cursor was; the panel stays
	// open for more.
	import { t, type MessageKey } from '@ternkit/tern';
	import { emojiName, findEmoji, GROUPS, recentEmoji, usedEmoji } from './emoji';
	import Icon from './Icon.svelte';

	let { insert }: { insert: (emoji: string) => void } = $props();

	let recent = $state<string[]>([]);
	let open = $state(false);
	let btn = $state<HTMLButtonElement>();
	let pop = $state<HTMLDivElement>();

	let q = $state('');
	const found = $derived(findEmoji(q));

	function toggle() {
		open = !open;
		q = '';
		if (open) recent = recentEmoji();
	}
	function pick(e: string) {
		insert(e);
		recent = usedEmoji(e);
	}

	$effect(() => {
		if (!open || !pop || !btn) return;
		const p = pop, b = btn;
		p.showPopover?.();
		const place = () => {
			const r = b.getBoundingClientRect();
			p.style.maxHeight = `${Math.max(200, Math.min(380, r.top - 16))}px`;
			const w = p.offsetWidth, h = p.offsetHeight;
			p.style.left = `${Math.round(Math.max(8, Math.min(r.left, innerWidth - w - 8)))}px`;
			p.style.top = `${Math.round(Math.max(8, r.top - h - 8))}px`;
		};
		place();
		const ro = new ResizeObserver(place);
		ro.observe(p);
		const away = (e: MouseEvent) => !p.contains(e.target as Node) && !b.contains(e.target as Node) && (open = false);
		const esc = (e: KeyboardEvent) => e.key === 'Escape' && (open = false);
		addEventListener('resize', place);
		addEventListener('mousedown', away, true);
		addEventListener('keydown', esc);
		return () => {
			ro.disconnect();
			removeEventListener('resize', place);
			removeEventListener('mousedown', away, true);
			removeEventListener('keydown', esc);
			if (p.isConnected) p.hidePopover?.();
		};
	});
</script>

<button class={['tb', { on: open }]} bind:this={btn} onmousedown={(e) => e.preventDefault()} onclick={toggle} title={t('m.emoji.title')} aria-label={t('m.emoji.title')} aria-expanded={open} data-testid="emoji"><Icon name="smile" size={17} /></button>
{#if open}
	<div class="pop emoji-pop" bind:this={pop} popover="manual" role="dialog" aria-label={t('m.emoji.title')} tabindex="-1" data-testid="emoji-pop">
		<label class="find"><Icon name="search" size={15} /><input type="search" bind:value={q} placeholder={t('m.h.search')} aria-label={t('m.emoji.search')} onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), found[0] && (pick(found[0].e), (q = '')))} /></label>
		{#if q.trim()}
			<div class="grid">{#each found as x (x.e)}<button onmousedown={(ev) => ev.preventDefault()} onclick={() => pick(x.e)} title={x.name} aria-label={x.name}>{x.e}</button>{/each}</div>
			{#if !found.length}<p class="none">{t('m.emoji.none')}</p>{/if}
		{:else}
		{#if recent.length}
			<div class="pop-title">{t('m.emoji.recent')}</div>
			<div class="grid">{#each recent as e (e)}<button onmousedown={(ev) => ev.preventDefault()} onclick={() => pick(e)} title={e}>{e}</button>{/each}</div>
		{/if}
		{#each Object.entries(GROUPS) as [g, list] (g)}
			<div class="pop-title">{t(`m.emoji.${g}` as MessageKey)}</div>
			<div class="grid">{#each list as x (x.e)}<button onmousedown={(ev) => ev.preventDefault()} onclick={() => pick(x.e)} title={emojiName(x)} aria-label={emojiName(x)}>{x.e}</button>{/each}</div>
		{/each}
		{/if}
	</div>
{/if}

<style>
	.pop.emoji-pop { position: fixed; inset: auto; margin: 0; width: 324px; min-width: 0; color: inherit; overflow-y: auto; padding: 6px 8px 10px; }
	.find { display: flex; align-items: center; gap: 8px; height: 34px; margin: 4px 0 6px; padding-inline: 10px; border-radius: 9px; background: var(--surface-2); color: var(--text-3); }
	.find input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; font: inherit; font-size: 14px; color: var(--text); }
	.find:focus-within { box-shadow: 0 0 0 2px var(--accent-soft); }
	.none { margin: 0; padding: 14px 8px; font-size: 13px; color: var(--text-3); }
	.grid { display: grid; grid-template-columns: repeat(8, 1fr); gap: 2px; }
	.grid button { height: 36px; border: 0; border-radius: 8px; background: none; font-size: 22px; line-height: 1; cursor: pointer; padding: 0; font-family: 'Apple Color Emoji', 'Segoe UI Emoji', 'Noto Color Emoji', sans-serif; }
	.grid button:hover { background: var(--surface-2); }
</style>
