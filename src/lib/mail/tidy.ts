// What the browser's editing leaves behind, put right.

const inert = (html: string) => new DOMParser().parseFromString(`<body>${html}`, 'text/html').body;

/** Lists under a line of a list belong to that line; the browser puts them
 * beside it, which other mail programs number or indent wrongly. */
export function nestLists(html: string): string {
	if (!/<\/(?:li|ul|ol)>\s*<(?:ul|ol)\b/i.test(html)) return html;
	const body = inert(html);
	let n = 0;
	for (const list of body.querySelectorAll('ul > ul, ul > ol, ol > ul, ol > ol')) {
		const line = list.previousElementSibling;
		if (line?.tagName !== 'LI' || list.closest('blockquote')) continue;
		line.append(list);
		n++;
	}
	return n ? body.innerHTML : html;
}

/** After something was deleted. Lines that became one get one look: the
 * browser writes the size the second had onto its text. And a message that
 * was emptied starts anew, not inside the heading it had. */
export function afterDelete(root: HTMLElement) {
	const sel = getSelection();
	const at = sel?.anchorNode;
	if (!sel?.isCollapsed || !at || !root.contains(at)) return;
	const block = (at instanceof Element ? at : at.parentElement)?.closest('h1, h2, h3, h4, h5, h6, p, div, li, td, th');
	if (block && root.contains(block) && block !== root)
		for (const s of block.querySelectorAll<HTMLElement>('[style*="font-size"]')) {
			// Sizes chosen here are words (large), never pixels.
			if (!/^[\d.]+px$/.test(s.style.fontSize)) continue;
			s.style.removeProperty('font-size');
			s.style.removeProperty('font-weight');
			if (!s.getAttribute('style')) s.removeAttribute('style');
		}
	if (root.textContent?.trim() || root.querySelector('img, table, hr, li')) return;
	root.querySelectorAll<HTMLElement>('div[style*="margin"]').forEach((x) => x.removeAttribute('style'));
	// More than one can be left inside another.
	for (let i = 0; i < 4 && root.querySelector('h1, h2, h3, h4, h5, h6, pre'); i++) document.execCommand('formatBlock', false, 'div');
}
