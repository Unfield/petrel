<script lang="ts">
	// The messages waiting to be sent later: when, to whom, and from which
	// mailbox; each can go now, at another time or back to Drafts, or be
	// written on.
	import { t } from '@ternkit/tern';
	import { anchored } from './anchored';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import WhenField from './WhenField.svelte';
	import { localInput, sendTimes } from './later';
	import type { MailStore } from './store.svelte';
	import type { Scheduled } from './types';
	import { locale } from './util';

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
	/** As in Gmail: writing on calls the sending off. */
	async function edit(s: Scheduled) {
		busy = s.id;
		if (await store.editScheduled(s)) close();
		busy = 0;
	}

	// Another time for one of them.
	let moving = $state<{ s: Scheduled; button: HTMLElement } | null>(null);
	let pickAt = $state('');
	function openTimes(s: Scheduled, button: HTMLElement) {
		if (moving?.s.id === s.id) return void (moving = null);
		pickAt = localInput(new Date(s.sendAt));
		moving = { s, button };
	}
	async function reschedule(at: Date) {
		if (!moving || !(at > new Date())) return;
		const { s } = moving;
		moving = null;
		busy = s.id;
		await store.reschedule(s, at);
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
							<button class="icon-btn" onclick={(e) => openTimes(s, e.currentTarget)} disabled={!!busy} title={t('m.sl.move')} aria-label={t('m.sl.move')} aria-expanded={moving?.s.id === s.id}><Icon name="clock" /></button>
							<button class="icon-btn" onclick={() => edit(s)} disabled={!!busy} title={t('m.sl.edit')} aria-label={t('m.sl.edit')}><Icon name="pencil" /></button>
							<button class="icon-btn" onclick={() => act(s.id, 'cancel')} disabled={!!busy} title={t('m.sl.cancelHint')} aria-label={t('m.sl.cancelHint')}><Icon name="x" /></button>
							<button class="btn" onclick={() => act(s.id, 'now')} disabled={!!busy}><Icon name="send" size={15} />{t('m.sl.now')}</button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
		{#if moving}
			{const from = $derived(moving.button)}
			<div class="pop later-pop" popover="manual" role="menu" tabindex="-1" data-testid="sl-times" {@attach anchored(() => from, () => (moving = null))}>
				<div class="pop-title">{t('m.sl.move')}</div>
				<WhenField onpick={reschedule} />
				{#each sendTimes() as p (p.label)}
					<button role="menuitem" onclick={() => reschedule(p.at)}><Icon name="clock" size={16} /><span class="grow">{t(p.label)}</span><span class="when">{p.at.toLocaleString(locale(), { weekday: 'short', hour: '2-digit', minute: '2-digit' })}</span></button>
				{/each}
				<div class="pop-title">{t('m.sl.pick')}</div>
				<form class="later-pick" onsubmit={(e) => (e.preventDefault(), reschedule(new Date(pickAt)))}>
					<input type="datetime-local" bind:value={pickAt} min={localInput(new Date())} aria-label={t('m.sl.pick')} />
					<button class="btn primary" type="submit" disabled={!pickAt || !(new Date(pickAt) > new Date())}>{t('m.sl.schedule')}</button>
				</form>
			</div>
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
		align-items: center;
		gap: 4px;
		flex: none;
	}
	@media (max-width: 560px) {
		.sl-list li {
			flex-direction: column;
			align-items: stretch;
		}
		.sl-actions .btn {
			margin-inline-start: auto;
		}
	}
</style>
