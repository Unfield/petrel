<script lang="ts">
	// The bar to find something in the open conversation.
	import { t } from '@ternkit/tern';
	import type { Find } from './find.svelte';
	import Icon from './Icon.svelte';

	let { find, onclose }: { find: Find; onclose: () => void } = $props();
	let input = $state<HTMLInputElement>();
	let typed = $state('');
	let wait: ReturnType<typeof setTimeout>;
	const none = $derived(!!find.query && !find.hits.length);

	$effect(() => {
		// Asked for again, or with something marked: that is looked for.
		const start = (e: Event) => {
			const marked = (e as CustomEvent<string>).detail;
			if (marked) find.look((typed = marked));
			input?.focus();
			input?.select();
		};
		window.addEventListener('petrel:findfocus', start);
		return () => (clearTimeout(wait), window.removeEventListener('petrel:findfocus', start));
	});
	function type() {
		clearTimeout(wait);
		wait = setTimeout(() => find.look(typed.trim()), 150);
	}
	function keys(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'Escape') onclose();
		else if (e.key === 'Enter' || e.key === 'F3' || ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'g')) {
			clearTimeout(wait);
			if (typed.trim() !== find.query) find.look(typed.trim());
			else find.step(e.shiftKey ? -1 : 1);
		} else return;
		e.preventDefault();
		e.stopPropagation();
	}
</script>

<div class="findbar" role="search" aria-label={t('m.find.title')} data-testid="find">
	<Icon name="search" size={16} />
	<input bind:this={input} bind:value={typed} oninput={type} onkeydown={keys} placeholder={t('m.find.title')} aria-label={t('m.find.title')} autocomplete="off" spellcheck="false" enterkeyhint="search" maxlength="200" />
	<span class={['n', { none }]} role="status">{#if none}{t('m.find.none')}{:else if find.query}{t('m.find.count', { n: Math.max(0, find.index) + 1, total: find.hits.length })}{/if}</span>
	<button class="tb" onclick={() => find.step(-1)} disabled={find.hits.length < 2} title={t('m.find.prev')}><Icon name="up" /></button>
	<button class="tb" onclick={() => find.step(1)} disabled={find.hits.length < 2} title={t('m.find.next')}><Icon name="down" /></button>
	<button class="tb" onclick={onclose} title={t('m.find.close')}><Icon name="x" /></button>
</div>

<style>
	.findbar {
		display: flex;
		align-items: center;
		gap: 4px;
		padding: 6px 10px 6px 18px;
		border-bottom: 1px solid var(--border);
		color: var(--text-3);
	}
	input {
		flex: 1;
		min-width: 0;
		height: 34px;
		margin-inline-start: 6px;
		border: 0;
		outline: 0;
		background: none;
		color: var(--text);
		font: inherit;
		font-size: 14px;
	}
	.n {
		margin-inline: 8px;
		font-size: 13px;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.none {
		color: var(--danger);
	}
	@media (max-width: 720px) {
		input {
			font-size: 16px;
		}
	}
</style>
