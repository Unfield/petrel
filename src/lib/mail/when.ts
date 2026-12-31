// Finds a date, and maybe a time, in a mail's text, for "Create event":
// "am 18.12. um 15 Uhr", "Freitag 14:30", "morgen um 9", "Dec 18 at 3pm",
// "18 December 2026, 10:00". The first date found wins; null without one.

const MONTHS: Record<string, number> = {
	jan: 0, januar: 0, january: 0, jänner: 0,
	feb: 1, februar: 1, february: 1,
	mär: 2, mrz: 2, märz: 2, mar: 2, march: 2,
	apr: 3, april: 3,
	mai: 4, may: 4,
	jun: 5, juni: 5, june: 5,
	jul: 6, juli: 6, july: 6,
	aug: 7, august: 7,
	sep: 8, sept: 8, september: 8,
	okt: 9, oct: 9, oktober: 9, october: 9,
	nov: 10, november: 10,
	dez: 11, dec: 11, dezember: 11, december: 11
};
const DAYS: Record<string, number> = {
	sonntag: 0, sunday: 0, montag: 1, monday: 1, dienstag: 2, tuesday: 2, mittwoch: 3, wednesday: 3,
	donnerstag: 4, thursday: 4, freitag: 5, friday: 5, samstag: 6, saturday: 6, sonnabend: 6
};
const month = Object.keys(MONTHS).sort((a, b) => b.length - a.length).join('|');
const day = Object.keys(DAYS).join('|');

// A time right after the date: "um 15 Uhr", "at 3pm", "14:30", ", 10:00 Uhr".
const TIME = /^[\s,]*(?:(?:um|at|ab|from|gegen|@)\s*)?(\d{1,2})(?:[:.](\d{2}))?\s*(uhr|h\b|am\b|pm\b|a\.m\.|p\.m\.)?/i;

function time(rest: string): [number, number] | null {
	const m = TIME.exec(rest);
	if (!m) return null;
	let h = +m[1];
	const min = m[2] ? +m[2] : 0;
	const suffix = (m[3] ?? '').toLowerCase().replace(/\./g, '');
	// A bare number isn't a time: "18.12. 2026" or "Friday 3 people".
	if (!m[2] && !suffix && !/^[\s,]*(um|at|ab|from|gegen|@)/i.test(rest)) return null;
	if (suffix === 'pm' && h < 12) h += 12;
	if (suffix === 'am' && h === 12) h = 0;
	if (h > 23 || min > 59) return null;
	return [h, min];
}

/** The first date (with its time, when one follows) in text, or null. */
export function findWhen(text: string, now = new Date()): { start: Date; timed: boolean; from: number; to: number } | null {
	const t = text.replace(/\s+/g, ' ');
	const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
	const found: { at: number; d: Date; end: number }[] = [];
	const add = (at: number, end: number, y: number | null, mo: number, d: number) => {
		let date = new Date(y ?? now.getFullYear(), mo, d);
		if (date.getMonth() !== mo || date.getDate() !== d) return; // 31.02.
		if (y === null && date < today) date = new Date(now.getFullYear() + 1, mo, d);
		found.push({ at, d: date, end });
	};
	const year = (s?: string) => (s ? (s.length === 2 ? 2000 + +s : +s) : null);
	let m: RegExpExecArray | null;
	// 18.12., 18.12.2026, 18.12.26
	const dotted = /(?<![\d.])(\d{1,2})\.(\d{1,2})\.(?:(\d{4}|\d{2})(?![\d.])|(?![\d.]))/g;
	while ((m = dotted.exec(t))) add(m.index, m.index + m[0].length, year(m[3]), +m[2] - 1, +m[1]);
	// 2026-12-18
	const iso = /\b(\d{4})-(\d{2})-(\d{2})\b/g;
	while ((m = iso.exec(t))) add(m.index, m.index + m[0].length, +m[1], +m[2] - 1, +m[3]);
	// 18. Dezember (2026), 18 December
	const dm = new RegExp(`\\b(\\d{1,2})\\.?\\s*(${month})\\.?(?![a-zäöü])(?:\\s+(\\d{4}))?`, 'gi');
	while ((m = dm.exec(t))) add(m.index, m.index + m[0].length, year(m[3]), MONTHS[m[2].toLowerCase()], +m[1]);
	// December 18th(, 2026)
	const md = new RegExp(`\\b(${month})\\.?\\s+(\\d{1,2})(?:st|nd|rd|th)?\\b(?:,?\\s+(\\d{4}))?`, 'gi');
	while ((m = md.exec(t))) add(m.index, m.index + m[0].length, year(m[3]), MONTHS[m[1].toLowerCase()], +m[2]);
	// morgen, übermorgen, tomorrow, heute, today
	const rel = /(?<![a-zäöü])(übermorgen|morgen|tomorrow|heute|today)(?![a-zäöü])/gi;
	while ((m = rel.exec(t))) {
		const w = m[1].toLowerCase();
		// "morgen früh" yes, "Guten Morgen" no.
		if (w === 'morgen' && /guten\s*$/i.test(t.slice(0, m.index))) continue;
		const n = w === 'übermorgen' ? 2 : w === 'morgen' || w === 'tomorrow' ? 1 : 0;
		found.push({ at: m.index, d: new Date(today.getFullYear(), today.getMonth(), today.getDate() + n), end: m.index + m[0].length });
	}
	// (am|on|next) Friday: the next one, not today
	const wd = new RegExp(`(?<![a-zäöü])(${day})(?![a-zäöü])`, 'gi');
	while ((m = wd.exec(t))) {
		const target = DAYS[m[1].toLowerCase()];
		const ahead = ((target - today.getDay() + 7) % 7) || 7;
		found.push({ at: m.index, d: new Date(today.getFullYear(), today.getMonth(), today.getDate() + ahead), end: m.index + m[0].length });
	}
	if (!found.length) return null;
	found.sort((a, b) => a.at - b.at);
	const first = found[0];
	// A weekday right before a date names that date: "Freitag, 18.12."
	const next = found[1];
	const pick = next && next.at - first.end <= 3 && /^[\s,]*(den\s*)?$/i.test(t.slice(first.end, next.at)) ? next : first;
	const hm = time(t.slice(pick.end));
	const start = new Date(pick.d);
	if (hm) start.setHours(hm[0], hm[1], 0, 0);
	return { start, timed: !!hm, from: first.at, to: pick.end };
}

/** Takes the day out of a task's title as typed: "Bericht bis Freitag" is
 * "Bericht", on Friday. Null without a day, or with nothing else. */
export function takeWhen(title: string, now = new Date()): { date: Date; rest: string } | null {
	const s = title.replace(/\s+/g, ' ').trim();
	const w = findWhen(s, now);
	if (!w) return null;
	const before = s.slice(0, w.from).replace(/(?:^|\s)(?:bis(?: zum)?|fällig(?: am)?|am|zum|nächsten|due(?: on| by)?|on|by|until|till|next)\s*$/i, '');
	const rest = (before.trimEnd() + ' ' + s.slice(w.to).trimStart()).trim().replace(/^[,;:–-]\s*|\s*[,;:–-]$/g, '');
	return rest ? { date: w.start, rest } : null;
}

const SHORT: Record<string, string> = {
	mo: 'monday', mon: 'monday', di: 'tuesday', tue: 'tuesday', tues: 'tuesday', mi: 'wednesday', wed: 'wednesday', do: 'thursday', thu: 'thursday', thur: 'thursday', thurs: 'thursday',
	fr: 'friday', fri: 'friday', sa: 'saturday', sat: 'saturday', so: 'sunday', sun: 'sunday', tmrw: 'tomorrow', tmr: 'tomorrow'
};
const PARTS: [RegExp, number][] = [
	[/(?:heute |this )?(?:abend|evening)|tonight/, 18],
	[/nachmittag|afternoon/, 14],
	[/mittag|noon/, 12],
	[/früh|vormittag|morning/, 8]
];

/** A time typed on its own, to snooze until or to send at: "Fr 9 Uhr",
 * "tomorrow 14:30", "in 2 hours", "3 Tage", "17:00". Without a time of day
 * it's 8 in the morning. Null when there's none, or it's past. */
export function typedWhen(text: string, now = new Date()): Date | null {
	let s = text.toLowerCase().replace(/\s+/g, ' ').trim();
	const after = (d: Date) => (d > now ? d : null);
	const day = (n: number, h = 8, min = 0) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + n, h, min);
	// "in 2 hours", "3 Tage", "90 min"
	const span = /^(?:in )?(\d{1,3}|an?|one|eine[rmn]?|ein) ?(min(?:ute[ns]?|s)?|h|hours?|hrs?|std|stunden?|d|days?|tag(?:en?)?|w|weeks?|wochen?|months?|monat(?:en?)?)\.?$/.exec(s);
	if (span) {
		const n = Number(span[1]) || (span[1] === '0' ? 0 : 1), u = span[2];
		if (/^min/.test(u)) return after(new Date(+now + n * 60e3));
		if (/^(h|std|stu)/.test(u)) return after(new Date(+now + n * 3600e3));
		if (/^mon/.test(u)) {
			// A month from the 31st is the last day of a shorter one.
			const d = new Date(now.getFullYear(), now.getMonth() + n + 1, 0, 8);
			d.setDate(Math.min(d.getDate(), now.getDate()));
			return after(d);
		}
		return after(day(/^w/.test(u) ? n * 7 : n));
	}
	if (/^(next week|nächste woche)$/.test(s)) return day((8 - now.getDay()) % 7 || 7);
	if (/^(this |am |next )?(weekend|wochenende)$/.test(s)) return day((6 - now.getDay() + 7) % 7 || 7, 9);
	s = s.replace(/^(?:(am|on|next|nächsten) )?([a-zü]+)\b\.?/, (all, _, w: string) => (Object.hasOwn(SHORT, w) ? SHORT[w] : all));
	// The part of the day comes off, unless a time says it better.
	let hour = 8, part = false;
	for (const [re, h] of PARTS) {
		const cut = s.replace(new RegExp(`(?<![a-zäöü])(?:${re.source})(?![a-zäöü])`), '');
		if (cut === s) continue;
		[s, hour, part] = [cut.replace(/\s+/g, ' ').trim(), h, true];
		break;
	}
	const found = findWhen(s, now);
	if (found) {
		if (found.timed) return after(found.start);
		// Here a bare number after the day is a time: "Fri 9".
		const bare = /^,? ?(\d{1,2})$/.exec(s.slice(found.to));
		if (bare && +bare[1] < 24) return after(new Date(found.start.getFullYear(), found.start.getMonth(), found.start.getDate(), +bare[1]));
		if (s.slice(found.to).trim()) return null;
		return after(new Date(found.start.getFullYear(), found.start.getMonth(), found.start.getDate(), hour));
	}
	// Only a time, or a part of the day: today, or tomorrow once it's past.
	const hm = s ? time(s) : part ? ([hour, 0] as [number, number]) : null;
	if (!hm || (s && s.replace(TIME, '').trim())) return null;
	return after(day(0, ...hm)) ?? day(1, ...hm);
}
