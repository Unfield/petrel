<script lang="ts">
	// A message's body, in a frame of its own: sandboxed (no scripts), with a
	// Content-Security-Policy that loads no remote content until the reader
	// allows images. Links open in a new tab, outside the sandbox.
	import { t } from '@ternkit/tern';
	import { deceptiveLink } from './util';

	let { html, plain, images, messageId, dark = false }: { html: string; plain: boolean; images: boolean; messageId: string; dark?: boolean } = $props();

	let frame = $state<HTMLIFrameElement>();
	let height = $state(60);
	// In dark mode HTML mail is turned dark as Outlook does: its colors
	// inverted, pictures kept. The page itself is see-through, so the card
	// behind shows as it is.

	const doc = $derived.by(() => {
		const origin = typeof location === 'undefined' ? '' : location.origin;
		// Inline images (cid:) come from Petrel's attachment endpoint.
		const body = html.replace(
			/(src\s*=\s*["']?)cid:([^"'\s>]+)/gi,
			(_, pre, cid) => `${pre}${origin}/api/mail/attachment?id=${encodeURIComponent(messageId)}&part=${encodeURIComponent('cid:' + cid)}`
		);
		const remote = images ? ' https: http:' : '';
		const csp = `default-src 'none'; style-src 'unsafe-inline'; img-src data: ${origin}${remote}; font-src data:${remote}; media-src 'none'`;
		// Plain text takes the app's colors; HTML mail keeps its own, on white.
		const base = plain
			? `body{margin:0;display:flow-root;font:15px/1.62 ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;color:var(--fg);background:transparent;overflow-wrap:anywhere}
			   a{color:var(--link)} blockquote{margin:.6em 0;padding-inline-start:12px;border-inline-start:3px solid var(--line);color:var(--muted)}
			   .petrel-plain{white-space:normal}`
			: `body{margin:0;padding:16px;font:15px/1.5 ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;color:#1f2328;background:#fff;overflow-wrap:anywhere}
			   img{max-width:100%;height:auto} table{max-width:100%!important} pre{white-space:pre-wrap}` +
				(dark
					? `html{filter:invert(1) hue-rotate(180deg);background:transparent} body{background:transparent}
			   img,picture,video,svg,[style*="background-image"],[background]{filter:invert(1) hue-rotate(180deg)}
			   img.petrel-blank{filter:none}`
					: '');
		const quote = `.petrel-quote-hidden{display:none!important}
			   .petrel-dots{display:flex;width:fit-content;align-items:center;justify-content:center;margin:8px 0;padding:0 8px;height:16px;border:0;border-radius:8px;background:var(--line,#e6e8eb);color:var(--muted,#57606a);font:700 13px/1 system-ui,sans-serif;letter-spacing:1px;cursor:pointer}
			   .petrel-dots:hover{filter:brightness(.93)}`;
		return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${csp}"><base target="_blank"><style>${base}${quote}</style></head><body>${body}</body></html>`;
	});

	// Mail laid out for a wider page is made smaller until it fits, as Outlook
	// does. Below half its size it couldn't be read, so it scrolls instead.
	let fitted = 0;
	function fit(again = false) {
		const d = frame?.contentDocument;
		if (plain || !d?.body || !frame!.clientWidth) return;
		if (!again && fitted === frame!.clientWidth) return;
		fitted = frame!.clientWidth;
		d.body.style.zoom = '';
		const wide = d.documentElement.scrollWidth;
		if (wide > fitted + 1) d.body.style.zoom = String(Math.max(0.5, Math.floor((fitted / wide) * 1000) / 1000));
	}

	function measure() {
		fit();
		const d = frame?.contentDocument;
		if (!d?.documentElement) return;
		// The body's own height, so the frame also shrinks when the quote folds;
		// scrollHeight never drops below the frame's current height.
		const b = d.body;
		const cs = b && d.defaultView?.getComputedStyle(b);
		const own = b && cs ? b.getBoundingClientRect().height + parseFloat(cs.marginTop) + parseFloat(cs.marginBottom) : 0;
		height = Math.max(40, Math.ceil(own || d.documentElement.scrollHeight));
	}

	// Where the quoted history starts, as mail apps mark it: Gmail, Apple
	// Mail and Thunderbird (cite), Outlook (its reply header), Yahoo, or a
	// last blockquote right after an "… wrote:" line (Petrel's own).
	const MARKS = '.gmail_quote, blockquote[type="cite"], .moz-cite-prefix, #divRplyFwdMsg, #appendonsend, .yahoo_quoted, div[name="messageReplySection"]';
	function quoteStart(d: Document): Element | null {
		const marked = d.body.querySelector(MARKS);
		if (marked) {
			// Outlook's separator line sits just before its header.
			const prev = marked.previousElementSibling;
			return prev?.tagName === 'HR' || (prev && /border-top/i.test(prev.getAttribute('style') ?? '') && !prev.textContent?.trim()) ? prev : marked;
		}
		const quotes = [...d.body.querySelectorAll(':scope > blockquote, :scope > div > blockquote')];
		const last = quotes.at(-1);
		if (!last) return null;
		// Only trailing history: nothing but whitespace after it.
		let after = '';
		for (let n = last.nextSibling; n; n = n.nextSibling) after += n.textContent ?? '';
		return after.trim() ? null : last;
	}
	function foldQuote(d: Document) {
		const start = quoteStart(d);
		if (!start || !start.parentElement) return;
		// What comes before must be a message of its own, not only the quote.
		const range = d.createRange();
		range.setStart(d.body, 0);
		range.setEndBefore(start);
		if (!range.toString().trim()) return;
		const hidden: Element[] = [];
		for (let n: Element | null = start; n; n = n.nextElementSibling) hidden.push(n);
		// An "On … wrote:" line just before belongs to the quote too, past
		// line breaks and blank text.
		let head: ChildNode | null = start.previousSibling;
		while (head && (head.nodeName === 'BR' || (head.nodeType === 3 && !head.textContent?.trim()))) head = head.previousSibling;
		const said = head?.textContent ?? '';
		let wrap: Element | null = null;
		if (head && /:\s*$/.test(said) && said.length < 300) {
			if (head.nodeType === 1) wrap = head as Element;
			else {
				wrap = d.createElement('span');
				head.replaceWith(wrap);
				wrap.append(head);
			}
		}
		const btn = d.createElement('button');
		btn.type = 'button';
		btn.className = 'petrel-dots';
		btn.textContent = '···';
		btn.setAttribute('aria-expanded', 'false');
		const set = (hide: boolean) => {
			for (const el of hidden) el.classList.toggle('petrel-quote-hidden', hide);
			wrap?.classList.toggle('petrel-quote-hidden', hide);
			btn.setAttribute('aria-expanded', String(!hide));
			btn.title = t(hide ? 'm.r.showQuote' : 'm.r.hideQuote');
			btn.setAttribute('aria-label', btn.title);
			measure();
		};
		btn.addEventListener('click', () => set(btn.getAttribute('aria-expanded') === 'true'));
		start.parentElement.insertBefore(btn, wrap?.parentElement === start.parentElement ? wrap : start);
		set(true);
	}

	function setup() {
		const d = frame?.contentDocument;
		if (!d) return;
		if (plain) {
			// Hand the theme's colors to the frame.
			const cs = getComputedStyle(frame!);
			d.documentElement.style.setProperty('--fg', cs.getPropertyValue('--text'));
			d.documentElement.style.setProperty('--muted', cs.getPropertyValue('--text-2'));
			d.documentElement.style.setProperty('--line', cs.getPropertyValue('--border'));
			d.documentElement.style.setProperty('--link', cs.getPropertyValue('--accent-ink'));
			d.documentElement.style.colorScheme = getComputedStyle(frame!).colorScheme;
		}
		for (const a of d.querySelectorAll('a[href]')) a.setAttribute('rel', 'noopener noreferrer');
		// A link whose text names another site than it opens asks first.
		d.addEventListener('click', (e) => {
			const a = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null;
			if (!a) return;
			const shown = deceptiveLink(a.textContent ?? '', a.href);
			if (shown && !confirm(t('m.r.linkWarn', { shown, real: new URL(a.href).hostname }))) e.preventDefault();
		});
		foldQuote(d);
		measure();
		new ResizeObserver(measure).observe(d.documentElement);
		for (const img of d.images) {
			// Without its picture only the description shows: that's text, and
			// turns light in dark mode like the rest.
			img.classList.toggle('petrel-blank', !img.naturalWidth);
			img.addEventListener('load', () => {
				img.classList.remove('petrel-blank');
				fit(true);
				measure();
			});
		}
		fit(true);
		measure();
	}
</script>

<iframe
	bind:this={frame}
	class={['mbody', { paper: !plain, dark: !plain && dark }]}
	title="Message"
	srcdoc={doc}
	sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox"
	referrerpolicy="no-referrer"
	style:height="{height}px"
	onload={setup}
></iframe>
