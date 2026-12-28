<script lang="ts">
	// No connection, or signed out: said once, where it's seen in every view,
	// with what's waiting. And drafts only this browser has.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';

	let { store }: { store: MailStore } = $props();
	const n = $derived(store.waiting.length);
</script>

{#if store.net !== 'ok' || n}
	<div class={['net', store.net]} role="status" data-testid="net">
		<Icon name={store.net === 'signedout' ? 'lock' : store.net === 'offline' ? 'alert' : 'send'} size={16} />
		<span>
			{#if store.net === 'offline'}<b>{t('m.net.offline')}</b>{:else if store.net === 'signedout'}<b>{t('m.net.signedOut')}</b>{/if}
			{#if n}<span>{t(n === 1 ? 'm.net.waitingOne' : 'm.net.waiting', { n })}</span>{:else if store.net === 'offline'}<span>{t('m.net.kept')}</span>{:else if store.net === 'signedout'}<span>{t('m.net.stays')}</span>{/if}
		</span>
		{#if n}<button onclick={() => store.editWaiting()} data-testid="net-edit">{t('m.net.edit')}</button>{/if}
		{#if store.net === 'signedout'}<a href="/login" target="_blank" rel="noopener">{t('m.net.signIn')}</a>
		{:else}<button onclick={() => store.probe()} data-testid="net-retry">{t('m.net.retry')}</button>{/if}
	</div>
{:else if store.onlyHere.length}
	<div class="net" role="status" data-testid="only-here">
		<Icon name="file" size={16} />
		<span><b>{t(store.onlyHere.length === 1 ? 'm.net.hereOne' : 'm.net.here', { n: store.onlyHere.length })}</b></span>
		<button onclick={() => store.openOnlyHere()}>{t('m.net.open')}</button>
	</div>
{/if}

<style>
	.net { position: fixed; z-index: 60; top: 64px; inset-inline: 12px; margin-inline: auto; width: fit-content; max-width: 620px; display: flex; align-items: center; gap: 10px; padding: 8px 14px; border-radius: 12px; font-size: 13px; color: var(--text); background: var(--surface); border: 1px solid var(--border); box-shadow: 0 6px 24px rgb(0 0 0 / .16); animation: in .2s .6s both; }
	.net.offline, .net.signedout { background: color-mix(in oklab, #f59e0b 16%, var(--surface)); border-color: color-mix(in oklab, #f59e0b 45%, var(--surface)); }
	.net > span { min-width: 0; }
	b { font-weight: 650; }
	.net a, .net button { flex: none; border: 0; background: none; padding: 5px 4px; font: inherit; font-weight: 650; color: var(--accent-ink); cursor: pointer; text-decoration: none; }
	.net a:hover, .net button:hover { text-decoration: underline; }
	@keyframes in { from { opacity: 0; } }
</style>
