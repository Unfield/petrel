// Where the keyboard is while dialogs and menus are open: it stays in them,
// and goes back where it was once they close.
import { untrack } from 'svelte';

/** Where the focus came from, for each element that got it. */
const from = new WeakMap<Element, Element | null>();
if (typeof document !== 'undefined') document.addEventListener('focusin', (e) => from.set(e.target as Element, e.relatedTarget as Element | null), true);

const ALL = 'button, a[href], input, select, textarea, summary, audio, video, iframe, [contenteditable="true"], [tabindex]';
const shown = (x: HTMLElement) => x.getClientRects().length > 0 && !(x as HTMLButtonElement).disabled;

/** Tab at the end of el goes on at its start, and the other way round. */
function cycle(el: HTMLElement, e: KeyboardEvent) {
	const all = [...el.querySelectorAll<HTMLElement>(ALL)].filter((x) => x.tabIndex >= 0 && shown(x));
	const on = document.activeElement;
	if (!all.length) return e.preventDefault();
	if (e.shiftKey ? on !== all[0] && on !== el : on !== all.at(-1)) return;
	e.preventDefault();
	(e.shiftKey ? all.at(-1) : all[0])!.focus();
}

/** For a dialog over the page. One of its own may take the focus first.
 * What reacts to the focus moving reads state: that must not run this again. */
export const modal = (el: HTMLElement) => untrack(() => hold(el));
function hold(el: HTMLElement) {
	const on = document.activeElement;
	const own = on && el.contains(on);
	const before = (own ? from.get(on) : on) as HTMLElement | null | undefined;
	if (!own) {
		el.tabIndex = -1;
		el.focus({ preventScroll: true });
	}
	const key = (e: KeyboardEvent) => e.key === 'Tab' && cycle(el, e);
	el.addEventListener('keydown', key);
	return () => {
		el.removeEventListener('keydown', key);
		const now = document.activeElement;
		// What closed it may have sent the focus somewhere itself.
		if (now && now !== document.body && !el.contains(now)) return;
		if (before?.isConnected && before !== document.body) before.focus({ preventScroll: true });
	};
}

/** For the field on top of a menu: with a mouse, typing can start at once; on
 * a phone the keyboard would cover the menu. Once the menu closes, the focus
 * goes back to what opened it. */
export const typing = (el: HTMLElement) => untrack(() => {
	if (!matchMedia('(hover: hover)').matches) return;
	const before = document.activeElement as HTMLElement | null;
	el.focus({ preventScroll: true });
	// In a popover not open yet.
	if (document.activeElement !== el) setTimeout(() => el.focus({ preventScroll: true }));
	return () => setTimeout(() => document.activeElement === document.body && before?.isConnected && before.focus({ preventScroll: true }));
});

let menu: HTMLElement | null = null;
let opener: HTMLElement | null = null;

/** The arrow keys, Home, End and Tab in whichever menu is open. True when
 * the key was for it. */
export function menuKeys(e: KeyboardEvent): boolean {
	if (menu) setTimeout(menuDone);
	if (e.metaKey || e.ctrlKey || e.altKey || !['ArrowDown', 'ArrowUp', 'Home', 'End', 'Tab'].includes(e.key)) return false;
	const open = [...document.querySelectorAll<HTMLElement>('.pop[role=menu]')].filter(shown).at(-1);
	const on = document.activeElement as HTMLElement | null;
	// A field has these keys for itself.
	if (!open || (e.key !== 'Tab' && on?.closest('input, textarea, select, [contenteditable="true"]'))) return false;
	const inside = open.contains(on);
	if (e.key === 'Tab') {
		if (inside && on !== open) cycle(open, e);
		// Text being written keeps the focus, whatever is open above it.
		if (inside || on?.closest('[contenteditable="true"], input, textarea')) return e.defaultPrevented;
	}
	const items = [...open.querySelectorAll<HTMLElement>('button, a[href]')].filter(shown);
	if (!items.length) return false;
	if (!inside) [menu, opener] = [open, on];
	const at = items.indexOf(on!);
	const last = items.length - 1;
	const to = e.key === 'Home' ? 0 : e.key === 'End' ? last : e.key === 'ArrowUp' || (e.key === 'Tab' && e.shiftKey) ? (at > 0 ? at - 1 : last) : at < last ? at + 1 : 0;
	e.preventDefault();
	items[to].focus();
	return true;
}
/** Once the menu closed, the focus goes back to what it was opened from. */
export function menuDone() {
	if (!menu || (menu.isConnected && shown(menu))) return;
	if (document.activeElement === document.body && opener?.isConnected) opener.focus({ preventScroll: true });
	menu = opener = null;
}

/** A group of role=radio buttons, by keyboard as real ones: Tab stops at the
 * chosen one, the arrow keys choose the next. */
export function radios(node: HTMLElement) {
	const all = () => [...node.querySelectorAll<HTMLElement>('[role=radio]')];
	const stops = () => {
		const list = all();
		const on = list.find((b) => b.getAttribute('aria-checked') === 'true') ?? list[0];
		for (const b of list) b.tabIndex = b === on ? 0 : -1;
	};
	const key = (e: KeyboardEvent) => {
		const list = all();
		const i = list.indexOf(e.target as HTMLElement);
		if (i < 0 || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
		const by = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
		const to = e.key === 'Home' ? 0 : e.key === 'End' ? list.length - 1 : by ? (i + by + list.length) % list.length : -1;
		if (to < 0) return;
		e.preventDefault();
		e.stopPropagation();
		list[to].focus();
		list[to].click();
	};
	stops();
	const seen = new MutationObserver(stops);
	seen.observe(node, { subtree: true, childList: true, attributeFilter: ['aria-checked'] });
	node.addEventListener('keydown', key);
	return () => (seen.disconnect(), node.removeEventListener('keydown', key));
}
