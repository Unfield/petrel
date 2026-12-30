<script lang="ts">
	// Gmail's "Manage subscriptions": every newsletter in the inbox by
	// sender, most frequent first, to leave in one click and clear out.
	import { t } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { Subscription } from './types';

	let { store }: { store: MailStore } = $props();
	let subs = $state<Subscription[] | null>(null);
	let error = $state('');
	let busy = $state('');
	const close = () => (store.ui.subscriptions = false);
	const left = $derived(new Set((store.prefs.unsubscribed ?? []).map((e) => e.toLowerCase())));

	$effect(() => {
		store.subscriptions().then(
			(s: Subscription[]) => (subs = s),
			(e: unknown) => (error = e instanceof Error ? e.message : String(e))
		);
	});

	async function leave(s: Subscription) {
		busy = s.email;
		if (await store.unsubscribe(s.message)) {
			store.setPref('unsubscribed', [s.email.toLowerCase(), ...(store.prefs.unsubscribed ?? []).filter((e) => e !== s.email.toLowerCase())].slice(0, 500));
		}
		busy = '';
	}

	async function clear(s: Subscription) {
		busy = s.email;
		await store.sweep(s.email, 'trash');
		subs = (subs ?? []).filter((x) => x.email !== s.email);
		busy = '';
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()} onkeydown={(e) => e.key === 'Escape' && close()}>
	<div class="help subs" role="dialog" aria-modal="true" {@attach modal} aria-label={t('m.sub.title')} data-testid="subscriptions">
		<div class="help-head"><h2>{t('m.sub.title')}</h2><button class="icon-btn" onclick={close} aria-label={t('cal.share.close')}><Icon name="x" /></button></div>
		<p class="sub-lead">{t('m.sub.lead')}</p>
		{#if error}
			<p class="sub-empty">{error}</p>
		{:else if !subs}
			<p class="sub-empty">{t('m.sub.loading')}</p>
		{:else if !subs.length}
			<p class="sub-empty">{t('m.sub.none')}</p>
		{:else}
			<ul class="sub-list">
				{#each subs as s (s.email)}
					{const gone = $derived(left.has(s.email.toLowerCase()))}
					<li>
						<span class="av">{(s.name || s.email).slice(0, 1).toUpperCase()}</span>
						<div class="sub-main">
							<span class="sub-name">{s.name || s.email}</span>
							<span class="sub-meta">{t('m.sub.count', { n: s.count })}{#if s.unread}&nbsp;· {t('m.unreadCount', { n: s.unread })}{/if}&nbsp;· {store.when(new Date(s.latest))}</span>
							<span class="sub-subject">{s.subject}</span>
						</div>
						<div class="sub-actions">
							{#if gone}
								<span class="sub-done"><Icon name="check" size={14} />{t('m.sub.left')}</span>
							{:else}
								<button class="btn" disabled={busy === s.email} onclick={() => leave(s)} data-testid="sub-leave">{t('m.sub.leave')}</button>
							{/if}
							<button class="btn" disabled={busy === s.email} onclick={() => clear(s)} title={t('m.sub.clearHint', { n: s.count })} data-testid="sub-clear">{t('m.sub.clear')}</button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</div>

<style>
	.subs {
		width: min(640px, 100%);
	}
	.sub-lead,
	.sub-empty {
		margin: 0;
		padding: 12px 22px 4px;
		color: var(--text-3);
		font-size: 13px;
	}
	.sub-empty {
		padding: 28px 22px 32px;
		text-align: center;
	}
	.sub-list {
		list-style: none;
		margin: 0;
		padding: 4px 22px 14px;
		max-height: min(70vh, 600px);
		overflow-y: auto;
	}
	.sub-list li {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px 0;
		border-top: 1px solid var(--border);
	}
	.sub-list li:first-child {
		border-top: 0;
	}
	.av {
		width: 34px;
		height: 34px;
		border-radius: 50%;
		display: grid;
		place-items: center;
		flex-shrink: 0;
		background: var(--accent-soft);
		color: var(--accent-ink);
		font-weight: 600;
	}
	.sub-main {
		flex: 1;
		min-width: 0;
		display: grid;
		gap: 1px;
	}
	.sub-name {
		font-weight: 600;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sub-meta,
	.sub-subject {
		font-size: 12.5px;
		color: var(--text-3);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sub-actions {
		display: flex;
		align-items: center;
		gap: 6px;
		flex-shrink: 0;
	}
	.sub-done {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		font-size: 13px;
		color: var(--text-3);
		padding: 0 6px;
	}
	@media (max-width: 560px) {
		.sub-list li {
			flex-wrap: wrap;
		}
		.sub-actions {
			width: 100%;
			justify-content: flex-end;
		}
	}
</style>
