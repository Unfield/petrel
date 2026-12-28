<script lang="ts">
	// Pictures attached to a message, large, as Gmail shows them: arrows
	// and the arrow keys go through them, Esc closes.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { Attachment } from './types';
	import { fmtSize } from './util';

	let { files, index = $bindable(), close }: { files: Attachment[]; index: number; close: () => void } = $props();
	const a = $derived(files[index]);
	let box = $state<HTMLDivElement>();

	const go = (d: number) => (index = (index + d + files.length) % files.length);
	$effect(() => {
		box?.focus();
		const key = (e: KeyboardEvent) => {
			if (e.key === 'Escape') (e.stopPropagation(), close());
			else if (e.key === 'ArrowRight' && files.length > 1) go(1);
			else if (e.key === 'ArrowLeft' && files.length > 1) go(-1);
		};
		addEventListener('keydown', key, true);
		return () => removeEventListener('keydown', key, true);
	});
</script>

<div class="lb" role="dialog" aria-modal="true" aria-label={a?.name} tabindex="-1" bind:this={box} onclick={(e) => e.target === e.currentTarget && close()} onkeydown={() => {}} data-testid="lightbox">
	<header>
		<span class="lb-name">{a?.name}<small>{a?.size ? fmtSize(a.size) : ''}{files.length > 1 ? `${a?.size ? ' · ' : ''}${index + 1}/${files.length}` : ''}</small></span>
		<a class="lb-btn" href={a?.url ? a.url + '&download=1' : undefined} download={a?.name} title={t('m.a.download')} aria-label={t('m.a.download')}><Icon name="download" size={18} /></a>
		<button class="lb-btn" onclick={close} title={t('m.lb.close')} aria-label={t('m.lb.close')} data-testid="lightbox-close"><Icon name="x" size={18} /></button>
	</header>
	{#if files.length > 1}
		<button class="lb-nav prev" onclick={() => go(-1)} aria-label={t('m.lb.prev')}><Icon name="left" size={22} /></button>
		<button class="lb-nav next" onclick={() => go(1)} aria-label={t('m.lb.next')}><Icon name="right" size={22} /></button>
	{/if}
	{#if a?.url}<img src={a.url} alt={a.name} />{:else}<span class="spinner"></span>{/if}
</div>

<style>
	.lb { position: fixed; inset: 0; z-index: 1000; background: rgb(0 0 0 / 0.86); display: grid; place-items: center; outline: none; }
	header { position: absolute; top: 0; inset-inline: 0; display: flex; align-items: center; gap: 6px; padding: 12px 16px; color: #fff; background: linear-gradient(rgb(0 0 0 / 0.5), transparent); }
	.lb-name { flex: 1; min-width: 0; font-size: 14px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.lb-name small { font-weight: 400; opacity: 0.7; margin-inline-start: 10px; }
	.lb-btn { width: 40px; height: 40px; display: grid; place-items: center; border-radius: 50%; border: 0; background: none; color: #fff; cursor: pointer; }
	.lb-btn:hover, .lb-nav:hover { background: rgb(255 255 255 / 0.15); }
	img { max-width: calc(100vw - 140px); max-height: calc(100vh - 120px); object-fit: contain; border-radius: 4px; box-shadow: 0 8px 40px rgb(0 0 0 / 0.5); background: #fff; }
	.lb-nav { position: absolute; top: 50%; translate: 0 -50%; width: 48px; height: 48px; border-radius: 50%; border: 0; background: rgb(255 255 255 / 0.08); color: #fff; display: grid; place-items: center; cursor: pointer; }
	.lb-nav.prev { inset-inline-start: 16px; }
	.lb-nav.next { inset-inline-end: 16px; }
	@media (max-width: 560px) { img { max-width: 100vw; } .lb-nav { top: auto; bottom: 20px; translate: none; } }
</style>
