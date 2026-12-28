<script lang="ts">
	// "Your vacation reply is on", above the list, as Gmail and Outlook
	// remind one who's back.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import { locale, ymd } from './util';

	let { store }: { store: MailStore } = $props();
	const today = ymd(new Date());
	const on = $derived(store.away.filter((a) => (!a.from || a.from <= today) && (!a.until || a.until >= today) && (store.account === 'all' || store.account === a.account) && store.accountById(a.account)));
	let busy = $state(0);
	async function off(account: number) {
		busy = account;
		await store.setAway(account, false);
		busy = 0;
	}
	const day = (d: string) => new Date(d + 'T12:00').toLocaleDateString(locale(), { day: 'numeric', month: 'long' });
</script>

{#each on as a (a.account)}
	<div class="away" role="status" data-testid="away">
		<Icon name="send" size={16} />
		<span
			><b>{a.until ? t('m.away.until', { x: day(a.until) }) : t('m.away.on')}</b
			>{#if store.accounts.length > 1}<small>{store.accountById(a.account)?.email}</small>{/if}</span
		>
		<a href="/settings/mailboxes/{a.account}#vacation">{t('m.away.edit')}</a>
		<button onclick={() => off(a.account)} disabled={busy === a.account} data-testid="away-off">{t('m.away.off')}</button>
	</div>
{/each}

<style>
	.away { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 10px; padding: 8px 14px; font-size: 13px; color: var(--text); background: color-mix(in oklab, #f59e0b 16%, var(--surface)); border-bottom: 1px solid var(--border); flex: none; }
	span { flex: 1; min-width: 140px; display: grid; }
	b { font-weight: 600; }
	small { font-size: 12px; color: var(--text-2); overflow: hidden; text-overflow: ellipsis; }
	.away a, .away button { border: 0; background: none; padding: 5px 4px; font: inherit; font-weight: 600; color: var(--accent-ink); cursor: pointer; text-decoration: none; }
	.away a:hover, .away button:hover { text-decoration: underline; }
	button:disabled { opacity: .5; }
</style>
