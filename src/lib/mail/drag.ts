// Drag and drop of messages onto folders and labels, as in Gmail and
// Outlook: rows drag their conversation (or the selection), sidebar items
// take them.
import type { MailStore } from './store.svelte';
import { emlName } from './util';

export const DRAG_TYPE = 'application/x-petrel-items';

/** Folders that can't take messages dropped on them. */
const CLOSED = new Set(['drafts', 'sent', 'snoozed', 'scheduled', 'all']);

export function canDrop(target: string) {
	return !CLOSED.has(target);
}

/** Starts dragging rows: the selection if the row is in it, else the row. */
export function startDrag(e: DragEvent, store: MailStore, id: string) {
	const ids = store.checked.has(id) ? [...store.checked] : [id];
	const dt = e.dataTransfer;
	if (!dt) return;
	dt.effectAllowed = 'copyMove';
	dt.setData(DRAG_TYPE, JSON.stringify(ids));
	// Onto the desktop, one goes as a file (Chrome and Edge).
	const m = ids.length === 1 ? store.item(ids[0])?.latest : undefined;
	if (m) dt.setData('DownloadURL', `message/rfc822:${emlName(m.subject)}:${new URL(`/api/mail/raw?id=${encodeURIComponent(m.id)}&download=1`, location.href)}`);
	dt.setData('text/plain', ids.length === 1 ? (store.item(ids[0])?.latest.subject ?? '') : String(ids.length));
	// A small badge follows the pointer instead of the whole row.
	const badge = document.createElement('div');
	badge.className = 'drag-badge';
	badge.textContent = ids.length === 1 ? store.item(ids[0])?.latest.subject || '—' : String(ids.length);
	(document.querySelector('.pm') ?? document.body).append(badge);
	dt.setDragImage(badge, 12, 12);
	setTimeout(() => badge.remove());
}

/** Whether what is dragged from the desktop may be mail: until it's let go
 * the browser tells only the kinds of the files, and not even of all. */
export function mailFiles(e: DragEvent): boolean {
	const files = [...(e.dataTransfer?.items ?? [])].filter((i) => i.kind === 'file');
	return files.length > 0 ? files.some((i) => ['', 'message/rfc822', 'application/mbox', 'application/octet-stream'].includes(i.type)) : !!e.dataTransfer?.types.includes('Files');
}

/** A sidebar item that takes dropped messages, and mail kept in files. */
export const dropTarget = (opts: { store: MailStore; target: string; account?: 'all' | number }) => (node: HTMLElement) => {
	let depth = 0;
	const files = (e: DragEvent) => mailFiles(e) && !!opts.store.importBox(opts.target, opts.account);
	const ours = (e: DragEvent) => (!!e.dataTransfer?.types.includes(DRAG_TYPE) && canDrop(opts.target)) || files(e);
	const over = (e: DragEvent) => {
		if (!ours(e)) return;
		e.preventDefault();
		e.stopPropagation();
		if (e.dataTransfer) e.dataTransfer.dropEffect = files(e) ? 'copy' : 'move';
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
		if (files(e)) return void opts.store.importMail([...(e.dataTransfer?.files ?? [])], opts.target, opts.account);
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
	return () => {
		node.removeEventListener('dragover', over);
		node.removeEventListener('dragenter', enter);
		node.removeEventListener('dragleave', leave);
		node.removeEventListener('drop', drop);
	};
};
