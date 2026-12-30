<script lang="ts">
	// Outlook's Sweep: clears a sender's mail out of the inbox. All of it, all
	// but the newest, or what is older than some days; and what comes later.
	// All that comes is a filter's to sweep; the other two, Petrel's own.
	import { t } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { Summary } from './types';

	let { store, who }: { store: MailStore; who: { email: string; name: string; account: number } } = $props();
	let found = $state.raw<Summary[] | null>(null);
	let filters = $state(false); // the mailbox's server runs them
	let error = $state('');
	let which = $state<'all' | 'newest' | 'old'>('all');
	let days = $state(10);
	let to = $state<'trash' | 'archive'>('trash');
	let future = $state(false);
	const close = () => (store.sweeping = null);

	$effect(() => {
		store.inboxFrom(who.email).then(
			(l) => (found = l),
			(e: unknown) => (error = e instanceof Error ? e.message : String(e))
		);
		store.runsFilters(who.account).then((yes) => (filters = yes));
		store.loadSweeps().catch(() => {});
	});

	const part = $derived.by(() => {
		const all = found ?? [];
		const before = Date.now() - days * 864e5;
		return { all, newest: all.slice(1), old: all.filter((m) => +new Date(m.date) < before) };
	});
	const chosen = $derived(part[which]);
	const can = $derived(which === 'all' ? filters : store.accounts.find((a) => a.id === who.account)?.protocol !== 'pop3');
	const later = $derived(future && can);
	/** What goes on already for this sender. */
	const on = $derived(store.sweeps?.find((s) => s.accountId === who.account && s.email === who.email.toLowerCase()));
	function go() {
		// Closed after it has all it needs: closing takes "who" away.
		const keep = which === 'all' ? null : which;
		void store.sweep(who.email, to, chosen, later && !keep ? who : undefined, later && keep ? { accountId: who.account, email: who.email, name: who.name, keep, days: keep === 'old' ? days : 0, action: to } : undefined);
		close();
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()} onkeydown={(e) => e.key === 'Escape' && close()}>
	<div class="help sweep" role="dialog" aria-modal="true" {@attach modal} aria-label={t('m.sw.title')} data-testid="sweep">
		<div class="help-head"><h2>{t('m.sw.title')}</h2><button class="icon-btn" onclick={close} aria-label={t('cal.share.close')}><Icon name="x" /></button></div>
		<div class="sw-body">
			<p class="sw-who"><b>{who.name || who.email}</b>{#if who.name}<span>{who.email}</span>{/if}</p>
			{#if error}
				<p class="sw-note" role="alert">{error}</p>
			{:else}
				<fieldset>
					<legend>{t('m.sw.which')}</legend>
					{#each ['all', 'newest', 'old'] as const as w (w)}
						<div class="sw-row">
							<label><input type="radio" name="sweep-which" value={w} bind:group={which} />{t(`m.sw.${w}`)}</label>
							{#if w === 'old'}
								<select bind:value={days} onchange={() => (which = 'old')} aria-label={t('m.sw.age')}>
									{#each [10, 30, 90, 365] as n (n)}<option value={n}>{t('m.sw.days', { n })}</option>{/each}
								</select>
							{/if}
							<span class="sw-n" data-testid="sweep-{w}">{found ? part[w].length : '…'}</span>
						</div>
					{/each}
				</fieldset>
				<fieldset>
					<legend>{t('m.sw.to')}</legend>
					<div class="sw-row"><label><input type="radio" name="sweep-to" value="trash" bind:group={to} />{t('m.sw.trash')}</label></div>
					<div class="sw-row"><label><input type="radio" name="sweep-to" value="archive" bind:group={to} />{t('m.sw.archive')}</label></div>
				</fieldset>
				{#if can}
					<label class="sw-later"><input type="checkbox" bind:checked={future} data-testid="sweep-later" /><span>{which === 'all' ? t('m.sw.later') : t('m.sw.goOn')}<small>{which === 'all' ? t('m.sw.laterHint') : t('m.sw.goOnHint')}</small></span></label>
				{/if}
				{#if on}
					<div class="sw-on" data-testid="sweep-on"><span><b>{t('m.sw.on')}</b> {store.sweepSays(on)}</span><button class="btn" onclick={() => (void store.stopSweep(on), close())}>{t('m.sw.stop')}</button></div>
				{/if}
			{/if}
		</div>
		<div class="sw-foot">
			<button class="btn" onclick={close}>{t('acc.box.cancel')}</button>
			<button class="btn primary" disabled={!found || (!chosen.length && !later)} onclick={go} data-testid="sweep-go">{!chosen.length && later ? t('m.sw.turnOn') : t(to === 'trash' ? 'm.sw.goTrash' : 'm.sw.goArchive', { n: chosen.length })}</button>
		</div>
	</div>
</div>

<style>
	.sweep { width: min(460px, 100%); max-height: calc(87vh - 16px); display: flex; flex-direction: column; }
	.sw-body { padding: 16px 22px 4px; overflow-y: auto; }
	.sw-who { margin: 0 0 14px; font-size: 14px; overflow-wrap: anywhere; }
	.sw-who span { display: block; color: var(--text-2); font-size: 13px; }
	.sw-note { font-size: 14px; color: var(--danger); }
	fieldset { border: 0; margin: 0 0 16px; padding: 0; min-width: 0; }
	legend { padding: 0; margin-bottom: 4px; font-size: 12.5px; font-weight: 600; color: var(--text-2); }
	.sw-row { display: flex; align-items: center; gap: 10px; min-height: 36px; font-size: 14px; }
	.sw-row label { display: flex; align-items: center; gap: 10px; min-height: 36px; cursor: pointer; }
	.sw-row label:last-child { flex: 1; }
	.sw-n { margin-inline-start: auto; color: var(--text-2); font-variant-numeric: tabular-nums; }
	input { width: 16px; height: 16px; margin: 0; flex: none; accent-color: var(--accent); }
	select { height: 32px; padding: 0 8px; border: 1px solid var(--border); border-radius: 8px; background: var(--surface); color: var(--text); font: inherit; font-size: 13.5px; }
	.sw-later { display: flex; gap: 10px; padding: 12px 0; border-top: 1px solid var(--border); font-size: 14px; cursor: pointer; }
	.sw-later input { margin-top: 2px; }
	.sw-later small { display: block; margin-top: 2px; font-size: 12.5px; color: var(--text-2); }
	.sw-on { display: flex; align-items: center; gap: 12px; margin-bottom: 14px; padding: 10px 12px; border-radius: 10px; background: var(--surface-2); font-size: 13.5px; }
	.sw-on span { flex: 1; }
	.sw-foot { display: flex; justify-content: flex-end; gap: 8px; padding: 14px 22px 18px; border-top: 1px solid var(--border); }
	@media (max-width: 480px) {
		.sw-foot .btn { flex: 1; justify-content: center; height: 42px; }
	}
</style>
