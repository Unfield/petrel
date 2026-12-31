import { anchored } from './anchored';
import { locale } from './util';

const two = (n: number) => String(n).padStart(2, '0');
const mins = (v: string) => +v.slice(0, 2) * 60 + +v.slice(3, 5);

/** The times to pick from: every half hour, or after a start the quarters of
 * the first hour and then the half hours, until midnight. */
export function timesFrom(after?: string): { v: string; long: number }[] {
	if (!after) return Array.from({ length: 48 }, (_, i) => ({ v: `${two(i >> 1)}:${i % 2 ? '30' : '00'}`, long: 0 }));
	const out: { v: string; long: number }[] = [];
	for (let long = 15, at = mins(after) + 15; at < 1440; long += long < 60 ? 15 : 30, at = mins(after) + long) out.push({ v: `${two(Math.floor(at / 60))}:${two(at % 60)}`, long });
	return out;
}

function span(long: number): string {
	const hours = long >= 60;
	return new Intl.NumberFormat(locale(), { style: 'unit', unit: hours ? 'hour' : 'minute', unitDisplay: 'short', maximumFractionDigits: 1 }).format(hours ? long / 60 : long);
}

/** A click on a time field lists times below it, as in Google Calendar; after()
 * is the start an end belongs to, for how long each one makes it. Typing works
 * as ever, and a phone keeps its own wheel. */
export const timeList = (after?: () => string | undefined) => (field: HTMLInputElement) => {
	field.classList.add('listed');
	let shut: (() => void) | undefined;
	const close = () => (shut?.(), (shut = undefined));
	function mark(pop: HTMLElement) {
		for (const o of pop.children) o.setAttribute('aria-selected', String((o as HTMLElement).dataset.v === field.value));
	}
	function open() {
		if (shut || field.disabled || field.readOnly || matchMedia('(pointer: coarse)').matches) return;
		const list = timesFrom(after?.() || undefined);
		if (!list.length) return;
		const pop = document.createElement('div');
		pop.className = 'pop time-list';
		pop.popover = 'manual';
		pop.setAttribute('role', 'listbox');
		pop.setAttribute('aria-label', field.getAttribute('aria-label') ?? '');
		const said = new Intl.DateTimeFormat(locale(), { hour: 'numeric', minute: '2-digit' });
		for (const { v, long } of list) {
			const o = document.createElement('div');
			o.setAttribute('role', 'option');
			o.dataset.v = v;
			o.textContent = said.format(new Date(2026, 0, 1, +v.slice(0, 2), +v.slice(3)));
			if (long) {
				const s = document.createElement('span');
				s.textContent = span(long);
				o.append(' ', s);
			}
			pop.append(o);
		}
		// The field keeps the cursor.
		const down = (e: MouseEvent) => e.preventDefault();
		const pick = (e: MouseEvent) => {
			const v = (e.target as HTMLElement).closest<HTMLElement>('[data-v]')?.dataset.v;
			if (!v) return;
			close();
			field.value = v;
			field.dispatchEvent(new Event('input', { bubbles: true }));
			field.dispatchEvent(new Event('change', { bubbles: true }));
		};
		const typed = () => mark(pop);
		pop.addEventListener('mousedown', down);
		pop.addEventListener('click', pick);
		field.addEventListener('input', typed);
		field.after(pop);
		mark(pop);
		const off = anchored(() => field, close, false, true)(pop);
		pop.style.minWidth = `${field.offsetWidth}px`;
		// At its time, or the next one listed.
		const near = [...pop.children].find((o) => (o as HTMLElement).dataset.v! >= (field.value || '08:00')) as HTMLElement | undefined;
		if (near) pop.scrollTop = near.offsetTop - pop.clientHeight / 2 + near.offsetHeight / 2;
		shut = () => {
			off();
			field.removeEventListener('input', typed);
			pop.remove();
		};
	}
	const enter = (e: KeyboardEvent) => (e.key === 'Enter' || e.key === 'Tab') && close();
	field.addEventListener('click', open);
	field.addEventListener('blur', close);
	field.addEventListener('keydown', enter);
	return () => {
		close();
		field.removeEventListener('click', open);
		field.removeEventListener('blur', close);
		field.removeEventListener('keydown', enter);
	};
};
