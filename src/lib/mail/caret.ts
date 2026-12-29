/** Where the cursor is on the page, within an element that's written in. */
function caretIn(el: HTMLElement): { top: number; bottom: number } | null {
	const sel = getSelection();
	if (!sel?.rangeCount || !el.contains(sel.focusNode)) return null;
	const r = document.createRange();
	r.setStart(sel.focusNode!, sel.focusOffset);
	const at = r.getClientRects()[0];
	if (at) return at;
	// An empty line has no rectangle of its own: its element has, or the
	// line break the cursor stands at.
	const n = sel.focusNode!;
	const near = n instanceof Element ? (n.childNodes[sel.focusOffset] ?? n.childNodes[sel.focusOffset - 1] ?? n) : n.parentElement;
	const box = (near instanceof Element ? near : n.parentElement)?.getBoundingClientRect();
	if (!box) return null;
	const line = parseFloat(getComputedStyle(el).lineHeight) || 24;
	return { top: box.top, bottom: near === el || box.height > line * 2 ? box.top + line : box.bottom };
}

/** On a text written in the page, not in a window: keeps the line with the
 * cursor above the bar that sticks to the lower edge. The browser thinks it
 * is in sight there. Also while what's above still loads and pushes it down,
 * until one scrolls. */
export const aboveBar = (bar: () => HTMLElement | null | undefined, scroller: () => HTMLElement | null | undefined) => (el: HTMLElement) => {
	const look = () => {
		const box = scroller(), foot = bar();
		const at = document.activeElement === el && caretIn(el);
		if (!box || !foot || !at) return;
		const under = at.bottom + 14 - foot.getBoundingClientRect().top;
		if (under > 0) box.scrollTop += under;
	};
	const soon = () => requestAnimationFrame(look);
	const sized = new ResizeObserver(look);
	const stop = () => sized.disconnect();
	const timer = setTimeout(stop, 2000);
	const inner = scroller()?.firstElementChild;
	if (inner) sized.observe(inner);
	soon();
	el.addEventListener('input', soon);
	el.addEventListener('keyup', soon);
	el.addEventListener('focus', soon);
	addEventListener('wheel', stop, { capture: true, passive: true });
	addEventListener('touchstart', stop, { capture: true, passive: true });
	return () => {
		clearTimeout(timer);
		stop();
		el.removeEventListener('input', soon);
		el.removeEventListener('keyup', soon);
		el.removeEventListener('focus', soon);
		removeEventListener('wheel', stop, true);
		removeEventListener('touchstart', stop, true);
	};
};
