// Dragging a task from the list to when it's due: a day in the calendar or
// its small month, or a group of the list, as in Gmail and Outlook.

const PLACES = '.mday, .allday, .col[data-day], .mini-grid [data-day], [data-due]';

/** Follows the pointer from a press on a task. Dropped on a day, `done` gets
 * it: YYYY-MM-DD, or '' for no date. */
export function carryTask(ev: PointerEvent, title: string, dayOf: (at: number) => string, done: (due: string) => void) {
	if (ev.button !== 0 || ev.pointerType === 'touch' || (ev.target as Element).closest('input, textarea, select, .tk-check')) return;
	const x0 = ev.clientX, y0 = ev.clientY;
	let badge: HTMLElement | undefined;
	let place: HTMLElement | undefined;
	const mark = (to: HTMLElement | undefined) => {
		if (to === place) return;
		place?.classList.remove('task-over');
		place = to;
		place?.classList.add('task-over');
	};
	const move = (m: PointerEvent) => {
		if (!badge) {
			if (Math.hypot(m.clientX - x0, m.clientY - y0) < 6) return;
			badge = document.createElement('div');
			badge.className = 'drag-badge carrying';
			badge.textContent = title;
			(document.querySelector('.pm') ?? document.body).append(badge);
			getSelection()?.removeAllRanges();
		}
		badge.style.transform = `translate(${m.clientX + 12}px, ${m.clientY + 12}px)`;
		mark(document.elementsFromPoint(m.clientX, m.clientY).find((x): x is HTMLElement => x.matches(PLACES)));
	};
	const end = (cancel: boolean) => {
		removeEventListener('pointermove', move);
		removeEventListener('pointerup', up);
		removeEventListener('pointercancel', off);
		removeEventListener('keydown', key, true);
		const to = place;
		mark(undefined);
		if (!badge) return;
		badge.remove();
		// The click that ends a drag opens nothing.
		const still = (e: MouseEvent) => (e.preventDefault(), e.stopPropagation());
		addEventListener('click', still, { capture: true, once: true });
		setTimeout(() => removeEventListener('click', still, true));
		if (!cancel && to) done(to.dataset.due ?? dayOf(Number(to.dataset.day)));
	};
	const up = () => end(false);
	const off = () => end(true);
	const key = (e: KeyboardEvent) => {
		if (e.key !== 'Escape' || !badge) return;
		e.preventDefault();
		e.stopPropagation();
		end(true);
	};
	addEventListener('pointermove', move);
	addEventListener('pointerup', up);
	addEventListener('pointercancel', off);
	addEventListener('keydown', key, true);
}
