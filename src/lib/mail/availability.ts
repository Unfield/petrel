// Share availability, as Outlook: free times from the user's calendars.

import { WORKDAYS, weekdayOf } from './repeat';

export type Free = { start: Date; end: Date };
type Busy = { start: string; end: string; allDay: boolean; away?: boolean; show?: 'busy' | 'free' };

/** Free stretches of at least min minutes within working hours (9–17) on
 * the next workdays, from now on, rounded to quarter hours. It looks two
 * weeks ahead: events has to reach as far. */
export function freeTimes(events: Busy[], now: Date, days = 5, min = 30, fromHour = 9, toHour = 17, workDays = WORKDAYS, closed: (d: Date) => boolean = () => false): Free[][] {
	const out: Free[][] = [];
	const day = new Date(now.getFullYear(), now.getMonth(), now.getDate());
	const q = 15 * 60000;
	for (let i = 0; out.length < days && i < 14; i++, day.setDate(day.getDate() + 1)) {
		if (!workDays.includes(weekdayOf(day)) || closed(day)) continue;
		let start = new Date(day.getFullYear(), day.getMonth(), day.getDate(), fromHour).getTime();
		const end = new Date(day.getFullYear(), day.getMonth(), day.getDate(), toHour).getTime();
		start = Math.max(start, Math.ceil(now.getTime() / q) * q);
		const busy = events
			.filter((e) => e.away || (e.allDay ? e.show === 'busy' : e.show !== 'free'))
			.map((e) => [new Date(e.start).getTime(), new Date(e.end).getTime()] as const)
			.filter(([s, e]) => e > start && s < end)
			.sort((a, b) => a[0] - b[0]);
		const free: Free[] = [];
		let at = start;
		for (const [s, e] of busy) {
			if (s - at >= min * 60000) free.push({ start: new Date(at), end: new Date(Math.floor(s / q) * q) });
			at = Math.max(at, Math.ceil(e / q) * q);
		}
		if (end - at >= min * 60000) free.push({ start: new Date(at), end: new Date(end) });
		if (free.length) out.push(free);
	}
	return out;
}

/** Times of so many minutes that lie in free stretches: one a day, two on
 * the first, as near as can be to the time of day asked for. */
export function suggestTimes(free: Free[][], wanted: Date, min: number, most = 4): Date[] {
	const q = 15 * 60000, length = min * 60000;
	const out: Date[] = [];
	for (const [i, day] of free.entries()) {
		const d = day[0].start;
		const at = new Date(d.getFullYear(), d.getMonth(), d.getDate(), wanted.getHours(), wanted.getMinutes()).getTime();
		const all = day.flatMap((f) => {
			const list: number[] = [];
			for (let s = +f.start; s + length <= +f.end; s += q) list.push(s);
			return list;
		});
		const near = all.sort((a, b) => Math.abs(a - at) - Math.abs(b - at) || a - b);
		const first = near.find((s) => s !== +wanted);
		if (first === undefined) continue;
		const picks = [first];
		// The second one doesn't overlap the first.
		const second = i ? undefined : near.find((s) => s !== +wanted && Math.abs(s - first) >= Math.max(length, 2 * q));
		if (second !== undefined) picks.push(second);
		out.push(...picks.sort((a, b) => a - b).map((s) => new Date(s)));
	}
	return out.slice(0, most);
}

export function dayLabel(d: Date, locale: string): string {
	return d.toLocaleDateString(locale, { weekday: 'short', day: 'numeric', month: 'short' });
}

export function rangeLabel(f: Free, locale: string): string {
	const tm = (x: Date) => x.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' });
	return `${tm(f.start)}–${tm(f.end)}`;
}
