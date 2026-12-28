<script lang="ts">
	// An event that came by mail: an invitation to answer or to propose
	// another time for, someone's answer or proposal, or an event to keep.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import Overlaps from './Overlaps.svelte';
	import ProposeForm from './ProposeForm.svelte';
	import type { MailStore } from './store.svelte';
	import type { Invite } from './types';
	import { locale, timeSpan } from './util';

	let { store, id, inv }: { store: MailStore; id: string; inv: Invite } = $props();

	const ANSWERS = [['accepted', 'cal.accept', 'ACCEPTED'], ['tentative', 'cal.maybe', 'TENTATIVE'], ['declined', 'cal.decline', 'DECLINED']] as const;
	const ev = $derived(inv.event);
	/** All-day events come as midnight UTC of their day. */
	const zone = $derived(ev.allDay ? { timeZone: 'UTC' } : {});
	const fmt = (o: Intl.DateTimeFormatOptions, d: Date) => new Intl.DateTimeFormat(locale(), o).format(d);
	const guest = $derived(ev.attendees?.[0]);
	const kind = $derived.by(() => {
		const name = guest?.name || guest?.email || '';
		if (inv.method === 'CANCEL') return t('cal.cancelled');
		if (inv.method === 'REQUEST') return t('cal.invite');
		if (inv.method === 'COUNTER') return t('cal.proposes', { name });
		if (inv.method === 'REPLY' && guest) {
			if (guest.status === 'ACCEPTED') return t('cal.repliedYes', { name });
			if (guest.status === 'TENTATIVE') return t('cal.repliedMaybe', { name });
			if (guest.status === 'DECLINED') return t('cal.repliedNo', { name });
		}
		return t('cal.event');
	});

	let proposing = $state(false);
	let busy = $state(false);
	async function run(what: () => Promise<unknown>) {
		busy = true;
		await what();
		busy = false;
	}
</script>

<div class="invite" data-testid="invite">
	<div class="date"><b>{fmt({ day: 'numeric', ...zone }, new Date(ev.start)).replace(/\D/g, '') || new Date(ev.start).getDate()}</b><span>{fmt({ month: 'short', ...zone }, new Date(ev.start))}</span></div>
	<div class="about">
		<div class="kind">{kind}</div>
		<b class={{ struck: inv.method === 'CANCEL' }}>{ev.title || t('cal.untitled')}</b>
		<span>{ev.allDay ? fmt({ dateStyle: 'full', timeZone: 'UTC' }, new Date(ev.start)) : timeSpan(new Date(ev.start), new Date(ev.end))}</span>
		{#if ev.location}<span>{ev.location}</span>{/if}
		{#if ev.organizer && (inv.method === 'REQUEST' || inv.method === 'CANCEL')}<span>{t('cal.organizer')}: {ev.organizer.name || ev.organizer.email}</span>{/if}
		{#if inv.checked && (inv.method === 'REQUEST' || inv.status !== 'ACCEPTED')}<Overlaps titles={inv.conflicts ?? []} test="invite" />{/if}
		{#if inv.method === 'REQUEST'}
			<div class="actions">
				{#each ANSWERS as [s, label, code] (s)}
					<button class={['btn sm', { primary: inv.status === code }]} onclick={() => store.respond(id, inv.part, s)}>{t(label)}</button>
				{/each}
				{#if !ev.allDay && !ev.repeat}<button class="btn sm" aria-expanded={proposing} onclick={() => (proposing = !proposing)} data-testid="invite-propose"><Icon name="clock" size={14} />{t('cal.propose')}</button>{/if}
			</div>
			{#if proposing}
				<ProposeForm {store} event={ev} send={async (p) => (await store.respond(id, inv.part, 'tentative', p)) && (proposing = false)} />
			{/if}
		{:else if inv.method === 'COUNTER'}
			<div class="actions">
				{#if inv.status === 'ACCEPTED'}<span class="taken"><Icon name="check" size={15} />{t('cal.taken')}</span>
				{:else}<button class="btn primary sm" disabled={busy} onclick={() => run(() => store.takeProposal(id, inv.part))}>{t('cal.take')}</button>{/if}
			</div>
		{:else if inv.method === '' || inv.method === 'PUBLISH'}
			<div class="actions"><button class="btn sm" disabled={busy} onclick={() => run(() => store.importEvents({ id, part: inv.part }))}><Icon name="calendar" size={14} />{t('cal.addTo')}</button></div>
		{/if}
	</div>
</div>

<style>
	.invite { display: flex; gap: 14px; margin: 0 18px 12px; padding: 12px 14px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); }
	.date { display: grid; justify-items: center; align-content: start; align-self: start; min-width: 46px; padding: 6px 0; border-radius: 10px; background: var(--surface); border: 1px solid var(--border); }
	.date b { font-size: 20px; line-height: 1.1; }
	.date span { font-size: 11px; color: var(--danger); font-weight: 650; }
	.about { display: grid; gap: 2px; flex: 1; font-size: 13px; color: var(--text-2); min-width: 0; overflow-wrap: anywhere; }
	.about > b { font-size: 15px; color: var(--text); }
	.about > b.struck { text-decoration: line-through; }
	.kind { font-size: 12px; color: var(--text-3); font-weight: 600; }
	.actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 8px; }
	.taken { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; color: var(--text); }
</style>
