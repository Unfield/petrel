<script lang="ts">
	// Shares one of my calendars with colleagues of the same keel workspace:
	// they read it, or also add and change events.
	import { t } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { CalendarShare } from './types';

	let { store }: { store: MailStore } = $props();
	const cal = $derived(store.calendars.find((c) => c.id === store.ui.share));
	let shares = $state<CalendarShare[] | null>(null);
	let error = $state('');
	let email = $state('');
	let write = $state(false);
	let busy = $state(false);
	const close = () => (store.ui.share = '');

	async function load() {
		error = '';
		try {
			shares = await store.calendarShares(store.ui.share);
		} catch (e) {
			shares = [];
			error = (e as Error).message;
		}
	}
	$effect(() => {
		if (store.ui.share) load();
	});

	async function change(addr: string, w: boolean, remove = false) {
		busy = true;
		error = '';
		try {
			await store.shareCalendar(store.ui.share, addr, w, remove);
			await load();
			return true;
		} catch (e) {
			error = (e as Error).message;
			return false;
		} finally {
			busy = false;
		}
	}

	async function add(e: SubmitEvent) {
		e.preventDefault();
		const addr = email.trim();
		if (addr && (await change(addr, write))) email = '';
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()} onkeydown={(e) => e.key === 'Escape' && close()}>
	<div class="help share-cal" role="dialog" aria-modal="true" {@attach modal} aria-label={t('cal.share.title', { name: cal?.name ?? '' })}>
		<div class="help-head"><h2>{t('cal.share.title', { name: cal?.name ?? '' })}</h2><button class="icon-btn" onclick={close} aria-label={t('cal.share.close')}><Icon name="x" /></button></div>
		<div class="share-body">
			<p class="share-hint">{t('cal.share.hint')}</p>
			<form class="share-add" onsubmit={add}>
				<input type="email" required bind:value={email} placeholder={t('cal.share.email')} aria-label={t('cal.share.email')} disabled={busy} />
				<select bind:value={write} aria-label={t('cal.share.access')} disabled={busy}>
					<option value={false}>{t('cal.share.read')}</option>
					<option value={true}>{t('cal.share.write')}</option>
				</select>
				<button class="btn primary" type="submit" disabled={busy || !email.trim()}>{t('cal.share.add')}</button>
			</form>
			{#if error}<p class="share-error" role="alert">{error}</p>{/if}
			{#if shares === null}
				<p class="share-empty">{t('cal.share.loading')}</p>
			{:else if !shares.length}
				<p class="share-empty">{t('cal.share.none')}</p>
			{:else}
				<ul class="share-list">
					{#each shares as s (s.email)}
						<li>
							<span class="share-who">{s.name || s.email}{#if s.name}<span class="sub">{s.email}</span>{/if}</span>
							<select value={s.write} onchange={(e) => change(s.email, (e.currentTarget as HTMLSelectElement).value === 'true')} aria-label={t('cal.share.access')} disabled={busy}>
								<option value={false}>{t('cal.share.read')}</option>
								<option value={true}>{t('cal.share.write')}</option>
							</select>
							<button class="icon-btn" onclick={() => change(s.email, false, true)} aria-label={t('cal.share.remove', { who: s.name || s.email })} title={t('cal.share.remove', { who: s.name || s.email })} disabled={busy}><Icon name="x" size={16} /></button>
						</li>
					{/each}
				</ul>
			{/if}
		</div>
	</div>
</div>

<style>
	.share-cal {
		width: min(520px, 100%);
		max-height: 100%;
		display: flex;
		flex-direction: column;
	}
	.share-body {
		min-height: 0;
		overflow-y: auto;
		padding: 16px 22px 20px;
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.share-hint,
	.share-empty {
		margin: 0;
		color: var(--text-3);
		font-size: 13.5px;
	}
	.share-error {
		margin: 0;
		color: var(--tern-danger);
		font-size: 13.5px;
	}
	.share-add {
		display: flex;
		gap: 8px;
	}
	.share-add input {
		flex: 1;
		min-width: 0;
	}
	.share-add input,
	.share-cal select {
		height: 36px;
		border: 1px solid var(--border);
		border-radius: 10px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-size: 14px;
		padding-inline: 10px;
	}
	.share-list {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
	}
	.share-list li {
		display: flex;
		align-items: center;
		gap: 8px;
		min-height: 44px;
		border-top: 1px solid var(--border);
	}
	.share-who {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.share-who .sub {
		color: var(--text-3);
		font-size: 12.5px;
	}
	@media (max-width: 560px) {
		.share-add {
			flex-wrap: wrap;
		}
		.share-add input {
			flex-basis: 100%;
		}
	}
</style>
