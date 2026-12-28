// Swiping a row in the list with a finger, as in Gmail's and Outlook's
// phone apps: the row follows the finger, the action shows under it, and
// far enough across, letting go does it.
import type { Attachment } from 'svelte/attachments';

export type SwipeLook = { label: string; color: string; icon: string; /** The row leaves the list. */ leaves: boolean };

export type SwipeOptions = {
	/** What a swipe that way does to the row, or null for nothing. */
	look: (id: string, dir: 'left' | 'right') => SwipeLook | null;
	run: (id: string, dir: 'left' | 'right') => void;
};

/** For the list: its rows have data-id. */
export function swipe(o: SwipeOptions): Attachment<HTMLElement> {
	return (list) => {
		let row: HTMLElement | null = null;
		let under: HTMLElement | null = null;
		let x = 0;
		let y = 0;
		let dx = 0;
		let swiping = false;
		let look: SwipeLook | null = null;
		let last = 0;
		let speed = 0;
		let seen = 0;

		const dir = () => (dx > 0 ? 'right' : 'left');
		/** Far enough, or a quick flick. */
		const enough = () => !!look && (Math.abs(dx) > Math.min(140, list.clientWidth * 0.35) || (Math.abs(dx) > 50 && speed * Math.sign(dx) > 0.6));

		function paint() {
			if (!row) return;
			look = dx ? o.look(row.dataset.id!, dir()) : null;
			row.style.transform = `translateX(${look ? dx : dx * 0.15}px)`; // nothing that way: it holds back
			if (!under) {
				under = document.createElement('div');
				under.className = 'swipe-under';
				under.setAttribute('aria-hidden', 'true');
				under.style.top = row.offsetTop + 'px';
				under.style.height = row.offsetHeight + 'px';
				list.append(under);
			}
			under.style.background = look?.color ?? 'transparent';
			under.dataset.dir = dir();
			under.classList.toggle('enough', enough());
			const html = look ? look.icon : '';
			if (under.dataset.look !== (look?.label ?? '')) {
				under.dataset.look = look?.label ?? '';
				under.innerHTML = html; // our own icon
				const s = document.createElement('span');
				s.textContent = look?.label ?? '';
				under.append(s);
			}
		}

		function end(done: boolean) {
			const r = row;
			const u = under;
			const go = done && swiping && enough();
			const d = dir();
			row = under = null;
			if (!r || !swiping) return;
			swiping = false;
			r.style.transition = 'transform .18s ease-out';
			const back = () => {
				r.style.transition = r.style.transform = r.style.zIndex = '';
				u?.remove();
			};
			const id = r.dataset.id!;
			if (go && look!.leaves) {
				r.style.transform = `translateX(${d === 'right' ? 100 : -100}%)`;
				setTimeout(() => {
					o.run(id, d);
					u?.remove();
					// If the row is still here (the server refused), it comes back.
					setTimeout(back, 600);
				}, 160);
			} else {
				if (go) o.run(id, d);
				r.style.transform = 'none';
				setTimeout(back, 180);
			}
		}

		const start = (e: TouchEvent) => {
			if (e.touches.length > 1) return end(false);
			const t = e.touches[0];
			// The screen's edge is the browser's own way back.
			if (t.clientX < 24 || t.clientX > innerWidth - 24) return;
			row = (e.target as HTMLElement).closest<HTMLElement>('.row[data-id]');
			x = last = t.clientX;
			y = t.clientY;
			dx = speed = 0;
			seen = e.timeStamp;
			swiping = false;
		};
		const move = (e: TouchEvent) => {
			if (!row) return;
			const t = e.touches[0];
			dx = t.clientX - x;
			if (!swiping) {
				const dy = Math.abs(t.clientY - y);
				if (dy > 10 && dy > Math.abs(dx)) return void (row = null); // scrolling
				if (Math.abs(dx) < 12 || Math.abs(dx) < dy * 1.5) return;
				swiping = true;
				x = t.clientX; // from here, without a jump
				dx = 0;
				row.style.transition = 'none';
				row.style.zIndex = '1';
			}
			if (e.cancelable) e.preventDefault();
			speed = (t.clientX - last) / Math.max(1, e.timeStamp - seen);
			last = t.clientX;
			seen = e.timeStamp;
			paint();
		};
		const up = () => end(true);
		const cancel = () => end(false);
		list.addEventListener('touchstart', start, { passive: true });
		list.addEventListener('touchmove', move, { passive: false });
		list.addEventListener('touchend', up);
		list.addEventListener('touchcancel', cancel);
		return () => {
			list.removeEventListener('touchstart', start);
			list.removeEventListener('touchmove', move);
			list.removeEventListener('touchend', up);
			list.removeEventListener('touchcancel', cancel);
			under?.remove();
		};
	};
}
