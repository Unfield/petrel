<script lang="ts">
	// An event that came by mail: an invitation to answer or to propose
	// another time for, someone's answer or proposal, or an event to keep.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { Invite } from './types';
	import { locale, ymd } from './util';

	let { store, id, inv }: { store: MailStore; id: string; inv: Invite } = $props();

	const ANSWERS = [['accepted', 'cal.accept', 'ACCEPTED'], ['tentative', 'cal.maybe', 'TENTATIVE'], ['declined', 'cal.decline', 'DECLINED']] as const;
	const ev = $derived(inv.event);
	/** All-day events come as midnight UTC of their day. */
	const zone = $derived(ev.allDay ? { timeZone: 'UTC' } : {});
	const fmt = (o: Intl.DateTimeFormatOptions, d: Date) => new Intl.DateTimeFormat(locale(), o).format(d);
	const span = (from: Date, to: Date) => (from.toDateString() === to.toDateString() ? `${fmt({ dateStyle: 'full', timeStyle: 'short' }, from)} – ${fmt({ timeStyle: 'short' }, to)}` : `${fmt({ dateStyle: 'full', timeStyle: 'short' }, from)} – ${fmt({ dateStyle: 'full', timeStyle: 'short' }, to)}`);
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

	// Another time.
	let other = $state<{ date: string; start: string; end: string; note: string } | null>(null);
	let busy = $state(false);
	const hm = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
	function propose() {
		const s = new Date(ev.start), e = new Date(ev.end);
		other = other ? null : { date: ymd(s), start: hm(s), end: hm(e), note: '' };
	}
	const chosen = $derived.by(() => {
		if (!other?.date || !other.start || !other.end) return null;
		const from = new Date(`${other.date}T${other.start}`), to = new Date(`${other.date}T${other.end}`);
		if (to <= from) to.setDate(to.getDate() + 1); // past midnight
		return { from, to };
	});
	const same = $derived(!!chosen && +chosen.from === +new Date(ev.start) && +chosen.to === +new Date(ev.end));
	/** The end keeps its distance to the start. */
	function setStart(v: string) {
		if (!other || !chosen || !v) return;
		const length = +chosen.to - +chosen.from;
		other.start = v;
		other.end = hm(new Date(+new Date(`${other.date}T${v}`) + length));
	}
	// What I have at that time.
	let clash = $state<string[] | null>(null);
	$effect(() => {
		const at = chosen;
		clash = null;
		if (!at || same) return;
		let on = true;
		const h = setTimeout(async () => {
			const list = await store.loadEvents(at.from, at.to).catch(() => null);
			if (on && list) clash = [...new Set(list.filter((e) => !e.allDay && e.uid !== ev.uid && new Date(e.start) < at.to && new Date(e.end) > at.from).map((e) => e.title || t('cal.untitled')))];
		}, 300);
		return () => ((on = false), clearTimeout(h));
	});
	async function send(e: SubmitEvent) {
		e.preventDefault();
		if (!chosen || !other || same) return;
		busy = true;
		const when = `${span(chosen.from, chosen.to)} (${Intl.DateTimeFormat().resolvedOptions().timeZone})`;
		if (await store.respond(id, inv.part, 'tentative', { start: chosen.from.toISOString(), end: chosen.to.toISOString(), note: other.note.trim(), when })) other = null;
		busy = false;
	}
	async function run(what: () => Promise<unknown>) {
		busy = true;
		await what();
		busy = false;
	}
</script>

{#snippet overlaps(titles: string[], test: string)}
	{#if titles.length}
		<span class="conflict" data-testid="{test}-conflict"><Icon name="alert" size={14} />{t('cal.conflict', { x: titles.join(', ') })}</span>
	{:else}
		<span class="free" data-testid="{test}-free">{t('cal.noConflict')}</span>
	{/if}
{/snippet}

<div class="invite" data-testid="invite">
	<div class="date"><b>{fmt({ day: 'numeric', ...zone }, new Date(ev.start)).replace(/\D/g, '') || new Date(ev.start).getDate()}</b><span>{fmt({ month: 'short', ...zone }, new Date(ev.start))}</span></div>
	<div class="about">
		<div class="kind">{kind}</div>
		<b class={{ struck: inv.method === 'CANCEL' }}>{ev.title || t('cal.untitled')}</b>
		<span>{ev.allDay ? fmt({ dateStyle: 'full', timeZone: 'UTC' }, new Date(ev.start)) : span(new Date(ev.start), new Date(ev.end))}</span>
		{#if ev.location}<span>{ev.location}</span>{/if}
		{#if ev.organizer && (inv.method === 'REQUEST' || inv.method === 'CANCEL')}<span>{t('cal.organizer')}: {ev.organizer.name || ev.organizer.email}</span>{/if}
		{#if inv.checked && (inv.method === 'REQUEST' || inv.status !== 'ACCEPTED')}{@render overlaps(inv.conflicts ?? [], 'invite')}{/if}
		{#if inv.method === 'REQUEST'}
			<div class="actions">
				{#each ANSWERS as [s, label, code] (s)}
					<button class={['btn sm', { primary: inv.status === code }]} onclick={() => store.respond(id, inv.part, s)}>{t(label)}</button>
				{/each}
				{#if !ev.allDay && !ev.repeat}<button class="btn sm" aria-expanded={!!other} onclick={propose} data-testid="invite-propose"><Icon name="clock" size={14} />{t('cal.propose')}</button>{/if}
			</div>
			{#if other}
				<form class="other" onsubmit={send} data-testid="propose-form">
					<div class="fields">
						<input type="date" required bind:value={other.date} aria-label={t('cal.starts')} />
						<span class="times"><input type="time" required value={other.start} onchange={(e) => setStart(e.currentTarget.value)} aria-label={t('cal.startTime')} /> – <input type="time" required bind:value={other.end} aria-label={t('cal.endTime')} /></span>
					</div>
					{#if clash}{@render overlaps(clash, 'propose')}{/if}
					<textarea rows="2" maxlength="2000" bind:value={other.note} placeholder={t('cal.proposeNote')} aria-label={t('cal.proposeNote')}></textarea>
					<div class="fields"><button class="btn primary sm" disabled={busy || !chosen || same}>{t('cal.proposeSend')}</button></div>
				</form>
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
	.conflict { display: inline-flex; align-items: center; gap: 6px; color: var(--tern-warning); }
	.free { color: var(--text-3); }
	.actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 8px; }
	.taken { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; color: var(--text); }
	.other { display: grid; gap: 8px; margin-top: 10px; max-width: 460px; }
	.fields, .times { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
	.times { flex-wrap: nowrap; }
	.other input, .other textarea { font: inherit; font-size: 14px; box-sizing: border-box; min-width: 0; padding: 0 10px; height: 36px; border: 1px solid var(--border); border-radius: 9px; background: var(--surface); color: var(--text); }
	.other textarea { width: 100%; height: auto; padding-block: 8px; resize: vertical; }
	@media (max-width: 720px) { .other input, .other textarea { font-size: 16px; } }
</style>
