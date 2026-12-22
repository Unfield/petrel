// Drag and drop of messages onto folders and labels, as in Gmail and
// Outlook: rows drag their conversation (or the selection), sidebar items
// take them.
import type { MailStore } from './store.svelte';

export const DRAG_TYPE = 'application/x-petrel-items';

/** Folders that can't take messages dropped on them. */
const CLOSED = new Set(['drafts', 'sent', 'snoozed', 'scheduled']);

export function canDrop(target: string) {
	return !CLOSED.has(target);
}

/** Starts dragging rows: the selection if the row is in it, else the row. */
export function startDrag(e: DragEvent, store: MailStore, id: string) {
	const ids = store.checked.has(id) ? [...store.checked] : [id];
	const dt = e.dataTransfer;
	if (!dt) return;
	dt.effectAllowed = 'move';
	dt.setData(DRAG_TYPE, JSON.stringify(ids));
	dt.setData('text/plain', ids.length === 1 ? (store.item(ids[0])?.latest.subject ?? '') : String(ids.length));
	// A small badge follows the pointer instead of the whole row.
	const badge = document.createElement('div');
	badge.className = 'drag-badge';
	badge.textContent = ids.length === 1 ? store.item(ids[0])?.latest.subject || '—' : String(ids.length);
	document.body.append(badge);
	dt.setDragImage(badge, 12, 12);
	setTimeout(() => badge.remove());
}

/** A sidebar item that takes dropped messages. */
export function dropTarget(node: HTMLElement, opts: { store: MailStore; target: string }) {
	let depth = 0;
	const ours = (e: DragEvent) => !!e.dataTransfer?.types.includes(DRAG_TYPE) && canDrop(opts.target);
	const over = (e: DragEvent) => {
		if (!ours(e)) return;
		e.preventDefault();
		e.stopPropagation();
		if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
	};
	const enter = (e: DragEvent) => {
		if (!ours(e)) return;
		depth++;
		node.classList.add('drop-hover');
	};
	const leave = () => {
		if (--depth <= 0) (depth = 0), node.classList.remove('drop-hover');
	};
	const drop = (e: DragEvent) => {
		if (!ours(e)) return;
		e.preventDefault();
		e.stopPropagation();
		depth = 0;
		node.classList.remove('drop-hover');
		try {
			const ids = JSON.parse(e.dataTransfer?.getData(DRAG_TYPE) || '[]');
			if (Array.isArray(ids) && ids.length) opts.store.dropOn(ids, opts.target);
		} catch {
			/* not ours after all */
		}
	};
	node.addEventListener('dragover', over);
	node.addEventListener('dragenter', enter);
	node.addEventListener('dragleave', leave);
	node.addEventListener('drop', drop);
	return {
		update(o: typeof opts) {
			opts = o;
		},
		destroy() {
			node.removeEventListener('dragover', over);
			node.removeEventListener('dragenter', enter);
			node.removeEventListener('dragleave', leave);
			node.removeEventListener('drop', drop);
		}
	};
}
