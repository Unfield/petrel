<script lang="ts">
	// A picture in the text of a message being written: its size, a
	// description for who can't see it, and removing it, as in Gmail.
	import { t } from '@ternkit/tern';
	import { anchored } from './anchored';
	import Icon from './Icon.svelte';

	let { img, changed, close }: { img: HTMLImageElement; changed: () => void; close: () => void } = $props();

	// Widths that fit a phone and a normal reading pane.
	const SIZES = [['small', 240], ['medium', 480], ['original', 0]] as const;
	// svelte-ignore state_referenced_locally
	let width = $state(+(img.getAttribute('width') ?? 0));
	// svelte-ignore state_referenced_locally
	let alt = $state(img.alt);

	function size(w: number) {
		width = w;
		// Outlook goes by the attribute, others by the style.
		if (w) img.setAttribute('width', String(w));
		else img.removeAttribute('width');
		img.style.width = w ? `${w}px` : '';
		changed();
	}
	function describe() {
		img.alt = alt.trim();
		changed();
	}
	function remove() {
		img.remove();
		changed();
		close();
	}
</script>

<div class="pop pic-pop" popover="manual" role="dialog" aria-label={t('m.c.pic.title')} {@attach anchored(() => img, close)} data-testid="picture-menu">
	<div class="sizes">
		{#each SIZES as [k, w] (k)}
			<!-- A picture smaller than that has only its own size. -->
			{#if !w || img.naturalWidth > w}<button class={['chip', { on: width === w }]} aria-pressed={width === w} onclick={() => size(w)}>{t(`m.c.pic.${k}`)}</button>{/if}
		{/each}
		<button class="tb" onclick={remove} title={t('m.c.pic.remove')} aria-label={t('m.c.pic.remove')}><Icon name="trash" size={16} /></button>
	</div>
	<input bind:value={alt} oninput={describe} onkeydown={(e) => e.key === 'Enter' && close()} placeholder={t('m.c.pic.alt')} aria-label={t('m.c.pic.alt')} />
</div>

<style>
	.pic-pop {
		position: fixed;
		inset: auto;
		margin: 0;
		width: 320px;
		max-width: calc(100vw - 16px);
		box-sizing: border-box;
		padding: 10px;
		color: inherit;
	}
	.sizes {
		display: flex;
		align-items: center;
		gap: 6px;
	}
	.sizes .tb {
		margin-inline-start: auto;
	}
	input {
		width: 100%;
		height: 34px;
		margin-top: 8px;
		box-sizing: border-box;
		padding-inline: 10px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--surface-2);
		color: var(--text);
		font: inherit;
		font-size: 14px;
	}
</style>
