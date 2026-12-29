// How an event repeats, in words, and what fits the day it starts on.

import { t } from '@ternkit/tern';
import type { RepeatRule } from './types';
import { locale } from './util';

/** Monday is 0, as in the rules. */
export const weekdayOf = (d: Date) => (d.getDay() + 6) % 7;
/** The days worked, unless set in Settings: Monday to Friday. */
export const WORKDAYS = [0, 1, 2, 3, 4];
/** A weekday's name; 4 January 2027 is a Monday. */
export const weekdayName = (n: number, weekday: 'long' | 'short' | 'narrow') => new Intl.DateTimeFormat(locale(), { weekday }).format(new Date(2027, 0, 4 + n));
/** Which such weekday of its month a day is, and whether it is the last. */
export const nthOf = (d: Date) => ({ n: Math.floor((d.getDate() - 1) / 7) + 1, last: new Date(d.getFullYear(), d.getMonth(), d.getDate() + 7).getMonth() !== d.getMonth() });

export const nthText = (nth: number, start: Date) => t(nth < 0 ? 'cal.rule.onLast' : 'cal.rule.onNth', { n: nth, day: weekdayName(weekdayOf(start), 'long') });

export function ruleText(r: RepeatRule, start: Date): string {
	let s = t(`cal.rule.every.${r.freq}`, { n: r.interval });
	if (r.freq === 'weekly' && r.days?.length) s += ' ' + t('cal.rule.onDays', { days: r.days.map((d) => weekdayName(d, r.days!.length > 1 ? 'short' : 'long')).join(', ') });
	if (r.nth) s += ' ' + nthText(r.nth, start);
	if (r.until) s += ', ' + t('cal.rule.untilDay', { day: new Intl.DateTimeFormat(locale(), { dateStyle: 'medium' }).format(new Date(r.until + 'T00:00')) });
	else if (r.count) s += ', ' + t('cal.rule.times', { n: r.count });
	return s;
}

/** The ISO week's number: the one with the year's first Thursday is 1. */
export function weekNumber(d: Date): number {
	const thursday = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 3 - weekdayOf(d));
	const first = new Date(thursday.getFullYear(), 0, 4);
	return 1 + Math.round((+thursday - +new Date(first.getFullYear(), 0, 4 + 3 - weekdayOf(first))) / (7 * 864e5));
}
