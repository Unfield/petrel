<script lang="ts">
	// Sent messages waiting for a reply: the ones nobody answered in time
	// first, to open and follow up on, then those still waiting.
	import { goto, t } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { FollowUp } from './types';
	import { locale } from './util';

	let { store }: { store: MailStore } = $props();
	const close = () => (store.ui.followUps = false);
	$effect(() => {
		void store.loadFollowUps(true);
	});
	$effect(() => {
		if (!store.followUps.length) close();
	});
	const ago = (at: string) => {
		const days = Math.round((Date.now() - +new Date(at)) / 864e5);
		return new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' }).format(-days, 'day');
	};
	async function open(f: FollowUp) {
		if (!f.sentId) return;
		close();
		await goto(`/mail?folder=sent&account=${f.accountId}&open=${encodeURIComponent(f.sentId)}`);
		store.fromURL(new URL(location.href));
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()} onkeydown={(e) => e.key === 'Escape' && close()}>
	<div class="help follow-ups" role="dialog" aria-modal="true" {@attach modal} aria-label={t('m.fu.title')}>
		<div class="help-head"><h2>{t('m.fu.title')}</h2><button class="icon-btn" onclick={close} aria-label={t('cal.share.close')}><Icon name="x" /></button></div>
		<p class="fu-lead">{t('m.fu.lead')}</p>
		<ul class="fu-list">
			{#each store.followUps as f (f.id)}
				{const acc = $derived(store.accounts.length > 1 ? store.accountById(f.accountId) : undefined)}
				<li class={{ due: f.due }}>
					<div class="fu-main">
						<span class="fu-state"><Icon name={f.due ? 'bell' : 'clock'} size={14} />{f.due ? t('m.fu.noReply', { when: ago(f.sentAt) }) : t('m.fu.waiting', { when: store.when(new Date(f.dueAt)) })}</span>
						<span class="fu-subject">{f.subject || t('m.noSubject')}</span>
						<span class="fu-to">{t('m.sl.to', { x: f.recipients })}{#if acc} · {acc.email}{/if}</span>
					</div>
					<div class="fu-actions">
						<button class="btn" onclick={() => store.dismissFollowUp(f.id)}>{f.due ? t('m.fu.done') : t('m.fu.stop')}</button>
						{#if f.due && f.sentId}<button class="btn primary" onclick={() => open(f)}>{t('m.fu.open')}</button>{/if}
					</div>
				</li>
			{/each}
		</ul>
	</div>
</div>

<style>
	.follow-ups {
		width: min(600px, 100%);
	}
	.fu-lead {
		margin: 0;
		padding: 12px 22px 4px;
		color: var(--text-3);
		font-size: 13px;
	}
	.fu-list {
		list-style: none;
		margin: 0;
		padding: 4px 22px 14px;
		max-height: min(70vh, 560px);
		overflow-y: auto;
	}
	.fu-list li {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px 0;
		border-top: 1px solid var(--border);
	}
	.fu-list li:first-child {
		border-top: 0;
	}
	.fu-main {
		flex: 1;
		min-width: 0;
		display: grid;
		gap: 2px;
	}
	.fu-state {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		font-size: 12.5px;
		color: var(--text-3);
	}
	.due .fu-state {
		color: var(--accent-ink);
		font-weight: 600;
	}
	.fu-subject {
		font-weight: 600;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.fu-to {
		font-size: 12.5px;
		color: var(--text-3);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.fu-actions {
		display: flex;
		gap: 6px;
		flex-shrink: 0;
	}
	@media (max-width: 560px) {
		.fu-list li {
			flex-direction: column;
			align-items: stretch;
		}
		.fu-actions {
			justify-content: flex-end;
		}
	}
</style>
