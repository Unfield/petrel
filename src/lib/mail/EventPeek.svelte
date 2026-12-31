<script lang="ts">
	// An event at a glance, beside where it was clicked: when, where, with
	// whom, my answer; editing it is one more click, as in Gmail and Outlook.
	import { t, type MessageKey } from '@ternkit/tern';
	import { formatAddresses } from './addresses';
	import AnswerNote from './AnswerNote.svelte';
	import { modal } from './focus';
	import EventFiles from './EventFiles.svelte';
	import GuestAnswers from './GuestAnswers.svelte';
	import Icon from './Icon.svelte';
	import ProposeForm from './ProposeForm.svelte';
	import type { MailStore } from './store.svelte';
	import type { CalEvent, Proposal } from './types';
	import { ruleText } from './repeat';
	import { isCall, linkParts, locale } from './util';

	type Answer = 'accepted' | 'tentative' | 'declined';
	let {
		store,
		event: e,
		at,
		calendar,
		readonly = false,
		mine,
		me,
		answering = false,
		onanswer,
		onedit,
		onduplicate,
		ondelete,
		onclose
	}: {
		store: MailStore;
		event: CalEvent;
		at: DOMRect;
		calendar?: { name: string; email?: string };
		/** From a calendar subscribed to: it can only be copied. */
		readonly?: boolean;
		/** My own event, not an invitation. */
		mine: boolean;
		me?: { status?: string };
		answering?: boolean;
		onanswer: (s: Answer, other?: Proposal, note?: string) => Promise<boolean>;
		onedit: () => void;
		onduplicate: () => void;
		ondelete: () => void;
		onclose: () => void;
	} = $props();

	let proposing = $state(false);
	let noting = $state(false);
	let note = $state('');
	const ANSWERS = [['accepted', 'cal.accept', 'ACCEPTED'], ['tentative', 'cal.maybe', 'TENTATIVE'], ['declined', 'cal.decline', 'DECLINED']] as const;
	const given = $derived(ANSWERS.find((a) => a[2] === me?.status)?.[0]);
	async function answer(s: Answer) {
		if (await onanswer(s, undefined, noting ? note.trim() : '')) {
			note = '';
			noting = false;
		}
	}
	const since = performance.now();
	const fmt = (o: Intl.DateTimeFormatOptions, d: Date) => new Intl.DateTimeFormat(locale(), o).format(d);
	const when = $derived.by(() => {
		const s = new Date(e.start);
		const en = e.allDay ? new Date(+new Date(e.end) - 12 * 3600e3) : new Date(e.end);
		const date: Intl.DateTimeFormatOptions = { weekday: 'long', day: 'numeric', month: 'long', ...(s.getFullYear() !== new Date().getFullYear() ? { year: 'numeric' } : {}) };
		const clock: Intl.DateTimeFormatOptions = { hour: 'numeric', minute: '2-digit' };
		if (e.allDay) return s.toDateString() === en.toDateString() ? fmt(date, s) : `${fmt(date, s)} – ${fmt(date, en)}`;
		if (s.toDateString() === en.toDateString()) return `${fmt(date, s)} · ${fmt(clock, s)} – ${fmt(clock, en)}`;
		return `${fmt({ ...date, ...clock }, s)} – ${fmt({ ...date, ...clock }, en)}`;
	});
	const people = $derived(e.attendees ?? []);
	/** One inside an event of a calendar subscribed to can't be asked for. */
	const files = $derived((e.files ?? []).filter((f) => f.url || !readonly));
	/** Everyone on it but me and the rooms, to write to. */
	const others = $derived.by(() => {
		const all = [...(e.organizer ? [e.organizer] : []), ...people.filter((p) => !p.kind)];
		return all.filter((p, i) => p.email && !store.isMe(p.email) && all.findIndex((x) => x.email.toLowerCase() === p.email.toLowerCase()) === i);
	});
	function write() {
		const account = store.calendars.find((c) => c.id === e.calendar)?.account;
		const c = { ...(account ? { accountId: account } : {}), to: formatAddresses(others.map((p) => ({ email: p.email, name: p.name ?? '' }))) + ', ', subject: e.title };
		onclose();
		store.compose(c);
	}
	/** An address rather than a room or a link: a street or a town to find. */
	const mapped = $derived(
		!!e.location && !/https?:/.test(e.location) && !people.some((p) => p.kind && p.name === e.location) &&
			(/,\s*\S/.test(e.location) || /\b\d{5}\b/.test(e.location) || /(stra(ß|ss)e|str\.|platz|allee|gasse|\bweg|\b(street|st|road|rd|avenue|ave|lane|square))\s*\d*/i.test(e.location))
	);

	// Right of the event, left of it, or wherever it fits.
	function place(el: HTMLElement) {
		const gap = 8, r = el.getBoundingClientRect(), w = innerWidth, h = innerHeight;
		if (w > 720) {
			const right = at.right + gap + r.width < w - gap;
			const left = at.left - gap - r.width > gap;
			const x = right ? at.right + gap : left ? at.left - gap - r.width : Math.min(Math.max(gap, at.left), w - r.width - gap);
			const y = right || left ? at.top : at.bottom + gap;
			el.style.left = Math.round(x) + 'px';
			el.style.top = Math.round(Math.max(gap, Math.min(y, h - r.height - gap))) + 'px';
		}
		el.focus({ preventScroll: true });
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<!-- The second click of a double click lands here: it edits, as in Outlook. -->
<div class="peek-scrim" onclick={(ev) => (ev.detail === 2 && !readonly && performance.now() - since < 600 ? onedit() : onclose())}></div>
{#key e.id + e.start}
	<div class="peek" role="dialog" tabindex="-1" aria-label={e.title || t('cal.untitled')} {@attach modal} {@attach place} style:--c={e.color} data-testid="event-peek">
		<div class="bar">
			{#if !readonly}<button class="tb" onclick={onedit} title={t('cal.edit')} aria-label={t('cal.edit')} data-testid="peek-edit"><Icon name="edit" /></button>{/if}
			{#if !e.locked}<button class="tb" onclick={onduplicate} title={readonly ? t('cal.feed.copy') : t('cal.duplicate')} aria-label={readonly ? t('cal.feed.copy') : t('cal.duplicate')}><Icon name="copy" /></button>{/if}
			{#if !readonly}<button class="tb" onclick={ondelete} title={t('cal.delete')} aria-label={t('cal.delete')} data-testid="peek-delete"><Icon name="trash" /></button>{/if}
			<button class="tb" onclick={onclose} title={t('cal.close')} aria-label={t('cal.close')}><Icon name="x" /></button>
		</div>
		<div class="line head"><span class="sq"></span><div><h3 class={{ off: e.cancelled }}>{e.title || t('cal.untitled')}</h3>{#if e.cancelled}<p class="off-note">{t('cal.cancelled')}</p>{/if}<p>{#each when.split(' · ') as part, i (i)}{#if i}{' · '}<span class="clock">{part}</span>{:else}{part}{/if}{/each}</p>{#if e.occurrence}<p class="dim">{e.exception ? t('cal.exception') : e.rule ? ruleText(e.rule, new Date(e.start)) : t(`cal.r.${e.repeat === 'custom' ? 'series' : e.repeat}` as MessageKey)}</p>{/if}</div></div>
		{#if e.url}<div class="line"><Icon name="video" size={17} /><a class="btn primary sm" href={e.url} target="_blank" rel="noopener noreferrer">{isCall(e.url) ? t('cal.join') : t('cal.openLink')}</a></div>{/if}
		{#if e.location}<div class="line"><Icon name="pin" size={17} /><p>{#each linkParts(e.location) as p, i (i)}{#if p.link}<a href={p.x} target="_blank" rel="noopener noreferrer">{p.x}</a>{:else}{p.x}{/if}{/each}{#if mapped}{' · '}<a href="https://www.openstreetmap.org/search?query={encodeURIComponent(e.location ?? '')}" target="_blank" rel="noopener noreferrer">{t('cal.map')}</a>{/if}</p></div>{/if}
		{#if people.length}
			<div class="line"><Icon name="user" size={17} />
				<div class="who">
					<GuestAnswers {store} {people} event={{ ...e, when, account: store.calendars.find((c) => c.id === e.calendar)?.account, organizer: e.organizer }} mine={mine && !readonly && !e.cancelled} onwrite={onclose} />
					{#if others.length && store.accounts.length}<button class="btn sm" onclick={write} data-testid="peek-write"><Icon name="mail" size={14} />{t('cal.writeGuests')}</button>{/if}
				</div>
			</div>
		{/if}
		{#if e.description}<div class="line"><Icon name="list" size={17} /><p class="desc">{#each linkParts(e.description) as p, i (i)}{#if p.link}<a href={p.x} target="_blank" rel="noopener noreferrer">{p.x}</a>{:else}{p.x}{/if}{/each}</p></div>{/if}
		{#if files.length}<div class="line"><Icon name="clip" size={17} /><div><EventFiles {store} {files} event={e.id} /></div></div>{/if}
		{#if e.private}<div class="line dim"><Icon name="lock" size={17} /><p>{e.locked ? t('cal.privateLocked') : t('cal.private')}</p></div>{/if}
		{#if e.away || e.focus || e.show === 'free'}<div class="line dim"><Icon name={e.focus ? 'moon' : 'clock'} size={17} /><p>{e.away ? t('cal.show.away') : e.focus ? t('cal.show.focus') : t('cal.show.free')}</p></div>{/if}
		{#if calendar}<div class="line dim"><Icon name="calendar" size={17} /><p>{calendar.name}{#if calendar.email}{' · '}{calendar.email}{/if}</p></div>{/if}
		{#if !mine && me}
			<div class="answer" data-testid="ev-answer">
				<span>{t('cal.going')}</span>
				{#each ANSWERS as [s, label, code] (s)}
					<button class={['btn sm', { primary: me.status === code }]} disabled={answering} onclick={() => answer(s)}>{t(label)}</button>
				{/each}
			</div>
			{#if noting}<AnswerNote bind:note answered={!!given} busy={answering} onsend={() => given && answer(given)} onclose={() => (noting = false)} />
			{:else if !proposing}<button class="btn sm propose" onclick={() => (noting = true)} data-testid="peek-note"><Icon name="edit" size={14} />{t('cal.note.add')}</button>{/if}
			{#if !noting && !e.allDay && !e.repeat && !e.occurrence}
				{#if proposing}<ProposeForm {store} event={e} send={async (p) => (await onanswer('tentative', p)) && (proposing = false)} />
				{:else}<button class="btn sm propose" onclick={() => (proposing = true)} data-testid="peek-propose"><Icon name="clock" size={14} />{t('cal.propose')}</button>{/if}
			{/if}
		{/if}
	</div>
{/key}

<style>
	.clock { white-space: nowrap; }
	.peek-scrim { position: fixed; inset: 0; z-index: 60; }
	.peek { position: fixed; z-index: 61; width: 370px; max-height: min(560px, calc(100dvh - 16px)); overflow-y: auto; box-sizing: border-box; padding: 6px 18px 16px; background: var(--surface); color: var(--text); border: 1px solid var(--border); border-radius: 16px; box-shadow: 0 16px 50px rgb(0 0 0 / .24); outline: none; }
	.bar { display: flex; justify-content: flex-end; margin-inline-end: -10px; }
	.line { display: grid; grid-template-columns: 18px minmax(0, 1fr); gap: 14px; padding: 7px 0; font-size: 13.5px; line-height: 1.45; align-items: start; }
	.line :global(.ic) { color: var(--text-3); margin-top: 1px; }
	.line .btn { justify-self: start; text-decoration: none; }
	.sq { width: 13px; height: 13px; border-radius: 4px; background: var(--c); margin: 6px 2px; }
	h3 { margin: 0 0 2px; font-size: 18px; line-height: 1.3; font-weight: 650; overflow-wrap: anywhere; }
	.off { text-decoration: line-through; }
	.off-note { color: var(--danger); font-weight: 600; }
	p { margin: 0; overflow-wrap: anywhere; }
	p a { color: var(--accent-ink); }
	.who .btn { margin-top: 6px; }
	.dim { color: var(--text-3); }
	.desc { white-space: pre-wrap; }
	.answer { display: flex; align-items: center; gap: 6px; font-size: 13.5px; border-top: 1px solid var(--border); margin-top: 8px; padding-top: 12px; }
	.propose { margin-top: 8px; }
	.answer span { margin-inline-end: auto; }
	@media (max-width: 720px) {
		.peek-scrim { background: rgb(0 0 0 / .3); }
		.peek { inset: auto 0 0 0; width: auto; max-height: 80dvh; border-radius: 18px 18px 0 0; padding-bottom: calc(18px + env(safe-area-inset-bottom)); }
	}
</style>
