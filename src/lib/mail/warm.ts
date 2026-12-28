// Fetches ahead what the pointer rests on: a moment's rest is meant, a
// pointer passing by isn't.
export function rest(run: () => void, ms = 90) {
	return (el: HTMLElement) => {
		let timer: ReturnType<typeof setTimeout> | undefined;
		const enter = (e: PointerEvent) => {
			if (e.pointerType === 'mouse') timer = setTimeout(run, ms);
		};
		const leave = () => clearTimeout(timer);
		el.addEventListener('pointerenter', enter);
		el.addEventListener('pointerleave', leave);
		return () => {
			leave();
			el.removeEventListener('pointerenter', enter);
			el.removeEventListener('pointerleave', leave);
		};
	};
}
