// What is pasted into a message, as the message's own: from Word, Excel,
// Google Docs or a web page it keeps its structure and emphasis, not that
// program's fonts, sizes, colours and backgrounds.

import { CELL } from './table';

const KEEP = /^(A|B|STRONG|I|EM|U|S|SUB|SUP|BR|P|DIV|UL|OL|LI|H[1-6]|HR|PRE|CODE|TABLE|THEAD|TBODY|TFOOT|TR|TD|TH|IMG)$/;
const BLOCK = /^(SECTION|ARTICLE|HEADER|FOOTER|MAIN|ASIDE|NAV|FIGURE|FIGCAPTION|ADDRESS|DL|DT|DD|CENTER)$/;
const DROP = 'script, style, meta, link, title, base, iframe, object, embed, svg, canvas, video, audio, input, button, select, textarea, template, noscript, colgroup, caption:empty';

/** Word writes lists as paragraphs that carry their bullet or number. */
function wordLists(doc: Document) {
	const level = (el: Element) => Number(/mso-list:[^;]*level(\d)/i.exec(el.getAttribute('style') ?? '')?.[1] ?? 0);
	let open: { list: Element; level: number }[] = [];
	let last: Element | null = null;
	for (const p of [...doc.body.querySelectorAll('p, h1, h2, h3, h4, h5, h6')]) {
		const at = level(p);
		if (!at) continue;
		const sign = [...p.querySelectorAll('span')].find((s) => /mso-list:\s*ignore/i.test(s.getAttribute('style') ?? ''));
		const ordered = /^\s*\(?(\d+|[a-z]|[ivx]+)[.)]/i.test(sign?.textContent ?? '');
		sign?.remove();
		if (!last || p.previousElementSibling !== last) open = [];
		while (open.length && open[open.length - 1].level > at) open.pop();
		let top = open[open.length - 1];
		if (!top || top.level < at) {
			const list = doc.createElement(ordered ? 'ol' : 'ul');
			const into = top?.list.lastElementChild;
			if (into) into.append(list);
			else p.before(list);
			open.push((top = { list, level: at }));
		}
		const li = doc.createElement('li');
		li.append(...p.childNodes);
		top.list.append(li);
		p.remove();
		last = open[0].list;
	}
}

function wrap(el: Element, tag: string) {
	const w = el.ownerDocument.createElement(tag);
	w.append(...el.childNodes);
	el.append(w);
}

function cleanAttributes(el: Element) {
	const href = el.tagName === 'A' ? (el.getAttribute('href') ?? '') : '';
	const src = el.tagName === 'IMG' ? (el.getAttribute('src') ?? '') : '';
	const align = (el as HTMLElement).style.textAlign || el.getAttribute('align') || '';
	for (const a of [...el.attributes]) if (!/^(alt|width|height|colspan|rowspan|start)$/i.test(a.name)) el.removeAttribute(a.name);
	if (/^(https?|mailto|tel):/i.test(href)) el.setAttribute('href', href);
	if (src) el.setAttribute('src', src);
	if (/^(center|right|end)$/i.test(align) && /^(P|DIV|H\d|TD|TH)$/.test(el.tagName)) (el as HTMLElement).style.textAlign = align;
}

/** The pasted HTML, cleaned; empty when nothing of it is left. */
export function cleanPaste(html: string): string {
	const doc = new DOMParser().parseFromString(html, 'text/html');
	doc.querySelectorAll(DROP).forEach((n) => n.remove());
	const notes = doc.createTreeWalker(doc.body, NodeFilter.SHOW_COMMENT);
	const gone: Node[] = [];
	while (notes.nextNode()) gone.push(notes.currentNode);
	gone.forEach((n) => n.parentNode?.removeChild(n));
	wordLists(doc);
	// Children first: an element is unwrapped once its own are done.
	for (const el of [...doc.body.querySelectorAll<HTMLElement>('*')].reverse()) {
		const { fontWeight: w, fontStyle, textDecorationLine: line, textDecoration, verticalAlign, display } = el.style;
		if (display === 'none') {
			el.remove();
			continue;
		}
		const lines = line || textDecoration;
		const bold = w === 'bold' || Number(w) >= 600;
		const plain = w === 'normal' || (w !== '' && Number(w) < 600);
		if (!/^(H\d|TABLE|TBODY|THEAD|TFOOT|TR|UL|OL|IMG|BR|HR)$/.test(el.tagName) && el.textContent?.trim()) {
			if (bold && !/^(B|STRONG|TH)$/.test(el.tagName)) wrap(el, 'b');
			if (fontStyle === 'italic' && !/^(I|EM)$/.test(el.tagName)) wrap(el, 'i');
			if (lines.includes('underline') && !/^(U|A)$/.test(el.tagName) && !el.closest('a')) wrap(el, 'u');
			if (lines.includes('line-through')) wrap(el, 's');
			if (el.tagName === 'SPAN' && /^(super|sub)$/.test(verticalAlign)) wrap(el, verticalAlign === 'sub' ? 'sub' : 'sup');
		}
		// Google Docs puts everything in a <b> that isn't bold.
		if (plain && /^(B|STRONG)$/.test(el.tagName)) el.replaceWith(...el.childNodes);
		else if (el.tagName === 'IMG') {
			// Word's pictures are files on that computer.
			if (/^(https?:|data:image\/(png|jpe?g|gif|webp);)/i.test(el.getAttribute('src') ?? '')) cleanAttributes(el);
			else el.remove();
		} else if (el.tagName === 'BLOCKQUOTE' || BLOCK.test(el.tagName)) {
			// Not as a blockquote: that is the message being answered.
			const div = doc.createElement('div');
			if (el.tagName === 'BLOCKQUOTE') div.style.marginInlineStart = '24px';
			div.append(...el.childNodes);
			el.replaceWith(div);
		} else if (!KEEP.test(el.tagName)) el.replaceWith(...el.childNodes);
		else {
			cleanAttributes(el);
			if (el.tagName === 'A' && !el.hasAttribute('href')) el.replaceWith(...el.childNodes);
		}
	}
	// Rows and columns get the lines of a table made here; one that only
	// lays out a page has none.
	for (const table of doc.body.querySelectorAll('table')) {
		if (table.querySelector('table') || table.parentElement?.closest('table') || ![...table.rows].some((r) => r.cells.length > 1)) continue;
		table.style.borderCollapse = 'collapse';
		for (const row of table.rows)
			for (const c of row.cells) {
				const align = c.style.textAlign;
				c.style.cssText = CELL;
				if (align) c.style.textAlign = align;
				// Word puts a paragraph in every cell, with room around it.
				const only = c.children.length === 1 && c.firstElementChild?.tagName === 'P' && c.textContent?.trim() === c.firstElementChild.textContent?.trim() ? (c.firstElementChild as HTMLElement) : null;
				if (only) {
					if (only.style.textAlign) c.style.textAlign = only.style.textAlign;
					c.replaceChildren(...only.childNodes);
				}
				c.removeAttribute('width');
				c.removeAttribute('height');
				if (!c.childNodes.length) c.innerHTML = '<br>';
			}
	}
	return doc.body.textContent?.trim() || doc.body.querySelector('img, hr, table') ? doc.body.innerHTML.trim() : '';
}

const LOOK = /^(color|background-color|font-family|font-size|font-weight|font-style|text-align|text-decoration(-line)?|vertical-align|margin-left|margin-inline-start|width|height|max-width|border-(collapse|spacing)|border(-(top|right|bottom|left))?(-(color|style|width))?|padding(-(top|right|bottom|left))?|white-space)$/;
const LOADS = /url|image|src|expression|\\/i;
const OWN = /^(alt|width|height|colspan|rowspan|start|align|dir|style|data-signature)$/i;

function keepOwn(el: HTMLElement) {
	const mention = el.tagName === 'A' && el.classList.contains('mention');
	for (const { name, value } of [...el.attributes]) {
		const keep =
			OWN.test(name) ||
			(name === 'href' && el.tagName === 'A' && /^(https?|mailto|tel):/i.test(value)) ||
			(name === 'src' && el.tagName === 'IMG' && /^(https?:|data:image\/(png|jpe?g|gif|webp);)/i.test(value)) ||
			// A picture of a quoted message that waits to be shown.
			(name === 'data-held-src' && el.tagName === 'IMG' && /^(https?:)?\/\//i.test(value)) ||
			(/^(color|face|size)$/.test(name) && el.tagName === 'FONT');
		if (!keep) el.removeAttribute(name);
	}
	if (mention) el.className = 'mention';
}

/** Text copied from the message itself, in its own look. The browser writes
 * the page's whole style on it, which doesn't belong in a message. That the
 * text is the same doesn't prove where the HTML is from, so it's cleaned as
 * strictly as any: only known elements, attributes and addresses. */
export function ownPaste(html: string, base: CSSStyleDeclaration): string {
	const doc = new DOMParser().parseFromString(html, 'text/html');
	doc.querySelectorAll(DROP).forEach((n) => n.remove());
	const notes = doc.createTreeWalker(doc.body, NodeFilter.SHOW_COMMENT);
	const gone: Node[] = [];
	while (notes.nextNode()) gone.push(notes.currentNode);
	gone.forEach((n) => n.parentNode?.removeChild(n));
	// Children first: an element is unwrapped once its own are done.
	for (const el of [...doc.body.querySelectorAll<HTMLElement>('*')].reverse()) {
		if (!KEEP.test(el.tagName) && !/^(SPAN|FONT|BLOCKQUOTE)$/.test(el.tagName)) {
			el.replaceWith(...el.childNodes);
			continue;
		}
		keepOwn(el);
		const cell = /^(TABLE|T[DHR])$/.test(el.tagName);
		for (const p of [...el.style]) {
			const v = el.style.getPropertyValue(p);
			if (!LOOK.test(p) || LOADS.test(v) || (!cell && v === base.getPropertyValue(p))) el.style.removeProperty(p);
		}
		if (!el.style.length) el.removeAttribute('style');
		if ((el.tagName === 'SPAN' && !el.attributes.length) || (el.tagName === 'A' && !el.hasAttribute('href')) || (el.tagName === 'IMG' && !el.hasAttribute('src'))) el.replaceWith(...el.childNodes);
	}
	return doc.body.innerHTML.trim();
}

/** Whether there is text in it, not only a picture. */
export const hasText = (html: string) => !!new DOMParser().parseFromString(html.replace(/<style[\s\S]*?<\/style>/gi, ''), 'text/html').body.textContent?.trim();
