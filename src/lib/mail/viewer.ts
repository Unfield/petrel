// What an attached file can be shown as, without downloading it: by its
// type, or by its name where the sender's program knew no better.

import type { Attachment } from './types';

export type Shown = 'picture' | 'pdf' | 'text' | 'table' | 'word' | 'excel' | 'slides' | 'video' | 'audio';

const MEDIA: Record<string, string> = {
	mp4: 'video/mp4', m4v: 'video/mp4', mov: 'video/quicktime', webm: 'video/webm',
	mp3: 'audio/mpeg', m4a: 'audio/mp4', aac: 'audio/aac', wav: 'audio/wav', ogg: 'audio/ogg', oga: 'audio/ogg', opus: 'audio/ogg', flac: 'audio/flac'
};
const TEXT = /\.(txt|text|log|md|markdown|json|xml|ya?ml|toml|ini|conf|cfg|env|properties|sql|css|js|ts|jsx|tsx|py|go|rs|java|kt|swift|c|h|cpp|cs|php|rb|sh|bat|ps1|diff|patch|srt|vtt|asc|sig)$/i;
const ext = (name: string) => /\.([a-z0-9]+)$/i.exec(name)?.[1].toLowerCase() ?? '';

/** Whether this browser shows PDFs inside a page. Phones don't, or only
 * the first page. */
export const embedsPDF = () => navigator.pdfViewerEnabled !== false && !matchMedia('(max-width: 720px), (pointer: coarse)').matches;

export function shownAs(a: Pick<Attachment, 'name' | 'type'>): Shown | null {
	const type = a.type.toLowerCase();
	const e = ext(a.name);
	if (/^image\/(png|jpe?g|gif|webp)$/.test(type) || (!type && /^(png|jpe?g|gif|webp)$/.test(e))) return 'picture';
	if (type === 'application/pdf' || e === 'pdf') return 'pdf';
	if (e === 'csv' || e === 'tsv' || type === 'text/csv' || type === 'text/tab-separated-values') return 'table';
	if (/^do[ct][xm]$/.test(e) || type.endsWith('wordprocessingml.document')) return 'word';
	if (/^xl[st][xm]$/.test(e) || type.endsWith('spreadsheetml.sheet')) return 'excel';
	if (/^(pp[ts]|pot)[xm]$/.test(e) || /presentationml\.(presentation|slideshow)$/.test(type)) return 'slides';
	const media = MEDIA[e] ?? type;
	if (media.startsWith('video/')) return 'video';
	if (media.startsWith('audio/')) return 'audio';
	if (type === 'text/plain' || TEXT.test(a.name)) return 'text';
	return null;
}

/** Whether the lightbox can show it here. */
export function viewable(a: Pick<Attachment, 'name' | 'type'>): boolean {
	const as = shownAs(a);
	return !!as && (as !== 'pdf' || embedsPDF());
}

/** The type to play or show the bytes as: never one that runs as a page. */
export function safeType(a: Attachment, as: Shown): string {
	if (as === 'pdf') return 'application/pdf';
	const media = MEDIA[ext(a.name)] ?? a.type.toLowerCase();
	return /^(video|audio)\/[\w.+-]+$/.test(media) ? media : 'application/octet-stream';
}

/** Text as it was written: UTF-8, UTF-16 with its mark, else Western. */
export function decode(b: ArrayBuffer): string {
	const u = new Uint8Array(b);
	if (u[0] === 0xff && u[1] === 0xfe) return new TextDecoder('utf-16le').decode(b);
	if (u[0] === 0xfe && u[1] === 0xff) return new TextDecoder('utf-16be').decode(b);
	try {
		return new TextDecoder('utf-8', { fatal: true }).decode(b);
	} catch {
		return new TextDecoder('windows-1252').decode(b);
	}
}

/** The rows of a CSV file, up to max. Its separator is the one its first
 * line has most of: comma, semicolon (as Excel writes in German) or tab. */
export function csv(text: string, max: number): { rows: string[][]; more: boolean } {
	let sep = '';
	const told = /^sep=(.)\r?\n/i.exec(text);
	if (told) {
		sep = told[1];
		text = text.slice(told[0].length);
	} else {
		const first = text.slice(0, 5000).replace(/"[^"]*"/g, '').split(/\r?\n/).find((l) => l.trim()) ?? '';
		sep = [',', ';', '\t', '|'].map((s) => [s, first.split(s).length] as const).sort((a, b) => b[1] - a[1])[0][0];
	}
	const rows: string[][] = [];
	let row: string[] = [];
	let cell = '';
	let quoted = false;
	const end = () => {
		row.push(cell);
		if (row.length > 1 || row[0].trim()) rows.push(row);
		row = [];
		cell = '';
	};
	for (let i = 0; i < text.length; i++) {
		const c = text[i];
		if (quoted) {
			if (c !== '"') cell += c;
			else if (text[i + 1] === '"') (cell += '"', i++);
			else quoted = false;
		} else if (c === '"' && !cell) quoted = true;
		else if (c === sep) (row.push(cell), (cell = ''));
		else if (c === '\n') {
			end();
			if (rows.length >= max) return { rows, more: !!text.slice(i + 1, i + 5000).trim() };
		} else if (c !== '\r') cell += c;
	}
	if (cell || row.length) end();
	return { rows, more: false };
}
