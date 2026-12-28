<script lang="ts">
	// Puts a link in the text of a message, or changes one: text and address,
	// as in Gmail.
	import { t } from '@ternkit/tern';
	import { onMount } from 'svelte';
	import { isEmail } from './addresses';

	let {
		at,
		text: startText,
		url: startURL,
		existing,
		apply,
		remove,
		close
	}: { at: { x: number; top: number; bottom: number }; text: string; url: string; existing: boolean; apply: (text: string, url: string) => void; remove: () => void; close: () => void } = $props();

	// svelte-ignore state_referenced_locally
	let text = $state(startText);
	// svelte-ignore state_referenced_locally
	let url = $state(startURL);
	let pop = $state<HTMLDivElement>();
	let urlInput = $state<HTMLInputElement>();

	/** What was typed as an address: "firma.de" is meant as https://firma.de. */
	const full = $derived.by(() => {
		const u = url.trim();
		if (/^(https?:\/\/|mailto:|tel:)\S+$/i.test(u)) return u;
		if (isEmail(u)) return 'mailto:' + u;
		return /^[^\s:/?#]+\.[^\s:/?#.]{2,}([/?#:]\S*)?$/.test(u) ? 'https://' + u : '';
	});

	onMount(() => {
		pop?.showPopover?.();
		if (pop) {
			const w = pop.offsetWidth, h = pop.offsetHeight;
			pop.style.left = `${Math.round(Math.max(8, Math.min(at.x, innerWidth - w - 8)))}px`;
			pop.style.top = `${Math.round(at.bottom + 8 + h > innerHeight ? Math.max(8, at.top - h - 8) : at.bottom + 8)}px`;
		}
		urlInput?.focus();
		urlInput?.select();
		const away = (e: MouseEvent) => !pop?.contains(e.target as Node) && close();
		addEventListener('mousedown', away, true);
		return () => removeEventListener('mousedown', away, true);
	});
</script>

<div class="pop link-pop" bind:this={pop} popover="manual" role="dialog" aria-label={t('m.c.link')} tabindex="-1" onkeydown={(e) => (e.stopPropagation(), e.key === 'Escape' && close())} data-testid="link-editor">
	<form onsubmit={(e) => (e.preventDefault(), full && apply(text.trim(), full))}>
		<label><span>{t('m.c.linkText')}</span><input bind:value={text} autocomplete="off" /></label>
		<label><span>{t('m.c.linkURL')}</span><input bind:this={urlInput} bind:value={url} placeholder="https://" autocomplete="off" autocapitalize="off" spellcheck="false" inputmode="url" /></label>
		<div class="acts">
			{#if existing}
				{#if full}<a class="btn sm" href={full} target="_blank" rel="noopener noreferrer">{t('m.c.linkOpen')}</a>{/if}
				<button type="button" class="btn sm" onclick={remove}>{t('m.c.linkRemove')}</button>
			{/if}
			<button class="btn primary sm" type="submit" disabled={!full}>{t('m.c.linkApply')}</button>
		</div>
	</form>
</div>

<style>
	.link-pop {
		position: fixed;
		inset: auto;
		margin: 0;
		width: 320px;
		max-width: calc(100vw - 16px);
		box-sizing: border-box;
		padding: 12px;
		color: inherit;
	}
	form {
		display: grid;
		gap: 8px;
	}
	label {
		display: grid;
		grid-template-columns: 56px 1fr;
		align-items: center;
		gap: 8px;
		font-size: 13px;
		color: var(--text-2);
	}
	input {
		min-width: 0;
		height: 34px;
		box-sizing: border-box;
		padding-inline: 10px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--surface-2);
		color: var(--text);
		font: inherit;
		font-size: 14px;
	}
	.acts {
		display: flex;
		justify-content: flex-end;
		gap: 6px;
	}
</style>
