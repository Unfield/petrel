// Writing in a window of its own, as in Gmail and Outlook. The page it was
// opened from hands the message over, and gets it back to send, to keep as a
// draft or to throw away, so that Undo stands where the rest of the mail is.
// Without that page the window does all of it itself.
import type { Compose } from './types';

/** What becomes of a message handed back. */
export type Fate = 'send' | 'archive' | 'schedule' | 'draft' | 'discard' | 'back';
export type Handed = { c: Compose; /** Changed since its last draft. */ unsaved: boolean };

export type Desk = {
	/** The message a window was opened for, as JSON: windows share no objects. */
	take: (id: string) => Promise<string | null>;
	/** Takes a message back; false when its mailbox isn't here. */
	give: (what: Fate, handed: string, text: string, at?: string) => boolean;
};
type Page = Window & { petrelDesk?: Desk };

export function openDesk(desk: Desk): () => void {
	(window as Page).petrelDesk = desk;
	return () => void delete (window as Page).petrelDesk;
}

/** The page this window was opened from, while it's there. */
export function desk(): Desk | undefined {
	try {
		const from = window.opener as Page | null;
		return from && !from.closed ? from.petrelDesk : undefined;
	} catch {
		return undefined; // it went to another site
	}
}

// Reloading the window goes on with the same message.
const KEY = 'petrel-apart';
type Left = Handed & { id: string; /** Its entry among what's kept in this browser. */ kept: string };
export function leave(left: Left) {
	try {
		// What's encrypted stays out of the browser's store.
		if (!left.c.encrypt) sessionStorage.setItem(KEY, JSON.stringify(left));
	} catch {
		/* no room: its draft is in the mailbox */
	}
}
export function pickUp(id: string): Left | null {
	try {
		const left = JSON.parse(sessionStorage.getItem(KEY) ?? 'null') as Left | null;
		sessionStorage.removeItem(KEY);
		return left?.id === id ? left : null;
	} catch {
		return null;
	}
}
