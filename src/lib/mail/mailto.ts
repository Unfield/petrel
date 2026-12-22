// mailto: links (RFC 6068), for Petrel as the browser's mail handler.

/** What to write, from a mailto: address: To, Cc, Bcc, Subject and Body. */
export function fromMailto(link: string): { to: string; cc: string; bcc: string; subject: string; html: string; showCc: boolean } {
	let s = link.trim();
	if (!/^mailto:/i.test(s)) s = 'mailto:' + s;
	s = s.slice(7);
	const at = s.indexOf('?');
	const dec = (x: string) => {
		try {
			return decodeURIComponent(x.replace(/\+/g, '%2B'));
		} catch {
			return x;
		}
	};
	const list = (x: string) => x.split(',').map((a) => dec(a).trim()).filter(Boolean);
	const to = list(at < 0 ? s : s.slice(0, at));
	const cc: string[] = [];
	const bcc: string[] = [];
	let subject = '';
	let body = '';
	for (const pair of at < 0 ? [] : s.slice(at + 1).split('&')) {
		const eq = pair.indexOf('=');
		const k = (eq < 0 ? pair : pair.slice(0, eq)).toLowerCase();
		const v = eq < 0 ? '' : pair.slice(eq + 1);
		if (k === 'to') to.push(...list(v));
		else if (k === 'cc') cc.push(...list(v));
		else if (k === 'bcc') bcc.push(...list(v));
		else if (k === 'subject') subject = dec(v).slice(0, 500);
		else if (k === 'body') body = dec(v).slice(0, 20000);
	}
	const esc = (x: string) => x.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
	const join = (a: string[]) => (a.length ? a.join(', ') + ', ' : '');
	return {
		to: join(to),
		cc: join(cc),
		bcc: join(bcc),
		subject,
		html: body ? '<div>' + esc(body).replace(/\r?\n/g, '<br>') + '</div>' : '',
		showCc: cc.length > 0 || bcc.length > 0
	};
}

/** Asks the browser to open mailto: links in Petrel. */
export function registerMailto(): boolean {
	if (typeof navigator.registerProtocolHandler !== 'function') return false;
	try {
		navigator.registerProtocolHandler('mailto', location.origin + '/mail?mailto=%s');
		return true;
	} catch {
		return false;
	}
}
