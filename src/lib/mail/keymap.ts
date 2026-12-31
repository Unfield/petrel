/** The single keys for mail, by what they do, as Gmail has them. Each can be
 * given another key, as with Gmail's custom keyboard shortcuts. */
export const KEYS = {
	next: 'j', prev: 'k', back: 'u', search: '/',
	compose: 'c', composeApart: 'C', reply: 'r', replyAll: 'a', forward: 'f', archive: 'e', delete: '#', star: 's', move: 'v', label: 'l', snooze: 'b', mute: 'm', task: 'T', select: 'x', spam: '!', undo: 'z', read: 'I', unread: 'U', expandAll: ';', collapseAll: ':'
} as const;
/** The same in the calendar: a key may mean one thing there and another in
 * mail. */
export const CAL_KEYS = {
	calToday: 't', calNext: 'j', calPrev: 'k', calDay: 'd', calWork: 'x', calWeek: 'w', calMonth: 'm', calYear: 'y', calAgenda: 'a', calNew: 'c', calEdit: 'e', calSearch: '/', calUndo: 'z'
} as const;
const ALL = { ...KEYS, ...CAL_KEYS };
export type KeyFor = keyof typeof ALL;
/** The keys that aren't Gmail's any more. */
export type OwnKeys = Partial<Record<KeyFor, string>>;

/** Those with a fixed meaning: the first of two (g i, * a), help, and the
 * ones for what is open. */
const FIXED = ['g', '*', '?', 'n', 'p', 'o'];
const MAIL = Object.keys(KEYS) as KeyFor[];
const CAL = Object.keys(CAL_KEYS) as KeyFor[];
/** Those among which each key has one meaning. */
const beside = (id: KeyFor) => (id in CAL_KEYS ? CAL : MAIL);

export const isKeyFor = (id: string): id is KeyFor => id in ALL;
/** The key it has unless another was given. */
export const usual = (id: KeyFor): string => ALL[id];
export const keyOf = (own: OwnKeys | undefined, id: KeyFor): string => own?.[id] ?? ALL[id];

/** What has a key, where id is. */
export const boundTo = (own: OwnKeys | undefined, key: string, id: KeyFor) => beside(id).find((x) => keyOf(own, x) === key);

/** Whether a key can be given to something. */
export const usable = (key: string) => [...key].length === 1 && key.trim() !== '' && !FIXED.includes(key);

/** The key as Petrel knows it by default: '' for one that lost its meaning. */
export function plainKey(own: OwnKeys | undefined, key: string, where: 'mail' | 'calendar' = 'mail'): string {
	if (!own || [...key].length !== 1) return key;
	const names = where === 'calendar' ? CAL : MAIL;
	const id = names.find((x) => keyOf(own, x) === key);
	if (id) return ALL[id];
	return names.some((x) => ALL[x] === key) ? '' : key;
}

/** Gives a key to something. What had it before gets the old one, so that
 * nothing is left without. Only what differs from Gmail's keys is kept. */
export function withKey(own: OwnKeys | undefined, id: KeyFor, key: string): OwnKeys | undefined {
	const all: OwnKeys = { ...own };
	const other = boundTo(own, key, id);
	if (other) all[other] = keyOf(own, id);
	all[id] = key;
	const left = (Object.keys(all) as KeyFor[]).filter((n) => n in ALL && all[n] !== ALL[n]);
	return left.length ? Object.fromEntries(left.map((n) => [n, all[n]])) : undefined;
}

/** A key as it is shown: C, or Shift and C. */
export const shown = (key: string): string[] => (key !== key.toLowerCase() ? ['Shift', key] : [key.toUpperCase()]);
