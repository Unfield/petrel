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
function word(v: string): string {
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

/** Splits as the server does: on spaces outside quotes. */
function tokens(s: string): string[] {
	return s.match(/(?:[^\s"]+|"[^"]*")+/g) ?? [];
}

/** The panel's fields for what the search box holds; words it doesn't place stay words. */
export function fromQuery(q: string): SearchFields {
	const f = blankFields();
	const rest: string[] = [];
	for (const tok of tokens(q)) {
		const i = tok.indexOf(':');
		const key = i > 0 ? tok.slice(0, i).toLowerCase() : '';
		const val = i > 0 ? tok.slice(i + 1).replace(/"/g, '') : '';
		if (!val) {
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
