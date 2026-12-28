// Sign-in and verification codes, to copy with one click as Apple Mail and
// Gmail offer it.

const ABOUT = /(verification|security|sign.?in|log.?in|login|access|confirmation|one.?time|authentication|2fa|pass)[ -]?(code|pin|passcode|password)|passcode|\botp\b|code to (verify|sign|log|confirm)|verify (your|this|that)|(best(ä|ae)tigungs|sicherheits|verifizierungs|anmelde|zugangs|einmal|freischalt|login|aktivierungs)[ -]?(code|pin|passwort|kennwort)|dein(en)? code|ihr(en)? code/i;
/** 400738, 400 738, 400-738, G-400738 or K7Q2XZ. */
const SHAPE = String.raw`(?:[A-Z]{1,3}-)?\d{4,8}|\d{3}[ -]\d{3,4}|(?=[A-Z0-9]*\d)(?=[A-Z0-9]*[A-Z])[A-Z0-9]{6,8}`;
const ALONE = new RegExp(`^(${SHAPE})$`);
const SAID = new RegExp(String.raw`(?:code|pin|passcode|otp|passwort|password)\b[^\n\d]{0,40}?(?:is|lautet|ist|:)\s*(${SHAPE})(?![\w€$%-])`, 'i');
const FIRST = new RegExp(String.raw`(?:^|\s)(${SHAPE}) (?:is your|ist (?:dein|ihr))`, 'i');

/** The text of a message as lines, each block on its own. */
export function linesOf(html: string): string[] {
	const doc = new DOMParser().parseFromString(html, 'text/html');
	for (const el of doc.querySelectorAll('style, script, title, blockquote, .gmail_quote')) el.remove();
	for (const el of doc.querySelectorAll('br')) el.replaceWith('\n');
	for (const el of doc.querySelectorAll('p, div, td, th, tr, li, h1, h2, h3, h4, h5, h6, table, section')) el.append('\n');
	return (doc.body.textContent ?? '').split('\n').map((l) => l.replace(/[\s\u00a0\u200b-\u200d\ufeff]+/g, ' ').trim()).filter(Boolean);
}

/** The code a message is about, without its spaces, or "". */
export function codeIn(subject: string, lines: string[]): string {
	const text = lines.slice(0, 60);
	if (!ABOUT.test(subject) && !ABOUT.test(text.join(' '))) return '';
	const all = [subject, ...text];
	const found = [...text.map((l) => ALONE.exec(l)?.[1]), ...all.map((l) => SAID.exec(l)?.[1]), ...all.map((l) => FIRST.exec(l)?.[1])].find((c) => c && !/^(19|20)\d\d$/.test(c) && c === c.toUpperCase());
	if (!found) return '';
	return /^\d{3}[ -]\d{3,4}$/.test(found) ? found.replace(/[ -]/, '') : found;
}
