// The plain-text side of a message: what text-only mail programs, ticket
// systems and mailing lists show. It keeps what the text alone would lose:
// bullets and numbers, where links go, the rows of a table, and what is quoted.

const SKIP = /^(STYLE|SCRIPT|TEMPLATE|NOSCRIPT|HEAD|TITLE|META|LINK)$/;
const BLOCK = /^(DIV|P|H[1-6]|UL|OL|LI|TABLE|THEAD|TBODY|TFOOT|TR|TD|TH|BLOCKQUOTE|PRE|HR|SECTION|ARTICLE|HEADER|FOOTER|CENTER|ADDRESS|FIGURE|DL|DT|DD)$/;
const BLOCKS = 'div, p, h1, h2, h3, h4, h5, h6, ul, ol, table, blockquote, pre, hr, center';
/** Has room above and below it. */
const APART = /^(P|H[1-6]|TABLE|PRE|HR|BLOCKQUOTE)$/;

const pad = (lines: string[], first: string, rest: string) => lines.map((l, i) => (i ? (l ? rest + l : '') : first + l));

/** Nothing but empty lines at either end. */
function trim(lines: string[]): string[] {
	let a = 0;
	let b = lines.length;
	while (a < b && !lines[a].trim()) a++;
	while (b > a && !lines[b - 1].trim()) b--;
	return lines.slice(a, b);
}

/** An element's lines; the last one may go on. */
function linesOf(el: Element, pre: boolean): string[] {
	const out: string[] = [];
	let cur = '';
	let open = false; // something of the line is there
	let gap = false;
	let n = el.tagName === 'OL' ? Number(el.getAttribute('start') ?? 1) || 1 : 0;
	const end = () => {
		if (open) out.push(pre ? cur : cur.replace(/[ \t]+$/, ''));
		cur = '';
		open = false;
	};
	const add = (s: string) => {
		if (!pre && (!cur || /\s$/.test(cur))) s = s.replace(/^[ \t]+/, '');
		if (!s) return;
		if (gap && !open && out.length && out.at(-1)) out.push('');
		gap = false;
		cur += s;
		open = true;
	};
	for (const node of el.childNodes) {
		if (node.nodeType === Node.TEXT_NODE) {
			const s = node.textContent ?? '';
			if (!pre) add(s.replace(/[ \t\r\n]+/g, ' '));
			else
				s.split(/\r?\n/).forEach((x, i) => {
					if (i) ((open = true), end());
					if (x) add(x);
				});
			continue;
		}
		if (!(node instanceof Element) || SKIP.test(node.tagName) || (node as HTMLElement).style?.display === 'none') continue;
		const tag = node.tagName;
		if (tag === 'BR') {
			open = true;
			end();
		} else if (tag === 'IMG') {
			const alt = node.getAttribute('alt')?.trim();
			if (alt && !node.closest('blockquote')) add(`[${alt}]`);
		} else if (BLOCK.test(tag) || node.querySelector(BLOCKS)) {
			end();
			let part = blockOf(node, pre);
			if (tag === 'LI') {
				const sign = el.tagName === 'OL' ? `${n++}. ` : '- ';
				part = pad(part.length ? part : [''], sign, ' '.repeat(sign.length));
			} else if (/^(UL|OL)$/.test(tag) && /^(UL|OL)$/.test(el.tagName)) part = pad(part, '   ', '   '); // indented by the editor
			if (!part.length) continue;
			const apart = APART.test(tag) && el.tagName !== 'LI';
			if ((gap || apart) && out.length && out.at(-1)) out.push('');
			out.push(...part);
			gap = apart;
		} else {
			const part = linesOf(node, pre);
			const href = tag === 'A' ? (node.getAttribute('href') ?? '') : '';
			const words = part.join(' ').trim();
			// Where it goes, unless its words say so already.
			const bare = (s: string) => s.replace(/^(https?:\/\/|mailto:|tel:)/i, '').replace(/\/$/, '').toLowerCase();
			if (/^(https?|mailto|tel):/i.test(href) && words && bare(href) !== bare(words)) part[part.length - 1] = part.at(-1)!.trimEnd() + ` <${href}>`;
			part.forEach((x, i) => {
				if (i) ((open = true), end());
				if (x) add(x);
			});
		}
	}
	out.push(...(open ? [pre ? cur : cur.trimEnd()] : []));
	return out;
}

function blockOf(el: Element, pre: boolean): string[] {
	switch (el.tagName) {
		case 'HR':
			return ['-'.repeat(20)];
		case 'PRE':
			return trim(linesOf(el, true));
		case 'BLOCKQUOTE':
			return trim(linesOf(el, pre)).map((l) => (l ? (l.startsWith('>') ? '>' : '> ') + l : '>'));
		case 'TR': {
			const cells = [...(el as HTMLTableRowElement).cells].map((c) => trim(linesOf(c, pre)));
			// A row of a table; one that lays out a page is read cell by cell.
			if (cells.length > 1 && cells.every((c) => c.length < 2) && !el.querySelector('table')) {
				const row = cells.map((c) => c[0]?.trim() ?? '');
				return row.some(Boolean) ? [row.join(' | ')] : [];
			}
			return cells.flat();
		}
	}
	return linesOf(el, pre);
}

export function asPlainText(el: Element): string {
	return trim(linesOf(el, false))
		.join('\n')
		.replace(/\u00a0/g, ' ')
		.replace(/\n{4,}/g, '\n\n\n');
}
