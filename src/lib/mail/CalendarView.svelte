<script lang="ts">
	import { plainKey } from './keymap';
	import { timeList } from './timelist';
	import { flushSync, onMount, untrack } from 'svelte';
	import { i18n, t, type MessageKey } from '@ternkit/tern';
	import EventPeek from './EventPeek.svelte';
	import EventFiles from './EventFiles.svelte';
	import EventPeople from './EventPeople.svelte';
	import PointerMenu from './PointerMenu.svelte';
	import { modal, radios } from './focus';
	import { REMINDERS, eventLength, reminderText } from './eventdefaults';
	import Icon from './Icon.svelte';
	import { ask } from './question.svelte';
	import { EVENT_COLORS, type MailStore } from './store.svelte';
	import { birthdaysOn } from './birthday';
	import { dayOff, holidaysOn } from './holidays';
	import CalendarPrint from './CalendarPrint.svelte';
	import CalendarYear from './CalendarYear.svelte';
	import PlaceField from './PlaceField.svelte';
	import RepeatEditor from './RepeatEditor.svelte';
	import Workplace from './Workplace.svelte';
	import { WORK_ICONS } from './workplace';
	import { WORKDAYS, nthOf, weekdayOf, weekNumber } from './repeat';
	import type { CalEvent, Contact, EventFile, Proposal, RepeatRule, SeriesScope, Task } from './types';
	import { holidayName, locale, weekStartsOn, wholeHour, ymd, isMac } from './util';

	let { store }: { store: MailStore } = $props();

	const HOUR = 48; // px per hour in the week and day views
	const LEAST = 18; // px of the shortest event there
	const VIEWS = ['day', 'work', 'week', 'month', 'year', 'agenda'] as const;
	type View = (typeof VIEWS)[number];
	// Kept on this device: a phone shows less than a desk.
	const kept = (typeof localStorage === 'undefined' ? '' : localStorage.getItem('petrel-cal-view')) as View;
	let view = $state<View>(VIEWS.includes(kept) ? kept : typeof innerWidth !== 'undefined' && innerWidth < 720 ? 'day' : 'week');
	function show(v: View, at?: Date) {
		view = v;
		dayOpen = null;
		if (at) store.calDate = at;
		localStorage.setItem('petrel-cal-view', v);
	}
	const cursor = $derived(store.calDate);
	const go = (d: Date) => ((dayOpen = null), unpick(), (store.calDate = startOfDay(d)));
	let events = $state<CalEvent[]>([]);
	/** Of the calendars subscribed to: only read, and fetched on their own,
	 * so a slow one doesn't hold up mine. */
	let feedEvents = $state.raw<CalEvent[]>([]);
	const readonly = (e: CalEvent) => !!e.locked || e.calendar.startsWith('feed:');
	let loading = $state(false);
	let failed = $state('');
	let editing = $state<Edit | null>(null);
	let saving = $state(false);
	let grid = $state<HTMLElement>();
	/** The event shown at a glance, beside where it was clicked. */
	let peek = $state<{ e: CalEvent; at: DOMRect } | null>(null);

	/** A day of the month whose events don't all fit: all of them, over it. */
	let dayOpen = $state<{ d: Date; at: DOMRect } | null>(null);
	const overDay = (el: HTMLElement) => {
		const r = el.getBoundingClientRect(), at = dayOpen!.at, gap = 8;
		el.style.left = Math.round(Math.max(gap, Math.min(at.left + at.width / 2 - r.width / 2, innerWidth - r.width - gap))) + 'px';
		el.style.top = Math.round(Math.max(gap, Math.min(at.top - gap, innerHeight - r.height - gap))) + 'px';
		el.focus({ preventScroll: true });
	};

	type Edit = {
		id: string;
		/** One of a series: which, and whether it was changed apart from it. */
		occurrence?: string;
		exception?: boolean;
		calendar: string;
		title: string;
		date: string;
		start: string;
		endDate: string;
		end: string;
		allDay: boolean;
		location: string;
		description: string;
		repeat: string;
		rule?: RepeatRule;
		away: boolean;
		focus: boolean;
		show?: 'busy' | 'free';
		private: boolean;
		/** Its own colour, '' for the calendar's. */
		tint: string;
		/** Minutes before the start, -1 for none. */
		reminder: number;
		uid: string;
		url: string;
		files: EventFile[];
		organizer?: CalEvent['organizer'];
		attendees: NonNullable<CalEvent['attendees']>;
	};

	const weekStart = $derived(weekStartsOn(i18n.locale));
	const fmt = (o: Intl.DateTimeFormatOptions, d: Date) => new Intl.DateTimeFormat(locale(), o).format(d);
	const time = (d: Date) => fmt({ hour: 'numeric', minute: '2-digit' }, d);

	function startOfDay(d: Date) {
		const x = new Date(d);
		x.setHours(0, 0, 0, 0);
		return x;
	}
	function addDays(d: Date, n: number) {
		const x = new Date(d);
		x.setDate(x.getDate() + n);
		return x;
	}
	function startOfWeek(d: Date) {
		const x = startOfDay(d);
		return addDays(x, -((x.getDay() - weekStart + 7) % 7));
	}
	const sameDay = (a: Date, b: Date) => a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
	const hm = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;

	const workDays = $derived(store.prefs.workDays?.length ? store.prefs.workDays : WORKDAYS);

	/** How many days a row of the month has. */
	const perRow = $derived(store.prefs.monthWorkDays ? workDays.length : 7);

	// The days the view shows.
	const range = $derived.by(() => {
		if (view === 'day') return { from: cursor, to: addDays(cursor, 1) };
		if (view === 'work') {
			const week = Array.from({ length: 7 }, (_, i) => addDays(startOfWeek(cursor), i)).filter((d) => workDays.includes(weekdayOf(d)));
			return { from: week[0], to: addDays(week.at(-1)!, 1) };
		}
		if (view === 'week') return { from: startOfWeek(cursor), to: addDays(startOfWeek(cursor), 7) };
		if (view === 'agenda') return { from: cursor, to: addDays(cursor, 30) };
		if (view === 'year') return { from: new Date(cursor.getFullYear(), 0, 1), to: new Date(cursor.getFullYear() + 1, 0, 1) };
		const first = new Date(cursor.getFullYear(), cursor.getMonth(), 1);
		const from = startOfWeek(first);
		return { from, to: addDays(from, 42) };
	});
	const days = $derived.by(() => {
		const out: Date[] = [];
		for (let d = range.from; d < range.to; d = addDays(d, 1)) if ((view !== 'work' && !(view === 'month' && perRow < 7)) || workDays.includes(weekdayOf(d))) out.push(d);
		// Without the weekend a week at either end may have no day of the month.
		if (view === 'month' && perRow < 7) return out.filter((_, i) => out.slice(i - (i % perRow), i - (i % perRow) + perRow).some((d) => d.getMonth() === cursor.getMonth()));
		return out;
	});
	const title = $derived.by(() => {
		if (view === 'month') return fmt({ month: 'long', year: 'numeric' }, cursor);
		if (view === 'year') return String(cursor.getFullYear());
		if (view === 'day') return fmt({ weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }, cursor);
		const last = addDays(range.to, -1);
		// Within a month it is named once.
		if (last.getMonth() === range.from.getMonth() && last.getFullYear() === range.from.getFullYear()) return new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'short', year: 'numeric' }).formatRange(range.from, last);
		return `${fmt({ day: 'numeric', month: 'short' }, range.from)} – ${fmt({ day: 'numeric', month: 'short', year: 'numeric' }, last)}`;
	});

	/** Where I work stands at the day, not among its events; a colleague's is
	 * an event as any other. */
	const isPlace = (e: CalEvent) => !!e.place && e.allDay && !e.cancelled && store.calendars.some((c) => c.id === e.calendar && !c.shared);
	const places = $derived.by(() => {
		const out = new Map<string, CalEvent>();
		for (const e of events) {
			if (!isPlace(e) || store.isRemoved(e)) continue;
			for (let d = startOfDay(new Date(Math.max(+new Date(e.start), +range.from))); d < range.to && covers(e, d); d = addDays(d, 1)) {
				// What was said for that day alone comes before every week's.
				if (!out.has(ymd(d)) || !e.occurrence || e.exception) out.set(ymd(d), e);
			}
		}
		return out;
	});
	const placeName = (e: CalEvent) => (e.place === 'office' || e.place === 'home' ? t(`cal.wp.${e.place}`) : e.title);
	let placing = $state.raw<{ day: Date; at: HTMLElement } | null>(null);
	const mayPlace = $derived(store.calendars.some((c) => !c.shared));

	// Reading a time from its text is slow for the thousands a year can have:
	// once for each event, not each time two are compared.
	/** Events being saved, as they will be: shown at once, in place of the
	 * one they change (was, by keyOf). */
	type Soon = { e: CalEvent; was: string; saved: Promise<unknown>; /** Not one of a series. */ single: boolean; /** As it is saved, once it was moved meanwhile. */ first?: CalEvent };
	let soon = $state.raw<Soon[]>([]);
	const making = (e: CalEvent) => soon.find((s) => s.e === e);
	/** The event on the server for one that is being saved, once it is there. */
	async function ready(s: Soon): Promise<CalEvent | undefined> {
		await s.saved;
		const e = s.first ?? s.e;
		// From one on, a series is a new one, with a UID of its own.
		const then = events.filter((x) => x.calendar === e.calendar && +new Date(x.start) === +new Date(e.start));
		return then.find((x) => x.uid === e.uid) ?? then.find((x) => x.title === e.title) ?? events.find((x) => x.uid === e.uid);
	}
	/** Deleted before they were saved: by UID and start. */
	let unwanted = $state.raw<string[]>([]);
	const uidAt = (e: CalEvent) => e.uid + ' ' + +new Date(e.start);
	const waiting = $derived(new Set(soon.map((s) => s.was)));
	const shown = $derived(
		[...store.inColor(soon.length ? events.filter((e) => !waiting.has(keyOf(e))) : events), ...soon.map((s) => s.e), ...store.inColor(feedEvents)]
			.filter((e) => (view === 'agenda' || !isPlace(e)) && !store.hiddenCalendars.has(e.calendar) && !store.isRemoved(e) && !unwanted.includes(uidAt(e)))
			.map((e) => ({ e, at: +new Date(e.start) }))
			.sort((a, b) => a.at - b.at || (a.e.title < b.e.title ? -1 : a.e.title > b.e.title ? 1 : 0))
			.map((x) => x.e)
	);
	const covers = (e: CalEvent, d: Date) => new Date(e.start) < addDays(d, 1) && new Date(e.end) > d && !(e.allDay && sameDay(new Date(e.end), d) && new Date(e.end).getHours() === 0 && !sameDay(new Date(e.start), d));
	/** The days shown with their events, put there event by event: asking each
	 * day about every event took a second for a full year. */
	const byDay = $derived.by(() => {
		const out = new Map<string, CalEvent[]>();
		for (const e of shown) {
			for (let d = startOfDay(new Date(Math.max(+new Date(e.start), +range.from))); d < range.to && covers(e, d); d = addDays(d, 1)) {
				const key = ymd(d);
				const list = out.get(key);
				if (list) list.push(e);
				else out.set(key, [e]);
			}
		}
		return out;
	});
	const on = (d: Date) => byDay.get(ymd(d)) ?? [];
	// Tasks stand on the day they're due.
	const tasks = $derived(store.hiddenCalendars.has('tasks') ? [] : store.tasks.filter((x) => x.due && !store.isRemoved(x)));
	const tasksOn = (d: Date) => tasks.filter((x) => x.due!.slice(0, 10) === ymd(d));
	// So do the birthdays of my contacts.
	const born = $derived(store.hiddenCalendars.has('birthdays') ? [] : store.people.filter((c) => c.birthday && !store.leaving.has(c.email)));
	const birthdays = (d: Date) => birthdaysOn(born, d);
	// And the public holidays of the place in the settings.
	const holidays = (d: Date) => (store.hiddenCalendars.has('holidays') ? [] : holidaysOn(store.prefs.holidays, d).map(holidayName));
	/** Worked: a working day that isn't a holiday. */
	const worked = (d: Date) => workDays.includes(weekdayOf(d)) && !dayOff(store.prefs.holidays, d);

	/** On the page while the browser prints, by the button or Ctrl+P. */
	let printing = $state(false);
	onMount(() => {
		if (!store.peopleLoaded) void store.loadPeople();
		const on = () => flushSync(() => (printing = true));
		const off = () => (printing = false);
		addEventListener('beforeprint', on);
		addEventListener('afterprint', off);
		return () => (removeEventListener('beforeprint', on), removeEventListener('afterprint', off));
	});
	function openTask(x: Task) {
		if (moved) return;
		store.taskOpen = x.id;
		store.ui.tasks = true;
	}
	const long = (e: CalEvent) => e.allDay || new Date(e.end).getTime() - new Date(e.start).getTime() >= 24 * 3600e3;
	const longs = $derived(shown.filter(long));
	const timed = (d: Date) => on(d).filter((e) => !long(e));
	/** When an event is, seen from one of its days: a trip from Wednesday
	 * 15:00 to Saturday is all day on Thursday, and ends on Saturday. */
	function when(e: CalEvent, d: Date, short = false): string {
		const [from, to] = [new Date(e.start), new Date(e.end)];
		const [before, after] = [from < d, to > addDays(d, 1)];
		if (e.allDay || (before && to >= addDays(d, 1))) return t('cal.allDay');
		if (before) return t('cal.until', { x: time(to) });
		if (after && long(e)) return t('cal.from', { x: time(from) });
		return short ? time(from) : `${time(from)} – ${time(to)}`;
	}

	/** Days in a row with what stands on them, line by line: an event of
	 * several days is one bar across them, on the same line each day, and what
	 * belongs to one day fills the lines between. */
	type Bar = { e: CalEvent; i: number; span: number; before: boolean; after: boolean };
	type Line = { bar: Bar } | { held: Bar } | { holiday: string } | { cake: { c: Contact; age?: number } } | { e: CalEvent } | { task: Task } | null;
	function lines(row: Date[], month: boolean, most: number): { list: Line[]; more: number }[] {
		const cells: Line[][] = row.map(() => []);
		const bars = longs
			.map((e) => {
				const at = row.map((d) => covers(e, d));
				const i = at.indexOf(true);
				return { e, i, span: at.filter(Boolean).length, before: i >= 0 && new Date(e.start) < row[i], after: i >= 0 && covers(e, addDays(row[at.lastIndexOf(true)], 1)) };
			})
			.filter((b) => b.i >= 0)
			.sort((a, b) => a.i - b.i || b.span - a.span);
		for (const bar of bars) {
			const under = cells.slice(bar.i, bar.i + bar.span);
			let n = 0;
			while (under.some((c) => c[n])) n++;
			under.forEach((c, k) => {
				while (c.length < n) c.push(null);
				c[n] = k ? { held: bar } : { bar };
			});
		}
		row.forEach((d, i) => {
			const own: Line[] = [...holidays(d).map((holiday) => ({ holiday })), ...birthdays(d).map((cake) => ({ cake })), ...(month ? timed(d).filter((e) => new Date(e.start) >= d).map((e) => ({ e })) : []), ...tasksOn(d).map((task) => ({ task }))];
			for (const x of own) {
				const free = cells[i].indexOf(null);
				if (free < 0) cells[i].push(x);
				else cells[i][free] = x;
			}
		});
		// A day has room for so many, or one less and how many more. A bar
		// without room on one of its days is left out on all of them.
		const barOf = (x: Line) => (x && 'bar' in x ? x.bar : x && 'held' in x ? x.held : undefined);
		const out = new Set<Bar>();
		for (let again = true; again; ) {
			again = false;
			for (const c of cells) {
				const room = c.length > 4 || c.some((x) => out.has(barOf(x)!)) ? 3 : 4;
				for (const x of c.slice(room)) {
					const b = barOf(x);
					if (b && !out.has(b)) {
						out.add(b);
						again = true;
					}
				}
			}
		}
		return cells.map((c) => {
			const room = c.length > 4 || c.some((x) => out.has(barOf(x)!)) ? 3 : 4;
			const list = c.slice(0, room).map((x) => (out.has(barOf(x)!) ? null : x));
			return { list, more: c.filter(Boolean).length - list.filter(Boolean).length };
		});
	}
	/** How many lines a day of the month has room for, by its height. */
	let monthH = $state(0);
	const room = $derived(monthH ? Math.max(3, Math.min(10, Math.floor((Math.max(96, (monthH - 28) / Math.max(1, days.length / perRow)) - 28) / 22))) : 4);
	const cells = $derived.by(() => {
		if (view === 'agenda' || view === 'year') return [];
		if (view !== 'month') return lines(days, false, view === 'day' ? 6 : 4);
		return Array.from({ length: days.length / perRow }, (_, w) => lines(days.slice(w * perRow, (w + 1) * perRow), true, room)).flat();
	});
	/** For the year: what each day has, and in which colors. */
	const busy = $derived.by(() => {
		const out = new Map<string, { colors: string[]; names: string[] }>();
		if (view !== 'year') return out;
		const add = (d: Date, color: string, name: string) => {
			const key = ymd(d);
			let b = out.get(key);
			if (!b) out.set(key, (b = { colors: [], names: [] }));
			if (!b.colors.includes(color)) b.colors.push(color);
			b.names.push(name);
		};
		for (const d of days) for (const e of on(d)) add(d, e.color, e.title || t('cal.untitled'));
		for (const x of tasks) add(new Date(x.due!.slice(0, 10) + 'T00:00'), 'var(--text-3)', x.title);
		for (const d of days) for (const h of holidays(d)) add(d, 'var(--danger)', h);
		if (born.length) for (const d of days) for (const b of birthdays(d)) add(d, '#ec4899', '🎂 ' + (b.c.name || b.c.email));
		return out;
	});
	/** The day of a bar that was taken hold of. */
	function heldDay(ev: PointerEvent, d: Date, span: number): Date {
		const r = (ev.currentTarget as HTMLElement).getBoundingClientRect();
		const part = (getComputedStyle(ev.currentTarget as HTMLElement).direction === 'rtl' ? r.right - ev.clientX : ev.clientX - r.left) / r.width;
		// Counted in the days shown: some may be left out between them.
		return days[days.findIndex((x) => +x === +d) + Math.min(span - 1, Math.max(0, Math.floor(part * span)))] ?? d;
	}

	/** My answer to someone's invitation, where it isn't yes. */
	function answerTo(e: CalEvent): '' | 'open' | 'maybe' | 'declined' {
		if (!e.organizer || !e.attendees?.length) return '';
		const mine = myAddresses(e.calendar);
		if (mine.has(e.organizer.email.toLowerCase())) return '';
		const me = e.attendees.find((a) => mine.has(a.email.toLowerCase()));
		if (!me) return '';
		return me.status === 'DECLINED' ? 'declined' : me.status === 'TENTATIVE' ? 'maybe' : !me.status || me.status === 'NEEDS-ACTION' ? 'open' : '';
	}
	const look = (e: CalEvent) => [{ cut: kept1(e), picked: picks.has(keyOf(e)) }, e.cancelled ? 'declined' : answerTo(e), { over: new Date(e.end) <= now, soon: !!making(e) }];
	function tip(e: CalEvent): string {
		if (e.cancelled) return `${e.title} · ${t('cal.cancelled')}`;
		const a = answerTo(e);
		return a ? `${e.title} · ${t(`cal.st.${a}`)}` : e.title;
	}

	// Side by side when events overlap: each gets a column of its group. What
	// has no room to be read is behind a count in the last column.
	type Placed = { e: CalEvent; col: number; cols: number; span: number; top: number; height: number; rest?: CalEvent[] };
	let gridW = $state(0);
	const beside = $derived(gridW ? Math.max(2, Math.floor((gridW - 56) / days.length / (view === 'day' ? 56 : 28))) : Infinity);
	function layoutDay(d: Date) {
		const list = timed(d).sort((a, b) => +new Date(a.start) - +new Date(b.start));
		const placed: Placed[] = [];
		let group: Placed[] = [];
		let groupEnd = 0;
		const close = () => {
			let cols = Math.max(1, ...group.map((g) => g.col + 1));
			if (cols > beside) {
				cols = beside;
				const out = group.filter((g) => g.col >= cols - 1);
				group = group.filter((g) => g.col < cols - 1);
				let last: Placed | undefined;
				for (const g of out) {
					if (last && g.top < last.top + last.height) {
						last.rest = [...(last.rest ?? [last.e]), g.e];
						last.height = Math.max(last.height, g.top + g.height - last.top);
					} else group.push((last = { ...g, col: cols - 1 }));
				}
			}
			for (const g of group) {
				g.cols = cols;
				// It takes the room beside it that no other needs.
				const near = group.filter((o) => o.col > g.col && o.top < g.top + g.height && g.top < o.top + o.height).map((o) => o.col);
				g.span = Math.min(cols, ...near) - g.col;
			}
			placed.push(...group);
			group = [];
		};
		for (const e of list) {
			const s = Math.max(+new Date(e.start), +d);
			// The shortest are drawn longer than they are: what follows at once
			// stands beside them, not over them.
			const en = Math.max(Math.min(+new Date(e.end), +addDays(d, 1)), s + (LEAST / HOUR) * 3600e3);
			if (s >= groupEnd) close();
			const at = ((s - +d) / 3600e3) * HOUR;
			const used = new Set(group.filter((g) => g.top + g.height > at + 0.5).map((g) => g.col));
			let col = 0;
			while (used.has(col)) col++;
			const p = { e, col, cols: 1, span: 1, top: at, height: ((en - s) / 3600e3) * HOUR };
			group.push(p);
			groupEnd = Math.max(groupEnd, en);
		}
		close();
		return placed;
	}

	let seq = 0;
	async function load() {
		const n = ++seq;
		loading = true;
		failed = '';
		try {
			if (!store.calendars.length) await store.loadCalendars();
			void store.loadFeedEvents(range.from, range.to).then((l) => n === seq && (feedEvents = l), () => {});
			const gone = store.removing.filter((r) => r.done);
			const list = await store.loadEvents(range.from, range.to);
			if (n !== seq) return;
			events = [...unsaved].reduce((l, apply) => apply(l), list);
			// What was deleted before this isn't in the list any more.
			if (gone.length) store.removing = store.removing.filter((r) => !gone.includes(r));
		} catch (e) {
			if (n === seq) failed = (e as Error).message;
		} finally {
			if (n === seq) loading = false;
		}
	}
	$effect(() => {
		void range.from;
		void range.to;
		// Only the range: load() also reads the calendars, and with none it
		// set them to a new empty list, ran again, and never finished.
		untrack(load);
	});
	// Events that were imported, or an invitation answered beside it.
	$effect(() => {
		if (store.calendarTurn) untrack(load);
	});

	// A calendar file dropped here is imported.
	let dropping = $state(false);
	const files = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files');
	function dropped(e: DragEvent) {
		if (!files(e)) return;
		e.preventDefault();
		dropping = false;
		const f = [...(e.dataTransfer?.files ?? [])].find((f) => /\.(ics|ical|ifb)$/i.test(f.name) || f.type === 'text/calendar');
		if (f) void store.importEvents(f);
		else store.notify(t('e.calImportFile'), undefined, true);
	}

	// The week and day views start at 7:00.
	$effect(() => {
		if (grid) grid.scrollTop = 7 * HOUR - 8;
	});

	// A new event asked for by address (keel Chat's "Termin" button): the
	// next full hour, with the room's people and, when given, its video call.
	$effect(() => {
		const req = store.newEvent;
		if (!req) return;
		if (!store.calendars.length) {
			// Loaded, and there's none to put it in.
			if (!loading) {
				store.newEvent = null;
				store.notify(t('cal.noCalendars'), undefined, true);
			}
			return;
		}
		store.newEvent = null;
		let start = req.start;
		if (!start) {
			start = new Date();
			start.setMinutes(0, 0, 0);
			start.setHours(start.getHours() + 1);
		}
		go(start);
		create(start, !!req.allDay);
		if (!editing) return;
		editing.title = req.title;
		if (req.description) editing.description = req.description;
		editing.attendees = req.attendees.map((email) => ({ email, status: 'NEEDS-ACTION' }));
		if (req.room && calOf(editing.calendar)?.meetings) void addMeeting(req.room);
	});

	function step(n: number) {
		if (view === 'month') go(new Date(cursor.getFullYear(), cursor.getMonth() + n, 1));
		else if (view === 'year') go(new Date(cursor.getFullYear() + n, cursor.getMonth(), 1));
		else go(addDays(cursor, n * (view === 'week' || view === 'work' ? 7 : view === 'agenda' ? 30 : 1)));
	}


	// What a new event starts out with, as set in the settings.
	const reminder = $derived(store.prefs.eventReminder ?? 15);
	const usualEnd = (start: Date) => new Date(+start + eventLength(store.prefs) * 60e3);

	function create(start: Date, allDay = false, until?: Date) {
		const cal = store.defaultCalendar();
		if (!cal) return store.notify(t('cal.noCalendars'), undefined, true);
		const end = until ?? (allDay ? start : usualEnd(start));
		peek = null;
		edit({ id: '', calendar: cal.id, title: '', date: ymd(start), start: hm(start), endDate: ymd(end), end: hm(end), allDay, location: '', description: '', repeat: '', away: false, focus: false, show: allDay ? 'free' : 'busy', private: false, tint: '', reminder: allDay ? -1 : reminder, uid: crypto.randomUUID(), url: '', files: [], attendees: [] });
	}

	function open(e: CalEvent, ev: MouseEvent) {
		if (moved) return; // the click that ends a drag
		if (adds(ev)) return pick(e);
		unpick();
		const at = (ev.currentTarget as HTMLElement).getBoundingClientRect();
		const s = making(e);
		if (!s) return void (peek = { e, at });
		// Not on the server yet: it opens as soon as it is.
		void ready(s).then((real) => {
			if (real && !peek && !editing) peek = { e: real, at };
			// A double click edits, as ever.
			if (real && ev.detail === 2 && peek && !editing && !readonly(real)) editPeeked();
		});
	}

	// Several at once, as in Outlook: Ctrl or ⌘ and a click adds an event or
	// takes it away. They're moved, copied and deleted together.
	const keyOf = (e: CalEvent) => e.id + ' ' + (e.occurrence ?? '');
	let picks = $state.raw(new Set<string>());
	const picked = $derived(picks.size ? shown.filter((e) => picks.has(keyOf(e))) : []);
	/** What was open when the pointer went down: the click closes it. */
	let wasOpen: CalEvent | undefined;
	function pick(e: CalEvent) {
		if (e.locked) return; // a colleague's, seen as busy only
		const next = new Set(picked.map(keyOf));
		// The one looked at is the first of them.
		if (!next.size && wasOpen && !wasOpen.locked) next.add(keyOf(wasOpen));
		const k = keyOf(e);
		if (!next.delete(k)) next.add(k);
		peek = null;
		picks = next;
		store.announce(t('cal.many.picked', { n: next.size }), 1500);
	}
	const adds = (ev: MouseEvent) => ev.shiftKey || (isMac() ? ev.metaKey : ev.ctrlKey);
	/** With one open, what is around it is covered: the click goes to the
	 * event below. */
	function through(ev: MouseEvent) {
		if (!peek || !adds(ev) || !(ev.target as HTMLElement).matches?.('.peek-scrim')) return;
		const el = document.elementsFromPoint(ev.clientX, ev.clientY).find((x) => x.matches('.cal .ev, .cal .chip-ev, .cal .aev'));
		if (!el) return;
		ev.stopPropagation();
		el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, metaKey: ev.metaKey, ctrlKey: ev.ctrlKey, shiftKey: ev.shiftKey, clientX: ev.clientX, clientY: ev.clientY }));
	}
	/** Lets go of them; whether there were any. */
	function unpick(): boolean {
		const any = picked.length > 0;
		if (picks.size) picks = new Set();
		return any;
	}
	/** An event, or all that are picked if it is one of them. */
	const withPicked = (e: CalEvent) => (picks.has(keyOf(e)) ? picked : [e]);
	const mine = (e: CalEvent) => !readonly(e) && !making(e) && mayMove(e);
	const oneOf = (e: CalEvent): SeriesScope => (e.occurrence ? 'this' : '');

	/** Moves or copies events by days and time, their distances kept; of a
	 * series only the ones picked. Copies go without their guests. */
	async function shiftAll(es: CalEvent[], by: { days: number; ms: number }, copy: boolean) {
		const list = es.filter((e) => (copy ? !e.locked : mine(e)));
		if (!list.length) return store.notify(t('cal.many.none'), undefined, true);
		if (!copy && !by.days && !by.ms) return;
		const usual = store.defaultCalendar()?.id;
		if (copy && !usual && list.some((e) => !calOf(e.calendar))) return store.notify(t('cal.noCalendars'), undefined, true);
		const to = (iso: string, e: CalEvent) => new Date(+addDays(new Date(iso), by.days) + (e.allDay ? 0 : by.ms));
		const there = new Map(list.map((e) => [keyOf(e), { start: to(e.start, e).toISOString(), end: to(e.end, e).toISOString() }]));
		if (!copy) events = events.map((x) => ({ ...x, ...there.get(keyOf(x)) }));
		const ids: string[] = [];
		await saveAll(
			list,
			(e, each) => {
				const at = { ...e, rule: undefined, ...there.get(keyOf(e))! };
				return copy ? persist({ ...asCopy({ ...at, calendar: calOf(e.calendar)?.id ?? usual! }), attendees: [] }, '', undefined, true, each) : persist(toEdit(at), oneOf(e), undefined, false, each);
			},
			(n) => t(copy ? 'cal.many.copied' : 'cal.many.moved', { n }),
			(done) => (copy ? store.dropEvents(ids) : saveAll(done, (e, each) => persist({ ...toEdit(e), rule: undefined }, oneOf(e), undefined, false, each), () => t('cal.undone'))),
			(id) => ids.push(id)
		);
	}
	/** Saves one event after the other, and says so once. */
	async function saveAll(list: CalEvent[], one: (e: CalEvent, each: (id: string) => void) => Promise<boolean>, said: (n: number) => string, undo?: (done: CalEvent[]) => unknown, each: (id: string) => unknown = () => {}) {
		const done: CalEvent[] = [];
		for (const e of list) {
			// What went wrong is said already; the rest stays as it was.
			if (!(await one(e, each))) break;
			done.push(e);
		}
		store.eventsChanged++;
		void load();
		if (done.length === list.length) store.notify(said(done.length), undo && (() => void undo(done)));
	}
	function removeAll(es: CalEvent[]) {
		const list = es.filter((e) => !readonly(e) && !making(e));
		const yet = es.filter(making);
		if (!list.length && !yet.length) return store.notify(t('cal.many.none'), undefined, true);
		unpick();
		for (const e of yet) void remove(e);
		if (!list.length) return;
		store.removeEvents(list, t('cal.many.deleted', { n: list.length }));
	}
	function paintAll(es: CalEvent[], tint: string) {
		menuFor = null;
		const list = es.filter((e) => !readonly(e) && !making(e) && tint !== (e.tint ?? ''));
		const save = (l: CalEvent[], c?: string) => (e: CalEvent, each: (id: string) => void) => persist({ ...toEdit(e), tint: c ?? e.tint ?? '', rule: undefined }, oneOf(e), undefined, true, each);
		if (list.length) void saveAll(list, save(list, tint), (n) => t('cal.many.painted', { n }), (done) => saveAll(done, save(done), () => t('cal.undone')));
	}

	// What else an event does: a menu on right-click, and Delete.
	let menuFor = $state.raw<{ e: CalEvent; x: number; y: number } | null>(null);
	const acts = (e: CalEvent) => (el: HTMLElement) => {
		const menu = (ev: MouseEvent) => {
			if (ev.shiftKey || e.locked) return; // the browser's own
			ev.preventDefault();
			if (making(e)) return;
			window.dispatchEvent(new CustomEvent('petrel:closemenus'));
			peek = null;
			const r = el.getBoundingClientRect();
			// From the keyboard it has no place of its own.
			menuFor = { e, x: ev.clientX || r.left + 12, y: ev.clientY || r.bottom };
		};
		const key = (ev: KeyboardEvent) => {
			if (hasMod(ev) && 'cx'.includes(ev.key.toLowerCase())) {
				ev.preventDefault();
				ev.stopPropagation();
				return keep(withPicked(e), ev.key.toLowerCase() === 'x');
			}
			if ((ev.key !== 'Delete' && ev.key !== 'Backspace') || ev.metaKey || ev.ctrlKey || ev.altKey || ev.repeat || (readonly(e) && !picks.has(keyOf(e)))) return;
			ev.preventDefault();
			ev.stopPropagation();
			if (withPicked(e).length > 1) removeAll(picked);
			else void remove(e);
		};
		el.addEventListener('contextmenu', menu);
		el.addEventListener('keydown', key);
		return () => {
			el.removeEventListener('contextmenu', menu);
			el.removeEventListener('keydown', key);
		};
	};
	/** Esc while something is dragged leaves it where it was. */
	function escapable(stop: (e: PointerEvent) => void) {
		const key = (k: KeyboardEvent) => {
			if (k.key !== 'Escape') return;
			k.preventDefault();
			k.stopImmediatePropagation();
			off();
			stop(new PointerEvent('pointercancel'));
			// Letting go then is no click on it.
			const eat = (c: Event) => (c.preventDefault(), c.stopPropagation());
			addEventListener('click', eat, true);
			addEventListener('pointerup', () => setTimeout(() => removeEventListener('click', eat, true)), { once: true });
		};
		const off = () => {
			removeEventListener('keydown', key, true);
			removeEventListener('pointerup', off);
			removeEventListener('pointercancel', off);
		};
		addEventListener('keydown', key, true);
		addEventListener('pointerup', off);
		addEventListener('pointercancel', off);
	}

	// Closing the editor asks before it loses what was typed.
	let before = '';
	function edit(ed: Edit) {
		before = JSON.stringify(ed);
		editing = ed;
	}
	async function closeEditor() {
		if (editing && JSON.stringify(editing) !== before && !(await ask(t('cal.discard'), { yes: t('m.ask.discard'), no: t('m.ask.keep'), danger: true }))) return;
		editing = null;
	}

	/** Moves the start, and the end along with it. */
	function setStart(to: { date?: string; start?: string }) {
		if (!editing || to.date === '' || to.start === '') return;
		const length = +endOf(editing) - +startOf(editing);
		Object.assign(editing, to);
		const en = new Date(+startOf(editing) + Math.max(0, length));
		const last = editing.allDay ? addDays(new Date(+en + 3600e3 * 2), -1) : en;
		editing.endDate = ymd(last);
		// The nth weekday of the month is that of the new day.
		if (to.date && editing.rule?.nth) {
			const { n, last: end } = nthOf(startOf(editing));
			editing.rule.nth = end && (n === 5 || editing.rule.nth < 0) ? -1 : n;
		}
		if (!editing.allDay) editing.end = hm(en);
	}
	function setAllDay(on: boolean) {
		if (!editing) return;
		editing.allDay = on;
		if (on) editing.focus = false; // it has hours
		// As in Gmail and Outlook: a birthday or a trip doesn't take the day.
		if (!editing.id) {
			editing.show = on ? 'free' : 'busy';
			// Its usual reminder, unless another was chosen.
			if (editing.reminder === (on ? reminder : -1)) editing.reminder = on ? -1 : reminder;
		}
		// Days have no times to go back to: the morning, then.
		if (!on && editing.start === editing.end) {
			const nine = new Date(+startOf({ ...editing, start: '09:00' }));
			Object.assign(editing, { start: '09:00', end: hm(usualEnd(nine)) });
		}
	}

	// "Only this event, or the series?"
	let asking = $state<{ kind: 'edit' | 'delete'; one: boolean; done: (s: SeriesScope | null) => void } | null>(null);
	function askScope(kind: 'edit' | 'delete', one = true) {
		return new Promise<SeriesScope | null>((resolve) => {
			asking = { kind, one, done: (s) => ((asking = null), resolve(s)) };
		});
	}
	/** What of a series a change is for; null when it was called off. */
	async function scopeFor(e: { occurrence?: string; exception?: boolean }, one = true): Promise<SeriesScope | null> {
		if (!e.occurrence) return '';
		return e.exception ? 'this' : askScope('edit', one);
	}

	function toEdit(e: CalEvent): Edit {
		const s = new Date(e.start);
		// All-day events end at the start of the day after.
		const en = e.allDay ? addDays(new Date(e.end), -1) : new Date(e.end);
		return { id: e.id, occurrence: e.occurrence, exception: e.exception, calendar: e.calendar, title: e.title, date: ymd(s), start: hm(s), endDate: ymd(en), end: hm(en), allDay: e.allDay, location: e.location ?? '', description: e.description ?? '', repeat: e.repeat ?? '', rule: e.rule && $state.snapshot(e.rule), away: !!e.away, focus: !!e.focus, show: e.show, private: !!e.private, tint: e.tint ?? '', reminder: e.reminder ?? -1, uid: e.uid, url: e.url ?? '', files: $state.snapshot(e.files ?? []), organizer: e.organizer, attendees: e.attendees ?? [] };
	}

	/** Gives an event a colour of its own, which is nobody else's business. */
	async function paint(e: CalEvent, tint: string) {
		menuFor = null;
		if (tint === (e.tint ?? '')) return;
		const was = toEdit(e);
		const scope = await scopeFor(e);
		if (scope === null) return;
		const back = !e.occurrence || scope === 'this' ? () => void persist({ ...was, rule: undefined }, scope, undefined, true).then(load) : undefined;
		const done = ahead(touched(e, scope), (x) => ({ tint, color: tint || calOf(x.calendar)?.color || x.color }));
		done(await persist({ ...was, tint, rule: undefined }, scope, back, true));
		load();
	}

	function setShow(s: string) {
		if (!editing) return;
		const focus = s === 'focus';
		Object.assign(editing, { away: s === 'away', focus, show: s === 'free' ? 'free' : 'busy' });
		if (focus && !editing.title.trim()) editing.title = t('cal.show.focus');
	}

	const REPEATS = ['daily', 'weekly', 'monthly', 'yearly'];
	function setRepeat(to: string) {
		if (!editing || to === 'kept') return;
		if (to === 'rule') {
			const freq = (REPEATS.includes(editing.repeat) ? editing.repeat : 'weekly') as RepeatRule['freq'];
			Object.assign(editing, { repeat: 'custom', rule: editing.rule ?? { freq, interval: 1 } });
		} else Object.assign(editing, { repeat: to, rule: undefined });
	}
	/** A series begins on a day it has: on the first of its weekdays from
	 * the chosen one on. */
	function fitStart(ed: Edit) {
		const r = ed.rule;
		if (ed.repeat !== 'custom' || !r) return;
		const d = startOf(ed);
		if (r.freq === 'weekly' && r.days?.length && !r.days.includes(weekdayOf(d))) {
			let n = 1;
			while (!r.days.includes((weekdayOf(d) + n) % 7)) n++;
			setStart({ date: ymd(addDays(d, n)) });
		}
	}

	let fileField = $state<EventFiles>();
	async function save() {
		if (!editing || saving || !(fileField?.flush() ?? true)) return;
		// Another repetition is the series' own.
		const was = JSON.parse(before) as Edit;
		const repeats = editing.repeat !== was.repeat || JSON.stringify(editing.rule) !== JSON.stringify(was.rule);
		if (repeats) fitStart(editing);
		const scope = editing.id ? await scopeFor(editing, !repeats) : '';
		if (scope === null || !editing) return;
		const series = !!editing.id && (!!was.occurrence || !!was.repeat || !!editing.repeat);
		// Undo takes a new event away again, or puts back what one was like;
		// a series the store puts back.
		const { uid } = editing;
		const back = !editing.id
			? () => void store.dropEvent(uid)
			: !was.occurrence || scope === 'this'
				? () => void persist(was.occurrence ? { ...was, rule: undefined } : was, scope).then(load)
				: undefined;
		// On which days it repeats, only the server knows.
		if (series && repeats) {
			saving = true;
			if (await persist(editing, scope, back)) editing = null;
			saving = false;
			return void load();
		}
		const ed = $state.snapshot(editing) as Edit, mine = before;
		editing = null;
		const saved = persist(series ? { ...ed, rule: undefined } : ed, scope, back).then(async (ok) => {
			// Not lost: it opens again, as it was typed.
			if (!ok) return void (store.unsavedEvents = [...store.unsavedEvents, { ed, before: mine }]);
			await load();
			for (let i = 0; i < 100 && loading; i++) await new Promise((done) => setTimeout(done, 50));
		});
		const will = asEvent(ed);
		const olds = ed.id ? touched(ed, scope) : [];
		soon = [
			...soon,
			...(olds.length
				? olds.map((x) => ({ single: !series, e: { ...x, ...will, ...shifted(x, span(was), span(ed), ed.allDay), id: 'soon:' + x.id }, was: keyOf(x), saved }))
				: [{ single: !ed.repeat, e: { ...will, id: 'soon:' + ed.uid }, was: '', saved }])
		];
		void saved.finally(() => (soon = soon.filter((s) => s.saved !== saved)));
	}
	$effect(() => {
		const [x, ...rest] = store.unsavedEvents;
		if (!x || editing) return;
		untrack(() => {
			store.unsavedEvents = rest;
			edit(x.ed as Edit);
			before = x.before;
		});
	});

	/** When an event as edited is; never shorter than nothing. */
	function span(ed: Edit): [Date, Date] {
		const start = ed.allDay ? new Date(`${ed.date}T00:00`) : new Date(`${ed.date}T${ed.start}`);
		let end = ed.allDay ? addDays(new Date(`${ed.endDate}T00:00`), 1) : new Date(`${ed.endDate}T${ed.end}`);
		if (end <= start) end = ed.allDay ? addDays(start, 1) : new Date(+start + 3600e3);
		return [start, end];
	}
	/** The events on screen a change is for: one, or those of its series.
	 * Days changed on their own stay as they are. */
	function touched(e: { id: string; occurrence?: string }, scope: SeriesScope): CalEvent[] {
		const at = e.occurrence ? +new Date(e.occurrence) : 0;
		return events.filter((x) => {
			if (x.id !== e.id) return false;
			const on = x.occurrence ? +new Date(x.occurrence) : 0;
			return on === at || (at > 0 && scope !== 'this' && !x.exception && (scope !== 'following' || on > at));
		});
	}
	/** When another of the series is, once one went from a time to a time. */
	function shifted(x: CalEvent, from: [Date, Date], to: [Date, Date], allDay: boolean): { start: string; end: string } {
		const days = (a: Date, b: Date) => Math.round((+startOfDay(b) - +startOfDay(a)) / 864e5);
		const start = addDays(startOfDay(new Date(x.start)), days(from[0], to[0]));
		const end = addDays(start, days(to[0], to[1]));
		if (!allDay) {
			start.setHours(to[0].getHours(), to[0].getMinutes());
			end.setHours(to[1].getHours(), to[1].getMinutes());
		}
		return { start: start.toISOString(), end: end.toISOString() };
	}
	/** Changes on screen that aren't saved yet. A list that comes meanwhile,
	 * after another change, doesn't know of them. */
	const unsaved = new Set<(l: CalEvent[]) => CalEvent[]>();
	/** Changes events on screen before they are saved. To be called once that
	 * is done, or has failed: then they are as they were. */
	function ahead(list: CalEvent[], change: (x: CalEvent) => Partial<CalEvent>): (ok: boolean) => void {
		const old = new Map(list.map((x) => [keyOf(x), x]));
		const same = (a: CalEvent, b: CalEvent) => +new Date(a.start) === +new Date(b.start) && +new Date(a.end) === +new Date(b.end) && a.allDay === b.allDay && (a.tint ?? '') === (b.tint ?? '');
		const apply = (l: CalEvent[]) =>
			l.map((x) => {
				const o = old.get(keyOf(x));
				return o && same(o, x) ? { ...x, ...change(x) } : x;
			});
		events = apply(events);
		unsaved.add(apply);
		return (ok) => {
			unsaved.delete(apply);
			if (!ok) events = events.map((x) => old.get(keyOf(x)) ?? x);
		};
	}
	/** How an event as edited will look in the calendar. */
	function asEvent(ed: Edit): CalEvent {
		const [start, end] = span(ed), cal = calOf(ed.calendar);
		return { id: ed.id, href: '', calendar: ed.calendar, account: cal?.account ?? 0, color: ed.tint || cal?.color || 'var(--accent)', uid: ed.uid, title: ed.title, start: start.toISOString(), end: end.toISOString(), allDay: ed.allDay, location: ed.location, description: ed.description, away: ed.away, focus: ed.focus, show: ed.show, private: ed.private };
	}

	/** Saves an event as edit says; people invited hear of the change. */
	async function persist(ed: Edit, scope: SeriesScope = '', undo?: () => void, quiet = false, each?: (id: string) => void): Promise<boolean> {
		const [start, end] = span(ed);
		const invite = !quiet && mayInvite(ed);
		const ok = await store.saveEvent({ id: ed.id, calendar: ed.calendar, title: ed.title, start: start.toISOString(), end: end.toISOString(), allDay: ed.allDay, location: ed.location, description: ed.description, repeat: ed.repeat, rule: ed.repeat === 'custom' ? ed.rule : undefined, away: ed.away, focus: ed.focus, show: ed.show, private: ed.private, tint: ed.tint, reminder: ed.reminder, uid: ed.id ? undefined : ed.uid, url: ed.url, files: ed.files.filter((f) => f.url).map(({ name, url }) => ({ name, url })), invite, attendees: invite ? ed.attendees : undefined, occurrence: ed.occurrence, scope }, undo, each);
		// New colleagues on the list join the event's chat room too.
		if (ok && invite && ed.url && calOf(ed.calendar)?.meetings) {
			void store.meeting({ calendar: ed.calendar, uid: ed.uid, title: ed.title, start: start.toISOString(), end: end.toISOString(), attendees: ed.attendees.filter((a) => !a.kind).map((a) => a.email) });
		}
		return ok;
	}

	// Search, as Gmail's and Outlook's: titles, places, notes and people of
	// the events half a year back and seven months ahead; of a series the
	// next occurrence (or the last, once it's over).
	let query = $state('');
	let pool = $state<CalEvent[] | null>(null);
	let searching = $state(false);
	let searchInput = $state<HTMLInputElement>();
	async function ensurePool() {
		if (pool || searching) return;
		searching = true;
		try {
			const now = startOfDay(new Date());
			const [from, to] = [addDays(now, -180), addDays(now, 210)];
			pool = (await Promise.all([store.loadEvents(from, to), store.loadFeedEvents(from, to).catch(() => [])])).flat();
		} catch (e) {
			failed = (e as Error).message;
		} finally {
			searching = false;
		}
	}
	const results = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q || !pool) return [];
		const words = q.split(/\s+/);
		const now = Date.now();
		const best = new Map<string, CalEvent>();
		for (const e of store.inColor(pool)) {
			if (store.hiddenCalendars.has(e.calendar) || store.isRemoved(e)) continue;
			const text = [e.title, e.location, e.description, e.organizer?.name, e.organizer?.email, ...(e.attendees ?? []).flatMap((a) => [a.name, a.email])].filter(Boolean).join(' ').toLowerCase();
			if (!words.every((w) => text.includes(w))) continue;
			const k = e.calendar + ' ' + e.uid;
			const had = best.get(k);
			const future = +new Date(e.end) >= now;
			if (!had) best.set(k, e);
			else if (future && (+new Date(had.end) < now || +new Date(e.start) < +new Date(had.start))) best.set(k, e);
			else if (!future && +new Date(had.end) < now && +new Date(e.start) > +new Date(had.start)) best.set(k, e);
		}
		return [...best.values()].sort((a, b) => +new Date(a.start) - +new Date(b.start));
	});
	function openFound(e: CalEvent, ev: MouseEvent) {
		go(new Date(e.start));
		open(e, ev);
	}

	/** A copy of the open event, as a new one: same time, people and
	 * details, its own video call later. */
	function duplicate(ed: Edit) {
		// From a calendar subscribed to, into one of mine.
		if (!calOf(ed.calendar)) {
			const mine = store.defaultCalendar();
			if (!mine) return store.notify(t('cal.noCalendars'), undefined, true);
			ed = { ...ed, calendar: mine.id };
		}
		peek = null;
		edit({ ...ed, id: '', occurrence: undefined, exception: undefined, uid: crypto.randomUUID(), title: t('cal.copyOf', { x: ed.title }), url: '', files: ed.files.filter((f) => f.url), organizer: undefined, attendees: mayInvite(ed) ? ed.attendees.map((a) => ({ ...a, status: 'NEEDS-ACTION' })) : [] });
	}

	// Dragging an event, as in Gmail and Outlook: its body moves it (to
	// another day too), its edges change when it begins or ends; in quarter hours.
	// Over the row for all-day events it becomes one, and one from there gets
	// hours in the grid. In the month it moves by days. Only my own events, not someone else's
	// invitation or a shared calendar's.
	const QUARTER = HOUR / 4;
	let drag = $state<{ key: string; dy: number; dh: number; dx: number; px: number; copy?: boolean; /** With the others picked. */ all?: boolean } | null>(null);
	/** Alt while dragging makes a copy, or Ctrl, as in Outlook. */
	const copies = (m: PointerEvent) => m.altKey || m.ctrlKey;
	let moved = false;
	function mayMove(e: CalEvent) {
		return (making(e)?.single ?? true) && mayInvite(toEdit(e));
	}
	function grab(ev: PointerEvent, e: CalEvent, key: string, resize: '' | 'start' | 'end') {
		if (ev.button !== 0 || !mayMove(e)) return;
		const el = ev.currentTarget as HTMLElement;
		const col = el.closest('.col') as HTMLElement | null;
		const cols = [...(grid?.querySelectorAll<HTMLElement>('.col') ?? [])];
		const from = col ? cols.indexOf(col) : 0;
		const width = col?.getBoundingClientRect().width ?? 1;
		const x0 = ev.clientX, y0 = ev.clientY;
		const all = !resize && withPicked(e).length > 1;
		moved = false;
		// An edge stops a quarter hour before the other one.
		const least = QUARTER - ((+new Date(e.end) - +new Date(e.start)) / 3600e3) * HOUR;
		const onmove = (m: PointerEvent) => {
			const dy = Math.round((m.clientY - y0) / QUARTER) * QUARTER;
			const dx = resize ? 0 : Math.max(-from, Math.min(cols.length - 1 - from, Math.round((m.clientX - x0) / width)));
			if (!moved && Math.abs(m.clientY - y0) < 4 && Math.abs(m.clientX - x0) < 4) return;
			moved = true;
			const top = resize || all ? undefined : under(m, '.allday');
			carried = top ? { e, from: +startOfDay(new Date(e.start)), over: Number(top.dataset.day), copy: copies(m), whole: true } : null;
			if (top) return void (drag = null);
			drag = resize === 'end' ? { key, dy: 0, dh: Math.max(least, dy), dx: 0, px: 0 } : resize ? { key, dy: Math.min(-least, dy), dh: -Math.min(-least, dy), dx: 0, px: 0 } : { key, dy, dh: 0, dx, px: dx * width, copy: copies(m), all };
		};
		const onup = (u: PointerEvent) => {
			removeEventListener('pointermove', onmove);
			removeEventListener('pointerup', onup);
			removeEventListener('pointercancel', onup);
			const d = drag, c = carried;
			drag = carried = null;
			// The click after a drag shouldn't open the event.
			setTimeout(() => (moved = false));
			if (u.type === 'pointercancel') return;
			if (c) return void (c.copy ? copyTo : move)(e, new Date(c.over), addDays(new Date(c.over), 1), true);
			if (!d || (!d.dy && !d.dh && !d.dx)) return;
			const by = (d.dy / HOUR) * 3600e3;
			// The next column may be days later: the work week leaves some out.
			const days = d.dx ? Math.round((+cols[from + d.dx].dataset.day! - +cols[from].dataset.day!) / 864e5) : 0;
			if (d.all) return void shiftAll(picked, { days, ms: by }, !!d.copy);
			const s = new Date(+addDays(new Date(e.start), days) + by);
			let en = new Date(+addDays(new Date(e.end), days) + by + (d.dh / HOUR) * 3600e3);
			if (en <= s) en = new Date(+s + 15 * 60e3);
			void (d.copy ? copyTo : move)(e, s, en);
		};
		addEventListener('pointermove', onmove);
		addEventListener('pointerup', onup);
		addEventListener('pointercancel', onup);
		escapable(onup);
	}

	const asCopy = (e: CalEvent): Edit => ({ ...toEdit(e), id: '', occurrence: undefined, exception: undefined, uid: crypto.randomUUID(), repeat: '', rule: undefined, url: '', organizer: undefined });
	/** A copy of an event at another time; one with people is looked at
	 * first, as they'd be invited. */
	async function copyTo(e: CalEvent, start: Date, end: Date, allDay = e.allDay) {
		const c = asCopy({ ...e, allDay, focus: e.focus && !allDay, start: start.toISOString(), end: end.toISOString() });
		if (c.attendees.length) return edit({ ...c, attendees: c.attendees.map((a) => ({ ...a, status: 'NEEDS-ACTION' })) });
		if (await persist(c, '', () => void store.dropEvent(c.uid))) load();
	}

	// Copy, cut and paste, as in Outlook and Google Calendar: an event goes
	// where the pointer is, or on the day shown.
	let clip = $state.raw<{ es: CalEvent[]; cut: boolean } | null>(null);
	const kept1 = (e: CalEvent) => !!clip?.cut && clip.es.some((x) => x.id === e.id && x.start === e.start);
	const hasMod = (k: KeyboardEvent | MouseEvent) => (k.metaKey || k.ctrlKey) && !k.altKey && !k.shiftKey;
	const MOD = isMac() ? '⌘' : 'Ctrl+';
	function keep(es: CalEvent[], cut: boolean) {
		es = es.filter((e) => !e.locked); // a colleague's, seen as busy only
		if (!es.length) return;
		const own = es.filter(mine);
		cut &&= own.length > 0;
		if (cut) es = own;
		clip = { es, cut };
		peek = null;
		// Its text goes along, to paste into a message.
		void navigator.clipboard?.writeText(es.map((e) => e.title || t('cal.untitled')).join('\n')).catch(() => {});
		store.notify(t(cut ? 'cal.clip.cut' : 'cal.clip.copied', { n: es.length, key: `${MOD}V` }));
	}
	const short = (s: string) => (s.length > 32 ? s.slice(0, 31).trimEnd() + '…' : s);
	type Slot = { day: Date; at?: Date };
	/** The day at a point of the window, and in the hours the half hour. */
	function slotAt(x: number, y: number): Slot | null {
		const el = document.elementsFromPoint(x, y).find((n): n is HTMLElement => n.matches('.cal .col, .cal .mday, .cal .allday'));
		if (!el) return null;
		const day = new Date(Number(el.dataset.day));
		return el.matches('.col') ? { day, at: quarter(Math.min(47, Math.max(0, Math.floor((y - el.getBoundingClientRect().top) / (HOUR / 2)))) * 2, day) } : { day };
	}
	let pointer = { x: -1, y: -1 };
	function paste(slot: Slot | null) {
		if (!clip) return;
		const { es, cut } = clip;
		// The first of them goes there, the others as far from it as they were.
		const e = es.reduce((a, b) => (+new Date(b.start) < +new Date(a.start) ? b : a));
		const s = new Date(e.start), en = new Date(e.end);
		// Elsewhere than over a day: the same weekday of the week shown, or the day itself.
		const day = slot?.day ?? days.find((d) => (view === 'work' || view === 'week') && d.getDay() === s.getDay()) ?? (view === 'work' || view === 'week' ? days[0] : startOfDay(cursor));
		const start = e.allDay ? startOfDay(day) : (slot?.at ?? new Date(day.getFullYear(), day.getMonth(), day.getDate(), s.getHours(), s.getMinutes()));
		const end = e.allDay ? addDays(start, Math.max(1, Math.round((+en - +s) / 864e5))) : new Date(+start + (+en - +s));
		if (es.length > 1) {
			if (cut) clip = null;
			const at = e.allDay ? undefined : slot?.at;
			const ms = at ? (at.getHours() - s.getHours()) * 3600e3 + (at.getMinutes() - s.getMinutes()) * 60e3 : 0;
			return void shiftAll(es, { days: Math.round((+startOfDay(day) - +startOfDay(s)) / 864e5), ms }, !cut);
		}
		if (cut) {
			clip = null;
			if (+start !== +s) void move(e, start, end);
			return;
		}
		// From a calendar subscribed to, into one of mine.
		const calendar = calOf(e.calendar)?.id ?? store.defaultCalendar()?.id;
		if (!calendar) return store.notify(t('cal.noCalendars'), undefined, true);
		void copyTo({ ...e, calendar, attendees: mayInvite(toEdit(e)) ? e.attendees : [] }, start, end);
	}
	function clipKeys(k: KeyboardEvent) {
		if (k.key === 'Escape' && clip?.cut) return void (clip = null);
		const key = k.key.toLowerCase();
		if (!hasMod(k) || k.repeat || k.defaultPrevented || !'acxv'.includes(key) || editing || asking || store.view !== 'calendar') return;
		const el = k.target as HTMLElement;
		if (el.closest?.('input, textarea, select, [contenteditable], .compose, [aria-modal="true"]')) return;
		if (key === 'a') {
			k.preventDefault();
			peek = null;
			picks = new Set(shown.filter((e) => !e.locked && days.some((d) => covers(e, d))).map(keyOf));
			store.announce(t('cal.many.picked', { n: picks.size }), 1500);
		} else if (key === 'v') {
			if (!clip) return;
			k.preventDefault();
			paste(slotAt(pointer.x, pointer.y));
		} else if ((peek || picked.length) && getSelection()?.isCollapsed !== false) {
			k.preventDefault();
			keep(picked.length ? picked : [peek!.e], key === 'x');
		}
	}
	/** A right-click on free time. */
	let slotMenu = $state.raw<{ slot: Slot; x: number; y: number } | null>(null);
	function onFree(ev: MouseEvent) {
		if (ev.defaultPrevented || ev.shiftKey || !(ev.target as HTMLElement).matches('.col, .mday, .allday')) return;
		const slot = slotAt(ev.clientX, ev.clientY);
		if (!slot) return;
		ev.preventDefault();
		window.dispatchEvent(new CustomEvent('petrel:closemenus'));
		peek = null;
		slotMenu = { slot, x: ev.clientX, y: ev.clientY };
	}

	/** Where events that are being saved were moved to. */
	const wanted = new Map<CalEvent, CalEvent>();
	/** Moves an event there, shown at once; Undo puts it back. */
	async function move(e: CalEvent, start: Date, end: Date, allDay = e.allDay) {
		const s = making(e);
		if (s) {
			// Shown there at once; saved there after the first saving, wherever
			// it was moved to last.
			const again = !!s.first, first = s.first ?? s.e;
			const next = { ...e, allDay, focus: e.focus && !allDay, start: start.toISOString(), end: end.toISOString() };
			soon = soon.map((x) => (x === s ? { ...s, e: next, first } : x));
			wanted.set(first, next);
			if (again) return;
			const real = await ready({ ...s, first });
			const to = wanted.get(first);
			wanted.delete(first);
			if (real && to) void move(real, new Date(to.start), new Date(to.end), to.allDay);
			return;
		}
		const scope = await scopeFor(e);
		if (scope === null) return;
		const done = ahead(touched(e, scope), (x) => ({ allDay, ...shifted(x, [new Date(e.start), new Date(e.end)], [start, end], allDay) }));
		const back = async () => {
			put(e, new Date(e.start), new Date(e.end), e.allDay);
			await persist({ ...toEdit(e), rule: undefined }, scope);
			load();
		};
		done(await persist(toEdit({ ...e, rule: undefined, allDay, focus: e.focus && !allDay, start: start.toISOString(), end: end.toISOString() }), scope, !e.occurrence || scope === 'this' ? () => void back() : undefined));
		load();
	}
	/** Shows an event at another time, before it is saved there. */
	function put(e: CalEvent, start: Date, end: Date, allDay = e.allDay) {
		events = events.map((x) => (x.id === e.id && x.occurrence === e.occurrence ? { ...x, allDay, start: start.toISOString(), end: end.toISOString() } : x));
	}

	// Drawing a new event over free time.
	let drawn = $state<{ day: number; from: number; to: number } | null>(null);
	const quarter = (n: number, d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate(), 0, n * 15);
	function draw(ev: PointerEvent, d: Date) {
		if (ev.button !== 0 || ev.pointerType === 'touch' || ev.target !== ev.currentTarget) return;
		const top = (ev.currentTarget as HTMLElement).getBoundingClientRect().top;
		const scroll = grid?.scrollTop ?? 0;
		const at = (y: number) => Math.max(0, Math.min(96, (y - top + (grid?.scrollTop ?? 0) - scroll) / QUARTER));
		const first = Math.floor(at(ev.clientY));
		const y0 = ev.clientY;
		moved = false;
		const onmove = (m: PointerEvent) => {
			if (!moved && Math.abs(m.clientY - y0) < 6) return;
			moved = true;
			const y = at(m.clientY);
			drawn = y >= first ? { day: +d, from: first, to: Math.max(first + 1, Math.ceil(y)) } : { day: +d, from: Math.floor(y), to: first + 1 };
		};
		const onup = (u: PointerEvent) => {
			removeEventListener('pointermove', onmove);
			removeEventListener('pointerup', onup);
			removeEventListener('pointercancel', onup);
			const x = drawn;
			drawn = null;
			setTimeout(() => (moved = false));
			if (x && u.type === 'pointerup') create(quarter(x.from, d), false, quarter(x.to, d));
		};
		addEventListener('pointermove', onmove);
		addEventListener('pointerup', onup);
		addEventListener('pointercancel', onup);
		escapable(onup);
	}

	// Dragging to another day of the month.
	let carried = $state<{ e: CalEvent | Task; from: number; over: number; copy: boolean; /** Over the hours, where it begins there. */ at?: Date; /** From the hours, to be all day. */ whole?: boolean } | null>(null);
	const under = (m: PointerEvent, what: string) => document.elementsFromPoint(m.clientX, m.clientY).find((x): x is HTMLElement => x.matches(what));
	const isCarried = (e: CalEvent) => !!carried && !carried.copy && (carried.e === e || ('start' in carried.e && picks.has(keyOf(carried.e)) && picks.has(keyOf(e))));
	function carry(ev: PointerEvent, e: CalEvent | Task, d: Date) {
		const task = !('start' in e);
		if (ev.button !== 0 || ev.pointerType === 'touch' || (!task && !mayMove(e))) return;
		const x0 = ev.clientX, y0 = ev.clientY;
		moved = false;
		const onmove = (m: PointerEvent) => {
			if (!moved && Math.hypot(m.clientX - x0, m.clientY - y0) < 5) return;
			moved = true;
			const cell = under(m, '.mday, .allday, .col');
			const over = cell ? Number(cell.dataset.day) : (carried?.over ?? +d);
			// One of all days gets hours in the grid; several together, or one
			// with hours that takes more than a day, go by days.
			const hours = !task && e.allDay && cell?.matches('.col') && withPicked(e).length < 2;
			const at = cell && hours ? quarter(Math.max(0, Math.min(95, Math.floor((m.clientY - cell.getBoundingClientRect().top) / QUARTER))), new Date(over)) : undefined;
			carried = { e, from: +d, over, copy: !task && copies(m), at };
		};
		const onup = (u: PointerEvent) => {
			removeEventListener('pointermove', onmove);
			removeEventListener('pointerup', onup);
			removeEventListener('pointercancel', onup);
			const c = carried;
			carried = null;
			setTimeout(() => (moved = false));
			const days = c ? Math.round((c.over - c.from) / 864e5) : 0;
			if (c?.at && !task && u.type === 'pointerup') return void (c.copy ? copyTo : move)(e, c.at, usualEnd(c.at), false);
			if (!days || u.type !== 'pointerup') return;
			if (task) void store.saveTask(e, { due: ymd(addDays(d, days)) + 'T00:00:00Z' });
			else if (withPicked(e).length > 1) void shiftAll(picked, { days, ms: 0 }, c!.copy);
			else void (c!.copy ? copyTo : move)(e, addDays(new Date(e.start), days), addDays(new Date(e.end), days));
		};
		addEventListener('pointermove', onmove);
		addEventListener('pointerup', onup);
		addEventListener('pointercancel', onup);
		escapable(onup);
	}

	/** An end of a bar, drawn to another day: it begins or ends there. */
	function stretch(ev: PointerEvent, e: CalEvent, side: 'start' | 'end') {
		ev.stopPropagation();
		if (ev.button !== 0 || ev.pointerType === 'touch' || !mayMove(e)) return;
		ev.preventDefault();
		const s0 = new Date(e.start), e0 = new Date(e.end);
		let s = s0, en = e0;
		moved = false;
		const onmove = (m: PointerEvent) => {
			const cell = under(m, '.mday, .allday, .col');
			if (!cell) return;
			const day = new Date(Number(cell.dataset.day));
			const on = (d: Date, clock: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate(), clock.getHours(), clock.getMinutes());
			let [a, b] = [s0, e0];
			if (side === 'start') a = on(day, s0);
			else b = e.allDay ? addDays(day, 1) : on(day, e0);
			// Never before it begins: a day is the least, or what the hours leave.
			if (b <= a) side === 'start' ? (a = e.allDay ? addDays(e0, -1) : on(addDays(e0, a.getHours() * 60 + a.getMinutes() < e0.getHours() * 60 + e0.getMinutes() ? 0 : -1), s0)) : (b = e.allDay ? addDays(startOfDay(s0), 1) : on(addDays(s0, e0.getHours() * 60 + e0.getMinutes() > s0.getHours() * 60 + s0.getMinutes() ? 0 : 1), e0));
			if (+a === +s && +b === +en) return;
			moved = true;
			put(e, (s = a), (en = b));
		};
		const onup = (u: PointerEvent) => {
			removeEventListener('pointermove', onmove);
			removeEventListener('pointerup', onup);
			removeEventListener('pointercancel', onup);
			setTimeout(() => (moved = false));
			const changed = +s !== +s0 || +en !== +e0;
			if (changed) put(e, s0, e0); // a series asks first
			if (changed && u.type === 'pointerup') void move(e, s, en);
		};
		addEventListener('pointermove', onmove);
		addEventListener('pointerup', onup);
		addEventListener('pointercancel', onup);
		escapable(onup);
	}

	async function remove(e: CalEvent) {
		if (readonly(e)) return;
		const s = making(e);
		if (s) {
			// Gone from view at once, and from the server once it is there.
			const gone = [uidAt(e), uidAt(s.first ?? e)];
			unwanted = [...unwanted, ...gone];
			if (s.first) wanted.delete(s.first);
			const real = await ready(s);
			if (real) void remove(real);
			unwanted = unwanted.filter((x) => !gone.includes(x));
			return;
		}
		const scope = e.occurrence ? await askScope('delete') : '';
		if (scope === null) return;
		editing = peek = null;
		store.removeEvent(e, scope);
	}
	/** The event the editor is open for. */
	let edited = $state.raw<CalEvent | null>(null);
	function editPeeked() {
		if (peek) editThis(peek.e);
	}
	function editThis(e: CalEvent) {
		if (readonly(e)) return;
		edited = e;
		edit(toEdit(e));
		peek = null;
	}

	/** Shortcuts, as in Gmail's calendar. */
	function keys(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			if (asking) asking.done(null);
			else if (editing) closeEditor();
			else if (peek) peek = null;
			else if (!unpick()) dayOpen = null;
			return;
		}
		if (editing || asking) return;
		const at = peek;
		const map: Record<string, () => unknown> = {
			t: () => go(new Date()),
			j: () => step(1),
			n: () => step(1),
			ArrowRight: () => step(1),
			k: () => step(-1),
			p: () => step(-1),
			ArrowLeft: () => step(-1),
			d: () => show('day'),
			x: () => show('work'),
			w: () => show('week'),
			m: () => show('month'),
			y: () => show('year'),
			a: () => show('agenda'),
			c: () => create(nextFree()),
			'/': () => searchInput?.focus(),
			z: () => {
				const undo = store.toast?.undo;
				store.toast = null;
				undo?.();
			}
		};
		if (at) Object.assign(map, { e: editPeeked, Delete: () => remove(at.e), Backspace: () => remove(at.e) });
		else if (picked.length) Object.assign(map, { Delete: () => removeAll(picked), Backspace: () => removeAll(picked) });
		const key = plainKey(store.prefs.keys, e.key, 'calendar');
		const fn = map[key];
		if (!fn) return;
		e.preventDefault();
		if (key !== 'e' && e.key !== 'Delete' && e.key !== 'Backspace') peek = null;
		fn();
	}
	onMount(() => {
		store.calKeys = keys;
		const tick = setInterval(() => (now = new Date()), 30_000);
		return () => {
			clearInterval(tick);
			if (store.calKeys === keys) store.calKeys = null;
		};
	});
	/** The next full hour today, or ten o'clock on the day shown. */
	function nextFree() {
		const n = new Date();
		if (sameDay(cursor, n) && n.getHours() < 23) return new Date(n.getFullYear(), n.getMonth(), n.getDate(), n.getHours() + 1);
		return new Date(cursor.getFullYear(), cursor.getMonth(), cursor.getDate(), 10);
	}

	// I may change who is invited to my own events, not to someone else's
	// meeting or in a calendar shared with me.
	function mayInvite(ed: Edit) {
		const c = calOf(ed.calendar);
		if (!c || c.shared) return false;
		return !ed.organizer || ed.organizer.email.toLowerCase() === c.email.toLowerCase();
	}
	// My place on someone else's invitation, to answer it from here.
	const myAddresses = (calendar: string) => new Set([calOf(calendar)?.email, ...store.accounts.map((a) => a.email)].filter(Boolean).map((e) => e!.toLowerCase()));
	function myAttendee(ed: Edit) {
		const mine = myAddresses(ed.calendar);
		return ed.attendees.find((a) => mine.has(a.email.toLowerCase()));
	}
	let answering = $state(false);
	async function answer(e: CalEvent, status: 'accepted' | 'tentative' | 'declined', other?: Proposal, note = '') {
		answering = true;
		// Where this event shows now: another may be open once it's answered.
		const mine = [peek && toEdit(peek.e), editing].flatMap((ed) => (ed && ed.id === e.id && (ed.occurrence ?? '') === (e.occurrence ?? '') ? (myAttendee(ed) ?? []) : []));
		// And in the grid.
		const me = myAddresses(e.calendar);
		for (const x of events) if (x.id === e.id) mine.push(...(x.attendees ?? []).filter((a) => me.has(a.email.toLowerCase()) && !mine.includes(a)));
		const was = mine.map((me) => me.status);
		const show = (to: (string | undefined)[]) => mine.forEach((me, i) => (me.status = to[i]));
		if (!other) show(mine.map(() => status.toUpperCase()));
		const ok = await store.answerEvent(e.id, status, other, note);
		if (ok) {
			show(mine.map(() => status.toUpperCase()));
			load();
		} else show(was);
		answering = false;
		return ok;
	}
	let meeting = $state(false);
	async function addMeeting(room = '') {
		if (!editing) return;
		const ed = editing;
		meeting = true;
		const m = await store.meeting({ calendar: ed.calendar, uid: ed.uid, title: ed.title, start: startOf(ed).toISOString(), end: endOf(ed).toISOString(), attendees: ed.attendees.filter((a) => !a.kind).map((a) => a.email), room: room || undefined });
		meeting = false;
		if (!m || editing !== ed) return;
		ed.url = m.callUrl;
		// Apps that don't show the event's link still find it in the text.
		const line = `${t('cal.videoCall')}: ${m.callUrl}`;
		if (!ed.description.includes(m.callUrl)) ed.description = ed.description ? `${ed.description}\n\n${line}` : line;
	}
	function removeMeeting() {
		if (!editing) return;
		const url = editing.url;
		editing.url = '';
		editing.description = editing.description
			.split('\n')
			.filter((l) => !l.includes(url))
			.join('\n')
			.trim();
	}

	const startOf = (ed: Edit) => (ed.allDay ? new Date(`${ed.date}T00:00`) : new Date(`${ed.date}T${ed.start}`));
	const endOf = (ed: Edit) => (ed.allDay ? addDays(new Date(`${ed.endDate}T00:00`), 1) : new Date(`${ed.endDate}T${ed.end}`));

	// At once: a frame later it could take the focus back from another field.
	const focus = (el: HTMLInputElement) => el.focus();
	const calOf = (id: string) => store.calendars.find((c) => c.id === id);
	let now = $state(new Date());
	const today = $derived(startOfDay(now));
	const hours = Array.from({ length: 24 }, (_, h) => h);
	const hourLabel = (h: number) => fmt(wholeHour(), new Date(2000, 0, 1, h));
	// A second time zone beside the hours, as Outlook shows: what o'clock it
	// is there at each of the shown day's hours here.
	const zone2 = $derived(store.prefs.zone2 || '');
	function zoneLabel(h: number): string {
		const at = new Date(cursor.getFullYear(), cursor.getMonth(), cursor.getDate(), h);
		try {
			// Whole hours as the column beside it shows them; minutes only where
			// the zone is off by a half or quarter hour (India, Nepal).
			const min = new Intl.DateTimeFormat('en', { minute: 'numeric', timeZone: zone2 }).format(at);
			return new Intl.DateTimeFormat(locale(), { ...wholeHour(), ...(Number(min) ? { minute: '2-digit' } : {}), timeZone: zone2 }).format(at);
		} catch {
			return '';
		}
	}
	const zoneName = $derived.by(() => {
		if (!zone2) return '';
		try {
			const p = new Intl.DateTimeFormat(i18n.locale, { timeZone: zone2, timeZoneName: 'short' }).formatToParts(cursor);
			return p.find((x) => x.type === 'timeZoneName')?.value ?? zone2;
		} catch {
			return zone2;
		}
	});
	const hereName = $derived(new Intl.DateTimeFormat(i18n.locale, { timeZoneName: 'short' }).formatToParts(cursor).find((x) => x.type === 'timeZoneName')?.value ?? '');
</script>

{#snippet taskChip(x: Task, d: Date)}
	<div class={['chip-task', { done: x.done, carried: carried?.e === x }]}>
		<button role="checkbox" aria-checked={x.done} aria-label={t('m.tk.done')} onclick={() => store.checkTask(x)}><Icon name={x.done ? 'checkSquare' : 'square'} size={14} /></button>
		<button class="tname" title={x.title} onpointerdown={(ev) => carry(ev, x, d)} onclick={() => openTask(x)}>{x.title}</button>
	</div>
{/snippet}

{#snippet holiday(name: string)}
	<div class="chip-ev cake hol" title="{t('cal.hol.one')}: {name}" data-testid="cal-holiday"><Icon name="flag" size={14} /><span>{name}</span></div>
{/snippet}

{#snippet cake(b: { c: Contact; age?: number })}
	{const text = $derived(b.age ? t('cal.turns', { name: b.c.name || b.c.email, n: b.age }) : b.c.name || b.c.email)}
	<button class="chip-ev cake" title="{t('acc.c.birthday')}: {text}" onclick={() => store.showContacts(b.c.email)} data-testid="cal-birthday"><Icon name="cake" size={14} /><span>{text}</span></button>
{/snippet}

{#snippet lock(e: CalEvent)}{#if e.private}<span class="lock" title={t('cal.private')}><Icon name="lock" size={11} /></span>{/if}{#if e.focus}<span class="lock" title={t('cal.show.focus')}><Icon name="moon" size={11} /></span>{/if}{/snippet}

{#snippet palette(own: string, usual: string | undefined, set: (c: string) => void)}
	<div class="ev-colors" role="radiogroup" aria-label={t('cal.color')} {@attach radios}>
		{#each own && own !== '-' && !(EVENT_COLORS as readonly string[]).includes(own) ? ['', own, ...EVENT_COLORS] : ['', ...EVENT_COLORS] as c (c)}
			{const label = $derived(!c ? t('cal.colors.usual') : (EVENT_COLORS as readonly string[]).includes(c) ? t(`cal.colors.${c}` as MessageKey) : c)}
			<button type="button" class={{ usual: !c }} role="radio" aria-checked={own === c} aria-label={label} title={label} style:--c={c || usual} onclick={() => set(c)}>{#if own === c}<Icon name="check" size={12} />{/if}</button>
		{/each}
	</div>
{/snippet}

{#snippet rest(d: Date, i: number)}
	{#if cells[i]?.more}<button class="more-ev" data-n={cells[i].more} aria-haspopup="dialog" onclick={(ev) => (dayOpen = { d, at: ev.currentTarget.parentElement!.getBoundingClientRect() })}>{t('cal.more', { n: cells[i].more })}</button>{/if}
{/snippet}

{#snippet line(x: Line, d: Date)}
	{#if !x || 'held' in x}
		<div class="gap"></div>
	{:else if 'bar' in x}
		{const { e, span, before, after } = $derived(x.bar)}
		<button class={['chip-ev solid bar', look(e), { before, after, carried: isCarried(e) }]} style:--c={e.color} style:--span={span} onpointerdown={(ev) => carry(ev, e, heldDay(ev, d, span))} onclick={(ev) => open(e, ev)} {@attach acts(e)} title={tip(e)}>{#if !e.allDay && !before}<i>{time(new Date(e.start))}</i>{/if}{@render lock(e)}{e.title || t('cal.untitled')}{#if mayMove(e)}{#if !before}<span class="bar-end" aria-hidden="true" onpointerdown={(ev) => stretch(ev, e, 'start')}></span>{/if}{#if !after}<span class="bar-end last" aria-hidden="true" onpointerdown={(ev) => stretch(ev, e, 'end')}></span>{/if}{/if}</button>
	{:else if 'holiday' in x}
		{@render holiday(x.holiday)}
	{:else if 'cake' in x}
		{@render cake(x.cake)}
	{:else if 'task' in x}
		{@render taskChip(x.task, d)}
	{:else}
		<button class={['chip-ev', look(x.e), { carried: isCarried(x.e) }]} style:--c={x.e.color} onpointerdown={(ev) => carry(ev, x.e, d)} onclick={(ev) => open(x.e, ev)} {@attach acts(x.e)} title={tip(x.e)}><i>{time(new Date(x.e.start))}</i>{@render lock(x.e)}{x.e.title || t('cal.untitled')}</button>
	{/if}
{/snippet}

{#if printing}
	{const grid = $derived(view === 'month' || view === 'week' || view === 'work')}
	<CalendarPrint {title} columns={grid ? (view === 'work' ? days.length : view === 'month' ? perRow : 7) : 1} month={view === 'month' ? cursor.getMonth() : undefined} weeks={weekStart === 1} days={days.map((d) => ({ d, events: on(d), tasks: tasksOn(d), birthdays: birthdays(d), holidays: holidays(d) }))} />
{/if}

<svelte:window onkeydown={clipKeys} onpointerdowncapture={() => (wasOpen = peek?.e)} onclickcapture={through} onpointermove={(e) => (pointer = { x: e.clientX, y: e.clientY })} />

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section
	class="pane cal"
	aria-label={t('cal.title')}
	oncontextmenu={onFree}
	ondragover={(e) => files(e) && (e.preventDefault(), (dropping = true))}
	ondragleave={(e) => !e.currentTarget.contains(e.relatedTarget as Node) && (dropping = false)}
	ondrop={dropped}
>
	{#if dropping}<div class="drop"><Icon name="calendar" size={28} /><b>{t('cal.import.drop')}</b></div>{/if}
	{#if placing}{#key placing}<Workplace {store} {days} day={placing.day} {places} at={placing.at} onclose={() => (placing = null)} />{/key}{/if}
	<div class="cal-head">
		<button class="btn sm" onclick={() => go(new Date())}>{t('cal.today')}</button>
		<button class="tb" onclick={() => step(-1)} title={t('cal.prev')} aria-label={t('cal.prev')}><Icon name="back" /></button>
		<button class="tb flip" onclick={() => step(1)} title={t('cal.next')} aria-label={t('cal.next')}><Icon name="back" /></button>
		<h2 aria-label={title}>{#if view === 'day'}<span class="t-long">{title}</span><span class="t-short">{fmt({ weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' }, cursor)}</span>{:else}{title}{/if}</h2>
		{#if weekStart === 1 && view !== 'month' && view !== 'year' && view !== 'agenda'}<span class="week-no">{t('cal.weekNo', { n: weekNumber(range.from) })}</span>{/if}
		{#if loading}<span class="spinner"></span>{/if}
		<span class="spacer"></span>
		<label class="cal-search">
			<Icon name="search" size={15} />
			<input bind:this={searchInput} bind:value={query} type="search" placeholder={t('m.h.search')} title={t('cal.search')} aria-label={t('cal.search')} onfocus={ensurePool} onkeydown={(e) => e.key === 'Escape' && ((query = ''), searchInput?.blur())} data-testid="cal-search" />
		</label>
		<div class="views" role="radiogroup" aria-label={t('cal.view')}>
			{#each VIEWS as v (v)}
				<button class={{ on: view === v }} role="radio" aria-checked={view === v} onclick={() => show(v)}>{t(`cal.${v}` as MessageKey)}</button>
			{/each}
		</div>
		<select class="view-pick" aria-label={t('cal.view')} value={view} onchange={(e) => show(e.currentTarget.value as View)}>
			{#each VIEWS as v (v)}<option value={v}>{t(`cal.${v}` as MessageKey)}</option>{/each}
		</select>
		<button class="tb print-cal" onclick={() => window.print()} title={t('cal.print')} aria-label={t('cal.print')}><Icon name="printer" /></button>
		<button class="btn primary sm new-ev" title={t('cal.new')} aria-label={t('cal.new')} onclick={() => create(nextFree())}><Icon name="plus" size={16} /><span>{t('cal.new')}</span></button>
	</div>

	{#if failed}<div class="list-error" role="alert"><Icon name="alert" size={16} /><span>{failed}</span><button class="btn sm" onclick={() => load()}>{t('m.net.retry')}</button></div>{/if}
	{#if query.trim()}
		<div class="agenda" data-testid="cal-results">
			{#if searching || !pool}
				<div class="cal-empty"><span class="spinner"></span></div>
			{:else if !results.length}
				<div class="cal-empty"><Icon name="search" size={28} /><b>{t('cal.noResults')}</b></div>
			{:else}
				{#each results as e (e.id + e.start)}
					{const d = $derived(new Date(e.start))}
					<div class={['aday', { today: sameDay(d, today), past: +new Date(e.end) < Date.now() }]}>
						<div class="adate"><b>{d.getDate()}</b><span>{fmt({ weekday: 'short', month: 'short', ...(d.getFullYear() !== today.getFullYear() ? { year: 'numeric' } : {}) }, d)}</span></div>
						<div class="alist">
							<button class="aev" style:--c={e.color} onclick={(ev) => openFound(e, ev)} {@attach acts(e)}>
								<span class="dot"></span>
								<span class="atime">{e.allDay ? t('cal.allDay') : `${time(d)} – ${long(e) ? fmt({ weekday: 'short', hour: 'numeric', minute: '2-digit' }, new Date(e.end)) : time(new Date(e.end))}`}</span>
								<b>{e.title || t('cal.untitled')}</b>{#if e.repeat}<span class="aloc" title={t('cal.repeats')}><Icon name="refresh" size={13} /></span>{/if}{#if e.location}<span class="aloc">{e.location}</span>{/if}
							</button>
						</div>
					</div>
				{/each}
			{/if}
		</div>
	{:else if !store.calendars.length && !loading}
		<div class="cal-empty"><Icon name="clock" size={28} /><b>{t('cal.none')}</b><span>{t('cal.noneSub')}</span></div>
	{:else if view === 'month'}
		<div class="month" style:--n={perRow} bind:clientHeight={monthH}>
			{#each days.slice(0, perRow) as d (+d)}<div class="dow">{fmt({ weekday: 'short' }, d)}</div>{/each}
			{#each days as d, i (+d)}
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
				<div class={['mday', { other: d.getMonth() !== cursor.getMonth(), today: sameDay(d, today), over: carried?.over === +d }]} data-day={+d} onclick={(ev) => ev.target === ev.currentTarget && unpick()} ondblclick={(ev) => ev.target === ev.currentTarget && create(new Date(d.getFullYear(), d.getMonth(), d.getDate(), 9))}>
					<button class="dnum" onclick={() => show('day', d)}>{d.getDate()}</button>
					{const p = $derived(places.get(ymd(d)))}
					{#if p}<span class="wp-m" title={`${t('cal.wp.title')}: ${placeName(p)}`}><Icon name={WORK_ICONS[p.place!]} size={13} /><span class="sr">{placeName(p)}</span></span>{/if}
					{#if weekStart === 1 && i % perRow === 0}<button class="wk" title={t('cal.weekNo', { n: weekNumber(d) })} onclick={() => show('week', d)} aria-label={t('cal.weekShort', { n: weekNumber(d) })}><span class="wk-long">{t('cal.weekShort', { n: weekNumber(d) })}</span><span class="wk-n">{weekNumber(d)}</span></button>{/if}
					{#each cells[i]?.list ?? [] as x, n (n)}{@render line(x, d)}{/each}
					{@render rest(d, i)}
				</div>
			{/each}
		</div>
	{:else if view === 'year'}
		<CalendarYear year={cursor.getFullYear()} {busy} onday={(d) => show('day', d)} onmonth={(d) => show('month', d)} />
	{:else if view === 'agenda'}
		<div class="agenda">
			{#each days as d (+d)}
				{const list = $derived(on(d))}
				{const todo = $derived(tasksOn(d))}
				{const cakes = $derived(birthdays(d))}
				{const off = $derived(holidays(d))}
				{#if list.length || todo.length || cakes.length || off.length}
					<div class={['aday', { today: sameDay(d, today) }]}>
						<div class="adate"><b>{d.getDate()}</b><span>{fmt({ weekday: 'short', month: 'short' }, d)}</span></div>
						<div class="alist">
							{#each off as h (h)}{@render holiday(h)}{/each}
							{#each cakes as b (b.c.email)}{@render cake(b)}{/each}
							{#each list as e (e.id + e.start)}
								<button class={['aev', look(e)]} title={tip(e)} style:--c={e.color} onclick={(ev) => open(e, ev)} {@attach acts(e)}>
									<span class="dot"></span>
									<span class="atime">{when(e, d)}</span>
									<b>{@render lock(e)}{e.title || t('cal.untitled')}</b>{#if e.location}<span class="aloc">{e.location}</span>{/if}
								</button>
							{/each}
							{#each todo as x (x.id)}{@render taskChip(x, d)}{/each}
						</div>
					</div>
				{/if}
			{:else}
				<div></div>
			{/each}
			{#if !shown.length && !days.some((d) => tasksOn(d).length || birthdays(d).length || holidays(d).length) && !loading}<div class="cal-empty"><b>{t('cal.nothing')}</b></div>{/if}
		</div>
	{:else}
		<div class={['tgrid-head', { zones: zone2 }]} style:--n={days.length}>
			<div class="gutter">{#if mayPlace}<button class="tb wp-set" title={t('cal.wp.title')} aria-label={t('cal.wp.title')} aria-haspopup="dialog" aria-expanded={!!placing} onclick={(ev) => (placing = placing ? null : { day: days.find((d) => sameDay(d, today)) ?? days[0], at: ev.currentTarget })} data-testid="workplace-set"><Icon name="building" size={17} /></button>{/if}{#if zone2}<span class="zn" title={zone2.replaceAll('_', ' ')}>{zoneName}</span><span class="zn">{hereName}</span>{/if}</div>
			{#each days as d (+d)}
				<button class={['th', { today: sameDay(d, today) }]} onclick={() => show('day', d)}><span>{fmt({ weekday: 'short' }, d)}</span><b>{d.getDate()}</b></button>
			{/each}
			{#if days.some((d) => places.has(ymd(d)))}
				<div class="gutter"></div>
				{#each days as d (+d)}
					{const p = $derived(places.get(ymd(d)))}
					<div class="wp-cell">{#if p}<button class="wp" title={`${t('cal.wp.title')}: ${placeName(p)}`} aria-label={`${t('cal.wp.title')}, ${fmt({ weekday: 'long' }, d)}: ${placeName(p)}`} aria-haspopup="dialog" onclick={(ev) => (placing = { day: d, at: ev.currentTarget })}><Icon name={WORK_ICONS[p.place!]} size={13} /><span>{placeName(p)}</span></button>{/if}</div>
				{/each}
			{/if}
			<div class="gutter allday-label">{t('cal.allDay')}</div>
			{#each days as d, i (+d)}
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
				<div class={['allday', { over: carried?.over === +d && !carried.at }]} data-day={+d} onclick={(ev) => ev.target === ev.currentTarget && !unpick() && create(d, true)}>
					{#each cells[i]?.list ?? [] as x, n (n)}{@render line(x, d)}{/each}
					{@render rest(d, i)}
				</div>
			{/each}
		</div>
		<div class={['tgrid', { zones: zone2 }]} bind:this={grid} bind:clientWidth={gridW} style:--n={days.length} style:--hour="{HOUR}px">
			<div class="gutter" data-testid="cal-gutter">
				{#each hours as h (h)}<div class="hl">{#if zone2}<span class="z2">{h ? zoneLabel(h) : ''}</span>{/if}<span>{h ? hourLabel(h) : ''}</span></div>{/each}
			</div>
			{#each days as d (+d)}
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
				<div class={['col', { today: sameDay(d, today) }]} data-day={+d} style:--ws={worked(d) ? (store.prefs.workStart ?? 9) : 24} style:--we={worked(d) ? (store.prefs.workEnd ?? 17) : 24} onpointerdown={(ev) => draw(ev, d)} onclick={(e) => { if (e.target === e.currentTarget && !moved && !unpick()) create(quarter(Math.floor(e.offsetY / (HOUR / 2)) * 2, d)); }}>
					{#if drawn?.day === +d}<div class="drawn" style:top="{drawn.from * QUARTER}px" style:height="{(drawn.to - drawn.from) * QUARTER}px">{time(quarter(drawn.from, d))} – {time(quarter(drawn.to, d))}</div>{/if}
					{#if carried?.at && carried.over === +d && 'start' in carried.e}{const from = $derived((carried.at.getHours() + carried.at.getMinutes() / 60) * HOUR)}<div class="drawn" style:top="{from}px" style:height="{((+usualEnd(carried.at) - +carried.at) / 3600e3) * HOUR}px">{carried.e.title || t('cal.untitled')}<br />{time(carried.at)} – {time(usualEnd(carried.at))}</div>{/if}
					{#each layoutDay(d) as p (p.e.id + p.e.start)}
						{#if p.rest}
							<button class="ev-rest" title={p.rest.map((e) => `${time(new Date(e.start))} ${e.title || t('cal.untitled')}`).join('\n')} aria-label={t('cal.more', { n: p.rest.length })} aria-haspopup="dialog" style:top="{p.top}px" style:height="{p.height}px" style:left="calc({(p.col / p.cols) * 100}% + 2px)" style:width="calc({(1 / p.cols) * 100}% - 4px)" onclick={(ev) => (dayOpen = { d, at: ev.currentTarget.getBoundingClientRect() })}>+{p.rest.length}</button>
						{:else}
						{const key = $derived(p.e.id + p.e.start)}
						{const g = $derived(drag && (drag.key === key || (drag.all && picks.has(keyOf(p.e)))) ? drag : null)}
						{const movable = $derived(mayMove(p.e))}
						{#if g?.copy}<div class={['ev', look(p.e)]} aria-hidden="true" style:--c={p.e.color} style:top="{p.top}px" style:height="{p.height}px" style:left="calc({(p.col / p.cols) * 100}% + 2px)" style:width="calc({(p.span / p.cols) * 100}% - 4px)"><b>{p.e.title || t('cal.untitled')}</b><span>{time(new Date(p.e.start))}</span></div>{/if}
						<button
							title={tip(p.e)}
							class={['ev', look(p.e), { movable, carried: isCarried(p.e), dragging: !!g, copying: g?.copy, short: p.height + (g?.dh ?? 0) < 36, tight: p.cols > 3 && view !== 'day' }]}
							style:--c={p.e.color}
							style:top="{p.top + (g?.dy ?? 0)}px"
							style:height="{Math.max(QUARTER, p.height + (g?.dh ?? 0))}px"
							style:left="calc({(p.col / p.cols) * 100}% + 2px)"
							style:width="calc({(p.span / p.cols) * 100}% - {p.cols > 3 && view !== 'day' ? 2 : 4}px)"
							style:translate={g?.px ? `${g.px}px 0` : undefined}
							onpointerdown={(ev) => grab(ev, p.e, key, '')}
							onclick={(ev) => open(p.e, ev)}
							{@attach acts(p.e)}
						>
							<b>{@render lock(p.e)}{p.e.title || t('cal.untitled')}</b><span>{g ? time(new Date(+new Date(p.e.start) + (g.dy / HOUR) * 3600e3)) + ' – ' + time(new Date(+new Date(p.e.end) + ((g.dy + g.dh) / HOUR) * 3600e3)) : time(new Date(p.e.start))}{p.e.location ? ' · ' + p.e.location : ''}</span>
							{#if movable}<span class="ev-resize" aria-hidden="true" onpointerdown={(ev) => (ev.stopPropagation(), grab(ev, p.e, key, 'end'))}></span>{#if p.height >= 30 && sameDay(new Date(p.e.start), d)}<span class="ev-resize first" aria-hidden="true" onpointerdown={(ev) => (ev.stopPropagation(), grab(ev, p.e, key, 'start'))}></span>{/if}{/if}
						</button>
						{/if}
					{/each}
					{#if sameDay(d, today)}<div class="now" style:top="{((+now - +d) / 3600e3) * HOUR}px"></div>{/if}
				</div>
			{/each}
		</div>
	{/if}
	{#if picked.length}
		<div class="picked-bar" role="toolbar" aria-label={t('cal.many.picked', { n: picked.length })} data-testid="picked-bar">
			<b>{t('cal.many.picked', { n: picked.length })}</b>
			{#if picked.some(mine)}<button class="tb" onclick={() => keep(picked, true)} title={t('cal.clip.cutIt')} aria-label={t('cal.clip.cutIt')}><Icon name="cut" size={18} /></button>{/if}
			<button class="tb" onclick={() => keep(picked, false)} title={t('cal.clip.copyIt')} aria-label={t('cal.clip.copyIt')}><Icon name="copy" size={18} /></button>
			{#if picked.some((e) => !readonly(e))}<button class="tb" onclick={() => removeAll(picked)} title={t('cal.delete')} aria-label={t('cal.delete')}><Icon name="trash" size={18} /></button>{/if}
			<button class="tb" onclick={unpick} title={t('acc.c.clear')} aria-label={t('acc.c.clear')}><Icon name="x" size={18} /></button>
		</div>
	{/if}
</section>

{#if editing}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="ev-scrim" onclick={closeEditor}></div>
	<div class="ev-dialog" role="dialog" tabindex="-1" aria-modal="true" aria-label={editing.id ? t('cal.edit') : t('cal.new')} {@attach modal}>
		<input class="ev-title" bind:value={editing.title} placeholder={t('cal.titlePlaceholder')} {@attach focus} onkeydown={(e) => e.key === 'Enter' && save()} />
		<div class="f"><Icon name="clock" size={18} /><div>
		<div class="ev-row">
			<span class="ev-when">
			<span class="ev-lbl" aria-hidden="true">{t('cal.starts')}</span>
			<input type="date" bind:value={() => editing!.date, (date) => setStart({ date })} aria-label={t('cal.starts')} />
			{#if !editing.allDay}<input type="time" bind:value={() => editing!.start, (start) => setStart({ start })} aria-label={t('cal.startTime')} {@attach timeList()} />{/if}
			</span>
			<span class="ev-dash">–</span>
			<span class="ev-when">
			<span class="ev-lbl" aria-hidden="true">{t('cal.ends')}</span>
			<input type="date" bind:value={editing.endDate} min={editing.date} aria-label={t('cal.ends')} />
			{#if !editing.allDay}<input type="time" bind:value={editing.end} aria-label={t('cal.endTime')} {@attach timeList(() => (editing?.endDate === editing?.date ? editing?.start : undefined))} />{/if}
			</span>
		</div>
		<div class="ev-row">
			<label class="check"><input type="checkbox" bind:checked={() => editing!.allDay, setAllDay} />{t('cal.allDay')}</label>
			<select value={editing.repeat === 'custom' ? (editing.rule ? 'rule' : 'kept') : editing.repeat} onchange={(e) => setRepeat(e.currentTarget.value)} disabled={editing.exception} aria-label={t('cal.repeat')}>
				<option value="">{t('cal.once')}</option>
				{#each ['daily', 'weekly', 'monthly', 'yearly'] as r (r)}<option value={r}>{t(`cal.r.${r}` as MessageKey)}</option>{/each}
				<option value="rule">{t('cal.r.choose')}</option>
				{#if editing.repeat === 'custom' && !editing.rule}<option value="kept">{t('cal.r.custom')}</option>{/if}
			</select>
		</div>
		{#if editing.repeat === 'custom' && editing.rule && !editing.exception}<RepeatEditor bind:rule={editing.rule} start={startOf(editing)} />{/if}
		{#if editing.exception}<p class="ev-note">{t('cal.exception')}</p>{/if}
		</div></div>
		{#if mayInvite(editing) || editing.attendees.length || editing.organizer}
		<div class="f"><Icon name="users" size={18} /><div>
		{#if editing.organizer && !mayInvite(editing)}
			<div class="people"><div><b>{t('cal.organizer')}</b> {editing.organizer.name || editing.organizer.email}</div></div>
			{const me = $derived(myAttendee(editing))}
			{#if me && editing.id}
				<div class="ev-answer" data-testid="ev-answer">
					<span>{t('cal.going')}</span>
					{#each [['accepted', 'cal.accept', 'ACCEPTED'], ['tentative', 'cal.maybe', 'TENTATIVE'], ['declined', 'cal.decline', 'DECLINED']] as const as [s, label, code] (s)}
						<button class={['btn sm', { primary: me.status === code }]} disabled={answering} onclick={() => edited && answer(edited, s)}>{t(label)}</button>
					{/each}
				</div>
			{/if}
		{/if}
		{#if mayInvite(editing) || editing.attendees.length}
			<EventPeople {store} calendar={editing.calendar} start={startOf(editing)} end={endOf(editing)} allDay={editing.allDay} bind:attendees={editing.attendees} editable={mayInvite(editing)} was={editing.id && edited ? { start: new Date(edited.start), end: new Date(edited.end) } : undefined} onpick={(d) => setStart({ date: ymd(d), start: hm(d) })} />
		{/if}
		</div></div>
		{/if}
		<div class="f"><Icon name="pin" size={18} /><div>
		<PlaceField {store} bind:value={editing.location} guests={editing.attendees.map((a) => a.email)} />
		</div></div>
		{#if editing.url || (calOf(editing.calendar)?.meetings && mayInvite(editing))}
		<div class="f"><Icon name="video" size={18} /><div>
		{#if editing.url}
			<div class="ev-call">
				<a href={editing.url} target="_blank" rel="noopener noreferrer">{editing.url.includes('://chat.') ? t('cal.videoCall') : editing.url}</a>
				<span class="spacer"></span>
				<a class="btn sm" href={editing.url} target="_blank" rel="noopener noreferrer">{t('cal.join')}</a>
				{#if mayInvite(editing)}<button type="button" class="tb" onclick={removeMeeting} title={t('cal.removeCall')} aria-label={t('cal.removeCall')}><Icon name="x" size={14} /></button>{/if}
			</div>
		{:else if calOf(editing.calendar)?.meetings && mayInvite(editing)}
			<button type="button" class="btn ev-addcall" onclick={() => addMeeting()} disabled={meeting}>{t('cal.addCall')}</button>
		{/if}
		</div></div>
		{/if}
		<div class="f"><Icon name="bell" size={18} /><div>
		<div class="ev-row">
			<select bind:value={editing.reminder} aria-label={t('cal.reminder')} data-testid="ev-reminder">
				<option value={-1}>{t('cal.noReminder')}</option>
				{#each REMINDERS as m (m)}<option value={m}>{reminderText(m)}</option>{/each}
				{#if editing.reminder >= 0 && !REMINDERS.includes(editing.reminder)}<option value={editing.reminder}>{reminderText(editing.reminder)}</option>{/if}
			</select>
		</div>
		</div></div>
		<div class="f"><Icon name="list" size={18} /><div>
		<textarea bind:value={editing.description} rows="3" placeholder={t('cal.description')}></textarea>
		</div></div>
		<div class="f"><Icon name="clip" size={18} /><div>
		<EventFiles bind:this={fileField} {store} bind:files={editing.files} event={editing.id} editable />
		</div></div>
		<div class="f"><span class="ev-cal" style:--c={editing.tint || calOf(editing.calendar)?.color}></span><div>
		<div class="ev-row">
			<select class="ev-in" bind:value={editing.calendar} disabled={!!editing.id} aria-label={t('cal.calendar')}>
				{#each store.calendars as c (c.id)}<option value={c.id}>{c.name} · {c.email}</option>{/each}
			</select>
			<select value={editing.away ? 'away' : editing.focus ? 'focus' : (editing.show ?? 'busy')} onchange={(e) => setShow(e.currentTarget.value)} aria-label={t('cal.show.label')} title={t('cal.show.label')} data-testid="ev-show">
				{#each ['busy', 'free', 'focus', 'away'] as const as s (s)}{#if s !== 'focus' || (!editing.allDay && !calOf(editing.calendar)?.shared) || editing.focus}<option value={s}>{t(`cal.show.${s}`)}</option>{/if}{/each}
			</select>
			{#if !calOf(editing.calendar)?.shared}<label class="check" title={t('cal.privateHint')}><input type="checkbox" bind:checked={editing.private} />{t('cal.private')}</label>{/if}
		</div>
		{@render palette(editing.tint, calOf(editing.calendar)?.color, (c) => editing && (editing.tint = c))}
		{#if editing.focus}<p class="ev-note">{t('cal.focusNote')}</p>{/if}
		{#if editing.away}<p class="ev-note">{t(editing.private ? 'cal.awayPrivate' : 'cal.awayNote')}</p>{/if}
		</div></div>
		<div class="ev-foot">
			{#if editing.id}<button class="btn" onclick={() => edited && remove(edited)}><Icon name="trash" size={16} /><span>{t('cal.delete')}</span></button>{/if}
			{#if editing.id}<button class="btn" onclick={() => editing && duplicate(editing)} data-testid="ev-duplicate"><Icon name="copy" size={16} /><span>{t('cal.duplicate')}</span></button>{/if}
			<span class="spacer"></span>
			<button class="btn" onclick={() => (editing = null)}>{t('acc.box.cancel')}</button>
			<button class="btn primary" onclick={save} disabled={saving}>{t('acc.settings.save')}</button>
		</div>
	</div>
{/if}

{#if dayOpen}
	{const d = $derived(dayOpen.d)}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="day-scrim" onclick={() => (dayOpen = null)}></div>
	{#key +d}
		<div class="day-all" role="dialog" tabindex="-1" aria-label={fmt({ dateStyle: 'full' }, d)} {@attach overDay} data-testid="day-all">
			<div class="day-all-head">
				<button class={['day-all-date', { today: sameDay(d, today) }]} onclick={() => show('day', d)} title={t('cal.openDay')}><span>{fmt({ weekday: 'long' }, d)}</span><b>{fmt({ day: 'numeric', month: 'long' }, d)}</b></button>
				<button class="tb" onclick={() => (dayOpen = null)} aria-label={t('cal.share.close')}><Icon name="x" /></button>
			</div>
			<div class="alist">
				{#each holidays(d) as h (h)}{@render holiday(h)}{/each}
				{#each birthdays(d) as b (b.c.email)}{@render cake(b)}{/each}
				{#each on(d) as e (e.id + e.start)}
					<button class={['aev', look(e)]} title={tip(e)} style:--c={e.color} onclick={(ev) => open(e, ev)} {@attach acts(e)}>
						<span class="dot"></span><span class="atime">{when(e, d, true)}</span><b>{@render lock(e)}{e.title || t('cal.untitled')}</b>
					</button>
				{/each}
				{#each tasksOn(d) as x (x.id)}{@render taskChip(x, d)}{/each}
			</div>
		</div>
	{/key}
{/if}

{#if peek}
	{const e = $derived(peek.e)}
	<EventPeek
		{store}
		event={e}
		at={peek.at}
		calendar={calOf(e.calendar) ?? store.feeds.find((f) => f.id === e.calendar)}
		readonly={readonly(e)}
		mine={mayInvite(toEdit(e))}
		me={myAttendee(toEdit(e))}
		{answering}
		onanswer={(s, other, note) => answer(e, s, other, note)}
		onedit={editPeeked}
		onduplicate={() => duplicate(toEdit(e))}
		ondelete={() => remove(e)}
		onclose={() => (peek = null)}
	/>
{/if}

{#if menuFor && withPicked(menuFor.e).length > 1}
	{const m = $derived(menuFor)}
	{const tints = $derived(new Set(picked.map((e) => e.tint ?? '')))}
	<PointerMenu
		x={m.x}
		y={m.y}
		testid="events-menu"
		onclose={() => (menuFor = null)}
		items={[
			picked.some(mine) && { icon: 'cut', label: t('cal.clip.cutIt'), run: () => keep(picked, true) },
			{ icon: 'copy', label: t('cal.clip.copyIt'), run: () => keep(picked, false) },
			'line',
			picked.some((e) => !readonly(e)) && { icon: 'trash', label: t('cal.many.delete', { n: picked.length }), danger: true, run: () => removeAll(picked) }
		]}
		below={picked.some((e) => !readonly(e)) ? hues : undefined}
	/>
	{#snippet hues()}{@render palette(tints.size === 1 ? [...tints][0] : '-', calOf(m.e.calendar)?.color ?? 'var(--accent)', (c) => paintAll(picked, c))}{/snippet}
{:else if menuFor}
	{const m = $derived(menuFor)}
	{const me = $derived(myAttendee(toEdit(m.e)))}
	{const readOnly = $derived(readonly(m.e))}
	{const asked = $derived(!readOnly && !mayInvite(toEdit(m.e)) && !!me)}
	<PointerMenu
		x={m.x}
		y={m.y}
		testid="event-menu"
		onclose={() => (menuFor = null)}
		items={[
			asked && { icon: 'check', label: t('cal.accept'), run: () => answer(m.e, 'accepted') },
			asked && { icon: 'clock', label: t('cal.maybe'), run: () => answer(m.e, 'tentative') },
			asked && { icon: 'x', label: t('cal.decline'), run: () => answer(m.e, 'declined') },
			asked && 'line',
			!readOnly && { icon: 'edit', label: t('cal.edit'), run: () => editThis(m.e) },
			!readOnly && mayMove(m.e) && { icon: 'cut', label: t('cal.clip.cutIt'), run: () => keep([m.e], true) },
			!m.e.locked && { icon: 'copy', label: t('cal.clip.copyIt'), run: () => keep([m.e], false) },
			!m.e.locked && { icon: 'layers', label: readOnly ? t('cal.feed.copy') : t('cal.duplicate'), run: () => duplicate(toEdit(m.e)) },
			!readOnly && 'line',
			!readOnly && { icon: 'trash', label: t('cal.delete'), danger: true, run: () => remove(m.e) }
		]}
		below={readOnly ? undefined : colours}
	/>
	{#snippet colours()}{@render palette(m.e.tint ?? '', calOf(m.e.calendar)?.color, (c) => void paint(m.e, c))}{/snippet}
{/if}

{#if slotMenu}
	{const s = $derived(slotMenu)}
	<PointerMenu
		x={s.x}
		y={s.y}
		testid="slot-menu"
		onclose={() => (slotMenu = null)}
		items={[
			{ icon: 'plus', label: t('cal.new'), run: () => create(s.slot.at ?? (view === 'month' ? new Date(s.slot.day.getFullYear(), s.slot.day.getMonth(), s.slot.day.getDate(), 9) : s.slot.day), !s.slot.at && view !== 'month') },
			clip && { icon: 'paste', label: clip.es.length > 1 ? t('cal.clip.pasteAll', { n: clip.es.length }) : t('cal.clip.paste', { x: short(clip.es[0].title || t('cal.untitled')) }), run: () => paste(s.slot) }
		]}
	/>
{/if}

{#if asking}
	{const q = $derived(asking)}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="ev-scrim ask" onclick={() => q.done(null)}></div>
	<div class="ev-dialog ask" role="alertdialog" tabindex="-1" aria-modal="true" aria-label={t(`cal.s.${q.kind}` as MessageKey)} data-testid="series-scope" {@attach modal} {@attach (el: HTMLElement) => el.querySelector('button')?.focus()}>
		<h3>{t(`cal.s.${q.kind}` as MessageKey)}</h3>
		{#if q.one}<button class="btn" onclick={() => q.done('this')}>{t('cal.s.this')}</button>{/if}
		<button class="btn" onclick={() => q.done('following')}>{t('cal.s.following')}</button>
		<button class="btn" onclick={() => q.done('')}>{t('cal.s.all')}</button>
		<div class="ev-foot"><span class="spacer"></span><button class="btn" onclick={() => q.done(null)}>{t('acc.box.cancel')}</button></div>
	</div>
{/if}

<style>
	.ev-scrim.ask { z-index: 72; }
	.ev-dialog.ask { z-index: 73; width: min(340px, 92vw); top: 26vh; }
	.ev-dialog.ask h3 { margin: 0 0 4px; font-size: 16px; font-weight: 650; }
	.ev-dialog.ask > .btn { justify-content: flex-start; height: 40px; }
	.drawn { position: absolute; inset-inline: 2px; z-index: 4; box-sizing: border-box; padding: 2px 6px; border-radius: 6px; background: var(--accent-soft); border: 1.5px solid var(--accent); color: var(--accent-ink); font-size: 11px; font-weight: 600; overflow: hidden; pointer-events: none; }
	.chip-task { display: flex; align-items: center; gap: 4px; min-width: 0; padding: 1px 5px; border-radius: 5px; font-size: 12px; }
	.chip-task:hover { background: var(--surface-3); }
	.chip-task button { border: 0; background: none; padding: 0; font: inherit; color: var(--accent-ink); cursor: pointer; display: grid; flex: none; }
	.chip-task .tname { display: block; flex: 1; min-width: 0; color: var(--text); text-align: start; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.chip-task.done .tname { text-decoration: line-through; color: var(--text-3); }
	.ev.copying { cursor: copy; }
	.ev.picked, .chip-ev.picked, .aev.picked { outline: 2px solid var(--accent); outline-offset: 0; z-index: 4; }
	.picked-bar { position: absolute; inset-inline: 0; bottom: 16px; width: fit-content; margin-inline: auto; z-index: 20; display: flex; align-items: center; gap: 2px; padding: 6px 8px 6px 18px; border: 1px solid var(--border); border-radius: 999px; background: var(--surface); color: var(--text); box-shadow: 0 8px 28px rgb(0 0 0 / .18); }
	.picked-bar b { font-size: 14px; font-weight: 650; margin-inline-end: 10px; white-space: nowrap; }
	.ev.cut, .chip-ev.cut, .aev.cut { opacity: .5; outline: 1.5px dashed var(--c); outline-offset: -1px; }
	.chip-task.carried { opacity: .45; }
	.alist .chip-task { font-size: 14px; padding: 5px 5px; gap: 8px; }
	.allday.over, .mday.over { background: var(--accent-soft); }
	.chip-ev.carried { opacity: .45; }
	.tgrid-head, .tgrid { scrollbar-gutter: stable; }
	.tgrid-head { overflow: hidden; }
	/* Narrow: the views become a menu, then the new-event button its icon. */
	.cal { container: cal / inline-size; }
	.view-pick { display: none; height: 32px; padding: 0 8px; border: 1px solid var(--border); border-radius: 9px; background: var(--surface); color: var(--text); font: inherit; font-size: 13.5px; }
	.new-ev { white-space: nowrap; flex: none; }
	@container cal (max-width: 1100px) {
		.cal-head .views { display: none; }
		.view-pick { display: block; }
	}
	@container cal (min-width: 641px) {
		.cal .cal-head { flex-wrap: nowrap; }
		.cal .cal-head h2 { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
		.cal-head .cal-search { flex: 0 1000 auto; min-width: 110px; }
		.cal-search input { min-width: 0; }
	}
	/* The search gives way, not the title. */
	@container cal (min-width: 1101px) {
		.cal .cal-head h2 { flex: none; }
	}
	.t-short { display: none; }
	@container cal (min-width: 641px) and (max-width: 760px) {
		.week-no, .print-cal { display: none; }
	}
	/* The title needs the room: the search is its symbol until it's used. */
	@container cal (min-width: 641px) and (max-width: 960px) {
		.t-long { display: none; }
		.t-short { display: inline; }
		.new-ev span { display: none; }
		.new-ev { width: 34px; padding: 0; justify-content: center; }
		.cal-head .cal-search { flex: 0 0 34px; min-width: 0; padding: 0 9px; overflow: hidden; }
		.cal-head .cal-search:focus-within, .cal-head .cal-search:has(input:not(:placeholder-shown)) { flex: 0 0 190px; }
	}
	@container cal (max-width: 640px) {
		.new-ev span, .cal-head .spacer, .print-cal { display: none; }
		.new-ev { width: 34px; padding: 0; justify-content: center; }
		.view-pick { margin-inline-start: auto; }
		/* The title's row: the search is its symbol until it's used. */
		.cal .cal-head h2 { order: 10; flex: 1 1 calc(100% - 124px); min-width: 0; margin: 0; font-size: 15px; overflow: hidden; text-overflow: ellipsis; }
		.week-no { order: 10; }
		.cal-search { order: 11; flex: 0 0 36px; height: 36px; padding: 0 10px; min-width: 0; overflow: hidden; }
		.cal-search input { width: 100%; min-width: 0; }
		.cal-search:focus-within, .cal-search:has(input:not(:placeholder-shown)) { flex: 1 1 100%; }
		.cal-head:has(.cal-search:focus-within, .cal-search input:not(:placeholder-shown)) :is(h2, .week-no) { display: none; }
	}
	.cal { display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
	.cal-head { display: flex; align-items: center; gap: 6px; padding: 10px 12px; border-bottom: 1px solid var(--border); flex-wrap: wrap; }
	.cal-head h2 { font-size: 17px; margin: 0 6px; font-weight: 650; white-space: nowrap; }
	.flip { transform: scaleX(-1); }
	:global([dir='rtl']) .cal-head .tb:not(.flip) { transform: scaleX(-1); }
	:global([dir='rtl']) .cal-head .flip { transform: none; }
	.spacer { flex: 1; }
	.views { display: flex; background: var(--surface-2); border-radius: 10px; padding: 2px; }
	.views button { border: 0; background: none; color: var(--text-2); font: inherit; font-size: 13px; padding: 5px 10px; border-radius: 8px; cursor: pointer; }
	.views button.on { background: var(--surface); color: var(--text); font-weight: 600; box-shadow: 0 1px 2px rgb(0 0 0 / 0.1); }
	.cal-empty { display: grid; justify-items: center; gap: 6px; padding: 60px 20px; color: var(--text-3); text-align: center; }
	.cal-empty b { color: var(--text); }

	.month { display: grid; grid-template-columns: repeat(var(--n, 7), minmax(0, 1fr)); grid-auto-rows: minmax(0, 1fr); grid-template-rows: auto; flex: 1; min-height: 0; overflow: auto; }
	.dow { padding: 6px 8px; font-size: 11.5px; text-transform: uppercase; letter-spacing: 0.05em; color: var(--text-3); border-bottom: 1px solid var(--border); }
	.cal { position: relative; }
	.drop { position: absolute; inset: 8px; z-index: 30; display: grid; place-content: center; justify-items: center; gap: 10px; border: 2px dashed var(--accent); border-radius: 14px; background: color-mix(in oklab, var(--surface) 88%, transparent); color: var(--accent-ink); pointer-events: none; }
	.week-no { font-size: 12.5px; color: var(--text-3); white-space: nowrap; }
	.wk { position: absolute; inset: 6px 6px auto auto; border: 0; background: none; padding: 2px 4px; border-radius: 6px; font: inherit; font-size: 11px; color: var(--text-3); cursor: pointer; }
	:global([dir='rtl']) .wk { inset: 6px auto auto 6px; }
	.wk-n { display: none; }
	.wk:hover { background: var(--surface-2); color: var(--text); }
	.mday { position: relative; min-height: 96px; border-inline-end: 1px solid var(--border); border-bottom: 1px solid var(--border); padding: 4px; display: flex; flex-direction: column; gap: 2px; min-width: 0; }
	.mday.other { background: color-mix(in oklab, var(--surface-2) 55%, transparent); }
	.mday.other .dnum { color: var(--text-3); }
	.dnum { align-self: flex-start; border: 0; background: none; font: inherit; font-size: 12.5px; font-weight: 600; color: var(--text-2); width: 24px; height: 24px; padding: 0; border-radius: 50%; cursor: pointer; }
	.mday.today .dnum, .th.today b { background: var(--accent-fill); color: var(--accent-fg); }
	.chip-ev { display: block; text-align: start; border: 0; background: none; font: inherit; font-size: 12px; color: var(--text); padding: 1px 6px; border-radius: 5px; cursor: pointer; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-inline-start: 3px solid var(--c); min-width: 0; }
	.chip-ev.solid { background: color-mix(in oklab, var(--c) 22%, transparent); border-inline-start-color: var(--c); }
	.chip-ev:hover { background: color-mix(in oklab, var(--c) 16%, transparent); }
	.mday > .chip-ev, .mday > .chip-task, .mday > .gap, .allday > .chip-ev, .allday > .chip-task, .allday > .gap { height: 20px; flex: none; line-height: 18px; }
	.gap { pointer-events: none; }
	/* One bar over all its days: their widths, and what lies between them. */
	.chip-ev.bar { position: relative; z-index: 1; width: calc(var(--span) * 100% + (var(--span) - 1) * var(--between)); background: color-mix(in oklab, var(--c) 22%, var(--surface)); font-weight: 500; }
	.chip-ev.bar:hover { background: color-mix(in oklab, var(--c) 32%, var(--surface)); }
	.mday { --between: 9px; }
	.allday { --between: 5px; }
	.bar.before { border-inline-start: 0; padding-inline-start: 9px; border-start-start-radius: 0; border-end-start-radius: 0; }
	.bar.after { border-start-end-radius: 0; border-end-end-radius: 0; }
	/* What's over steps back but stays easy to read; what I haven't agreed to is only outlined,
	   maybe is hatched, declined is struck through. */
	.chip-ev.open, .ev.open { background: var(--surface); box-shadow: inset 0 0 0 1px var(--c); }
	.chip-ev.maybe, .ev.maybe { background: repeating-linear-gradient(135deg, color-mix(in oklab, var(--c) 26%, var(--surface)) 0 5px, color-mix(in oklab, var(--c) 9%, var(--surface)) 5px 10px); }
	.chip-ev.declined, .ev.declined b, .aev.declined b { text-decoration: line-through; }
	.chip-ev.declined, .ev.declined { background: var(--surface); box-shadow: inset 0 0 0 1px color-mix(in oklab, var(--c) 45%, transparent); color: var(--text-2); }
	.aev.declined { color: var(--text-2); }
	.chip-ev.over, .ev.over { color: var(--text-2); border-inline-start-color: color-mix(in oklab, var(--c) 45%, var(--surface)); }
	.ev.over:not(.open, .maybe, .declined), .chip-ev.over:is(.solid, .bar):not(.open, .maybe, .declined) { background: color-mix(in oklab, var(--c) 13%, var(--surface)); }
	.ev.over:not(.open, .maybe, .declined):hover, .chip-ev.over:is(.solid, .bar):not(.open, .maybe, .declined):hover { background: color-mix(in oklab, var(--c) 18%, var(--surface)); }
	.ev.over b, .aev.over b { font-weight: 500; }
	.chip-ev.over i, .aev.over .aloc { color: inherit; }
	.aev.over, .aday.past { color: var(--text-2); }
	.aev.over .dot, .aday.past .dot { opacity: .5; }
	.aev.open .dot, .aev.declined .dot { background: none; box-shadow: inset 0 0 0 2px var(--c); }
	.ev.dragging { opacity: .92; }
	.chip-ev.carried { opacity: .45; }
	.chip-ev i { font-style: normal; color: var(--text-3); margin-inline-end: 4px; font-size: 11px; }
	.cake { display: flex; align-items: center; gap: 5px; border-inline-start: 0; padding-inline: 4px; color: var(--accent-ink); }
	.cake.hol { color: var(--danger); cursor: default; }
	.cake span { overflow: hidden; text-overflow: ellipsis; color: var(--text); }
	.cake :global(.ic) { flex: none; }
	.alist .cake { font-size: 14px; padding: 5px; gap: 8px; }
	.day-scrim { position: fixed; inset: 0; z-index: 58; }
	.day-all { position: fixed; z-index: 59; width: min(300px, calc(100vw - 16px)); max-height: min(440px, calc(100dvh - 16px)); overflow-y: auto; box-sizing: border-box; padding: 8px 10px 12px; background: var(--surface); color: var(--text); border: 1px solid var(--border); border-radius: 16px; box-shadow: 0 16px 50px rgb(0 0 0 / .24); outline: none; }
	.day-all-head { display: flex; align-items: flex-start; justify-content: space-between; margin-bottom: 4px; }
	.day-all-date { border: 0; background: none; color: inherit; font: inherit; text-align: start; padding: 4px 8px; border-radius: 10px; cursor: pointer; display: grid; gap: 1px; }
	.day-all-date:hover { background: var(--surface-2); }
	.day-all-date span { font-size: 12px; color: var(--text-3); }
	.day-all-date b { font-size: 16px; font-weight: 650; }
	.day-all-date.today b { color: var(--accent-ink); }
	.day-all .atime { min-width: 4.2rem; }
	.day-all .aev b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
	.more-ev { border-radius: 5px; }
	.more-ev:hover { background: var(--surface-3); color: var(--text); }
	.more-ev { white-space: nowrap; overflow: hidden; border: 0; background: none; font: inherit; font-size: 11.5px; color: var(--text-3); text-align: start; padding: 0 6px; cursor: pointer; }

	.tgrid-head { display: grid; grid-template-columns: 56px repeat(var(--n), minmax(0, 1fr)); border-bottom: 1px solid var(--border); }
	.th { border: 0; background: none; font: inherit; display: grid; justify-items: center; padding: 6px 0 4px; color: var(--text-2); cursor: pointer; }
	.th span { font-size: 11.5px; text-transform: uppercase; letter-spacing: 0.05em; color: var(--text-3); }
	.th b { font-size: 18px; width: 32px; height: 32px; display: grid; place-items: center; border-radius: 50%; }
	.wp-set { width: 32px; height: 32px; margin: 12px auto 0; display: grid; place-items: center; color: var(--text-3); }
	.tgrid-head.zones .wp-set { grid-column: 1 / -1; margin-top: 2px; }
	.wp-cell { min-width: 0; padding: 0 2px 4px; display: grid; justify-items: center; }
	.wp { display: flex; align-items: center; gap: 5px; max-width: 100%; height: 22px; padding: 0 8px; border: 0; border-radius: 11px; background: var(--surface-2); color: var(--text-2); font: inherit; font-size: 12px; cursor: pointer; }
	.wp span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.wp:hover { background: var(--surface-3); color: var(--text); }
	.wp-m { position: absolute; top: 9px; inset-inline-start: 32px; color: var(--text-3); display: grid; }
	@container cal (max-width: 640px) {
		.wp { padding: 0 5px; }
		.wp span { display: none; }
		.tgrid-head[style*='--n: 1;'] .wp span, .tgrid-head[style*='--n:1;'] .wp span { display: inline; }
	}
	.allday-label { font-size: 10.5px; color: var(--text-3); padding: 4px; text-align: end; }
	.allday { border-inline-start: 1px solid var(--border); padding: 2px; display: grid; gap: 2px; min-height: 26px; align-content: start; min-width: 0; }
	.tgrid { display: grid; grid-template-columns: 56px repeat(var(--n), minmax(0, 1fr)); flex: 1; min-height: 0; overflow-y: auto; position: relative; }
	.tgrid-head.zones, .tgrid.zones { grid-template-columns: 104px repeat(var(--n), minmax(0, 1fr)); }
	.zones .gutter .hl, .tgrid-head.zones > .gutter:first-child { display: grid; grid-template-columns: 1fr 1fr; gap: 4px; }
	.zones .gutter .hl .z2 { color: var(--text-3); opacity: .75; }
	.tgrid-head.zones > .gutter:first-child { align-items: end; padding: 0 6px 4px 0; }
	.zn { font-size: 10px; color: var(--text-3); text-align: end; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.gutter .hl { height: var(--hour); font-size: 10.5px; color: var(--text-3); text-align: end; padding-inline-end: 6px; transform: translateY(-7px); }
	.col { position: relative; height: calc(24 * var(--hour)); border-inline-start: 1px solid var(--border); --off: color-mix(in oklab, var(--text) 3.5%, transparent); background-image: repeating-linear-gradient(to bottom, var(--border) 0 1px, transparent 1px var(--hour)), linear-gradient(to bottom, var(--off) calc(var(--ws) * var(--hour)), transparent 0 calc(var(--we) * var(--hour)), var(--off) 0); cursor: cell; }
	.col.today { background-color: color-mix(in oklab, var(--accent) 4%, transparent); }
	.ev { position: absolute; border: 0; border-radius: 6px; padding: 3px 6px; text-align: start; font: inherit; font-size: 12px; overflow: hidden; cursor: pointer; background: color-mix(in oklab, var(--c) 24%, var(--surface)); border-inline-start: 3px solid var(--c); color: var(--text); display: flex; flex-direction: column; line-height: 1.25; }
	.ev-rest { position: absolute; display: flex; justify-content: center; padding: 4px 0; border: 1px solid var(--border); border-radius: 6px; background: var(--surface-2); color: var(--text-2); font: inherit; font-size: 12px; font-weight: 600; line-height: 1.25; cursor: pointer; overflow: hidden; }
	.ev-rest:hover { background: var(--surface-3); color: var(--text); }
	/* Half an hour has room for one line. */
	.ev.short { flex-direction: row; align-items: center; gap: 6px; padding-block: 0; line-height: 1.2; }
	.ev.short b { flex: 0 1 auto; min-width: 0; }
	.ev.short span:not(.lock) { flex: 0 100 auto; min-width: 0; }
	/* Many at once leave slivers: their titles run down them. */
	.ev { container: ev / inline-size; }
	.soon { cursor: progress; }
	.ev.tight { padding-inline: 1px; border-inline-start-width: 2px; }
	@container ev (max-width: 30px) {
		.ev:not(.short) b { writing-mode: vertical-rl; font-size: 11px; line-height: 12px; max-height: 100%; }
		.ev:not(.short) span:not(.ev-resize, .lock) { display: none; }
	}
	.ev:hover { background: color-mix(in oklab, var(--c) 34%, var(--surface)); }
	.ev.movable { touch-action: none; cursor: grab; }
	.ev.dragging { z-index: 5; cursor: grabbing; box-shadow: 0 6px 18px rgb(0 0 0 / .18); opacity: .92; }
	.ev-resize { position: absolute; inset-inline: 0; bottom: 0; height: 6px; cursor: ns-resize; }
	.ev-resize.first { bottom: auto; top: 0; height: 5px; }
	.ev.carried { opacity: .45; }
	.bar-end { position: absolute; inset-block: 0; inset-inline-start: 0; width: 7px; cursor: ew-resize; }
	.bar-end.last { inset-inline: auto 0; }
	.lock { display: inline-block; vertical-align: -1px; margin-inline-end: 3px; }
	.ev b { font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.ev span { color: var(--text-2); font-size: 11px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.now { position: absolute; inset-inline: 0; height: 2px; background: var(--danger); z-index: 2; pointer-events: none; }
	.now::before { content: ''; position: absolute; inset-inline-start: -5px; top: -4px; width: 10px; height: 10px; border-radius: 50%; background: var(--danger); }

	.agenda { flex: 1; overflow-y: auto; padding: 8px 16px 40px; }
	.aday { display: grid; grid-template-columns: 72px minmax(0, 1fr); gap: 12px; padding: 10px 0; border-bottom: 1px solid var(--border); }
	.adate { display: grid; justify-items: start; align-content: start; gap: 2px; }
	.adate b { font-size: 22px; line-height: 1; }
	.adate span { font-size: 12px; color: var(--text-3); text-transform: uppercase; }
	.aday.today .adate b { color: var(--accent-ink); }
	.alist { display: grid; gap: 2px; }
	.aev { display: flex; align-items: baseline; gap: 10px; border: 0; background: none; font: inherit; text-align: start; padding: 5px 8px; border-radius: 8px; cursor: pointer; color: var(--text); }
	.aev:hover { background: var(--surface-2); }
	.aev .dot { width: 9px; height: 9px; border-radius: 50%; background: var(--c); flex: none; align-self: center; }
	.atime { color: var(--text-2); font-size: 13px; min-width: 110px; white-space: nowrap; flex: none; }
	.aloc { color: var(--text-3); font-size: 13px; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.aev b { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 0 1 auto; }
	.alist { min-width: 0; grid-template-columns: minmax(0, 1fr); }

	.ev-scrim { position: fixed; inset: 0; background: rgb(0 0 0 / 0.25); z-index: 70; }
	.ev-dialog { position: fixed; inset-inline-start: 50%; top: 12vh; transform: translateX(-50%); width: min(600px, 94vw); max-height: 84vh; overflow-y: auto; background: var(--surface); border: 1px solid var(--border); border-radius: 16px; box-shadow: 0 20px 60px rgb(0 0 0 / 0.3); padding: 18px; display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; z-index: 71; }
	/* What a line is about stands before it. */
	.f { display: grid; grid-template-columns: 18px minmax(0, 1fr); gap: 12px; color: var(--text-3); }
	.f > :global(svg) { margin-top: 9px; }
	.f > div { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; color: var(--text); }
	.ev-lbl { display: none; }
	:global([dir='rtl']) .ev-dialog { transform: translateX(50%); }
	.ev-dialog input:not([type='checkbox']), .ev-dialog select, .ev-dialog textarea { font: inherit; font-size: 14px; height: 36px; padding-inline: 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); min-width: 0; }
	.ev-dialog textarea { height: auto; padding-block: 8px; resize: vertical; }
	.ev-title { font-size: 18px !important; font-weight: 600; height: 42px !important; background: transparent !important; border-color: transparent !important; border-bottom: 2px solid var(--accent) !important; border-radius: 0 !important; padding-inline: 2px !important; }
	.ev-row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
	/* The day and its time stay together. */
	.ev-when { display: flex; flex: 1 1 13rem; gap: 8px; min-width: 0; }
	.ev-title:focus-visible { outline: none; }
	.ev-row input[type='date'] { flex: 1 1 7.25rem; }
	.ev-row input[type='time'] { flex: 0 0 7.6rem; }
	.check { display: flex; align-items: center; gap: 6px; font-size: 14px; margin-inline-end: auto; }
	.ev-row .ev-in { flex: 1 1 12rem; min-width: 0; }
	.ev-note { margin: -2px 0 0; font-size: 12.5px; color: var(--text-3); }
	.people { font-size: 13px; display: grid; gap: 2px; color: var(--text-2); }
	.ev-answer { display: flex; align-items: center; gap: 6px; font-size: 13px; color: var(--text-2); }
	.ev-answer span { margin-right: auto; }
	.ev-call { display: flex; align-items: center; gap: 8px; font-size: 14px; padding: 6px 8px; border-radius: 9px; background: var(--surface-2); }
	.ev-call a:not(.btn) { color: var(--accent-ink); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
	.ev-addcall { justify-self: start; }
	/* Saving is in reach however long the form. */
	.ev-dialog:not(.ask) .ev-foot { position: sticky; bottom: -18px; z-index: 5; margin: 0 -18px -18px; padding: 12px 18px; border-top: 1px solid var(--border); background: var(--surface); }
	.ev-foot { display: flex; gap: 8px; align-items: center; margin-top: 4px; flex-wrap: wrap; }
	.cal-search { display: flex; align-items: center; gap: 6px; height: 32px; padding: 0 10px; border: 1px solid var(--border); border-radius: 9px; background: var(--surface); color: var(--text-3); }
	.cal-search:focus-within { border-color: var(--accent); }
	.cal-search input { border: 0; outline: 0; background: none; font: inherit; font-size: 13.5px; color: var(--text); width: 150px; }
	.ev-colors { display: flex; flex-wrap: wrap; gap: 6px; padding: 6px 8px; max-width: 190px; }
	.ev-dialog .ev-colors { padding: 4px 0; max-width: none; gap: 8px; }
	.ev-colors button { display: grid; place-items: center; width: 24px; height: 24px; padding: 0; border: 0; border-radius: 50%; background: var(--c); color: #fff; cursor: pointer; }
	.ev-colors .usual { background: linear-gradient(135deg, var(--c) 50%, var(--surface-3) 50%); }
	/* All in one row, on a phone as well. */
	@media (max-width: 720px) {
		.ev-dialog .ev-colors { flex-wrap: nowrap; gap: min(8px, 1.3vw); }
		.ev-dialog .ev-colors button { flex: 0 1 24px; min-width: 0; height: auto; aspect-ratio: 1; }
	}
	.ev-colors button:hover, .ev-colors [aria-checked=true] { box-shadow: 0 0 0 2px var(--surface), 0 0 0 3.5px var(--c); }
	.ev-cal { width: 12px; height: 12px; margin: 12px 3px; border-radius: 4px; background: var(--c); }
	@media (max-width: 720px) {
		.mday { min-height: 64px; }
		.ev-when { flex-basis: 100%; }
		.ev-dash { display: none; }
		/* The whole screen, as an app's form. */
		.ev-dialog:not(.ask) { inset: 0; transform: none; width: auto; max-height: none; border: 0; border-radius: 0; padding: 12px 16px; padding-top: max(12px, env(safe-area-inset-top)); display: flex; flex-direction: column; align-items: stretch; gap: 14px; }
		.ev-dialog:not(.ask) .ev-foot { bottom: -12px; margin: auto -16px -12px; padding: 12px 16px max(12px, env(safe-area-inset-bottom)); }
		.ev-lbl { display: block; flex: 0 0 3.4rem; align-self: center; font-size: 13.5px; color: var(--text-2); }
		.ev-foot .btn:has(> :global(svg)) > span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
		.ev-foot .btn.primary { padding-inline: 22px; }
		.ev-row input[type='time'] { flex: 0 0 8rem; }
		/* Its number alone fits beside the day's. */
		.wk-long { display: none; }
		.wk { inset-inline-end: 2px; }
		:global([dir='rtl']) .wk { inset-inline: auto 2px; }
		.wk-n { display: inline; }
		.chip-ev i { display: none; }
		.aday { grid-template-columns: 56px minmax(0, 1fr); }
		.aev { flex-wrap: wrap; column-gap: 8px; row-gap: 0; }
		.agenda .atime { min-width: 96px; }
		.agenda .dot { align-self: flex-start; margin-top: 6px; }
		.agenda .aev b { flex: 1 1 0; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; white-space: normal; overflow-wrap: anywhere; }
		.aev .aloc { flex-basis: 100%; padding-inline-start: 17px; }
		.tgrid .ev { padding-inline: 3px 2px; }
		.tgrid .ev.tight { padding-inline: 0; }
		/* "+3": the words don't fit. */
		.more-ev { font-size: 0; padding: 0 4px; }
		.more-ev::before { content: '+' attr(data-n); font-size: 11.5px; font-weight: 600; }
	}
</style>
