// Contacts that look like one person: the same name, or the same phone.

import type { Contact } from './types';

const nameKey = (c: Contact) => c.name.normalize('NFKC').toLowerCase().replace(/[.,]/g, ' ').split(/\s+/).filter(Boolean).sort().join(' ');
/** The last nine digits, so +49 30… and 030… are one number. */
const phoneKeys = (c: Contact) =>
	[c.phone, ...(c.more?.phones ?? [])].map((p) => p.replace(/\D/g, '')).filter((d) => d.length >= 7).map((d) => 'p' + d.slice(-9));
const pair = (a: Contact, b: Contact) => [a.email, b.email].sort().join(' ');
/** What the user said about a group: none of them is another one. */
export const apartPairs = (list: Contact[]) => list.flatMap((a, i) => list.slice(i + 1).map((b) => pair(a, b)));

/** How much is noted about someone: who knows most stays when merging. */
const weight = (c: Contact) => c.uses + (c.phone ? 10 : 0) + (c.company ? 10 : 0) + (c.birthday ? 10 : 0) + 5 * (c.groups?.length ?? 0) + (c.others?.length ?? 0) + (c.more ? 10 : 0);
export const byWeight = (list: Contact[]) => [...list].sort((a, b) => weight(b) - weight(a));

export function duplicates(people: Contact[], apart: string[]): Contact[][] {
	const no = new Set(apart);
	const at = new Map<Contact, Contact[]>();
	const seen = new Map<string, Contact[]>();
	for (const c of people) {
		if (!c.saved) continue;
		at.set(c, [c]);
		const n = nameKey(c);
		for (const key of new Set([n && 'n' + n, ...phoneKeys(c)])) {
			if (!key) continue;
			const like = seen.get(key) ?? [];
			for (const o of like) {
				const [mine, theirs] = [at.get(c)!, at.get(o)!];
				if (mine === theirs || mine.some((a) => theirs.some((b) => no.has(pair(a, b))))) continue;
				theirs.push(...mine);
				for (const x of mine) at.set(x, theirs);
			}
			seen.set(key, [...like, c]);
		}
	}
	return [...new Set(at.values())].filter((g) => g.length > 1).map(byWeight);
}

/** A contact with what was typed about them added: what they had stays, and
 * nothing typed is lost. */
export function foldIn(had: Contact, typed: Contact): Contact {
	const more = { phones: [], title: '', address: '', website: '', ...had.more };
	const extra = { phones: [], title: '', address: '', website: '', ...typed.more };
	const digits = (p: string) => p.replace(/[^\d+]/g, '');
	const phones = [had.phone, ...more.phones, typed.phone, ...extra.phones].filter((p, i, all) => p?.trim() && all.findIndex((x) => digits(x) === digits(p)) === i);
	const addresses = [...new Set([had.email, ...(had.others ?? []), typed.email, ...(typed.others ?? [])].map((e) => e.trim().toLowerCase()).filter(Boolean))];
	const groups = [...(had.groups ?? [])];
	for (const g of typed.groups ?? []) if (!groups.some((x) => x.toLowerCase() === g.toLowerCase())) groups.push(g);
	const notes = typed.notes?.trim() && !had.notes?.includes(typed.notes.trim()) ? [had.notes, typed.notes.trim()].filter(Boolean).join('\n') : had.notes;
	return {
		...had,
		name: had.name || typed.name,
		others: addresses.slice(1),
		phone: phones[0] ?? '',
		company: had.company || typed.company,
		birthday: had.birthday || typed.birthday,
		groups,
		notes,
		more: { phones: phones.slice(1), title: more.title || extra.title, address: more.address || extra.address, website: more.website || extra.website }
	};
}
