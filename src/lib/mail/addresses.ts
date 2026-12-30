// Address lines: "Lena Fischer <lena@firma.de>, bob@firma.de". They stay text
// in a message being written, and are taken apart here to show and check them.

export type Addr = { name?: string; email: string };

/** Splits at commas, semicolons and line breaks, but not inside quotes or <…>. */
export function splitAddresses(line: string): string[] {
	const out: string[] = [];
	let cur = '';
	let quoted = false;
	let angle = false;
	for (let i = 0; i < line.length; i++) {
		const ch = line[i];
		if (ch === '\\' && quoted) {
			cur += ch + (line[++i] ?? '');
			continue;
		}
		// A quote only opens a name when it is closed again.
		if (ch === '"' && (quoted || line.indexOf('"', i + 1) > 0)) quoted = !quoted;
		else if (ch === '<' && !quoted) angle = line.indexOf('>', i) > 0;
		else if (ch === '>' && !quoted) angle = false;
		if (!quoted && !angle && (ch === ',' || ch === ';' || ch === '\n' || ch === '\r')) {
			out.push(cur);
			cur = '';
		} else cur += ch;
	}
	out.push(cur);
	return out.map((s) => s.trim()).filter(Boolean);
}

export function parseAddress(s: string): Addr {
	const m = /^(.*?)<([^<>]*)>\s*$/s.exec(s.trim());
	if (!m) return { email: s.trim().replace(/^mailto:/i, '') };
	const name = m[1].trim().replace(/^"(.*)"$/s, '$1').replace(/\\(.)/g, '$1').trim();
	return { name: name || undefined, email: m[2].trim() };
}

/** "Name <address>", with the name in quotes when it needs them ("Fischer, Lena"). */
export function formatAddress(a: Addr): string {
	const name = a.name?.replace(/[\r\n<>]+/g, ' ').trim();
	if (!name || name === a.email) return a.email;
	return `${/[^\p{L}\p{M}\p{N} .'’_-]/u.test(name) ? `"${name.replace(/(["\\])/g, '\\$1')}"` : name} <${a.email}>`;
}

export const formatAddresses = (list: Addr[]) => list.map(formatAddress).join(', ');

export const isEmail = (s: string) => /^[^\s@,;<>()"]+@[^\s@,;<>()"]+\.[^\s@,;<>()".]+$/.test(s);

/** The addresses on a line, in lower case. */
export const emailsOn = (line: string) => splitAddresses(line).map((x) => parseAddress(x).email.toLowerCase());

// Where most private mail goes, and names close to these that are real.
const BIG = ['gmail.com', 'googlemail.com', 'outlook.com', 'outlook.de', 'hotmail.com', 'hotmail.de', 'yahoo.com', 'yahoo.de', 'icloud.com', 'protonmail.com', 't-online.de', 'freenet.de', 'posteo.de', 'mailbox.org'];
const REAL = /^(mail|email|ymail|cloud|gmail|googlemail|outlook|hotmail|yahoo|icloud|protonmail|t-online|freenet|posteo|mailbox)$/;
const ENDS = /^(con|cmo|ocm|vom|cim|cm|om|co|comm|coom|xom)$/;

const domainOf = (email: string) => email.slice(email.lastIndexOf('@') + 1).toLowerCase();
/** Anyone can have an address there: it says nothing of who works together. */
const isPublic = (domain: string) => BIG.includes(domain) || REAL.test(domain.split('.')[0]) || /^(gmx|web|live|msn|aol|me|mac|proton|zoho|pm)\.[a-z.]+$/.test(domain);

/** Who on a message is outside my company, when colleagues are on it too: that
 * is when something internal gets out. Mail that only goes outside is just
 * mail. `mine` are my own addresses. */
export function outsiders(to: string[], mine: string[]): string[] {
	const home = athome(mine);
	const own = new Set(mine.map((x) => x.toLowerCase()));
	if (!to.some((x) => home(x) && !own.has(x.toLowerCase()))) return [];
	return strangers(to, mine);
}

/** Tells whether an address is of my company. */
function athome(mine: string[]) {
	const homes = [...new Set(mine.map(domainOf))].filter((d) => d && !isPublic(d));
	return (email: string) => homes.some((h) => domainOf(email) === h || domainOf(email).endsWith('.' + h));
}

/** Everyone who isn't me or of my company. */
export function strangers(to: string[], mine: string[]): string[] {
	const home = athome(mine);
	const own = new Set(mine.map((x) => x.toLowerCase()));
	return [...new Set(to)].filter((x) => isEmail(x) && !home(x) && !own.has(x.toLowerCase()));
}

/** One letter wrong, missing, too many, or two swapped. */
function near(a: string, b: string): boolean {
	if (a === b || Math.abs(a.length - b.length) > 1) return false;
	let i = 0;
	while (i < a.length && a[i] === b[i]) i++;
	let j = 0;
	while (j < Math.min(a.length, b.length) - i && a[a.length - 1 - j] === b[b.length - 1 - j]) j++;
	const x = a.slice(i, a.length - j), y = b.slice(i, b.length - j);
	return (x.length <= 1 && y.length <= 1) || (x.length === 2 && x === [...y].reverse().join(''));
}

/** The address probably meant when the provider's name is mistyped, as in
 * mia@gmial.com. */
export function meant(email: string): string | undefined {
	const at = email.lastIndexOf('@');
	const [name, ...rest] = email.slice(at + 1).toLowerCase().split('.');
	if (at < 1 || rest.length !== 1) return;
	const big = REAL.test(name)
		? ENDS.test(rest[0]) && BIG.find((b) => b === name + '.com')
		: BIG.find((b) => near(name, b.split('.')[0]) && (b.split('.')[1] === rest[0] || (b.endsWith('.com') && ENDS.test(rest[0]))));
	return big ? email.slice(0, at + 1) + big : undefined;
}

type Lines = { cc?: string; bcc?: string; copy?: string };

/** The lines of a message with my own address on Cc or Bcc. */
export function withCopy(c: Lines, on: 'cc' | 'bcc', email: string) {
	const line = splitAddresses(c[on] ?? '');
	return { [on]: [...line, email].join(', ') + ', ', copy: email, showCc: true };
}

/** And without it. */
export function withoutCopy(c: Lines): { cc?: string; bcc?: string; copy?: undefined } {
	if (!c.copy) return {};
	const off = (l = '') => {
		const left = splitAddresses(l).filter((x) => parseAddress(x).email.toLowerCase() !== c.copy);
		return left.length ? left.join(', ') + ', ' : '';
	};
	return { cc: off(c.cc), bcc: off(c.bcc), copy: undefined };
}
