// Gmail's search options: the fields of the panel, and the search box
// text they stand for (Petrel's operators, see internal/mail/search.go).

export type SearchFields = {
	from: string;
	to: string;
	subject: string;
	words: string;
	within: '' | '1d' | '7d' | '1m' | '1y';
	size: '' | 'larger' | 'smaller';
	mb: string;
	attachment: boolean;
	unread: boolean;
	starred: boolean;
};

export const blankFields = (): SearchFields => ({ from: '', to: '', subject: '', words: '', within: '', size: '', mb: '', attachment: false, unread: false, starred: false });

/** A value as one search word: quoted when it has a space. */
export function word(v: string): string {
	const s = v.trim().replace(/"/g, '');
	return /\s/.test(s) ? `"${s}"` : s;
}

export function toQuery(f: SearchFields): string {
	const out: string[] = [];
	if (f.from.trim()) out.push('from:' + word(f.from));
	if (f.to.trim()) out.push('to:' + word(f.to));
	if (f.subject.trim()) out.push('subject:' + word(f.subject));
	if (f.within) out.push('newer_than:' + f.within);
	const mb = parseFloat(f.mb.replace(',', '.'));
	if (f.size && mb > 0) out.push(`${f.size}:${mb}M`);
	if (f.attachment) out.push('has:attachment');
	if (f.unread) out.push('is:unread');
	if (f.starred) out.push('is:starred');
	if (f.words.trim()) out.push(f.words.trim());
	return out.join(' ');
}

const KEYS = 'from|von|to|an|cc|subject|betreff|has|hat|filename|datei|in|category|kategorie|label|l|is|ist|after|since|nach|seit|before|vor|on|am|larger|size|größer|groesser|smaller|kleiner|newer_than|newer|older_than|older';
const EITHER = /^(OR|ODER|\|)$/;

/** Quotes as phones write them, and "from: ada", as the server reads them. */
const plain = (s: string) =>
	s.replace(/[“”„‟«»]/g, '"').replace(new RegExp(`(^|[\\s({-])(${KEYS}):\\s+(?=[^\\s:]+(?:\\s|$)|["({])`, 'gi'), '$1$2:');

/** Splits as the server does: on spaces outside quotes and groups. */
function tokens(s: string): string[] {
	return plain(s).match(/(?:[({][^(){}]*[)}]|[^\s"]|"[^"]*"?)+/g) ?? [];
}

/** Every word and operator on its own, those in groups too: from:(ada OR
 * bob) is from:ada and from:bob. Without those left out by a minus. */
function terms(q: string): string[] {
	const out: string[] = [];
	const groups: { key: string; not: boolean }[] = [];
	for (const m of plain(q).matchAll(/([)}])|(-?)([({])|(-?)((?:[^\s"(){}]|"[^"]*"?)+)/g)) {
		const [, close, minus, open, not, word] = m;
		const top = groups.at(-1);
		if (close) groups.pop();
		else if (open) groups.push({ key: top?.key ?? '', not: !!minus || !!top?.not });
		else if (word.endsWith(':') && /[({]/.test(plain(q)[m.index + m[0].length] ?? '')) {
			// The group after an operator: read with it.
			groups.push({ key: word, not: !!not || !!top?.not });
		} else if (!EITHER.test(word) && !/^(AND|UND)$/.test(word) && !not && !top?.not) out.push((word.includes(':') ? '' : (top?.key ?? '')) + word);
	}
	return out;
}

/** The panel's fields for what the search box holds; words it doesn't place stay words. */
export function fromQuery(q: string): SearchFields {
	const f = blankFields();
	const rest: string[] = [];
	// One or the other can't be told apart in the fields.
	if (tokens(q).some((x) => EITHER.test(x))) return { ...f, words: q.trim() };
	for (const tok of tokens(q)) {
		const i = tok.indexOf(':');
		const key = i > 0 ? tok.slice(0, i).toLowerCase() : '';
		const val = i > 0 ? tok.slice(i + 1).replace(/"/g, '') : '';
		if (!val || /^[({]/.test(val)) {
			rest.push(tok);
			continue;
		}
		if ((key === 'from' || key === 'von') && !f.from) f.from = val;
		else if ((key === 'to' || key === 'an') && !f.to) f.to = val;
		else if ((key === 'subject' || key === 'betreff') && !f.subject) f.subject = val;
		else if ((key === 'newer_than' || key === 'newer') && ['1d', '7d', '1m', '1y'].includes(val.toLowerCase())) f.within = val.toLowerCase() as SearchFields['within'];
		else if ((key === 'larger' || key === 'size' || key === 'smaller') && /^\d+([.,]\d+)?m$/i.test(val)) {
			f.size = key === 'smaller' ? 'smaller' : 'larger';
			f.mb = val.slice(0, -1);
		} else if (key === 'has' && /^attachments?$/i.test(val)) f.attachment = true;
		else if (key === 'is' && /^(unread|ungelesen)$/i.test(val)) f.unread = true;
		else if (key === 'is' && /^(starred|flagged|markiert)$/i.test(val)) f.starred = true;
		else rest.push(tok);
	}
	f.words = rest.join(' ');
	return f;
}

/** Search words offered while typing. */
export const operators = ['from:', 'to:', 'cc:', 'subject:', 'label:', 'has:attachment', 'filename:', 'is:unread', 'is:read', 'is:starred', 'in:inbox', 'in:sent', 'in:archive', 'in:trash', 'in:spam', 'newer_than:7d', 'older_than:1y', 'before:', 'after:', 'larger:5M', 'smaller:100K'];

const LAST = /(?:(?:from|von|to|an|cc|subject|betreff|label|in):\s+(?=[^\s:]+$))?(?:[^\s"({]|"[^"]*"?)+$/i;

/** The word being typed at the end: its operator, if it has one, and its value. */
export function lastToken(q: string): { key: string; value: string } {
	const tok = q.match(LAST)?.[0] ?? '';
	const i = tok.indexOf(':');
	const key = i > 0 ? tok.slice(0, i).toLowerCase() : '';
	return { key: ({ von: 'from', an: 'to' } as Record<string, string>)[key] ?? key, value: tok.slice(i > 0 ? i + 1 : 0).replace(/"/g, '').trim() };
}

/** q with the word being typed replaced. */
export const replaceLast = (q: string, by: string) => q.replace(LAST, '') + by;

/** The words of a search to mark in the results: plain ones, from: and
 * subject:. In a message's text the sender's name isn't what was looked for. */
export function markedWords(q: string, text = false): string[] {
	const out: string[] = [];
	for (const tok of terms(q)) {
		const m = /^(from|von|subject|betreff):(.+)$/i.exec(tok);
		if (!m && new RegExp(`^(${KEYS}):.`, 'i').test(tok)) continue;
		if (text && m) continue;
		const w = (m ? m[2] : tok).replace(/"/g, '').trim();
		if (w.length > 1) out.push(w);
	}
	return out;
}

const pattern = (words: string[]) => new RegExp('(' + words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|') + ')', 'gi');

/** Where the words are in a document's text, to mark them without changing it. */
export function foundIn(d: Document, words: string[]): Range[] {
	const out: Range[] = [];
	if (!words.length || !d.body) return out;
	const re = pattern(words);
	const walk = d.createTreeWalker(d.body, NodeFilter.SHOW_TEXT);
	for (let n = walk.nextNode(); n && out.length < 1000; n = walk.nextNode())
		for (const m of (n.textContent ?? '').matchAll(re)) {
			const r = d.createRange();
			r.setStart(n, m.index);
			r.setEnd(n, m.index + m[0].length);
			out.push(r);
		}
	return out;
}

/** Text in parts, to mark the words found. */
export function marked(text: string, words: string[]): { text: string; hit: boolean }[] {
	if (!words.length || !text) return [{ text, hit: false }];
	return text.split(pattern(words)).map((p, i) => ({ text: p, hit: i % 2 === 1 })).filter((p) => p.text);
}
