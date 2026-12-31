<script lang="ts">
	// Who a meeting is with: attendees and rooms, with their busy times on
	// the meeting's day. The server sends the invitations when it is saved.
	import { t, type MessageKey } from '@ternkit/tern';
	import { dayLabel, freeTimes, rangeLabel, suggestTimes } from './availability';
	import { dayOff } from './holidays';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { Busy, Person, Room } from './types';
	import { locale, wholeHour } from './util';

	let {
		store,
		calendar,
		start,
		end,
		allDay,
		attendees = $bindable([]),
		editable,
		was,
		onpick
	}: { store: MailStore; calendar: string; start: Date; end: Date; allDay: boolean; attendees: Person[]; editable: boolean; /** When it is so far, for one that is changed: people are busy with it. */ was?: { start: Date; end: Date }; onpick: (start: Date) => void } = $props();

	const FROM = 7; // the day strip shows 7:00 to 20:00
	const TO = 20;
	let rooms = $state<Room[]>([]);
	let busy = $state<Record<string, Busy[]>>({});
	let term = $state('');
	let options = $state<{ name?: string; email: string; members?: { name?: string; email: string }[] }[]>([]);
	let active = $state(0);
	let timer: ReturnType<typeof setTimeout>;

	$effect(() => {
		const c = calendar;
		if (!editable) return;
		store.rooms(c).then((r) => (rooms = r));
	});

	const day = $derived.by(() => {
		const d = new Date(start);
		d.setHours(0, 0, 0, 0);
		return d;
	});
	const emails = $derived([...attendees.map((a) => a.email), ...rooms.map((r) => r.email)].filter((e, i, all) => all.indexOf(e) === i));
	$effect(() => {
		const list = emails.slice(0, 50);
		const c = calendar;
		const d = day;
		if (!list.length) return void (busy = {});
		let stale = false;
		const h = setTimeout(() => store.freeBusy(c, list, d, new Date(+d + 864e5)).then((b) => stale || (busy = others(b)), () => stale || (busy = {})), 250);
		return () => ((stale = true), clearTimeout(h));
	});

	/** Busy times without those of this very meeting. */
	const others = (all: Record<string, Busy[]>) =>
		!was ? all : Object.fromEntries(Object.entries(all).map(([e, l]) => [e, l.filter((b) => +new Date(b.start) !== +was!.start || +new Date(b.end) !== +was!.end)]));

	// Times that suit everyone, as in Gmail and Outlook: at once when the
	// chosen one doesn't, or on request.
	let asked = $state(false);
	let times = $state<Date[] | null>(null);
	let unchecked = $state(false); // nobody's times could be had: none are suggested
	let again = $state(0);
	const minutes = $derived(Math.round((+end - +start) / 60000));
	const guests = $derived(attendees.map((a) => a.email).join());
	const knownGuests = $derived(attendees.filter((a) => known(a.email)));
	const suggest = $derived(editable && !allDay && minutes > 0 && knownGuests.length > 0 && (asked || knownGuests.some((a) => clash(a.email))));
	const wanted = $derived(+start);
	$effect(() => {
		if (!suggest) return void (times = null);
		const c = calendar, list = guests.split(',').slice(0, 50), at = new Date(wanted), min = minutes, from = new Date(Math.max(Date.now(), +day));
		const { workStart = 9, workEnd = 17, workDays, holidays } = store.prefs;
		void again;
		let stale = false;
		const h = setTimeout(async () => {
			const to = new Date(+from + 15 * 864e5);
			try {
				const [mine, all] = await Promise.all([store.myEvents(from, to), store.freeBusy(c, list, from, to)]);
				if (stale) return;
				const taken = Object.values(others(all)).flat().map((b) => ({ ...b, allDay: false }));
				const own = mine.filter((e) => !was || +new Date(e.start) !== +was.start || +new Date(e.end) !== +was.end);
				times = suggestTimes(freeTimes([...own, ...taken], from, 4, min, workStart, workEnd, workDays, (d) => dayOff(holidays, d)), at, min);
				unchecked = false;
			} catch {
				if (!stale) (times = []), (unchecked = true);
			}
		}, 300);
		return () => ((stale = true), clearTimeout(h));
	});

	function clash(email: string) {
		if (allDay) return false;
		return (busy[email] ?? []).some((b) => new Date(b.start) < end && new Date(b.end) > start);
	}
	const known = (email: string) => email in busy;
	const pct = (d: Date) => Math.min(100, Math.max(0, ((+d - +day) / 3600e3 - FROM) / (TO - FROM) * 100));
	const span = (s: Date, e: Date) => `inset-inline-start:${pct(s)}%;width:${Math.max(0.8, pct(e) - pct(s))}%`;
	const hour = (h: number) => new Intl.DateTimeFormat(locale(), wholeHour()).format(new Date(2000, 0, 1, h));

	function add(p: Person) {
		const email = p.email.trim().toLowerCase();
		if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email) || attendees.some((a) => a.email === email)) return;
		attendees = [...attendees, { ...p, email, status: 'NEEDS-ACTION' }];
		term = '';
		options = [];
	}
	/** A person, or every member of a group. */
	function pick(o: { name?: string; email: string; members?: { name?: string; email: string }[] }) {
		for (const p of o.members ?? [o]) add({ name: p.name, email: p.email } as Person);
		term = '';
		options = [];
	}
	const drop = (email: string) => (attendees = attendees.filter((a) => a.email !== email));

	function typed() {
		clearTimeout(timer);
		const q = term.trim();
		if (!q) return void (options = []);
		timer = setTimeout(async () => {
			const taken = new Set(attendees.map((a) => a.email));
			options = (await store.suggest(q)).filter((o) => o.members || !taken.has(o.email.toLowerCase())).slice(0, 6);
			active = 0;
		}, 120);
	}
	function keys(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' && options.length) (e.preventDefault(), (active = (active + 1) % options.length));
		else if (e.key === 'ArrowUp' && options.length) (e.preventDefault(), (active = (active - 1 + options.length) % options.length));
		else if (e.key === 'Enter' || e.key === ',') {
			e.preventDefault();
			e.stopPropagation();
			if (options.length) pick(options[active]);
			else if (term.trim()) add({ email: term });
		} else if (e.key === 'Escape' && options.length) (e.stopPropagation(), (options = []));
		else if (e.key === 'Backspace' && !term && attendees.length) drop(attendees[attendees.length - 1].email);
	}
	const freeRooms = $derived(rooms.filter((r) => !attendees.some((a) => a.email === r.email)));
	function pickRoom(e: Event) {
		const sel = e.currentTarget as HTMLSelectElement;
		const r = rooms.find((x) => x.email === sel.value);
		if (r) add({ email: r.email, name: r.name, kind: r.kind });
		sel.value = '';
	}
</script>

<div class="people-edit">
	{#if editable}
		<div class="add">
			<div class="who">
				<input
					bind:value={term}
					oninput={typed}
					onkeydown={keys}
					onblur={() => setTimeout(() => (options = []), 150)}
					placeholder={t('cal.addPeople')}
					aria-label={t('cal.addPeople')}
					autocomplete="off"
				/>
				{#if options.length}
					<ul class="opts" role="listbox">
						{#each options as o, i (o.members ? 'g:' + o.name : o.email)}
							<li role="option" aria-selected={i === active}>
								<button type="button" class={{ on: i === active }} onmousedown={(e) => (e.preventDefault(), pick(o))}>
									<b>{o.name || o.email}</b>{#if o.members}<span>{t('m.c.groupOf', { n: o.members.length })}</span>{:else if o.name}<span>{o.email}</span>{/if}
								</button>
							</li>
						{/each}
					</ul>
				{/if}
			</div>
			{#if freeRooms.length}
				<select onchange={pickRoom} aria-label={t('cal.addRoom')}>
					<option value="">{t('cal.addRoom')}</option>
					{#each freeRooms as r (r.email)}
						<option value={r.email}>{r.name}{known(r.email) ? ' · ' + (clash(r.email) ? t('cal.busy') : t('cal.free')) : ''}</option>
					{/each}
				</select>
			{/if}
		</div>
	{/if}
	{#if attendees.length}
		<div class="strip-head" aria-hidden="true">
			<span></span>
			<div class="hours">{#each [8, 12, 16] as h (h)}<i style:inset-inline-start="{((h - FROM) / (TO - FROM)) * 100}%">{hour(h)}</i>{/each}</div>
			<span></span>
		</div>
		{#each attendees as a (a.email)}
			<div class="guest">
				<div class="gname">
					{#if a.kind}<Icon name="calendar" size={14} />{/if}
					<b title={a.email}>{a.name || a.email}</b>
					{#if a.status && a.status !== 'NEEDS-ACTION'}<span class="ps {a.status.toLowerCase()}">{t(`cal.ps.${a.status}` as MessageKey)}</span>
					{:else if known(a.email)}<span class={['ps', { clash: clash(a.email) }]}>{clash(a.email) ? t('cal.busy') : t('cal.free')}</span>{/if}
				</div>
				<div class="strip" title={known(a.email) ? '' : t('cal.noBusy')}>
					{#if !allDay}<span class="mine" style={span(start, end)}></span>{/if}
					{#each busy[a.email] ?? [] as b, i (i)}<span class="b" style={span(new Date(b.start), new Date(b.end))}></span>{/each}
					{#if !known(a.email)}<span class="unknown"></span>{/if}
				</div>
				{#if editable}<button type="button" class="x" onclick={() => drop(a.email)} title={t('cal.removePerson')} aria-label={t('cal.removePerson')}><Icon name="x" size={14} /></button>{:else}<span></span>{/if}
			</div>
		{/each}
		{#if suggest && times}
			<div class="times" role="group" aria-label={t('cal.ft.title')} data-testid="ev-times">
				<span>{unchecked ? t('cal.ft.failed') : times.length ? t('cal.ft.title') : t('cal.ft.none')}</span>
				{#if unchecked}<button type="button" onclick={() => again++}>{t('m.net.retry')}</button>{/if}
				{#each times as s (+s)}
					<button type="button" onclick={() => ((asked = true), onpick(s))}>{dayLabel(s, locale())} · {rangeLabel({ start: s, end: new Date(+s + minutes * 60000) }, locale())}</button>
				{/each}
				{#if times.length && knownGuests.length < attendees.length}<p class="note">{t('cal.ft.unknown', { x: attendees.filter((a) => !known(a.email)).map((a) => a.name || a.email).join(', ') })}</p>{/if}
			</div>
		{:else if editable && !allDay && knownGuests.length && !suggest}
			<button type="button" class="find" onclick={() => (asked = true)}><Icon name="clock" size={14} />{t('cal.ft.find')}</button>
		{/if}
		{#if editable}<p class="note">{t('cal.inviteNote')}</p>{/if}
	{/if}
</div>

<style>
	.people-edit { display: grid; gap: 6px; font-size: 13px; }
	.add { display: flex; gap: 8px; }
	.who { position: relative; flex: 1; display: grid; }
	.add select { flex: 0 1 11rem; }
	/* The dialog's field style is scoped to CalendarView: the same here. */
	.add input, .add select { font: inherit; font-size: 14px; height: 36px; padding-inline: 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); min-width: 0; box-sizing: border-box; }
	.add input:focus-visible, .add select:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
	.opts { position: absolute; top: 100%; inset-inline: 0; margin: 4px 0 0; padding: 4px; list-style: none; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; box-shadow: 0 8px 24px rgb(0 0 0 / 0.18); z-index: 3; }
	.opts button { display: grid; width: 100%; text-align: start; border: 0; background: none; font: inherit; padding: 6px 8px; border-radius: 7px; cursor: pointer; color: var(--text); }
	.opts button.on { background: var(--surface-2); }
	.opts span { color: var(--text-3); font-size: 12px; }
	.strip-head, .guest { display: grid; grid-template-columns: minmax(0, 9.5rem) 1fr 24px; gap: 8px; align-items: center; }
	.hours { position: relative; height: 14px; }
	.hours i { position: absolute; transform: translateX(-50%); font-style: normal; font-size: 10.5px; color: var(--text-3); }
	.gname { display: flex; align-items: center; gap: 5px; min-width: 0; color: var(--text-2); }
	.gname b { font-weight: 500; color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.ps { font-size: 11.5px; color: var(--text-3); white-space: nowrap; }
	.ps.clash, .ps.declined { color: var(--danger); }
	.ps.accepted { color: var(--accent-ink); }
	.strip { position: relative; height: 18px; border-radius: 5px; background: var(--surface-2); overflow: hidden; }
	.strip span { position: absolute; top: 0; bottom: 0; }
	.strip .mine { background: color-mix(in oklab, var(--accent) 22%, transparent); outline: 1px solid var(--accent); outline-offset: -1px; border-radius: 4px; }
	.strip .b { background: color-mix(in oklab, var(--text-3) 55%, transparent); border-radius: 3px; }
	.strip .unknown { inset: 0; background: repeating-linear-gradient(135deg, transparent 0 5px, color-mix(in oklab, var(--text-3) 18%, transparent) 5px 7px); }
	.x { width: 24px; height: 24px; display: grid; place-items: center; border: 0; background: none; border-radius: 6px; color: var(--text-3); cursor: pointer; }
	.x:hover { background: var(--surface-2); color: var(--text); }
	.times { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 4px; }
	.times > span { flex: 1 0 100%; font-size: 12px; font-weight: 600; color: var(--text-2); }
	.times button { height: 30px; padding: 0 11px; border: 1px solid var(--border); border-radius: 999px; background: var(--surface); color: var(--text); font: inherit; font-size: 12.5px; cursor: pointer; }
	.times button:hover { border-color: var(--accent); background: var(--accent-soft); color: var(--accent-ink); }
	.times .note { flex: 1 0 100%; }
	.find { justify-self: start; display: inline-flex; align-items: center; gap: 6px; border: 0; background: none; padding: 4px 0; font: inherit; font-weight: 600; color: var(--accent-ink); cursor: pointer; }
	.note { margin: 0; font-size: 12px; color: var(--text-3); }
</style>
