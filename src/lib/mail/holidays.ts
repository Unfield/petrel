// Public holidays, worked out here rather than fetched: Germany and its
// states, Austria, Switzerland, the United States, and England and Wales.
// No imports: the tests read this file on its own.

export const STATES = ['bw', 'by', 'be', 'bb', 'hb', 'hh', 'he', 'mv', 'ni', 'nw', 'rp', 'sl', 'sn', 'st', 'sh', 'th'] as const;
export const COUNTRIES = ['at', 'ch', 'us', 'gb'] as const;
type State = (typeof STATES)[number];
export type HolidayRegion = 'de' | `de-${State}` | (typeof COUNTRIES)[number];

export type HolidayName =
	| 'newYear' | 'epiphany' | 'women' | 'goodFriday' | 'easter' | 'easterMonday' | 'labour' | 'ascension' | 'whitSunday' | 'whitMonday' | 'corpusChristi'
	| 'assumption' | 'children' | 'unity' | 'reformation' | 'allSaints' | 'repentance' | 'christmas' | 'secondChristmas' | 'liberation' | 'uprising'
	| 'atNational' | 'immaculate' | 'swiss'
	| 'king' | 'presidents' | 'memorial' | 'juneteenth' | 'independence' | 'laborDay' | 'columbus' | 'veterans' | 'thanksgiving'
	| 'earlyMay' | 'spring' | 'summer' | 'boxing';

/** part: kept in some towns only. instead: the weekday off for one on a weekend. */
export type Holiday = { name: HolidayName; part?: boolean; instead?: boolean };

const key = (d: Date) => `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`;

/** Easter Sunday, by the Gregorian calendar's rule (Meeus). */
export function easter(y: number): Date {
	const a = y % 19, b = Math.floor(y / 100), c = y % 100;
	const h = (19 * a + b - Math.floor(b / 4) - Math.floor((b - Math.floor((b + 8) / 25) + 1) / 3) + 15) % 30;
	const l = (32 + 2 * (b % 4) + 2 * Math.floor(c / 4) - h - (c % 4)) % 7;
	const n = h + l - 7 * Math.floor((a + 11 * h + 22 * l) / 451) + 114;
	return new Date(y, Math.floor(n / 31) - 1, (n % 31) + 1);
}

/** The nth such weekday (0 Sunday) of a month, the last for -1. */
function nth(y: number, month: number, weekday: number, n: number): Date {
	if (n < 0) {
		const last = new Date(y, month, 0);
		return new Date(y, month - 1, last.getDate() - ((last.getDay() - weekday + 7) % 7));
	}
	const first = new Date(y, month - 1, 1);
	return new Date(y, month - 1, 1 + ((weekday - first.getDay() + 7) % 7) + 7 * (n - 1));
}

function year(region: HolidayRegion, y: number): Map<string, Holiday[]> {
	const out = new Map<string, Holiday[]>();
	const add = (d: Date, name: HolidayName, more: Omit<Holiday, 'name'> = {}) => {
		const k = key(d);
		out.set(k, [...(out.get(k) ?? []), { name, ...more }]);
	};
	const on = (month: number, day: number, name: HolidayName, more?: Omit<Holiday, 'name'>) => add(new Date(y, month - 1, day), name, more);
	const e = easter(y);
	const after = (days: number, name: HolidayName) => add(new Date(y, e.getMonth(), e.getDate() + days), name);

	if (region === 'us') {
		// One on a Saturday is taken on Friday, one on a Sunday on Monday.
		const fixed = (of: number, month: number, day: number, name: HolidayName) => {
			const d = new Date(of, month - 1, day);
			const off = d.getDay() === 6 ? -1 : d.getDay() === 0 ? 1 : 0;
			if (of === y) add(d, name);
			const other = new Date(of, month - 1, day + off);
			if (off && other.getFullYear() === y) add(other, name, { instead: true });
		};
		fixed(y, 1, 1, 'newYear');
		fixed(y + 1, 1, 1, 'newYear');
		add(nth(y, 1, 1, 3), 'king');
		add(nth(y, 2, 1, 3), 'presidents');
		add(nth(y, 5, 1, -1), 'memorial');
		if (y >= 2021) fixed(y, 6, 19, 'juneteenth');
		fixed(y, 7, 4, 'independence');
		add(nth(y, 9, 1, 1), 'laborDay');
		add(nth(y, 10, 1, 2), 'columbus');
		fixed(y, 11, 11, 'veterans');
		add(nth(y, 11, 4, 4), 'thanksgiving');
		fixed(y, 12, 25, 'christmas');
		return out;
	}
	if (region === 'gb') {
		on(1, 1, 'newYear');
		const first = new Date(y, 0, 1).getDay();
		if (first === 6 || first === 0) on(1, first === 6 ? 3 : 2, 'newYear', { instead: true });
		after(-2, 'goodFriday');
		after(1, 'easterMonday');
		add(nth(y, 5, 1, 1), 'earlyMay');
		add(nth(y, 5, 1, -1), 'spring');
		add(nth(y, 8, 1, -1), 'summer');
		on(12, 25, 'christmas');
		on(12, 26, 'boxing');
		const xmas = new Date(y, 11, 25).getDay();
		if (xmas === 6 || xmas === 0) on(12, 27, 'christmas', { instead: true });
		if (xmas === 6 || xmas === 5) on(12, 28, 'boxing', { instead: true });
		return out;
	}
	if (region === 'ch') {
		// Those of every canton; the others differ from one to the next.
		on(1, 1, 'newYear');
		after(39, 'ascension');
		on(8, 1, 'swiss');
		on(12, 25, 'christmas');
		return out;
	}
	on(1, 1, 'newYear');
	after(1, 'easterMonday');
	on(5, 1, 'labour');
	after(39, 'ascension');
	after(50, 'whitMonday');
	on(12, 25, 'christmas');
	on(12, 26, 'secondChristmas');
	if (region === 'at') {
		on(1, 6, 'epiphany');
		after(60, 'corpusChristi');
		on(8, 15, 'assumption');
		on(10, 26, 'atNational');
		on(11, 1, 'allSaints');
		on(12, 8, 'immaculate');
		return out;
	}
	const land = region.slice(3) as State | '';
	const some = (...l: State[]) => l.includes(land as State);
	after(-2, 'goodFriday');
	on(10, 3, 'unity');
	if (some('bw', 'by', 'st')) on(1, 6, 'epiphany');
	if ((some('be') && y >= 2019) || (some('mv') && y >= 2023)) on(3, 8, 'women');
	if (some('bb')) {
		after(0, 'easter');
		after(49, 'whitSunday');
	}
	if (some('bw', 'by', 'he', 'nw', 'rp', 'sl')) after(60, 'corpusChristi');
	if (some('sl')) on(8, 15, 'assumption');
	if (some('by')) on(8, 15, 'assumption', { part: true });
	if (some('th') && y >= 2019) on(9, 20, 'children');
	if (y === 2017 || some('bb', 'mv', 'sn', 'st', 'th') || (some('hb', 'hh', 'ni', 'sh') && y >= 2018)) on(10, 31, 'reformation');
	if (some('bw', 'by', 'nw', 'rp', 'sl')) on(11, 1, 'allSaints');
	// The Wednesday before 23 November.
	if (some('sn')) add(new Date(y, 10, 22 - ((new Date(y, 10, 22).getDay() - 3 + 7) % 7)), 'repentance');
	// Berlin's, for one year each.
	if (some('be') && y === 2025) on(5, 8, 'liberation');
	if (some('be') && y === 2028) on(6, 17, 'uprising');
	return out;
}

const known = new Map<string, Map<string, Holiday[]>>();

/** The public holidays of a day. */
export function holidaysOn(region: string | undefined, d: Date): Holiday[] {
	if (!region) return [];
	const k = region + d.getFullYear();
	let days = known.get(k);
	if (!days) known.set(k, (days = year(region as HolidayRegion, d.getFullYear())));
	return days.get(key(d)) ?? [];
}

/** Whether a day is off everywhere in the region, or taken instead. */
export const dayOff = (region: string | undefined, d: Date) => holidaysOn(region, d).some((h) => !h.part);
