/** Puts a menu where the pointer is, inside the screen. A click elsewhere, or
 * scrolling, closes it. */
export const atPointer = (x: number, y: number, close: () => void) => (el: HTMLElement) => {
	const r = el.getBoundingClientRect();
	el.style.left = Math.max(8, Math.min(x, innerWidth - r.width - 8)) + 'px';
	el.style.top = Math.max(8, y + r.height > innerHeight - 8 ? y - r.height : y) + 'px';
	const off = () => close();
	const on = ['petrel:closemenus', 'blur', 'resize', 'wheel'];
	for (const w of on) window.addEventListener(w, off, { passive: true });
	return () => {
		for (const w of on) window.removeEventListener(w, off);
	};
};

/** Shows an element in the top layer at its button, inside the screen: below
 * it, or above where there is no room (or when asked), from its end or its
 * start. A click elsewhere or Escape closes it. */
export const anchored = (button: () => HTMLElement | null | undefined, close: () => void, above = false, start = above) => (pop: HTMLElement) => {
	pop.showPopover?.();
	const place = () => {
		const b = button()?.getBoundingClientRect();
		if (!b) return;
		const w = pop.offsetWidth, h = pop.offsetHeight;
		const up = above ? b.top - h - 8 >= 8 : b.bottom + 6 + h > innerHeight - 8 && b.top > innerHeight - b.bottom;
		const left = start ? b.left : b.right - w;
		pop.style.left = `${Math.round(Math.max(8, Math.min(left, innerWidth - w - 8)))}px`;
		pop.style.top = `${Math.round(Math.max(8, up ? b.top - h - 6 : Math.min(b.bottom + 6, innerHeight - h - 8)))}px`;
	};
	place();
	const away = (e: MouseEvent) => !pop.contains(e.target as Node) && !button()?.contains(e.target as Node) && close();
	const esc = (e: KeyboardEvent) => {
		if (e.key !== 'Escape') return;
		e.stopPropagation();
		close();
		button()?.focus();
	};
	addEventListener('resize', place);
	addEventListener('scroll', place, true);
	addEventListener('mousedown', away, true);
	addEventListener('keydown', esc, true);
	return () => {
		removeEventListener('resize', place);
		removeEventListener('scroll', place, true);
		removeEventListener('mousedown', away, true);
		removeEventListener('keydown', esc, true);
	};
};
