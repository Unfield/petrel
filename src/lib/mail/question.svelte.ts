// Questions before something is lost, in Petrel's own dialog rather than the
// browser's. Ask.svelte shows them.

export type Question = {
	title: string;
	note?: string;
	/** A web address to show in full, its site standing out. */
	link?: string;
	yes: string;
	no?: string;
	/** What yes does can't be taken back, or is risky. */
	danger?: boolean;
	/** The safe answer is the one at hand. */
	careful?: boolean;
	done: (yes: boolean) => void;
};

export const asked = $state<{ q: Question | null }>({ q: null });

/** Asks, and tells whether the answer was yes. Of a text of several
 * sentences the question is the title. */
export function ask(text: string, o: Omit<Question, 'title' | 'note' | 'done'> & { note?: string }): Promise<boolean> {
	const cut = text.indexOf('? ');
	const [title, rest] = cut > 0 ? [text.slice(0, cut + 1), text.slice(cut + 2)] : [text, undefined];
	return new Promise((resolve) => {
		asked.q?.done(false);
		const done = (yes: boolean) => {
			asked.q = null;
			resolve(yes);
		};
		// After the key that asked is dealt with: Escape would close it again.
		setTimeout(() => (asked.q = { note: rest, ...o, title, done }));
	});
}
