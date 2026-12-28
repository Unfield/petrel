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
