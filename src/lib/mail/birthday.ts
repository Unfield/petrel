// Birthdays as contacts have them: 1990-05-12, or --05-12 without the year.

import type { Contact } from './types';
import { locale } from './util';

export function readBirthday(s: string | undefined): { year?: number; month: number; day: number } | null {
	const x = /^(\d{4}|-)-(\d\d)-(\d\d)$/.exec(s ?? '');
	return x && { year: x[1] === '-' ? undefined : +x[1], month: +x[2], day: +x[3] };
}

export const writeBirthday = (day: string, month: string, year: string) => (day || month || year ? `${year ? year.padStart(4, '0') : '-'}-${month.padStart(2, '0')}-${day.padStart(2, '0')}` : '');

/** "12 May 1990", in the reader's language. */
export function birthdayText(s: string): string {
	const b = readBirthday(s);
	if (!b) return '';
	return new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'long', ...(b.year ? { year: 'numeric' } : {}) }).format(new Date(b.year ?? 2000, b.month - 1, b.day));
}

/** Who has their birthday on a day, and how old they get if that's known.
 * A 29 February is kept on the 28th in other years. */
export function birthdaysOn(people: Contact[], d: Date): { c: Contact; age?: number }[] {
	const leap = new Date(d.getFullYear(), 1, 29).getMonth() === 1;
	const out: { c: Contact; age?: number }[] = [];
	for (const c of people) {
		const b = readBirthday(c.birthday);
		if (!b || !c.saved) continue;
		const day = b.month === 2 && b.day === 29 && !leap ? 28 : b.day;
		if (b.month !== d.getMonth() + 1 || day !== d.getDate()) continue;
		const age = b.year ? d.getFullYear() - b.year : undefined;
		if (age === undefined || age >= 0) out.push({ c, age: age || undefined });
	}
	return out;
}
