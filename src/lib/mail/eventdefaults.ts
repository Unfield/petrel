// How new events start out, and how reminders read.
import { t } from '@ternkit/tern';
import type { Prefs } from './types';

export const LENGTHS = [15, 30, 45, 60, 90, 120];
export const REMINDERS = [0, 5, 10, 15, 30, 60, 120, 1440, 2880, 10080];

/** How many minutes a new event takes. With a break after it, as Google's
 * speedy meetings, five less, or ten from an hour on. */
export function eventLength(p: Pick<Prefs, 'eventMinutes' | 'eventEarly'>): number {
	const n = p.eventMinutes ?? 60;
	return p.eventEarly && n >= 30 ? n - (n < 60 ? 5 : 10) : n;
}

/** "15 minutes before", "1 day before", "At start". */
export function reminderText(m: number) {
	if (m === 0) return t('cal.rem.atStart');
	if (m % 1440 === 0) return t('cal.rem.days', { n: m / 1440 });
	if (m % 60 === 0) return t('cal.rem.hours', { n: m / 60 });
	return t('cal.rem.minutes', { n: m });
}
