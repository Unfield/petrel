<script lang="ts">
	// Who a meeting is with: attendees and rooms, with their busy times on
	// the meeting's day. The server sends the invitations when it is saved.
	import { t, type MessageKey } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { Busy, Person, Room } from './types';
	import { locale } from './util';

	let {
		store,
		calendar,
		start,
		end,
		allDay,
		attendees = $bindable([]),
		editable
	}: { store: MailStore; calendar: string; start: Date; end: Date; allDay: boolean; attendees: Person[]; editable: boolean } = $props();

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
		const h = setTimeout(async () => (busy = await store.freeBusy(c, list, d, new Date(+d + 864e5))), 250);
		return () => clearTimeout(h);
	});

	function clash(email: string) {
		if (allDay) return false;
		return (busy[email] ?? []).some((b) => new Date(b.start) < end && new Date(b.end) > start);
	}
	const known = (email: string) => email in busy;
	const pct = (d: Date) => Math.min(100, Math.max(0, ((+d - +day) / 3600e3 - FROM) / (TO - FROM) * 100));
	const span = (s: Date, e: Date) => `inset-inline-start:${pct(s)}%;width:${Math.max(0.8, pct(e) - pct(s))}%`;
	const hour = (h: number) => new Intl.DateTimeFormat(locale(), { hour: 'numeric' }).format(new Date(2000, 0, 1, h));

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
			<div class="row">
				<div class="name">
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
	.strip-head, .row { display: grid; grid-template-columns: minmax(0, 9.5rem) 1fr 24px; gap: 8px; align-items: center; }
	.hours { position: relative; height: 14px; }
	.hours i { position: absolute; transform: translateX(-50%); font-style: normal; font-size: 10.5px; color: var(--text-3); }
	.name { display: flex; align-items: center; gap: 5px; min-width: 0; color: var(--text-2); }
	.name b { font-weight: 500; color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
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
	.note { margin: 0; font-size: 12px; color: var(--text-3); }
</style>
