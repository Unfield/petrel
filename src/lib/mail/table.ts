// Tables in a message being written, as in Outlook. Their look is inline:
// it's what every mail program keeps.

export const CELL = 'border:1px solid #b8bec8;padding:6px 10px;min-width:48px;vertical-align:top;text-align:start';

export function tableHTML(rows: number, cols: number): string {
	const row = `<tr>${`<td style="${CELL}"><br></td>`.repeat(cols)}</tr>`;
	return `<table style="border-collapse:collapse" cellspacing="0">${'<tbody>' + row.repeat(rows) + '</tbody>'}</table><div><br></div>`;
}

/** The cell the cursor is in, of a table written here or pasted; not one
 * in the signature or a quoted message. */
export function cellAt(body: HTMLElement | undefined): HTMLTableCellElement | null {
	const n = getSelection()?.anchorNode;
	if (!n || !body?.contains(n)) return null;
	const cell = (n instanceof Element ? n : n.parentElement)?.closest<HTMLTableCellElement>('td, th') ?? null;
	return cell && body.contains(cell) && !cell.closest('blockquote, [data-signature]') ? cell : null;
}

export function putCursor(el: Element) {
	const r = document.createRange();
	r.selectNodeContents(el);
	r.collapse(true);
	const sel = getSelection();
	sel?.removeAllRanges();
	sel?.addRange(r);
}

const rowOf = (c: HTMLTableCellElement) => c.parentElement as HTMLTableRowElement;
const tableOf = (c: HTMLTableCellElement) => c.closest('table') as HTMLTableElement;

function blank(like: HTMLTableCellElement): HTMLTableCellElement {
	const c = document.createElement('td');
	c.style.cssText = like.style.cssText || CELL;
	c.innerHTML = '<br>';
	return c;
}

export function addRow(cell: HTMLTableCellElement): HTMLTableRowElement {
	const row = document.createElement('tr');
	for (const c of rowOf(cell).cells) {
		const n = blank(c);
		n.colSpan = c.colSpan;
		row.append(n);
	}
	rowOf(cell).after(row);
	return row;
}

export function addColumn(cell: HTMLTableCellElement) {
	const at = cell.cellIndex;
	for (const row of tableOf(cell).rows) (row.cells[at] ?? row.cells[row.cells.length - 1])?.after(blank(cell));
}

/** Tab to the next cell, Shift+Tab to the one before; Tab in the last one
 * begins a new row. */
export function step(cell: HTMLTableCellElement, back: boolean) {
	const all = [...tableOf(cell).rows].flatMap((r) => [...r.cells]);
	const next = all[all.indexOf(cell) + (back ? -1 : 1)];
	if (next) putCursor(next);
	else if (!back) putCursor(addRow(cell).cells[0]);
}

/** Removes the row, the column or the whole table, and leaves the cursor
 * nearby. */
export function remove(cell: HTMLTableCellElement, what: 'row' | 'column' | 'table') {
	const table = tableOf(cell);
	const at = cell.cellIndex;
	const row = rowOf(cell);
	const near = what === 'row' ? (table.rows[row.rowIndex + 1] ?? table.rows[row.rowIndex - 1])?.cells[at] : (row.cells[at + 1] ?? row.cells[at - 1]);
	if (what === 'table' || !near) {
		const line = document.createElement('div');
		line.innerHTML = '<br>';
		table.replaceWith(line);
		return putCursor(line);
	}
	if (what === 'row') row.remove();
	else for (const r of [...table.rows]) r.cells[at]?.remove();
	putCursor(near);
}
