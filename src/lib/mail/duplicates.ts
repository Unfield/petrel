// Contacts that look like one person: the same name, or the same phone.

import type { Contact } from './types';

const nameKey = (c: Contact) => c.name.normalize('NFKC').toLowerCase().replace(/[.,]/g, ' ').split(/\s+/).filter(Boolean).sort().join(' ');
/** The last nine digits, so +49 30… and 030… are one number. */
const phoneKey = (c: Contact) => {
	const d = c.phone.replace(/\D/g, '');
	return d.length >= 7 ? d.slice(-9) : '';
};
const pair = (a: Contact, b: Contact) => [a.email, b.email].sort().join(' ');
/** What the user said about a group: none of them is another one. */
export const apartPairs = (list: Contact[]) => list.flatMap((a, i) => list.slice(i + 1).map((b) => pair(a, b)));

/** How much is noted about someone: who knows most stays when merging. */
const weight = (c: Contact) => c.uses + (c.phone ? 10 : 0) + (c.company ? 10 : 0) + (c.birthday ? 10 : 0) + 5 * (c.groups?.length ?? 0) + (c.others?.length ?? 0);
export const byWeight = (list: Contact[]) => [...list].sort((a, b) => weight(b) - weight(a));

export function duplicates(people: Contact[], apart: string[]): Contact[][] {
	const no = new Set(apart);
	const at = new Map<Contact, Contact[]>();
	const seen = new Map<string, Contact[]>();
	for (const c of people) {
		if (!c.saved) continue;
		at.set(c, [c]);
		const n = nameKey(c);
		const p = phoneKey(c);
		for (const key of [n && 'n' + n, p && 'p' + p]) {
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
