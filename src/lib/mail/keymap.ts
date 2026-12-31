/** The single keys for mail, by what they do, as Gmail has them. Each can be
 * given another key, as with Gmail's custom keyboard shortcuts. */
export const KEYS = {
	next: 'j', prev: 'k', back: 'u', search: '/',
	compose: 'c', composeApart: 'C', reply: 'r', replyAll: 'a', forward: 'f', archive: 'e', delete: '#', star: 's', move: 'v', label: 'l', snooze: 'b', mute: 'm', task: 'T', select: 'x', spam: '!', undo: 'z', read: 'I', unread: 'U', expandAll: ';', collapseAll: ':'
} as const;
export type KeyFor = keyof typeof KEYS;
/** The keys that aren't Gmail's any more. */
export type OwnKeys = Partial<Record<KeyFor, string>>;

/** Those with a fixed meaning: the first of two (g i, * a), help, and the
 * ones for what is open. */
const FIXED = ['g', '*', '?', 'n', 'p', 'o'];
const NAMES = Object.keys(KEYS) as KeyFor[];

export const keyOf = (own: OwnKeys | undefined, id: KeyFor): string => own?.[id] ?? KEYS[id];

/** What does this, by its key. */
export const boundTo = (own: OwnKeys | undefined, key: string) => NAMES.find((id) => keyOf(own, id) === key);

/** Whether a key can be given to something. */
export const usable = (key: string) => [...key].length === 1 && key.trim() !== '' && !FIXED.includes(key);

/** The key as Petrel knows it by default: '' for one that lost its meaning. */
export function plainKey(own: OwnKeys | undefined, key: string): string {
	if (!own || [...key].length !== 1) return key;
	const id = boundTo(own, key);
	if (id) return KEYS[id];
	return (Object.values(KEYS) as string[]).includes(key) ? '' : key;
}

/** Gives a key to something. What had it before gets the old one, so that
 * nothing is left without. Only what differs from Gmail's keys is kept. */
export function withKey(own: OwnKeys | undefined, id: KeyFor, key: string): OwnKeys | undefined {
	const all = Object.fromEntries(NAMES.map((n) => [n, keyOf(own, n)])) as Record<KeyFor, string>;
	const other = boundTo(own, key);
	if (other) all[other] = all[id];
	all[id] = key;
	const left = NAMES.filter((n) => all[n] !== KEYS[n]);
	return left.length ? Object.fromEntries(left.map((n) => [n, all[n]])) : undefined;
}

/** A key as it is shown: C, or Shift and C. */
export const shown = (key: string): string[] => (key !== key.toLowerCase() ? ['Shift', key] : [key.toUpperCase()]);
