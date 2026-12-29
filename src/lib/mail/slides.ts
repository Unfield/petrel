// PowerPoint files as something to look at: each slide with its text,
// pictures, shapes and tables where they are on it. As in office.ts, only
// data is taken from the file, for Slides.svelte to show.
import { all, attr, kid, kids, letter, mainPart, PICTURE, relations, roman, unzip, xml } from './office';

/** Sizes are in hundredths of the slide's width (cqw), places in % of it. */
export type SlideRun = { text: string; b?: boolean; i?: boolean; u?: boolean; s?: boolean; size: number; color?: string; font?: string; href?: string; up?: number };
export type SlidePara = { runs: SlideRun[]; align?: string; mark?: string; markColor?: string; size: number; left: number; indent: number; before: number; line: number };
export type SlideText = { paras: SlidePara[]; anchor: string; inset: number[]; nowrap: boolean };
export type SlideCell = { text: SlideText; fill?: string; wide: number; high: number };
export type SlideShape = {
	x: number; y: number; w: number; h: number;
	turn?: string; fill?: string; line?: string; width?: number; round?: string; clip?: string;
	path?: { d: string; box: string; fill?: boolean };
	img?: string; crop?: number[]; alt?: string;
	text?: SlideText; table?: { cols: number[]; rows: { h: number; cells: SlideCell[] }[] }; chart?: boolean;
};
export type Slide = { back: string; shapes: SlideShape[] };
export type Deck = { ratio: number; slides: Slide[]; more: boolean };

const SLIDES = 300;
const SHAPES = 20_000; // in all
const LETTERS = 2_000_000;

// Outlines that aren't a box, in % of it.
const OUTLINE: Record<string, string> = {
	triangle: '50% 0, 100% 100%, 0 100%', rtTriangle: '0 0, 100% 100%, 0 100%', diamond: '50% 0, 100% 50%, 50% 100%, 0 50%',
	parallelogram: '25% 0, 100% 0, 75% 100%, 0 100%', trapezoid: '25% 0, 75% 0, 100% 100%, 0 100%', hexagon: '25% 0, 75% 0, 100% 50%, 75% 100%, 25% 100%, 0 50%',
	pentagon: '50% 0, 100% 38%, 81% 100%, 19% 100%, 0 38%', homePlate: '0 0, 80% 0, 100% 50%, 80% 100%, 0 100%', chevron: '0 0, 75% 0, 100% 50%, 75% 100%, 0 100%, 25% 50%',
	rightArrow: '0 25%, 60% 25%, 60% 0, 100% 50%, 60% 100%, 60% 75%, 0 75%', leftArrow: '100% 25%, 40% 25%, 40% 0, 0 50%, 40% 100%, 40% 75%, 100% 75%',
	downArrow: '25% 0, 75% 0, 75% 60%, 100% 60%, 50% 100%, 0 60%, 25% 60%', upArrow: '25% 100%, 75% 100%, 75% 40%, 100% 40%, 50% 0, 0 40%, 25% 40%',
	star5: '50% 0, 62% 38%, 100% 38%, 69% 60%, 81% 100%, 50% 76%, 19% 100%, 31% 60%, 0 38%, 38% 38%', octagon: '29% 0, 71% 0, 100% 29%, 100% 71%, 71% 100%, 29% 100%, 0 71%, 0 29%'
};

const num = (e: Element | null | undefined, name: string, or = 0) => {
	const n = parseFloat(attr(e, name));
	return Number.isFinite(n) ? n : or;
};
const yes = (v: string) => v === '1' || v === 'true';

/** A colour made lighter, darker or see-through, as the file says. */
function mixed(hex: string, c: Element): string {
	let [r, g, b] = [0, 2, 4].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
	let alpha = 1;
	for (const m of kids(c)) {
		const v = num(m, 'val') / 100_000;
		if (m.localName === 'alpha') alpha = v;
		else if (m.localName === 'shade') [r, g, b] = [r * v, g * v, b * v];
		else if (m.localName === 'tint') [r, g, b] = [r, g, b].map((x) => x * v + 1 - v);
		else if (m.localName === 'lumMod' || m.localName === 'lumOff') {
			const [max, min] = [Math.max(r, g, b), Math.min(r, g, b)];
			const l = (max + min) / 2;
			const to = Math.min(1, Math.max(0, m.localName === 'lumMod' ? l * v : l + v));
			// The same hue and saturation at another lightness.
			const s = max === min ? 0 : (max - min) / (1 - Math.abs(2 * l - 1));
			const spread = s * (1 - Math.abs(2 * to - 1));
			[r, g, b] = [r, g, b].map((x) => to + (max === min ? 0 : ((x - min) / (max - min) - 0.5) * spread));
		}
	}
	return `rgb(${[r, g, b].map((x) => Math.round(Math.min(1, Math.max(0, x)) * 255)).join(' ')}${alpha < 1 ? ` / ${Math.max(0, alpha).toFixed(2)}` : ''})`;
}

/** A PowerPoint file. Its pictures are kept by keep, to be let go of later. */
export async function slides(bytes: ArrayBuffer, keep: (b: Blob) => string): Promise<Deck> {
	const files = unzip(bytes);
	const part = await mainPart(files, 'ppt/presentation.xml');
	const show = await xml(files, part);
	const ids = kids(kid(show, 'sldIdLst'), 'sldId');
	if (!show) throw new Error('no presentation');
	const size = kid(show, 'sldSz');
	const W = Math.max(num(size, 'cx', 12_192_000), 1);
	const H = Math.max(num(size, 'cy', 6_858_000), 1);
	const cqw = (emu: number) => (emu / W) * 100;
	const pt = (n: number) => cqw(n * 12_700);
	const rels = await relations(files, part);

	const pictures = new Map<string, string>();
	async function picture(file: string): Promise<string> {
		const known = pictures.get(file);
		if (known !== undefined) return known;
		const type = PICTURE[/\.(\w+)$/.exec(file)?.[1].toLowerCase() ?? ''];
		const data = type ? await files(file).catch(() => null) : null;
		const url = data ? keep(new Blob([data], { type })) : '';
		pictures.set(file, url);
		return url;
	}

	type Part = { root: Element; rels: Map<string, string> };
	const parts = new Map<string, Promise<Part | null>>();
	const open = (name: string | undefined) => {
		if (!name) return Promise.resolve(null);
		let p = parts.get(name);
		if (!p) parts.set(name, (p = (async () => {
			const root = await xml(files, name);
			return root && { root, rels: await relations(files, name) };
		})()));
		return p;
	};
	const beside = (p: Part | null, dir: string) => [...(p?.rels.values() ?? [])].find((t) => t.includes(`/${dir}/`));

	let left = SHAPES;
	let letters = LETTERS;

	async function slide(at: Part): Promise<Slide> {
		const layout = await open(beside(at, 'slideLayouts'));
		const master = await open(beside(layout, 'slideMasters'));
		const theme = (await open(beside(master, 'theme')))?.root;
		const elements = kid(theme, 'themeElements');
		const scheme = new Map(kids(kid(elements, 'clrScheme')).map((c) => [c.localName, attr(kids(c)[0], 'lastClr') || attr(kids(c)[0], 'val')]));
		const map = kid(kid(at.root, 'clrMapOvr'), 'overrideClrMapping') ?? kid(kid(layout?.root, 'clrMapOvr'), 'overrideClrMapping') ?? kid(master?.root, 'clrMap');
		const typeface = (which: string) => attr(kid(kid(kid(elements, 'fontScheme'), which), 'latin'), 'typeface');

		/** The colour in e, such as a solidFill. */
		function color(e: Element | null | undefined, own?: string): string | undefined {
			const c = kids(e).find((x) => x.localName.endsWith('Clr'));
			if (!c) return;
			const v = attr(c, 'val');
			if (c.localName === 'prstClr') return /^[a-z]+$/i.test(v) ? v.toLowerCase() : undefined;
			if (v === 'phClr') return own;
			const hex = c.localName === 'srgbClr' ? v : c.localName === 'sysClr' ? attr(c, 'lastClr') : (scheme.get(attr(map, v) || v) ?? '');
			return /^[0-9a-f]{6}$/i.test(hex) ? mixed(hex, c) : undefined;
		}
		/** What fills a shape: 'none', a colour, a run of colours, or a picture. */
		async function fill(e: Element | null | undefined, from: Part | null, own?: string): Promise<string | undefined> {
			for (const f of kids(e)) {
				if (f.localName === 'noFill') return 'none';
				if (f.localName === 'solidFill') return color(f, own) ?? 'none';
				if (f.localName === 'pattFill') return color(kid(f, 'bgClr')) ?? 'none';
				if (f.localName === 'gradFill') {
					const stops = kids(kid(f, 'gsLst'), 'gs').map((g) => [num(g, 'pos') / 1000, color(g, own)] as const).filter((x) => x[1]).sort((a, b) => a[0] - b[0]);
					if (!stops.length) return 'none';
					const list = stops.map(([at, c]) => `${c} ${at}%`).join(', ');
					return kid(f, 'path') ? `radial-gradient(${list}${stops.length > 1 ? '' : `, ${stops[0][1]}`})` : `linear-gradient(${90 + num(kid(f, 'lin'), 'ang') / 60_000}deg, ${list}${stops.length > 1 ? '' : `, ${stops[0][1]}`})`;
				}
				if (f.localName === 'blipFill') {
					const url = await picture(from?.rels.get(attr(kid(f, 'blip'), 'embed')) ?? '');
					return url ? `center / 100% 100% no-repeat url("${url}")` : 'none';
				}
			}
		}
		async function back(): Promise<string> {
			for (const p of [at, layout, master]) {
				const bg = kid(kid(p?.root, 'cSld'), 'bg');
				if (!bg) continue;
				const f = await fill(kid(bg, 'bgPr'), p) ?? color(kid(bg, 'bgRef'));
				if (f && f !== 'none') return f;
			}
			return '#fff';
		}

		// A placeholder has its place and look from the layout, and that from
		// the master.
		const place = (sp: Element) => kid(kid(kids(sp).find((c) => /^nv/.test(c.localName)), 'nvPr'), 'ph');
		const kind = (ph: Element) => attr(ph, 'type').replace('ctrTitle', 'title').replace(/^(subTitle|obj|)$/, 'body');
		const held = (p: Part | null) => kids(kid(kid(p?.root, 'cSld'), 'spTree')).filter((s) => place(s));
		function above(sp: Element): Element[] {
			const ph = place(sp);
			if (!ph) return [];
			const idx = attr(ph, 'idx');
			const l = held(layout).find((s) => idx && attr(place(s), 'idx') === idx) ?? held(layout).find((s) => kind(place(s)!) === kind(ph));
			const m = held(master).find((s) => kind(place(s)!) === kind(l ? place(l)! : ph));
			return [l, m].filter((x) => !!x);
		}

		function written(body: Element | undefined, sp: Element | null, from: Part, base?: string, bold = false): SlideText | undefined {
			if (!body || letters <= 0 || !all(body, 't').some((t) => t.textContent)) return;
			const up = sp ? above(sp) : [];
			const ph = sp && place(sp);
			const bodies = [body, ...up.map((u) => kid(u, 'txBody'))];
			const styles = kid(master?.root, 'txStyles');
			const looks = [...bodies.map((b) => kid(b, 'lstStyle')), ph ? kid(styles, kind(ph) === 'title' ? 'titleStyle' : kind(ph) === 'body' ? 'bodyStyle' : 'otherStyle') : kid(show, 'defaultTextStyle')];
			const box = (name: string) => bodies.map((b) => attr(kid(b, 'bodyPr'), name)).find(Boolean) ?? '';
			const fit = kid(kid(body, 'bodyPr'), 'normAutofit');
			const scale = num(fit, 'fontScale', 100_000) / 100_000;
			const counts: number[] = [];
			const paras: SlidePara[] = [];
			for (const p of kids(body, 'p')) {
				const pPr = kid(p, 'pPr');
				const depth = Math.min(Math.max(num(pPr, 'lvl'), 0), 8);
				const levels = [pPr, ...looks.map((l) => kid(l, `lvl${depth + 1}pPr`))];
				const say = (name: string) => levels.map((l) => attr(l, name)).find(Boolean) ?? '';
				const defaults = levels.slice(1).map((l) => kid(l, 'defRPr'));
				const run = (r: Element | undefined): Omit<SlideRun, 'text'> => {
					const all = [r, ...defaults];
					const get = (name: string) => all.map((x) => attr(x, name)).find(Boolean) ?? '';
					const face = all.map((x) => attr(kid(x, 'latin'), 'typeface')).find(Boolean) ?? '+mn-lt';
					const font = face === '+mj-lt' ? typeface('majorFont') : face === '+mn-lt' ? typeface('minorFont') : face;
					const to = from.rels.get(attr(kid(r, 'hlinkClick'), 'id')) ?? '';
					const href = /^(https?|mailto):/i.test(to) ? to : undefined;
					const size = pt(Math.min(Math.max((parseFloat(get('sz')) || 1800) / 100, 1), 400) * scale);
					const own = color(kid(r, 'solidFill'));
					return {
						size, href, b: yes(get('b')) || bold || undefined, i: yes(get('i')) || undefined, u: /^(?!none)./.test(get('u')) || !!href || undefined, s: /Strike$/.test(get('strike')) || undefined,
						color: own ?? (href ? color(kid(scheme.size ? hlink : null, 'solidFill')) : undefined) ?? base ?? defaults.map((x) => color(kid(x, 'solidFill'))).find(Boolean) ?? text1,
						font: /^[\w .-]+$/.test(font) ? font : undefined, up: parseFloat(get('baseline')) || undefined
					};
				};
				const runs: SlideRun[] = [];
				for (const r of kids(p)) {
					if (r.localName === 'br') runs.push({ ...run(kid(r, 'rPr')), text: '\n' });
					else if (r.localName === 'r' || r.localName === 'fld') {
						const text = kid(r, 't')?.textContent ?? '';
						letters -= text.length;
						if (text) runs.push({ ...run(kid(r, 'rPr')), text });
					}
				}
				const first = runs[0] ?? run(kid(p, 'endParaRPr'));
				const bullet = levels.map((l) => kids(l).find((x) => /^bu(None|Char|AutoNum|Blip)$/.test(x.localName))).find(Boolean);
				let mark: string | undefined;
				if (runs.length && bullet?.localName === 'buAutoNum') {
					counts.length = Math.min(counts.length, depth + 1);
					const n = (counts[depth] = Math.min((counts[depth] ?? num(bullet, 'startAt', 1) - 1) + 1, 32_767));
					const type = attr(bullet, 'type');
					const s = n < 1 ? String(n) : /^alpha/.test(type) ? letter(n) : /^roman/.test(type) ? roman(n) : String(n);
					mark = (/ParenBoth$/.test(type) ? '(' : '') + (/Uc/.test(type) ? s.toUpperCase() : s) + (/Paren/.test(type) ? ')' : /Period$/.test(type) ? '.' : '');
				} else if (runs.length) {
					counts.length = Math.min(counts.length, depth);
					// Symbol fonts have other pictures behind their letters.
					const c = attr(bullet, 'char');
					if (bullet && bullet.localName !== 'buNone') mark = /^[•–—\-◦▪■○●►»*]$/.test(c) ? c : '•';
				}
				const lnPct = levels.map((l) => kid(kid(l, 'lnSpc'), 'spcPct')).find(Boolean);
				const bef = levels.map((l) => kid(l, 'spcBef')).find(Boolean);
				const algn = say('algn');
				paras.push({
					runs, mark, markColor: levels.map((l) => color(kid(l, 'buClr'))).find(Boolean) ?? first.color, size: first.size,
					align: algn === 'ctr' ? 'center' : algn === 'r' ? 'right' : /^(just|dist)/.test(algn) ? 'justify' : undefined,
					left: cqw(num(levels.find((l) => attr(l, 'marL')), 'marL')), indent: cqw(num(levels.find((l) => attr(l, 'indent')), 'indent')),
					before: kid(bef, 'spcPts') ? pt((num(kid(bef, 'spcPts'), 'val') / 100) * scale) : (first.size * num(kid(bef, 'spcPct'), 'val')) / 100_000,
					line: Math.min(Math.max((num(lnPct, 'val', 100_000) - num(fit, 'lnSpcReduction')) / 100_000, 0.5), 4) * 1.2
				});
			}
			const inset = (name: string, or: number) => cqw(parseFloat(box(name)) || (box(name) === '0' ? 0 : or));
			return { paras, anchor: { ctr: 'center', b: 'flex-end' }[box('anchor')] ?? 'flex-start', inset: [inset('tIns', 45_720), inset('rIns', 91_440), inset('bIns', 45_720), inset('lIns', 91_440)], nowrap: box('wrap') === 'none' };
		}
		const doc = document.implementation.createDocument('', 'x');
		const scheming = (name: string) => {
			const f = doc.createElement('f');
			const s = f.appendChild(doc.createElement('solidFill'));
			s.appendChild(doc.createElement('schemeClr')).setAttribute('val', name);
			return f;
		};
		const hlink = scheming('hlink');
		const text1 = color(kid(scheming('tx1'), 'solidFill')) ?? '#000';

		// Where a group's own measures are on the slide.
		type Frame = { x: number; y: number; sx: number; sy: number };
		const spot = (x: Element | undefined, f: Frame) => {
			const [off, ext] = [kid(x, 'off'), kid(x, 'ext')];
			return { x: f.x + num(off, 'x') * f.sx, y: f.y + num(off, 'y') * f.sy, w: Math.max(num(ext, 'cx') * f.sx, 0), h: Math.max(num(ext, 'cy') * f.sy, 0) };
		};
		const on = (r: { x: number; y: number; w: number; h: number }) => ({ x: cqw(r.x), y: (r.y / H) * 100, w: cqw(r.w), h: (r.h / H) * 100 });

		async function shapes(tree: Element | null | undefined, from: Part, frame: Frame, deep: number, own: boolean): Promise<SlideShape[]> {
			const out: SlideShape[] = [];
			for (let e of kids(tree)) {
				if (e.localName === 'AlternateContent') e = kids(kid(e, 'Fallback'))[0] ?? kids(kid(e, 'Choice'))[0] ?? e;
				if (!/^(sp|pic|cxnSp|grpSp|graphicFrame)$/.test(e.localName) || --left < 0) continue;
				const about = kid(kids(e).find((c) => /^nv/.test(c.localName)), 'cNvPr');
				if (yes(attr(about, 'hidden')) || (!own && place(e))) continue;
				const up = above(e);
				const spPr = kid(e, 'spPr');
				if (e.localName === 'grpSp') {
					const x = kid(kid(e, 'grpSpPr'), 'xfrm');
					const at = spot(x, frame);
					const [co, ce] = [kid(x, 'chOff'), kid(x, 'chExt')];
					const [sx, sy] = [at.w / (num(ce, 'cx') || at.w || 1), at.h / (num(ce, 'cy') || at.h || 1)];
					if (deep < 10) out.push(...(await shapes(e, from, x ? { x: at.x - num(co, 'x') * sx, y: at.y - num(co, 'y') * sy, sx, sy } : frame, deep + 1, own)));
					continue;
				}
				const xfrm = kid(spPr, 'xfrm') ?? kid(e, 'xfrm') ?? up.map((u) => kid(kid(u, 'spPr'), 'xfrm')).find(Boolean);
				if (!xfrm) continue;
				const r = spot(xfrm, frame);
				if (e.localName === 'graphicFrame') {
					const data = kid(kid(e, 'graphic'), 'graphicData');
					const tbl = kid(data, 'tbl');
					if (tbl) out.push({ ...on(r), table: await table(tbl, from) });
					else if (/diagram/.test(attr(data, 'uri'))) {
						// SmartArt keeps a drawing of itself beside its data.
						const d = await open((from.rels.get(attr(kid(data, 'relIds'), 'dm')) ?? '').replace(/data(\d*)\.xml$/, 'drawing$1.xml'));
						if (d) out.push(...(await shapes(kid(d.root, 'spTree'), d, { x: r.x, y: r.y, sx: frame.sx, sy: frame.sy }, deep + 1, true)));
					} else if (/chart/.test(attr(data, 'uri'))) out.push({ ...on(r), chart: true });
					else {
						const pic = await picture(from.rels.get(attr(all(data, 'blip')[0], 'embed')) ?? '');
						if (pic) out.push({ ...on(r), img: pic });
					}
					continue;
				}
				const s: SlideShape = on(r);
				const turns = [num(xfrm, 'rot') && `rotate(${num(xfrm, 'rot') / 60_000}deg)`, yes(attr(xfrm, 'flipH')) && 'scaleX(-1)', yes(attr(xfrm, 'flipV')) && 'scaleY(-1)'];
				if (e.localName === 'pic') {
					const blip = kid(e, 'blipFill');
					s.img = await picture(from.rels.get(attr(kid(blip, 'blip'), 'embed')) ?? '');
					if (!s.img) continue;
					s.alt = attr(about, 'descr');
					const c = kid(blip, 'srcRect');
					const crop = ['t', 'r', 'b', 'l'].map((k) => num(c, k) / 100_000);
					if (crop.some((x) => x) && crop[0] + crop[2] < 0.99 && crop[1] + crop[3] < 0.99) s.crop = crop;
				}
				const style = kid(e, 'style');
				const geom = kid(spPr, 'prstGeom');
				const shape = attr(geom, 'prst');
				const ln = kid(spPr, 'ln') ?? up.map((u) => kid(kid(u, 'spPr'), 'ln')).find(Boolean);
				const lineRef = kid(style, 'lnRef');
				const line = kid(ln, 'noFill') ? undefined : (color(kid(ln, 'solidFill')) ?? (num(lineRef, 'idx') ? color(lineRef) : undefined));
				if (line) (s.line = line), (s.width = Math.max(cqw(num(ln, 'w', 9525)), 0.05));
				const custom = kid(spPr, 'custGeom');
				if (e.localName === 'cxnSp' || shape === 'line') {
					if (!line) continue;
					s.path = { d: 'M0 0L100 100', box: '0 0 100 100' };
				} else {
					let f = await fill(spPr, from);
					for (const u of up) f ??= await fill(kid(u, 'spPr'), layout);
					const ref = kid(style, 'fillRef');
					if (!f && num(ref, 'idx')) f = color(ref);
					if (f && f !== 'none') s.fill = f;
					if (custom) s.path = outline(custom);
					else if (shape === 'ellipse') s.round = '50%';
					else if (/^(round|flowChartAlternate|flowChartTerminator)/.test(shape)) {
						const adj = num(kids(kid(geom, 'avLst'), 'gd')[0], 'x', NaN);
						const own = parseFloat(attr(kids(kid(geom, 'avLst'), 'gd')[0], 'fmla').replace('val ', ''));
						s.round = `${cqw(Math.min(r.w, r.h) * Math.min(Number.isFinite(own) ? own / 100_000 : Number.isFinite(adj) ? adj : 0.1667, 0.5))}cqw`;
					} else if (OUTLINE[shape]) s.clip = `polygon(${OUTLINE[shape]})`;
				}
				if (turns.some(Boolean)) s.turn = turns.filter(Boolean).join(' ');
				s.text = written(kid(e, 'txBody'), e, from, color(kid(style, 'fontRef')));
				// What was drawn mirrored is still read the right way round.
				if (s.text && turns[1]) s.turn = [turns[0], turns[2]].filter(Boolean).join(' ') || undefined;
				if (s.fill || s.line || s.img || s.text) out.push(s);
			}
			return out;
		}

		/** A shape drawn by hand, as an SVG path. */
		function outline(g: Element): SlideShape['path'] {
			const p = kids(kid(g, 'pathLst'), 'path')[0];
			let d = '';
			for (const c of kids(p)) {
				const pts = kids(c, 'pt').map((q) => `${num(q, 'x')} ${num(q, 'y')}`).join(' ');
				if (c.localName === 'moveTo') d += `M${pts}`;
				else if (c.localName === 'lnTo') d += `L${pts}`;
				else if (c.localName === 'cubicBezTo') d += `C${pts}`;
				else if (c.localName === 'quadBezTo') d += `Q${pts}`;
				else if (c.localName === 'close') d += 'Z';
				if (d.length > 200_000) break;
			}
			return { d, box: `0 0 ${num(p, 'w') || 1} ${num(p, 'h') || 1}`, fill: attr(p, 'fill') !== 'none' };
		}

		async function table(t: Element, from: Part) {
			const cols = kids(kid(t, 'tblGrid'), 'gridCol').slice(0, 100).map((c) => num(c, 'w'));
			const sum = cols.reduce((a, b) => a + b, 0) || 1;
			const head = yes(attr(kid(t, 'tblPr'), 'firstRow'));
			const accent = color(kid(scheming('accent1'), 'solidFill'));
			const rows = [];
			for (const [i, r] of kids(t, 'tr').entries()) {
				if (--left < 0) break;
				const cells: SlideCell[] = [];
				for (const c of kids(r, 'tc')) {
					if (yes(attr(c, 'hMerge')) || yes(attr(c, 'vMerge'))) continue;
					const pr = kid(c, 'tcPr');
					const own = await fill(pr, from);
					const top = head && i === 0 && !own && !!accent;
					const text = written(kid(c, 'txBody'), null, from, top ? '#fff' : undefined, head && i === 0) ?? { paras: [], anchor: 'flex-start', inset: [0.4, 0.75, 0.4, 0.75], nowrap: false };
					text.anchor = { ctr: 'middle', b: 'bottom' }[attr(pr, 'anchor')] ?? 'top';
					cells.push({ text, fill: own === 'none' ? undefined : (own ?? (top ? accent : undefined)), wide: Math.min(Math.max(num(c, 'gridSpan', 1), 1), 100), high: Math.min(Math.max(num(c, 'rowSpan', 1), 1), 1000) });
				}
				rows.push({ h: cqw(num(r, 'h')), cells });
			}
			return { cols: cols.map((c) => (c / sum) * 100), rows };
		}

		const whole: Frame = { x: 0, y: 0, sx: 1, sy: 1 };
		const drawn: SlideShape[] = [];
		const hides = (p: Part | null) => /^(0|false)$/.test(attr(p?.root, 'showMasterSp'));
		if (master && !hides(at) && !hides(layout)) drawn.push(...(await shapes(kid(kid(master.root, 'cSld'), 'spTree'), master, whole, 0, false)));
		if (layout && !hides(at)) drawn.push(...(await shapes(kid(kid(layout.root, 'cSld'), 'spTree'), layout, whole, 0, false)));
		drawn.push(...(await shapes(kid(kid(at.root, 'cSld'), 'spTree'), at, whole, 0, true)));
		return { back: await back(), shapes: drawn };
	}

	const out: Slide[] = [];
	let more = false;
	for (const id of ids) {
		if (out.length >= SLIDES || left <= 0 || letters <= 0) {
			more = true;
			break;
		}
		const name = rels.get([...id.attributes].find((a) => a.localName === 'id' && a.name !== 'id')?.value ?? '');
		const p = await open(name);
		if (name) parts.delete(name); // only layouts are met again
		if (p && !/^(0|false)$/.test(attr(p.root, 'show'))) out.push(await slide(p));
	}
	return { ratio: W / H, slides: out, more: more || left <= 0 || letters <= 0 };
}
