<script lang="ts">
	// An event that came by mail: an invitation to answer or to propose
	// another time for, someone's answer or proposal, or an event to keep.
	import { t } from '@ternkit/tern';
	import type { MessageKey } from '@ternkit/tern';
	import AnswerNote from './AnswerNote.svelte';
	import EventFiles from './EventFiles.svelte';
	import GuestAnswers from './GuestAnswers.svelte';
	import Icon from './Icon.svelte';
	import Overlaps from './Overlaps.svelte';
	import ProposeForm from './ProposeForm.svelte';
	import type { MailStore } from './store.svelte';
	import type { Invite } from './types';
	import { ruleText } from './repeat';
	import { isCall, linkParts, locale, timeSpan } from './util';

	let { store, id, inv }: { store: MailStore; id: string; inv: Invite } = $props();

	const ANSWERS = [['accepted', 'cal.accept', 'ACCEPTED'], ['tentative', 'cal.maybe', 'TENTATIVE'], ['declined', 'cal.decline', 'DECLINED']] as const;
	const ev = $derived(inv.event);
	/** All-day events come as midnight UTC of their day. */
	const zone = $derived(ev.allDay ? { timeZone: 'UTC' } : {});
	const fmt = (o: Intl.DateTimeFormatOptions, d: Date) => new Intl.DateTimeFormat(locale(), o).format(d);
	const guest = $derived(ev.attendees?.[0]);
	/** With the address where the message is from someone else: anyone can
	 *  write any name into an invitation. */
	const organizer = $derived.by(() => {
		const { name, email } = ev.organizer ?? { email: '' };
		const from = store.full.get(id)?.from?.[0]?.email;
		return name && name !== email && from?.toLowerCase() !== email.toLowerCase() ? `${name} (${email})` : name || email;
	});
	const kind = $derived.by(() => {
		const name = guest?.name || guest?.email || '';
		if (inv.method === 'CANCEL') return t('cal.cancelled');
		if (inv.method === 'REQUEST') return t(inv.revised || inv.change === 'new' ? 'cal.changed.title' : 'cal.invite');
		if (inv.method === 'COUNTER') return t('cal.proposes', { name });
		if (inv.method === 'REPLY' && guest) {
			if (guest.status === 'ACCEPTED') return t('cal.repliedYes', { name });
			if (guest.status === 'TENTATIVE') return t('cal.repliedMaybe', { name });
			if (guest.status === 'DECLINED') return t('cal.repliedNo', { name });
		}
		return t('cal.event');
	});

	/** Everything on it is over: a cancelled event has nothing to join. */
	const on = $derived(inv.method !== 'CANCEL' && inv.method !== 'REPLY');
	function span(e: { start: string; end: string; allDay: boolean }) {
		const from = new Date(e.start), to = new Date(e.end);
		if (!e.allDay) return timeSpan(from, to);
		const f = new Intl.DateTimeFormat(locale(), { dateStyle: 'full', timeZone: 'UTC' });
		const last = new Date(+to - 864e5); // it ends as the day after begins
		return last > from ? `${f.format(from)} – ${f.format(last)}` : f.format(from);
	}
	const when = $derived(span(ev));
	/** What the calendar had, where the organizer changed it. */
	const was = $derived(inv.change === 'new' && inv.method === 'REQUEST' ? inv.was : undefined);
	const wasWhen = $derived(was && span(was) !== when ? span(was) : '');
	$effect(() => {
		if (inv.change === 'new' && inv.trusted && !inv.taken) void store.takeUpdate(id, inv.part);
	});
	const repeats = $derived(ev.occurrence ? t('cal.r.series') : ev.rule ? ruleText(ev.rule, new Date(ev.start)) : ev.repeat ? t(`cal.r.${ev.repeat === 'custom' ? 'series' : ev.repeat}` as MessageKey) : '');
	const files = $derived(on ? (ev.files ?? []).filter((f) => f.url) : []);
	const guests = $derived(on ? (ev.attendees ?? []).filter((a) => !a.kind && a.email !== ev.organizer?.email) : []);
	const FEW = 4;
	let all = $state(false);
	const who = $derived(guests.slice(0, all || guests.length <= FEW + 1 ? undefined : FEW).map((a) => (store.isMe(a.email) ? t('cal.me') : a.name || a.email)));
	/** The day it is on, in my calendar. */
	function showDay() {
		const d = new Date(ev.start);
		store.calDate = ev.allDay ? new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()) : new Date(d.getFullYear(), d.getMonth(), d.getDate());
		store.showCalendar();
	}

	let proposing = $state(false);
	let noting = $state(false);
	let note = $state('');
	/** Sends my answer, with the note if there is one. */
	async function answer(s: (typeof ANSWERS)[number][0]) {
		const said = noting ? note.trim() : '';
		noting = false;
		if (await store.respond(id, inv.part, s, undefined, said)) note = '';
		else noting = !!said;
	}
	const given = $derived(ANSWERS.find((a) => a[2] === inv.status)?.[0]);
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
		{#if was?.title && was.title !== ev.title}{@render before(was.title)}{/if}
		{#if wasWhen}{@render before(wasWhen)}{/if}
		<span class={{ fresh: wasWhen }}>{when}</span>
		{#if repeats}<span class="rep"><Icon name="repeat" size={14} />{repeats}</span>{/if}
		{#if was?.location && was.location !== ev.location}{@render before(was.location)}{/if}
		{#if ev.location}<span class={{ fresh: was && was.location !== ev.location }}>{#each linkParts(ev.location) as p, i (i)}{#if p.link}<a href={p.x} target="_blank" rel="noopener noreferrer">{p.x}</a>{:else}{p.x}{/if}{/each}</span>{/if}
		{#if ev.organizer && (inv.method === 'REQUEST' || inv.method === 'CANCEL')}<span>{t('cal.organizer')}: {organizer}</span>{/if}
		{#if guests.length > 1}<span data-testid="invite-guests">{t('cal.guests')}: {who.join(', ')}{#if who.length < guests.length}{' '}<button class="more" onclick={() => (all = true)}>{t('cal.more', { n: guests.length - who.length })}</button>{/if}</span>{/if}
		{#if files.length}<div class="files"><EventFiles {store} {files} /></div>{/if}
		{#if inv.checked && (inv.method === 'REQUEST' || inv.status !== 'ACCEPTED')}<Overlaps titles={inv.conflicts ?? []} test="invite" />{/if}
		{#if inv.guests?.length && inv.was}<div class="answers"><GuestAnswers {store} people={inv.guests} most={6} mine event={{ ...inv.was, when: span(inv.was), organizer: ev.organizer, account: store.calendars.find((c) => c.email === ev.organizer?.email)?.account }} /></div>{/if}
		{#if inv.change === 'old' && inv.was}
			<span class="note line" data-testid="invite-old"><Icon name="alert" size={15} /><span>{t('cal.changed.old', { when: span(inv.was) })}</span></span>
		{:else if inv.change === 'new' && inv.taken}
			<span class="note ok" role="status" data-testid="invite-taken"><Icon name="check" size={15} />{t('cal.changed.taken')}</span>
		{:else if inv.change === 'new' && !inv.trusted}
			<span class="note" data-testid="invite-new"><Icon name="alert" size={15} />{t('cal.changed.behind')} <button class="btn sm" disabled={busy} onclick={() => run(() => store.takeUpdate(id, inv.part, true))}>{t('cal.changed.take')}</button></span>
		{/if}
		{#if inv.method === 'REQUEST'}
			<div class="actions">
				<div class="answer" role="group" aria-label={kind}>
					{#each ANSWERS as [s, label, code] (s)}
						<button class={{ on: inv.status === code }} aria-pressed={inv.status === code} onclick={() => answer(s)}>{#if inv.status === code}<Icon name="check" size={14} />{/if}{t(label)}</button>
					{/each}
				</div>
				{@render join()}
			</div>
			{#if noting}<AnswerNote bind:note answered={!!given} onsend={() => given && answer(given)} onclose={() => (noting = false)} />{/if}
			<div class="actions besides">
				<button class="btn sm" aria-expanded={noting} onclick={() => ((noting = !noting), (proposing = false))} data-testid="invite-note"><Icon name="edit" size={14} />{t('cal.note.add')}</button>
				{#if !ev.allDay && !ev.repeat}<button class="btn sm" aria-expanded={proposing} onclick={() => ((proposing = !proposing), (noting = false))} data-testid="invite-propose"><Icon name="clock" size={14} />{t('cal.propose')}</button>{/if}
				{@render day()}
			</div>
			{#if proposing}
				<ProposeForm {store} event={ev} send={async (p) => (await store.respond(id, inv.part, 'tentative', p)) && (proposing = false)} />
			{/if}
		{:else if inv.method === 'COUNTER'}
			<div class="actions">
				{#if inv.status === 'ACCEPTED'}<span class="taken"><Icon name="check" size={15} />{t('cal.taken')}</span>
				{:else}<button class="btn primary sm" disabled={busy} onclick={() => run(() => store.takeProposal(id, inv.part))}>{t('cal.take')}</button>{/if}
				{@render links()}
			</div>
		{:else if inv.method === '' || inv.method === 'PUBLISH'}
			<div class="actions"><button class="btn sm" disabled={busy} onclick={() => run(() => store.importEvents({ id, part: inv.part }))}><Icon name="calendar" size={14} />{t('cal.addTo')}</button>{@render links()}</div>
		{:else if inv.method === 'CANCEL' && inv.held}
			<div class="actions"><button class="btn sm" disabled={busy} onclick={() => run(() => store.dropCancelled(id, inv.part))} data-testid="invite-drop"><Icon name="trash" size={14} />{t('cal.drop')}</button>{@render links()}</div>
		{/if}
	</div>
</div>

{#snippet before(x: string)}<span class="was"><span class="sr">{t('cal.changed.before')}: </span><s>{x}</s></span>{/snippet}

{#snippet links()}{@render join()}{@render day()}{/snippet}

{#snippet join()}
	{#if on && ev.url}<a class="btn sm" href={ev.url} target="_blank" rel="noopener noreferrer"><Icon name={isCall(ev.url) ? 'video' : 'link'} size={14} />{isCall(ev.url) ? t('cal.join') : t('cal.openLink')}</a>{/if}
{/snippet}

{#snippet day()}
	{#if store.calendars.length}<button class="btn sm" onclick={showDay} data-testid="invite-day"><Icon name="calendar" size={14} />{t('cal.showDay')}</button>{/if}
{/snippet}

<style>
	.invite { display: flex; gap: 14px; margin: 0 18px 12px; padding: 12px 14px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); }
	.date { display: grid; justify-items: center; align-content: start; align-self: start; min-width: 46px; padding: 6px 0; border-radius: 10px; background: var(--surface); border: 1px solid var(--border); }
	.date b { font-size: 20px; line-height: 1.1; }
	.date span { font-size: 11px; color: var(--danger); font-weight: 650; }
	.about { display: grid; gap: 2px; flex: 1; font-size: 13px; color: var(--text-2); min-width: 0; overflow-wrap: anywhere; }
	.about > b { font-size: 15px; color: var(--text); }
	.about > b.struck { text-decoration: line-through; }
	.was { color: var(--text-3); }
	.fresh { color: var(--text); font-weight: 600; }
	.note { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 6px; color: var(--text); }
	.note.line { flex-wrap: nowrap; align-items: flex-start; }
	.note.line :global(.ic) { margin-top: 2px; }
	.note :global(.ic) { flex: none; color: #d97706; }
	.note.ok :global(.ic) { color: var(--accent-ink); }
	.kind { font-size: 12px; color: var(--text-3); font-weight: 600; }
	.actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 8px; }
	.actions a { text-decoration: none; }
	/* One choice of three, so one control. */
	.answer { display: inline-flex; border: 1px solid var(--border); border-radius: 999px; background: var(--surface); overflow: hidden; }
	.answer button { display: inline-flex; align-items: center; justify-content: center; gap: 5px; min-width: 62px; height: 32px; padding-inline: 14px; border: 0; background: none; color: var(--text); font: inherit; font-weight: 600; cursor: pointer; }
	.answer button + button { border-inline-start: 1px solid var(--border); }
	.answer button:hover { background: var(--surface-3); }
	.answer button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; border-radius: 999px; }
	.answer button.on { background: var(--accent-fill); color: var(--accent-fg); }
	/* What else can be done stands back behind the answer. */
	.besides { margin-top: 4px; margin-inline-start: -8px; }
	.besides :global(.btn) { border-color: transparent; background: none; color: var(--accent-ink); padding-inline: 8px; }
	.besides :global(.btn:hover) { background: var(--surface-3); }
	.besides:empty { display: none; }
	.about span a { color: var(--accent-ink); }
	.rep { display: inline-flex; align-items: center; gap: 6px; }
	.about .more { display: inline; width: auto; height: auto; min-height: 0; border: 0; padding: 0; background: none; font: inherit; color: var(--accent-ink); cursor: pointer; }
	.answers { margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--border); }
	.files { --surface-2: var(--surface); margin: 6px 0 2px; max-width: 420px; }
	.taken { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; color: var(--text); }
</style>
