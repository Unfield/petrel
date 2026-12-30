<script lang="ts">
	// The messages waiting to be sent later: when, to whom, and from which
	// mailbox; each can go now or back to Drafts.
	import { t } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';

	let { store }: { store: MailStore } = $props();
	let busy = $state(0);
	const close = () => (store.ui.scheduled = false);
	$effect(() => {
		void store.loadScheduled();
	});
	$effect(() => {
		if (!store.scheduled.length && !busy) close();
	});

	async function act(id: number, action: 'cancel' | 'now') {
		busy = id;
		await store.scheduledAction(id, action);
		busy = 0;
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()} onkeydown={(e) => e.key === 'Escape' && close()}>
	<div class="help scheduled" role="dialog" aria-modal="true" {@attach modal} aria-label={t('m.sl.title')}>
		<div class="help-head"><h2>{t('m.sl.title')}</h2><button class="icon-btn" onclick={close} aria-label={t('cal.share.close')}><Icon name="x" /></button></div>
		{#if !store.scheduled.length}
			<p class="sl-empty">{t('m.sl.empty')}</p>
		{:else}
			<ul class="sl-list">
				{#each store.scheduled as s (s.id)}
					{const acc = $derived(store.accounts.length > 1 ? store.accountById(s.accountId) : undefined)}
					<li>
						<div class="sl-main">
							<span class="sl-when"><Icon name="clock" size={14} />{store.when(new Date(s.sendAt))}</span>
							<span class="sl-subject">{s.subject || t('m.noSubject')}</span>
							<span class="sl-to">{t('m.sl.to', { x: s.recipients })}{#if acc} · {acc.email}{/if}</span>
							{#if s.error}<span class="sl-error" role="alert">{t('m.sl.failed', { x: s.error })}</span>{/if}
						</div>
						<div class="sl-actions">
							<button class="btn" onclick={() => act(s.id, 'cancel')} disabled={!!busy}>{t('m.sl.cancel')}</button>
							<button class="btn primary" onclick={() => act(s.id, 'now')} disabled={!!busy}><Icon name="send" size={15} />{t('m.sl.now')}</button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</div>

<style>
	.scheduled {
		width: min(600px, 100%);
	}
	.sl-empty {
		margin: 0;
		padding: 16px 22px 22px;
		color: var(--text-3);
	}
	.sl-list {
		list-style: none;
		margin: 0;
		padding: 4px 22px 14px;
		max-height: min(70vh, 560px);
		overflow-y: auto;
	}
	.sl-list li {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px 0;
		border-top: 1px solid var(--border);
	}
	.sl-list li:first-child {
		border-top: 0;
	}
	.sl-main {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.sl-when {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		color: var(--accent-ink);
		font-size: 12.5px;
		font-weight: 600;
	}
	.sl-subject {
		font-weight: 600;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sl-to {
		color: var(--text-3);
		font-size: 13px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sl-error {
		color: var(--tern-danger);
		font-size: 13px;
	}
	.sl-actions {
		display: flex;
		gap: 6px;
		flex: none;
	}
	@media (max-width: 560px) {
		.sl-list li {
			flex-direction: column;
			align-items: stretch;
		}
		.sl-actions .btn {
			flex: 1;
			justify-content: center;
		}
	}
</style>
