// The charts in PowerPoint and Word files, drawn from the numbers the file
// keeps with them: columns, bars, lines, areas, pies and points. Others
// (radar, stock, maps) aren't, and are only named.
import { all, attr, kid, kids, shownNumber } from './office';

type Kind = 'bar' | 'line' | 'area' | 'pie' | 'scatter';
type Series = { kind: Kind; name: string; color: string; colors: (string | undefined)[]; cats: string[]; xs: (number | null)[]; values: (number | null)[]; format: string; second: boolean; stack: '' | 'stacked' | 'percent'; label: { val: boolean; pct: boolean; cat: boolean }; smooth: boolean; dots: boolean; joined: boolean };
export type Chart = { title: string; series: Series[]; flat: boolean; turned: boolean; hole: number; gap: number; legend: string; size: number; ink: string; axes: { min?: number; max?: number; format: string; hidden: boolean }[]; from1904: boolean };
export type Mark = { d: string; fill?: string; stroke?: string; width?: number; tip?: string } | { text: string; x: number; y: number; at: 'start' | 'middle' | 'end'; size: number; bold?: boolean; color?: string };

const POINTS = 1000;
const SERIES = 40;
const KINDS: Record<string, Kind> = { bar: 'bar', bar3D: 'bar', line: 'line', line3D: 'line', area: 'area', area3D: 'area', pie: 'pie', pie3D: 'pie', ofPie: 'pie', doughnut: 'pie', scatter: 'scatter' };

const val = (e: Element | null | undefined, name: string) => attr(kid(e, name), 'val');
const yes = (e: Element | null | undefined, name: string) => !!kid(e, name) && !/^(0|false)$/.test(val(e, name));
// Beyond this, sums and differences would run over.
const num = (s: string) => (s.trim() && Math.abs(+s) < 1e100 ? +s : undefined);

/** Reads a chart. color tells the colour in an element such as solidFill,
 * accent the design's n-th one. */
export function chart(root: Element, color: (e: Element | null | undefined) => string | undefined, accent: (n: number) => string, locale: string): Chart | null {
	const c = kid(root, 'chart');
	const plot = kid(c, 'plotArea');
	if (!plot) return null;
	const from1904 = yes(root, 'date1904');
	const words = (e: Element | null | undefined) => all(e, 'p').map((p) => all(p, 't').map((t) => t.textContent).join('')).join(' ').trim();
	/** A row of cells as the file last saw them. */
	const cells = (e: Element | null | undefined) => {
		let cache = all(e, 'numCache')[0] ?? all(e, 'numLit')[0] ?? all(e, 'strCache')[0] ?? all(e, 'strLit')[0];
		const levels = all(e, 'multiLvlStrCache')[0];
		const count = num(val(levels ?? cache, 'ptCount')) ?? 0;
		if (levels) cache = kid(levels, 'lvl')!;
		const format = kid(cache, 'formatCode')?.textContent ?? '';
		const list: string[] = Array.from({ length: Math.min(Math.max(Math.trunc(count), 0), POINTS) }, () => '');
		for (const p of kids(cache, 'pt')) {
			const i = num(attr(p, 'idx')) ?? -1;
			if (i >= 0 && i < POINTS && Number.isInteger(i)) {
				while (list.length < i) list.push('');
				list[i] = kid(p, 'v')?.textContent ?? '';
			}
		}
		return { list, format, numbers: /^num/.test(cache?.localName ?? '') };
	};
	const axis = new Map(kids(plot).filter((x) => /Ax$/.test(x.localName)).map((x) => [val(x, 'axId'), x]));
	const series: Series[] = [];
	const values: Element[] = []; // the axes with numbers, the main one first
	let flat = false;
	let turned = false;
	let hole = 0;
	let gap = 1.5;
	for (const g of kids(plot).filter((x) => x.localName.endsWith('Chart'))) {
		const kind = KINDS[g.localName.slice(0, -5)];
		if (!kind) return null;
		const mine = kids(g, 'axId').map((a) => axis.get(attr(a, 'val'))).filter((a) => !!a);
		const y = kind === 'scatter' ? mine[1] : mine.find((a) => a.localName === 'valAx');
		if (y && !values.includes(y)) values.push(y);
		if (kind === 'bar') {
			flat = val(g, 'barDir') === 'bar';
			gap = Math.min((num(val(g, 'gapWidth')) ?? 150) / 100, 5);
			turned = flat && val(kid(mine.find((a) => a !== y), 'scaling'), 'orientation') === 'maxMin';
		}
		if (g.localName === 'doughnutChart') hole = Math.min(Math.max((num(val(g, 'holeSize')) ?? 50) / 100, 0.1), 0.9);
		const grouping = val(g, 'grouping');
		for (const s of kids(g, 'ser').slice(0, SERIES - series.length)) {
			const at = num(val(s, 'idx')) ?? series.length;
			const shape = kid(s, 'spPr');
			const line = color(kid(kid(shape, 'ln'), 'solidFill'));
			const own = color(kid(shape, 'solidFill')) ?? color(all(kid(shape, 'gradFill'), 'gs')[0]);
			const x = cells(kid(s, 'cat') ?? kid(s, 'xVal'));
			const v = cells(kid(s, 'val') ?? kid(s, 'yVal'));
			const says = kid(s, 'dLbls') ?? kid(g, 'dLbls');
			const colors: (string | undefined)[] = [];
			for (const p of kids(s, 'dPt')) {
				const i = num(val(p, 'idx')) ?? -1;
				if (i >= 0 && i < POINTS) colors[i] = color(kid(kid(p, 'spPr'), 'solidFill'));
			}
			series.push({
				kind, name: cells(kid(s, 'tx')).list[0] ?? kid(kid(s, 'tx'), 'v')?.textContent ?? '',
				color: (kind === 'line' || kind === 'scatter' ? (line ?? color(kid(kid(kid(s, 'marker'), 'spPr'), 'solidFill'))) : own) ?? accent(at), colors,
				cats: x.numbers ? x.list.map((q) => (num(q) === undefined ? q : shownNumber(+q, x.format, locale, from1904))) : x.list,
				xs: x.list.map((q, i) => (x.numbers ? (num(q) ?? null) : i + 1)), values: v.list.map((q) => num(q) ?? null), format: v.format,
				second: values.indexOf(y!) > 0, stack: grouping === 'stacked' ? 'stacked' : grouping === 'percentStacked' ? 'percent' : '',
				label: { val: yes(says, 'showVal'), pct: yes(says, 'showPercent'), cat: yes(says, 'showCatName') },
				smooth: yes(s, 'smooth'), dots: kind === 'scatter' ? val(kid(s, 'marker'), 'symbol') !== 'none' : kind === 'line' && !!kid(s, 'marker') && val(kid(s, 'marker'), 'symbol') !== 'none',
				joined: kind !== 'scatter' || (!kid(kid(shape, 'ln'), 'noFill') && val(g, 'scatterStyle') !== 'marker')
			});
		}
	}
	if (!series.some((s) => s.values.some((v) => v !== null))) return null;
	const heading = kid(c, 'title');
	const auto = !yes(c, 'autoTitleDeleted') && series.length === 1 ? series[0].name : '';
	const text = kid(root, 'txPr');
	return {
		title: words(heading) || (heading || !kid(c, 'autoTitleDeleted') ? auto : ''), series, flat, turned, hole, gap,
		legend: kid(c, 'legend') ? val(kid(c, 'legend'), 'legendPos') || 'r' : '',
		size: Math.min(Math.max((num(attr(all(text, 'defRPr')[0], 'sz')) ?? 1200) / 100, 7), 24), ink: color(kid(all(text, 'defRPr')[0], 'solidFill')) ?? '#555',
		axes: values.slice(0, 2).map((a) => {
			const f = kid(a, 'numFmt');
			return { min: num(val(kid(a, 'scaling'), 'min')), max: num(val(kid(a, 'scaling'), 'max')), format: f && !/^(1|true)$/.test(attr(f, 'sourceLinked')) ? attr(f, 'formatCode') : '', hidden: yes(a, 'delete') };
		}),
		from1904
	};
}

/** Round steps from below the least number to above the greatest. */
function steps(low: number, high: number, about: number, min?: number, max?: number): number[] {
	let [a, b] = [min ?? Math.min(low, 0), max ?? Math.max(high, 0)];
	if (!(b > a)) b = a + (Math.abs(a) || 1);
	const raw = (b - a) / about;
	const unit = 10 ** Math.floor(Math.log10(raw));
	const step = unit * ([1, 2, 2.5, 5, 10].find((m) => m * unit >= raw * 0.999) ?? 10);
	if (min === undefined) a = Math.floor(a / step + 1e-9) * step;
	if (max === undefined) b = Math.ceil(b / step - 1e-9) * step;
	const out: number[] = [];
	for (let i = 0; i <= 50 && a + i * step <= b + step * 1e-6; i++) out.push(+(a + i * step).toPrecision(12));
	return out.length > 1 ? out : [a, b];
}

/** Draws a chart w by h points large. */
export function draw(c: Chart, w: number, h: number, locale: string): Mark[] {
	const out: Mark[] = [];
	const size = Math.min(c.size, Math.max(Math.min(w, h) / 9, 5));
	const wide = (s: string) => s.length * size * 0.54;
	const cut = (s: string, room: number) => (wide(s) <= room ? s : s.slice(0, Math.max(Math.floor(room / (size * 0.54)) - 1, 1)).trimEnd() + '…');
	const say = (text: string, x: number, y: number, at: 'start' | 'middle' | 'end', more: Partial<{ size: number; bold: boolean; color: string }> = {}) => text && out.push({ text, x, y, at, size, color: c.ink, ...more });
	const box = (x: number, y: number, bw: number, bh: number) => `M${x.toFixed(2)} ${y.toFixed(2)}h${bw.toFixed(2)}v${bh.toFixed(2)}h${(-bw).toFixed(2)}Z`;
	let [l, t, r, b] = [size * 0.8, size * 0.8, w - size * 0.8, h - size * 0.8];
	if (c.title) {
		say(cut(c.title, (r - l) / 1.25), w / 2, t + size * 1.1, 'middle', { size: size * 1.25 });
		t += size * 2.2;
	}

	const pie = c.series.every((s) => s.kind === 'pie');
	const accentOf = (s: Series, i: number) => s.colors[i] ?? s.color;
	const names = pie ? c.series[0].cats.map((name, i) => ({ name, color: accentOf(c.series[0], i) })) : c.series.map((s) => ({ name: s.name, color: s.color }));
	if (c.legend && names.some((n) => n.name)) {
		const key = (n: { name: string; color: string }, x: number, y: number, room: number) => {
			out.push({ d: box(x, y - size * 0.62, size * 0.65, size * 0.65), fill: n.color });
			say(cut(n.name, room), x + size, y, 'start');
		};
		if (/^(r|l|tr)$/.test(c.legend)) {
			const room = Math.min(Math.max(...names.map((n) => wide(n.name))) + size * 1.4, w * 0.35);
			const list = names.slice(0, Math.max(Math.floor((b - t) / (size * 1.5)), 1));
			const x = c.legend === 'l' ? l : r - room + size * 0.3;
			list.forEach((n, i) => key(n, x, (t + b) / 2 + (i - (list.length - 1) / 2) * size * 1.5 + size * 0.35, room - size * 1.3));
			if (c.legend === 'l') l += room + size * 0.5;
			else r -= room + size * 0.5;
		} else {
			// In rows, as many names each as fit.
			const rows: { n: (typeof names)[number]; wide: number }[][] = [[]];
			for (const n of names) {
				const space = Math.min(wide(n.name), (r - l) * 0.6) + size * 2;
				if (rows.at(-1)!.length && rows.at(-1)!.reduce((a, q) => a + q.wide, space) > r - l) rows.push([]);
				rows.at(-1)!.push({ n, wide: space });
			}
			const some = rows.slice(0, 3);
			const top = c.legend === 't' ? t : b - some.length * size * 1.5;
			some.forEach((row, i) => {
				let x = w / 2 - row.reduce((a, q) => a + q.wide, 0) / 2 + size * 0.5;
				for (const q of row) {
					key(q.n, x, top + (i + 0.75) * size * 1.5, q.wide - size * 1.9);
					x += q.wide;
				}
			});
			if (c.legend === 't') t += some.length * size * 1.5 + size * 0.5;
			else b = top - size * 0.5;
		}
	}
	if (r - l < 10 || b - t < 10) return out;
	const shown = (n: number, format: string) => shownNumber(n, format, locale, c.from1904);

	if (pie) {
		const [x, y] = [(l + r) / 2, (t + b) / 2];
		const full = Math.min(r - l, b - t) / 2;
		const rings = c.hole ? c.series : c.series.slice(0, 1);
		rings.forEach((s, ring) => {
			const total = s.values.reduce((a: number, v) => a + Math.abs(v ?? 0), 0);
			if (!total) return;
			const inner = full * c.hole;
			const from = c.hole ? inner + ((full - inner) * ring) / rings.length : 0;
			const to = c.hole ? inner + ((full - inner) * (ring + 1)) / rings.length : full;
			let turn = 0;
			s.values.forEach((v, i) => {
				const part = Math.abs(v ?? 0) / total;
				if (!part) return;
				const p = (a: number, q: number) => `${(x + Math.sin(a * 2 * Math.PI) * q).toFixed(2)} ${(y - Math.cos(a * 2 * Math.PI) * q).toFixed(2)}`;
				const end = turn + Math.min(part, 0.99999);
				const big = part > 0.5 ? 1 : 0;
				out.push({
					d: `M${p(turn, to)}A${to} ${to} 0 ${big} 1 ${p(end, to)}` + (from ? `L${p(end, from)}A${from} ${from} 0 ${big} 0 ${p(turn, from)}Z` : `L${x} ${y}Z`),
					fill: accentOf(s, i), stroke: '#fff', width: 1, tip: `${s.cats[i] ?? ''}: ${shown(v!, s.format)} (${Math.round(part * 100)}%)`
				});
				const text = [s.label.cat && s.cats[i], s.label.val && shown(v!, s.format), s.label.pct && `${Math.round(part * 100)}%`].filter(Boolean).join(' ');
				if (text && part > 0.03) {
					const [a, q] = [(turn + part / 2) * 2 * Math.PI, (from + to) / 2 + (from ? 0 : to * 0.15)];
					say(text, x + Math.sin(a) * q, y - Math.cos(a) * q + size * 0.35, 'middle', { color: '#fff', bold: true });
				}
				turn += part;
			});
		});
		return out;
	}

	const bars = c.series.filter((s) => s.kind === 'bar');
	const points = c.series.some((s) => s.kind === 'scatter');
	const count = Math.max(...c.series.map((s) => Math.max(s.values.length, s.cats.length)), 1);
	// What each is drawn from and to, those stacked on the ones before.
	const spans = new Map<Series, ([number, number] | null)[]>();
	const heaps = new Map<string, { up: number; down: number }>();
	for (const s of c.series) {
		spans.set(s, s.values.map((v, i) => {
			if (v === null) return null;
			if (!s.stack) return [0, v];
			const peers = c.series.filter((o) => o.kind === s.kind && o.stack && o.second === s.second);
			const whole = s.stack === 'percent' ? peers.reduce((a, o) => a + Math.abs(o.values[i] ?? 0), 0) || 1 : 1;
			const id = `${s.kind} ${s.second} ${i}`;
			const heap = heaps.get(id) ?? { up: 0, down: 0 };
			heaps.set(id, heap);
			const side = v < 0 ? 'down' : 'up';
			const from = heap[side];
			return [from, (heap[side] += v / whole)];
		}));
	}
	const scale = (second: boolean) => {
		const mine = c.series.filter((s) => s.second === second);
		if (!mine.length) return null;
		const ends = mine.flatMap((s) => spans.get(s)!.flatMap((p) => (p ? [p[1]] : [])));
		const ax = c.axes[second ? 1 : 0];
		const percent = mine.some((s) => s.stack === 'percent');
		let [low, high] = [Math.min(...ends), Math.max(...ends)];
		// Lines far above nothing needn't start there, as in Office.
		const near = mine.every((s) => s.kind === 'line' || s.kind === 'scatter') && low > 0 && low > high * 0.83;
		const about = Math.min(Math.max(Math.round((c.flat ? (r - l) / 5 : b - t) / (size * 2.2)), 2), 8);
		const ticks = steps(low, high, about, ax?.min ?? (near ? steps(0, high - low, 4)[1] * Math.floor((low - (high - low) / 2) / steps(0, high - low, 4)[1]) : undefined), ax?.max ?? (percent ? 1 : undefined));
		const format = ax?.format || (percent ? '0%' : mine[0].format);
		return { ticks, texts: ax?.hidden ? [] : ticks.map((n) => shown(n, format)), low: ticks[0], high: Math.max(ticks.at(-1)!, ax?.max ?? -Infinity) };
	};
	const [main, other] = [scale(false) ?? scale(true)!, c.flat ? null : scale(true)];
	const cats = c.series.find((s) => s.cats.some(Boolean))?.cats ?? Array.from({ length: count }, (_, i) => String(i + 1));
	const widest = (list: string[]) => Math.max(0, ...list.map(wide));
	if (c.flat) l += Math.min(widest(cats), (r - l) * 0.35) + size * 0.6;
	else {
		l += main.texts.length ? widest(main.texts) + size * 0.6 : 0;
		if (other?.texts.length) r -= widest(other.texts) + size * 0.6;
	}
	b -= size * 1.6;
	if (r - l < 10 || b - t < 10) return out;

	const along = (s: { low: number; high: number }, n: number) => {
		const q = Math.min(Math.max((n - s.low) / (s.high - s.low), 0), 1);
		return c.flat ? l + q * (r - l) : b - q * (b - t);
	};
	main.ticks.forEach((n, i) => {
		const at = along(main, n);
		out.push({ d: c.flat ? `M${at.toFixed(2)} ${t}V${b}` : `M${l} ${at.toFixed(2)}H${r}`, stroke: n === 0 ? '#999' : '#ddd', width: 0.75 });
		if (main.texts[i]) c.flat ? say(main.texts[i], at, b + size * 1.3, 'middle') : say(main.texts[i], l - size * 0.5, at + size * 0.35, 'end');
	});
	if (other) other.ticks.forEach((n, i) => say(other.texts[i] ?? '', r + size * 0.5, along(other, n) + size * 0.35, 'start'));

	const scaleOf = (s: Series) => (s.second && other ? other : main);
	let place = (_: Series, i: number) => l + ((i + 0.5) / count) * (r - l);
	if (points) {
		const xs = c.series.flatMap((s) => s.xs.filter((x) => x !== null));
		const ticks = steps(Math.min(...xs), Math.max(...xs), Math.min(Math.max(Math.round((r - l) / (size * 5)), 2), 8), Math.min(...xs) > Math.max(...xs) * 0.8 ? Math.min(...xs) : undefined);
		const x = (n: number) => l + Math.min(Math.max((n - ticks[0]) / (ticks.at(-1)! - ticks[0]), 0), 1) * (r - l);
		for (const n of ticks) say(shown(n, ''), x(n), b + size * 1.3, 'middle');
		place = (s, i) => x(s.xs[i] ?? i + 1);
	} else {
		const slot = (c.flat ? b - t : r - l) / count;
		const every = Math.max(Math.ceil(c.flat ? (size * 1.2) / slot : Math.min(widest(cats) + size * 0.5, size * 6) / slot), 1);
		for (let i = 0; i < count; i += every) {
			if (c.flat) say(cut(cats[i] ?? '', l - size), l - size * 0.5, (c.turned ? t + (i + 0.5) * slot : b - (i + 0.5) * slot) + size * 0.35, 'end');
			else say(cut(cats[i] ?? '', slot * every - size * 0.3), l + (i + 0.5) * slot, b + size * 1.3, 'middle');
		}
		// Columns beside each other, those stacked on one.
		const lanes = bars.some((s) => s.stack) ? 1 : bars.length;
		const thick = slot / (lanes + c.gap);
		bars.forEach((s, n) =>
			spans.get(s)!.forEach((p, i) => {
				if (!p) return;
				const start = i * slot + (thick * c.gap) / 2 + (lanes > 1 ? n * thick : 0);
				const [from, to] = [along(scaleOf(s), p[0]), along(scaleOf(s), p[1])];
				const tip = `${[cats[i], s.name].filter(Boolean).join(', ')}: ${shown(s.values[i]!, s.format)}`;
				if (c.flat) {
					// Counted from below, unless the axis is turned around.
					const y = c.turned ? t + start : b - start - thick;
					out.push({ d: box(Math.min(from, to), y, Math.abs(to - from), thick * 0.96), fill: accentOf(s, i), tip });
					if (s.label.val) say(shown(s.values[i]!, s.format), s.stack ? (from + to) / 2 : to + size * 0.3, y + thick / 2 + size * 0.35, s.stack ? 'middle' : 'start', s.stack ? { color: '#fff' } : {});
				} else {
					out.push({ d: box(l + start, Math.min(from, to), thick * 0.96, Math.abs(to - from)), fill: accentOf(s, i), tip });
					if (s.label.val) say(shown(s.values[i]!, s.format), l + start + thick / 2, s.stack ? (from + to) / 2 + size * 0.35 : Math.min(from, to) - size * 0.35, 'middle', s.stack ? { color: '#fff' } : {});
				}
			})
		);
	}
	// Areas behind, lines and points before them.
	for (const s of [...c.series.filter((x) => x.kind === 'area').reverse(), ...c.series.filter((x) => x.kind === 'line' || x.kind === 'scatter')]) {
		const pts = spans.get(s)!.map((p, i) => p && { x: place(s, i), y: b - ((Math.min(Math.max(p[1], scaleOf(s).low), scaleOf(s).high) - scaleOf(s).low) / (scaleOf(s).high - scaleOf(s).low)) * (b - t), low: along(scaleOf(s), p[0]), i });
		let d = '';
		let last: { x: number; y: number } | null = null;
		for (const p of pts) {
			if (p) d += !last ? `M${p.x.toFixed(2)} ${p.y.toFixed(2)}` : s.smooth ? `C${((last.x + p.x) / 2).toFixed(2)} ${last.y.toFixed(2)} ${((last.x + p.x) / 2).toFixed(2)} ${p.y.toFixed(2)} ${p.x.toFixed(2)} ${p.y.toFixed(2)}` : `L${p.x.toFixed(2)} ${p.y.toFixed(2)}`;
			last = p;
		}
		const there = pts.filter((p) => !!p);
		if (s.kind === 'area') {
			if (there.length) out.push({ d: `M${there.map((p) => `${p.x.toFixed(2)} ${p.y.toFixed(2)}`).join('L')}L${[...there].reverse().map((p) => `${p.x.toFixed(2)} ${p.low.toFixed(2)}`).join('L')}Z`, fill: s.color, tip: s.name });
			continue;
		}
		if (s.joined) out.push({ d, stroke: s.color, width: Math.max(size / 6, 1), tip: s.name });
		const dot = s.dots || !s.joined ? size * 0.28 : 0;
		for (const p of there) {
			const q = dot || size * 0.4;
			// One without a dot still says its number under the pointer.
			out.push({ d: `M${(p.x - q).toFixed(2)} ${p.y.toFixed(2)}a${q} ${q} 0 1 0 ${2 * q} 0a${q} ${q} 0 1 0 ${-2 * q} 0`, fill: dot ? accentOf(s, p.i) : 'transparent', tip: `${[s.kind === 'scatter' ? shown(s.xs[p.i] ?? 0, '') : cats[p.i], s.name].filter(Boolean).join(', ')}: ${shown(s.values[p.i]!, s.format)}` });
			if (s.label.val) say(shown(s.values[p.i]!, s.format), p.x, p.y - size * 0.6, 'middle');
		}
	}
	return out;
}
