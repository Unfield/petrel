// Word and Excel files as something to look at: their text, headings,
// lists, tables and pictures, and the cells of their sheets. Only data is
// taken from them, for Lightbox.svelte to show; nothing of the file runs
// or is put into the page as it is.

import { chart, type Chart } from './chart';
import { colors, design, mixed } from './colors';

export type Run = { text?: string; b?: boolean; i?: boolean; u?: boolean; s?: boolean; href?: string; img?: string; wide?: number; note?: number; chart?: Chart; high?: number };
export type Para = { k: 'p'; level: number; mark?: string; depth: number; align?: string; runs: Run[] };
export type Block = Para | { k: 'table'; rows: Block[][][] };
export type Doc = { blocks: Block[]; notes: Block[][]; more: boolean };
export type Cell = { text: string; num?: boolean; b?: boolean };
export type Sheet = { name: string; cols: string[]; rows: { n: number; cells: Cell[] }[]; more: boolean; figures: Figure[] };
/** What lies on a sheet, wide by high points large. */
export type Figure = { chart?: Chart; img?: string; alt: string; wide: number; high: number };

const MAX = 60 << 20; // unpacked, for one part of the file
const BLOCKS = 4000;
const ROWS = 1000;
const COLS = 100;
const FIGURES = 60;

// ─── ZIP ─────────────────────────────────────────────────────────────────

/** The files of a ZIP archive, unpacked when asked for. */
export function unzip(b: ArrayBuffer): (name: string) => Promise<Uint8Array<ArrayBuffer> | null> {
	const v = new DataView(b);
	let end = b.byteLength - 22;
	while (end >= 0 && v.getUint32(end, true) !== 0x06054b50) end--;
	if (end < 0) throw new Error('not a zip');
	const at = new Map<string, { method: number; size: number; offset: number }>();
	let p = v.getUint32(end + 16, true);
	for (let n = v.getUint16(end + 10, true); n > 0 && v.getUint32(p, true) === 0x02014b50; n--) {
		const len = v.getUint16(p + 28, true);
		const name = new TextDecoder().decode(new Uint8Array(b, p + 46, len));
		at.set(name.toLowerCase(), { method: v.getUint16(p + 10, true), size: v.getUint32(p + 20, true), offset: v.getUint32(p + 42, true) });
		p += 46 + len + v.getUint16(p + 30, true) + v.getUint16(p + 32, true);
	}
	return async (name) => {
		const e = at.get(name.replace(/^\//, '').toLowerCase());
		if (!e) return null;
		const from = e.offset + 30 + v.getUint16(e.offset + 26, true) + v.getUint16(e.offset + 28, true);
		const packed = new Uint8Array(b, from, e.size);
		if (e.method === 0) return new Uint8Array(packed);
		if (e.method !== 8) throw new Error('unknown packing');
		// The size a file claims isn't to be trusted: it's counted.
		const parts: Uint8Array<ArrayBuffer>[] = [];
		let total = 0;
		const r = new Blob([packed]).stream().pipeThrough(new DecompressionStream('deflate-raw')).getReader();
		for (;;) {
			const { done, value } = await r.read();
			if (done) break;
			total += value.length;
			if (total > MAX) throw (void r.cancel(), new Error('too big'));
			parts.push(new Uint8Array(value));
		}
		return new Uint8Array(await new Blob(parts).arrayBuffer());
	};
}

type Files = ReturnType<typeof unzip>;

export async function xml(files: Files, name: string): Promise<Element | null> {
	const b = await files(name);
	if (!b) return null;
	const d = new DOMParser().parseFromString(new TextDecoder(b[0] === 0xff ? 'utf-16le' : 'utf-8').decode(b), 'application/xml').documentElement;
	return d.getElementsByTagName('parsererror').length ? null : d;
}

// Prefixes differ between programs; the names behind them don't.
export const kids = (e: Element | null | undefined, name?: string) => [...(e?.children ?? [])].filter((c) => !name || c.localName === name);
export const kid = (e: Element | null | undefined, name: string) => kids(e, name)[0] as Element | undefined;
export const attr = (e: Element | null | undefined, name: string) => [...(e?.attributes ?? [])].find((a) => a.localName === name)?.value ?? '';
const val = (e: Element | null | undefined, name: string) => attr(kid(e, name), 'val');
export const all = (e: Element | null | undefined, name: string) => [...(e?.getElementsByTagNameNS('*', name) ?? [])];
const on = (e: Element | null | undefined, name: string) => !!kid(e, name) && !/^(0|false|none|off)$/.test(val(e, name));

/** What a part of the file refers to, by id. */
export async function relations(files: Files, part: string): Promise<Map<string, string>> {
	const [, dir, name] = /^(.*\/)?([^/]+)$/.exec(part)!;
	const out = new Map<string, string>();
	for (const r of kids(await xml(files, `${dir ?? ''}_rels/${name}.rels`))) {
		const target = attr(r, 'Target');
		out.set(attr(r, 'Id'), attr(r, 'TargetMode') === 'External' ? target : target.startsWith('/') ? target.slice(1) : new URL(target, 'http://x/' + (dir ?? '')).pathname.slice(1));
	}
	return out;
}

/** The main part, which programs may name as they like. */
export async function mainPart(files: Files, usual: string): Promise<string> {
	const rels = await xml(files, '_rels/.rels');
	const r = kids(rels).find((x) => attr(x, 'Type').endsWith('/officeDocument'));
	return r ? attr(r, 'Target').replace(/^\//, '') : usual;
}

// How lists count.
export const roman = (n: number) => ([[1000, 'm'], [900, 'cm'], [500, 'd'], [400, 'cd'], [100, 'c'], [90, 'xc'], [50, 'l'], [40, 'xl'], [10, 'x'], [9, 'ix'], [5, 'v'], [4, 'iv'], [1, 'i']] as [number, string][]).reduce((o, [v, c]) => {
	while (n >= v) (o += c), (n -= v);
	return o;
}, '');
export const letter = (n: number) => String.fromCharCode(97 + ((n - 1) % 26)).repeat(Math.ceil(n / 26));

// ─── Word ────────────────────────────────────────────────────────────────

export const PICTURE: Record<string, string> = { png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif', webp: 'image/webp', bmp: 'image/bmp' };

/** A Word file. Its pictures are kept by keep, to be let go of later. */
export async function word(bytes: ArrayBuffer, keep: (b: Blob) => string, locale: string): Promise<Doc> {
	const files = unzip(bytes);
	const part = await mainPart(files, 'word/document.xml');
	const body = kid(await xml(files, part), 'body');
	if (!body) throw new Error('no document');
	const rels = await relations(files, part);
	const beside = (type: string) => [...rels.values()].find((t) => t.endsWith(`/${type}.xml`)) ?? `word/${type}.xml`;

	const scheme = design(await xml(files, [...rels.values()].find((t) => t.includes('/theme/')) ?? ''));

	// Styles, whose ids are in the language of the author's Word; their
	// names aren't.
	type Style = { level: number; num?: Element; b: boolean; based: string };
	const styles = new Map<string, Style>();
	for (const s of kids(await xml(files, beside('styles')), 'style')) {
		const name = val(s, 'name').toLowerCase();
		const h = /^heading (\d)/.exec(name);
		styles.set(attr(s, 'styleId'), { level: name === 'title' ? 1 : h ? Math.min(+h[1], 6) : 0, num: kid(kid(s, 'pPr'), 'numPr'), b: on(kid(s, 'rPr'), 'b'), based: val(s, 'basedOn') });
	}
	const styled = <T>(id: string, get: (s: Style) => T | undefined): T | undefined => {
		for (let n = 0; id && n < 10; n++) {
			const s = styles.get(id);
			if (!s) return;
			const x = get(s);
			if (x) return x;
			id = s.based;
		}
	};

	// Lists are counted here, as Word does.
	const numbering = await xml(files, beside('numbering'));
	const abstract = new Map(kids(numbering, 'abstractNum').map((a) => [attr(a, 'abstractNumId'), a]));
	const lists = new Map(kids(numbering, 'num').map((n) => [attr(n, 'numId'), abstract.get(val(n, 'abstractNumId'))]));
	const counts = new Map<Element, number[]>();
	const written = (n: number, fmt: string) => fmt === 'lowerLetter' ? letter(n) : fmt === 'upperLetter' ? letter(n).toUpperCase() : fmt === 'lowerRoman' ? roman(n) : fmt === 'upperRoman' ? roman(n).toUpperCase() : String(n);
	// Word counts no further, and a file may claim any start.
	const LAST = 32767;
	const first = (l: Element | undefined) => Math.min(Math.max(Math.trunc(+(val(l, 'start') || 1)) || 0, 0), LAST);
	function mark(num: Element | undefined): { mark?: string; depth: number } {
		const list = lists.get(val(num, 'numId'));
		if (!list) return { depth: 0 };
		const depth = Math.min(+val(num, 'ilvl') || 0, 8);
		const level = (i: number) => kids(list, 'lvl').find((l) => +attr(l, 'ilvl') === i);
		const c = counts.get(list) ?? [];
		counts.set(list, c);
		c.length = Math.min(c.length, depth + 1);
		for (let i = 0; i <= depth; i++) c[i] ??= first(level(i)) - (i === depth ? 1 : 0);
		c[depth] = Math.min(c[depth] + 1, LAST);
		const fmt = val(level(depth), 'numFmt');
		if (fmt === 'bullet') return { mark: '•', depth };
		if (fmt === 'none') return { depth };
		const text = val(level(depth), 'lvlText') || `%${depth + 1}.`;
		return { mark: text.replace(/%(\d)/g, (_, d) => written(c[+d - 1] ?? 1, val(level(+d - 1), 'numFmt'))), depth };
	}

	// Footnotes and endnotes, in the order the text comes to them.
	const noted: { kind: string; id: string }[] = [];

	let left = BLOCKS;
	async function runs(e: Element, href?: string): Promise<Run[]> {
		const out: Run[] = [];
		for (const c of kids(e)) {
			if (c.localName === 'hyperlink') {
				const to = rels.get(attr(c, 'id')) ?? '';
				out.push(...(await runs(c, /^(https?|mailto):/i.test(to) ? to : undefined)));
			} else if (/^(ins|smartTag|sdt|sdtContent|fldSimple|moveTo|customXml|dir|bdo)$/.test(c.localName)) out.push(...(await runs(c, href)));
			else if (c.localName === 'r') {
				const p = kid(c, 'rPr');
				const look = { b: on(p, 'b') || undefined, i: on(p, 'i') || undefined, u: on(p, 'u') || undefined, s: on(p, 'strike') || undefined, href };
				if (on(p, 'vanish')) continue;
				let text = '';
				for (let x of kids(c)) {
					if (x.localName === 'AlternateContent') x = kid(kid(x, 'Choice'), 'drawing') ?? x;
					if (x.localName === 't') text += x.textContent ?? '';
					else if (x.localName === 'tab') text += '\t';
					else if (x.localName === 'br' || x.localName === 'cr') text += '\n';
					else if (x.localName === 'noBreakHyphen') text += '\u2011';
					else if (x.localName === 'footnoteReference' || x.localName === 'endnoteReference') {
						if (text) out.push({ ...look, text });
						text = '';
						out.push({ note: noted.push({ kind: x.localName.slice(0, -9), id: attr(x, 'id') }) });
					}
					else if (x.localName === 'drawing' || x.localName === 'pict') {
						const pic = all(x, 'blip')[0] ?? all(x, 'imagedata')[0];
						const file = rels.get(attr(pic, 'embed') || attr(pic, 'id')) ?? '';
						const type = PICTURE[/\.(\w+)$/.exec(file)?.[1].toLowerCase() ?? ''];
						const data = type ? await files(file).catch(() => null) : null;
						if (text) out.push({ ...look, text });
						text = '';
						const plot = rels.get(attr(all(x, 'chart')[0], 'id'));
						const drawn = plot && (await xml(files, plot).catch(() => null));
						const c = drawn && chart(drawn, colors(scheme), (n) => mixed(scheme.get(`accent${(n % 6) + 1}`) ?? ''), locale);
						const wide = (name: string) => Math.min(Math.max(+attr(all(x, 'extent')[0], name) / 12700 || 300, 20), 2000);
						if (c) out.push({ chart: c, wide: wide('cx'), high: wide('cy') });
						else if (data) out.push({ img: keep(new Blob([data], { type })), wide: Math.round(+attr(all(x, 'extent')[0], 'cx') / 9525) || undefined });
						else for (const t of all(x, 'txbxContent').slice(0, 1)) for (const q of kids(t, 'p')) out.push(...(await runs(q)), { text: '\n' });
					}
				}
				if (text) out.push({ ...look, text });
			}
		}
		return out;
	}
	async function blocks(e: Element): Promise<Block[]> {
		const out: Block[] = [];
		for (const c of kids(e)) {
			if (left <= 0) break;
			if (c.localName === 'p') {
				left--;
				const p = kid(c, 'pPr');
				const style = val(p, 'pStyle');
				const outline = val(p, 'outlineLvl');
				const level = styled(style, (s) => s.level) ?? (outline && +outline < 6 ? +outline + 1 : 0);
				const bold = !level && styled(style, (s) => s.b);
				const rs = await runs(c);
				// An empty line in a list has no number.
				const m = rs.length ? mark(kid(p, 'numPr') ?? styled(style, (s) => s.num)) : { depth: 0 };
				const jc = val(p, 'jc');
				out.push({ k: 'p', level, ...m, align: jc === 'center' ? 'center' : jc === 'right' || jc === 'end' ? 'end' : undefined, runs: bold ? rs.map((r) => ({ ...r, b: true })) : rs });
			} else if (c.localName === 'tbl') {
				const rows: Block[][][] = [];
				for (const r of kids(c, 'tr')) {
					const cells: Block[][] = [];
					for (const x of kids(r).flatMap((x) => (x.localName === 'sdt' ? kids(kid(x, 'sdtContent')) : [x])).filter((x) => x.localName === 'tc')) cells.push(await blocks(x));
					rows.push(cells);
					if (left <= 0) break;
				}
				out.push({ k: 'table', rows });
			} else if (/^(sdt|sdtContent|customXml|ins)$/.test(c.localName)) out.push(...(await blocks(c)));
		}
		return out;
	}
	const got = await blocks(body);
	const notes: Block[][] = [];
	for (const kind of ['footnote', 'endnote']) {
		if (!noted.some((n) => n.kind === kind)) continue;
		const texts = kids(await xml(files, beside(kind + 's')), kind);
		for (const [i, n] of [...noted].entries()) {
			const text = n.kind === kind && texts.find((t) => attr(t, 'id') === n.id);
			if (text) notes[i] = await blocks(text);
		}
	}
	return { blocks: got, notes: Array.from(notes, (n) => n ?? []), more: left <= 0 };
}

// ─── Excel ───────────────────────────────────────────────────────────────

const column = (ref: string) => [...ref.replace(/[^A-Z]/gi, '').toUpperCase()].reduce((n, c) => n * 26 + c.charCodeAt(0) - 64, 0) - 1;
const letters = (i: number): string => (i >= 26 ? letters(Math.floor(i / 26) - 1) : '') + String.fromCharCode(65 + (i % 26));

// The formats Excel knows by number only.
const KNOWN: Record<number, string> = { 1: '0', 2: '0.00', 3: '#,##0', 4: '#,##0.00', 9: '0%', 10: '0.00%', 11: '0.00E+00', 14: 'd.m.yyyy', 15: 'd-mmm-yy', 16: 'd-mmm', 17: 'mmm-yy', 18: 'h:mm', 19: 'h:mm:ss', 20: 'h:mm', 21: 'h:mm:ss', 22: 'd.m.yyyy h:mm', 37: '#,##0', 38: '#,##0', 39: '#,##0.00', 40: '#,##0.00', 45: 'mm:ss', 46: '[h]:mm:ss', 47: 'mm:ss' };

/** A number as its cell shows it. */
export function shownNumber(n: number, format: string, locale: string, from1904 = false): string {
	const f = format.split(';')[0].replace(/\[\$([^\]-]*)[^\]]*\]/g, '"$1"');
	const code = f.replace(/"[^"]*"|\\./g, '').replace(/\[(?![hms]+\])[^\]]*\]/gi, '').replace(/_./g, '');
	const round = (d: number) => n.toLocaleString(locale, { maximumFractionDigits: d, useGrouping: false });
	if (!code.trim() || /^(general|standard|@)$/i.test(code.trim())) return Math.abs(n) >= 1e15 ? String(n) : round(10);
	if (/[ymdhs]/i.test(code) && !/[0#?]/.test(code.replace(/\.0+/g, ''))) {
		if (/\[h+\]/i.test(code)) {
			const s = Math.round(n * 86400);
			return `${Math.floor(s / 3600)}:${String(Math.floor(s / 60) % 60).padStart(2, '0')}${/s/i.test(code) ? ':' + String(s % 60).padStart(2, '0') : ''}`;
		}
		// Excel's 1900 has a 29 February that never was.
		const day = from1904 ? n + 1462 : n < 60 ? n + 1 : n;
		const at = new Date(Math.round((day - 25569) * 86400) * 1000);
		if (isNaN(+at)) return String(n);
		const has = (r: RegExp) => r.test(code);
		const time = has(/h|s/i);
		const months = has(/m/i) && (has(/[dy]/i) || !time);
		const o: Intl.DateTimeFormatOptions = { timeZone: 'UTC' };
		if (has(/d/i)) o.day = has(/dd/i) ? '2-digit' : 'numeric';
		if (has(/dddd/i)) o.weekday = 'long';
		else if (has(/ddd/i)) o.weekday = 'short';
		if (months) o.month = has(/mmmm/i) ? 'long' : has(/mmm/i) ? 'short' : has(/d/i) ? '2-digit' : 'numeric';
		if (has(/y/i)) o.year = 'numeric';
		if (time) Object.assign(o, has(/h/i) ? { hour: '2-digit', minute: '2-digit' } : { minute: '2-digit' }, has(/s/i) ? { second: '2-digit' } : {});
		return at.toLocaleString(locale, o);
	}
	if (/e\+/i.test(code)) return n.toExponential(Math.min((/\.(0+)/.exec(code)?.[1] ?? '').length, 20));
	if (code.includes('/')) return round(4);
	const decimals = (/\.([0#?]+)/.exec(code)?.[1] ?? '').slice(0, 20);
	const text = (code.includes('%') ? n * 100 : n).toLocaleString(locale, { minimumFractionDigits: decimals.replace(/[^0]/g, '').length, maximumFractionDigits: decimals.length, useGrouping: /[#0],[#0]/.test(code), minimumIntegerDigits: Math.min(Math.max((/^[^.]*?([0#,]+)/.exec(code)?.[1] ?? '').replace(/[^0]/g, '').length, 1), 21) });
	// A currency or a unit stands where the format has it.
	const words = (s: string) => s.replace(/_./g, '').replace(/\*./g, '').replace(/\\(.)|"([^"]*)"/g, (_, a, b) => a ?? b ?? '').replace(/\[[^\]]*\]/g, '');
	const first = f.search(/[0#?](?=[^"]*(?:"[^"]*"[^"]*)*$)/);
	const last = Math.max(f.lastIndexOf('0'), f.lastIndexOf('#'), f.lastIndexOf('?'));
	return (n < 0 && text.startsWith('-') ? '-' + words(f.slice(0, first)) + text.slice(1) : words(f.slice(0, first)) + text) + words(f.slice(last + 1));
}

/** The sheets of an Excel file that aren't hidden, each read when asked for. */
export async function excel(bytes: ArrayBuffer, keep: (b: Blob) => string, locale: string): Promise<{ names: string[]; read: (i: number) => Promise<Sheet> }> {
	const files = unzip(bytes);
	const part = await mainPart(files, 'xl/workbook.xml');
	const book = await xml(files, part);
	if (!book) throw new Error('no workbook');
	const rels = await relations(files, part);
	const beside = (type: string) => [...rels.values()].find((t) => t.toLowerCase().endsWith(`/${type}.xml`.toLowerCase())) ?? `xl/${type}.xml`;
	const every = kids(kid(book, 'sheets'), 'sheet');
	const sheets = every.filter((s) => !/hidden/i.test(attr(s, 'state')));
	const from1904 = /^(1|true)$/.test(attr(kid(book, 'workbookPr'), 'date1904'));
	const string = (e: Element) => kids(e).map((c) => (c.localName === 't' ? c.textContent : c.localName === 'r' ? (kid(c, 't')?.textContent ?? '') : '')).join('');
	const shared = kids(await xml(files, beside('sharedStrings')), 'si').map(string);
	const look = await xml(files, beside('styles'));
	const own = new Map(kids(kid(look, 'numFmts')).map((f) => [+attr(f, 'numFmtId'), attr(f, 'formatCode')]));
	const bold = kids(kid(look, 'fonts')).map((f) => on(f, 'b'));
	const styles = kids(kid(look, 'cellXfs')).map((x) => ({ format: own.get(+attr(x, 'numFmtId')) ?? KNOWN[+attr(x, 'numFmtId')] ?? '', b: bold[+attr(x, 'fontId')] || undefined }));

	const partOf = (s: Element) => rels.get(attr(s, 'id')) ?? `xl/worksheets/sheet${every.indexOf(s) + 1}.xml`;
	const scheme = design(await xml(files, [...rels.values()].find((t) => t.includes('/theme/')) ?? '').catch(() => null));

	// What the cells of a sheet hold, as it is.
	type Raw = Map<string, { v: string; format: string }>;
	const held = new Map<Element, Promise<Raw>>();
	const raw = (s: Element) => {
		const load = async (): Promise<Raw> => {
			const out: Raw = new Map();
			for (const c of all(kid(await xml(files, partOf(s)), 'sheetData'), 'c')) {
				const v = kid(c, 'v')?.textContent ?? '';
				out.set(attr(c, 'r').toUpperCase(), { v: attr(c, 't') === 's' ? (shared[+v] ?? '') : attr(c, 't') === 'inlineStr' ? string(kid(c, 'is') ?? c) : v, format: styles[+attr(c, 's')]?.format ?? '' });
			}
			return out;
		};
		return held.get(s) ?? held.set(s, load()).get(s)!;
	};
	/** Gives a chart its numbers from the cells, where the program that wrote
	 * the file left that to Excel. */
	async function filled(root: Element) {
		for (const ref of [...all(root, 'numRef'), ...all(root, 'strRef')]) {
			if (kids(ref).some((x) => x.localName.endsWith('Cache'))) continue;
			const at = /^(?:'((?:[^']|'')+)'|([^'!]+))!\$?([A-Z]{1,3})\$?(\d{1,7})(?::\$?([A-Z]{1,3})\$?(\d{1,7}))?$/i.exec(kid(ref, 'f')?.textContent.trim() ?? '');
			const s = at && every.find((x) => attr(x, 'name') === (at[1]?.replaceAll("''", "'") ?? at[2]));
			if (!s) continue;
			const cells = await raw(s).catch(() => null);
			if (!cells) continue;
			const [c1, r1] = [column(at[3]), +at[4]];
			const [c2, r2] = [column(at[5] ?? at[3]), +(at[6] ?? at[4])];
			const list: { v: string; format: string }[] = [];
			for (let r = r1; r <= r2 && list.length < ROWS; r++) for (let c = c1; c <= c2 && list.length < ROWS; c++) list.push(cells.get(letters(c) + r) ?? { v: '', format: '' });
			const add = (to: Element, name: string, text = '') => {
				const e = to.appendChild(root.ownerDocument.createElementNS(root.namespaceURI, name));
				e.textContent = text;
				return e;
			};
			const cache = add(ref, list.every((x) => !x.v || !isNaN(+x.v)) ? 'numCache' : 'strCache');
			add(cache, 'formatCode', list.find((x) => x.v)?.format);
			add(cache, 'ptCount').setAttribute('val', String(list.length));
			list.forEach((x, i) => {
				if (!x.v) return;
				const pt = add(cache, 'pt');
				pt.setAttribute('idx', String(i));
				add(pt, 'v', x.v);
			});
		}
		return root;
	}
	/** The charts and pictures on a sheet. */
	async function figures(root: Element, part: string): Promise<Figure[]> {
		const id = attr(kid(root, 'drawing'), 'id');
		const from = id && (await relations(files, part)).get(id);
		const page = from ? await xml(files, from) : null;
		if (!page) return [];
		const own = await relations(files, from!);
		const out: Figure[] = [];
		for (const a of kids(page).filter((x) => x.localName.endsWith('Anchor')).slice(0, FIGURES)) {
			// Between two cells, as large as such cells usually are.
			const place = (end: string, name: string) => +(kid(kid(a, end), name)?.textContent ?? '') || 0;
			const size = (side: string, line: string, off: string, each: number) => {
				const n = kid(a, 'ext') ? +attr(kid(a, 'ext'), side) / 12700 : (place('to', line) - place('from', line)) * each + (place('to', off) - place('from', off)) / 12700;
				return Math.min(Math.max(n || 0, 24), 1200);
			};
			const [wide, high] = [size('cx', 'col', 'colOff', 48), size('cy', 'row', 'rowOff', 15)];
			const alt = attr(all(a, 'cNvPr')[0], 'descr');
			for (const c of all(a, 'chart').slice(0, 1)) {
				const drawn = await xml(files, own.get(attr(c, 'id')) ?? '').catch(() => null);
				const read = drawn && chart(await filled(drawn), colors(scheme), (n) => mixed(scheme.get(`accent${(n % 6) + 1}`) ?? ''), locale);
				if (read) out.push({ chart: read, alt, wide: Math.max(wide, 160), high: Math.max(high, 100) });
			}
			for (const b of all(a, 'blip').slice(0, 1)) {
				const file = own.get(attr(b, 'embed')) ?? '';
				const type = PICTURE[/\.(\w+)$/.exec(file)?.[1].toLowerCase() ?? ''];
				const data = type ? await files(file).catch(() => null) : null;
				if (data) out.push({ img: keep(new Blob([data], { type })), alt, wide, high });
			}
		}
		return out;
	}

	const done = new Map<number, Sheet>();
	async function read(i: number): Promise<Sheet> {
		const was = done.get(i);
		if (was) return was;
		const s = sheets[i];
		const root = await xml(files, partOf(s));
		if (!root) throw new Error('no sheet');
		const rows: Sheet['rows'] = [];
		let wide = 0;
		let n = 0;
		let more = false;
		for (const r of kids(kid(root, 'sheetData'), 'row')) {
			n = +attr(r, 'r') || n + 1;
			const cells: Cell[] = [];
			let at = -1;
			for (const c of kids(r, 'c')) {
				at = attr(c, 'r') ? column(attr(c, 'r')) : at + 1;
				if (at >= COLS) {
					more = true;
					break;
				}
				const type = attr(c, 't');
				const style = styles[+attr(c, 's')];
				const v = kid(c, 'v')?.textContent ?? '';
				let cell: Cell;
				if (type === 's') cell = { text: shared[+v] ?? '' };
				else if (type === 'inlineStr') cell = { text: string(kid(c, 'is') ?? c) };
				else if (type === 'b') cell = { text: v === '1' ? '✓' : '✗' };
				else if (type === 'str' || type === 'e' || type === 'd' || v === '' || isNaN(+v)) cell = { text: v };
				else cell = { text: shownNumber(+v, style?.format ?? '', locale, from1904), num: true };
				if (!cell.text) continue;
				if (style?.b) cell.b = true;
				while (cells.length < at) cells.push({ text: '' });
				cells[at] = cell;
				wide = Math.max(wide, at + 1);
			}
			if (!cells.length) continue;
			if (rows.length >= ROWS) {
				more = true;
				break;
			}
			// A few empty rows stay as they are; a long gap closes up.
			const gap = n - (rows.at(-1)?.n ?? n - 1) - 1;
			if (gap <= 3) for (let g = n - gap; g < n; g++) rows.push({ n: g, cells: [] });
			rows.push({ n, cells });
		}
		const sheet = { name: attr(s, 'name'), cols: Array.from({ length: wide }, (_, i) => letters(i)), rows, more, figures: await figures(root, partOf(s)).catch(() => []) };
		done.set(i, sheet);
		return sheet;
	}
	return { names: sheets.map((s) => attr(s, 'name')), read };
}
