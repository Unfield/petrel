// Share availability, as Outlook: free times from the user's calendars.

export type Free = { start: Date; end: Date };
type Busy = { start: string; end: string; allDay: boolean; away?: boolean };

/** Free stretches of at least min minutes within working hours (9–17) on
 * the next workdays, from now on, rounded to quarter hours. */
export function freeTimes(events: Busy[], now: Date, days = 5, min = 30, fromHour = 9, toHour = 17): Free[][] {
	const out: Free[][] = [];
	const day = new Date(now.getFullYear(), now.getMonth(), now.getDate());
	const q = 15 * 60000;
	for (let i = 0; out.length < days && i < days * 3; i++, day.setDate(day.getDate() + 1)) {
		const wd = day.getDay();
		if (wd === 0 || wd === 6) continue;
		let start = new Date(day.getFullYear(), day.getMonth(), day.getDate(), fromHour).getTime();
		const end = new Date(day.getFullYear(), day.getMonth(), day.getDate(), toHour).getTime();
		start = Math.max(start, Math.ceil(now.getTime() / q) * q);
		const busy = events
			.filter((e) => !e.allDay || e.away)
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
		out.push(free.filter((f) => f.end.getTime() - f.start.getTime() >= min * 60000));
	}
	return out.filter((d) => d.length);
}

export function dayLabel(d: Date, locale: string): string {
	return d.toLocaleDateString(locale, { weekday: 'short', day: 'numeric', month: 'short' });
}

export function rangeLabel(f: Free, locale: string): string {
	const tm = (x: Date) => x.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' });
	return `${tm(f.start)}–${tm(f.end)}`;
}
