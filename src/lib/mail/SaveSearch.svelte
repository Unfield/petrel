<script lang="ts">
	// Keeps the search shown in the sidebar, under a name.
	import { t } from '@ternkit/tern';
	import type { MailStore } from './store.svelte';

	let { store, onclose }: { store: MailStore; onclose: () => void } = $props();
	const saved = $derived(store.savedSearch);
	let name = $state((() => store.savedSearch?.name ?? store.shown)());
	const start = (el: HTMLInputElement) => {
		el.focus();
		el.select();
	};
	function submit(e: SubmitEvent) {
		e.preventDefault();
		store.saveSearch(name);
		onclose();
	}
</script>

<form class="pop end save-search" onsubmit={submit} data-testid="save-search-form">
	<label for="save-search-name">{t('m.sv.name')}</label>
	<input id="save-search-name" {@attach start} bind:value={name} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), onclose())} maxlength="60" autocomplete="off" />
	<div class="row-end">
		{#if saved}<button type="button" class="btn sm" onclick={() => (store.removeSearch(saved), onclose())}>{t('m.sv.remove')}</button>{/if}
		<button class="btn sm primary" disabled={!name.trim()}>{t('m.sv.save')}</button>
	</div>
</form>

<style>
	.save-search { width: 270px; padding: 12px; display: grid; gap: 8px; }
	label { font-size: 13px; color: var(--text-2); }
	input { font: inherit; font-size: 14px; height: 36px; padding-inline: 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); width: 100%; box-sizing: border-box; }
	.row-end { display: flex; justify-content: flex-end; gap: 8px; }
</style>
