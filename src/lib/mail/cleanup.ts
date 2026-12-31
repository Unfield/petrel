// Outlook's "Clean Up Conversation": earlier messages that a later one
// quotes from the first word to the last say nothing it doesn't.
import type { Message } from './types';
import { inText } from './util';

/** The words of a text, run together: how a mail program breaks and marks
 * the lines it quotes doesn't matter then. */
const words = (s: string) => s.toLowerCase().normalize('NFC').replace(/[^\p{L}\p{N}]+/gu, '');

function textOf(m: Message): string {
	const doc = new DOMParser().parseFromString(m.body.html, 'text/html');
	doc.querySelectorAll('style, script, title').forEach((e) => e.remove());
	return words(doc.body.textContent ?? '');
}

const pictures = (m: Message) => m.attachments.filter((a) => a.inline).length;

/** Shorter ones could be there by chance. */
const SHORTEST = 12;
/** How far above a quote its writer is named: "On …, Ada wrote:", or
 * Outlook's From, Sent, To and Subject. */
const HEADER = 500;

/** The messages of a conversation, oldest first, that a later one holds
 * completely. What was marked, unread, encrypted, or has files, stays. */
export function redundant(msgs: Message[]): Message[] {
	const texts = msgs.map(textOf);
	return msgs.filter((m, i) => {
		const text = texts[i];
		if (text.length < SHORTEST || !m.seen || m.flagged || m.pinned || m.keywords.some((k) => !k.startsWith('$'))) return false;
		if (m.attachments.some((a) => !inText(m.body.html, a)) || m.invite || m.poll || m.vote || m.pgp || m.bounce) return false;
		const who = m.from.flatMap((a) => [words(a.email), words(a.name ?? '')]).filter(Boolean);
		return msgs.some((later, j) => {
			if (j <= i || later.pgp || pictures(later) < pictures(m)) return false;
			// Quoted, not only said in the same words: its writer is named above it.
			for (let at = texts[j].indexOf(text); at >= 0; at = texts[j].indexOf(text, at + 1)) {
				const above = texts[j].slice(Math.max(0, at - HEADER), at);
				if (who.some((w) => above.includes(w))) return true;
			}
			return false;
		});
	});
}
