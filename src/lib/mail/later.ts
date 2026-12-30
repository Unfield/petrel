import type { MessageKey } from '@ternkit/tern';

/** That many days from now, at that hour. */
export function dayAt(days: number, hour: number): Date {
	const d = new Date();
	d.setDate(d.getDate() + days);
	d.setHours(hour, 0, 0, 0);
	return d;
}

/** Times to send a message later: tomorrow morning and afternoon, and
 * Monday morning unless that's tomorrow. */
export function sendTimes(): { label: MessageKey; at: Date }[] {
	const list: { label: MessageKey; at: Date }[] = [
		{ label: 'm.sl.tomorrowMorning', at: dayAt(1, 8) },
		{ label: 'm.sl.tomorrowAfternoon', at: dayAt(1, 13) }
	];
	const toMonday = (8 - new Date().getDay()) % 7 || 7;
	if (toMonday > 1) list.push({ label: 'm.sl.monday', at: dayAt(toMonday, 8) });
	return list;
}

/** A time as a datetime-local field has it. */
export function localInput(d: Date): string {
	const p = (n: number) => String(n).padStart(2, '0');
	return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}
