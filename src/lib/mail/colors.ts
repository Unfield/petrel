// The colours in Office files: of the file's design, by name, or its own.
import { attr, kid, kids } from './office';

const num = (e: Element, name: string) => parseFloat(attr(e, name)) || 0;

/** A colour made lighter, darker or see-through, as the file says. */
export function mixed(hex: string, c?: Element): string {
	if (!/^[0-9a-f]{6}$/i.test(hex)) return '#5b9bd5';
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

/** The colours of a design, by name. */
export const design = (theme: Element | null | undefined) => new Map(kids(kid(kid(theme, 'themeElements'), 'clrScheme')).map((c) => [c.localName, attr(kids(c)[0], 'lastClr') || attr(kids(c)[0], 'val')]));

const USUAL: Record<string, string> = { tx1: 'dk1', bg1: 'lt1', tx2: 'dk2', bg2: 'lt2' };

/** Tells the colour in an element, such as a solidFill. map gives names to
 * the design's; own is what the file calls the placeholder's. */
export function colors(scheme: Map<string, string>, map?: Element | null) {
	return (e: Element | null | undefined, own?: string): string | undefined => {
		const c = kids(e).find((x) => x.localName.endsWith('Clr'));
		if (!c) return;
		const v = attr(c, 'val');
		if (c.localName === 'prstClr') return /^[a-z]+$/i.test(v) ? v.toLowerCase() : undefined;
		if (v === 'phClr') return own;
		const hex = c.localName === 'srgbClr' ? v : c.localName === 'sysClr' ? attr(c, 'lastClr') : (scheme.get(attr(map, v) || v) ?? scheme.get(USUAL[v]) ?? '');
		return /^[0-9a-f]{6}$/i.test(hex) ? mixed(hex, c) : undefined;
	};
}
