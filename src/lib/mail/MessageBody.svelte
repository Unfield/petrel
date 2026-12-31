<script lang="ts">
	// A message's body, in a frame of its own: sandboxed (no scripts), with a
	// Content-Security-Policy that loads no remote content until the reader
	// allows images. Links open in a new tab, outside the sandbox.
	import { untrack } from 'svelte';
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import { ask } from './question.svelte';
	import { findIn } from './find.svelte';
	import { foundIn } from './searchQuery';
	import { deceptiveLink, escapeHTML, keepFiles, plainCid } from './util';

	let { html, plain, images, messageId, dark = false, junk = false, size = 1, words = [], find = '', deep = false, onfound, onquote, onpicture }: { html: string; plain: boolean; images: boolean; messageId: string; dark?: boolean; /** From the spam folder: every link asks. */ junk?: boolean; /** How much larger than it is, from the settings. */ size?: number; words?: string[]; /** Looked for in the conversation, also in quotes if deep. */ find?: string; deep?: boolean; onfound?: (found: { ranges: Range[]; quoted: number } | null) => void; onquote?: (html: string) => void; /** Shows its pictures large: their Content-IDs, and which. */ onpicture?: (cids: string[], index: number) => void } = $props();

	let frame = $state<HTMLIFrameElement>();
	let height = $state(60);
	// In dark mode HTML mail is turned dark as Outlook does: its colors
	// inverted, pictures kept. The page itself is see-through, so the card
	// behind shows as it is.

	/** Written rather than laid out: nothing in it has a ground of its own, so
	 * it needs no sheet of paper either and stands as plain text does. */
	const bare = $derived(!plain && !/<[^>]*(\bbgcolor\s*=|\bbackground(-color|-image)?\s*[:=])/i.test(
		html.replace(/\b(bgcolor\s*=\s*"?|background(-color)?\s*:\s*)(#fff(fff)?\b|white\b|transparent\b|none\b|initial\b|inherit\b|rgba?\(\s*255\s*,\s*255\s*,\s*255\s*(,\s*1\s*)?\)|rgba\([^)]*,\s*0\s*\))/gi, '')
	));

	const doc = $derived.by(() => {
		const origin = typeof location === 'undefined' ? '' : location.origin;
		// Inline images (cid:) come from Petrel's attachment endpoint.
		const body = html.replace(
			/(src\s*=\s*["']?)cid:([^"'\s>]+)/gi,
			(_, pre, cid) => `${pre}${origin}/api/mail/attachment?id=${encodeURIComponent(messageId)}&part=${encodeURIComponent('cid:' + plainCid(cid))}`
		)
			// The frame is as high as its content: a part as high as the window
			// would grow with it, so it gets the height of a usual one.
			.replace(/style="[^"]*"/gi, (st) => st.replace(/([\d.]+)[sld]?vh\b/gi, (_, n) => Math.round(Number(n) * 6) + 'px'));
		const remote = images ? ' https: http:' : '';
		const csp = `default-src 'none'; style-src 'unsafe-inline'; img-src data: ${origin}${remote}; font-src data:${remote}; media-src 'none'`;
		// Plain text takes the app's colors; HTML mail keeps its own, on white.
		const base = plain
			? `body{margin:0;display:flow-root;font:15px/1.62 ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;color:var(--fg);background:transparent;overflow-wrap:anywhere}
			   a{color:var(--link)} blockquote{margin:.6em 0;padding-inline-start:12px;border-inline-start:3px solid var(--line);color:var(--muted)}
			   .petrel-plain{white-space:normal}`
			: `body{margin:0;padding:16px;font:15px/1.5 ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;color:#1f2328;background:#fff;overflow-wrap:anywhere}
			   ${bare ? 'body{padding:0;display:flow-root;line-height:1.62;background:transparent}' : ''}
			   img{max-width:100%;height:auto} table{max-width:100%!important} pre{white-space:pre-wrap}` +
				(dark
					? `html{filter:invert(1) hue-rotate(180deg);background:transparent} body{background:transparent}
			   img,picture,video,svg,[style*="background-image"],[background]{filter:invert(1) hue-rotate(180deg)}
			   img.petrel-blank{filter:none}
			   .petrel-flip{filter:invert(1) hue-rotate(180deg)}
			   .petrel-flip.petrel-keep,.petrel-keep{filter:none!important}`
					: '');
		const quote = `.petrel-alt{display:inline-block;max-width:100%;color:#57606a;font:13px/1.4 system-ui,sans-serif}
			   .petrel-quote-hidden{display:none!important}
			   img.petrel-large{cursor:zoom-in}
			   .petrel-dots{display:flex;width:fit-content;align-items:center;justify-content:center;margin:8px 0;padding:0 8px;height:16px;border:0;border-radius:8px;background:var(--line,#e6e8eb);color:var(--muted,#57606a);font:700 13px/1 system-ui,sans-serif;letter-spacing:1px;cursor:pointer}
			   .petrel-dots:hover{filter:brightness(.93)}`;
		return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${csp}"><base target="_blank"><style>${base}${quote}::highlight(petrel-found){background:#ffd666;color:#1f2328}::highlight(petrel-now){background:#ff9632;color:#1f2328}</style></head><body inert>${body}</body></html>`;
	});

	// Mail laid out for a wider page is made smaller until it fits, as Outlook
	// does. Below half its size it couldn't be read, so it scrolls instead.
	let fitted = 0;
	function fit(again = false) {
		const d = frame?.contentDocument;
		if (!d?.body || !frame!.clientWidth) return;
		const own = size === 1 ? '' : String(size);
		if (plain) return void (d.body.style.zoom = own);
		if (!again && fitted === frame!.clientWidth) return;
		fitted = frame!.clientWidth;
		d.body.style.zoom = own;
		const wide = d.documentElement.scrollWidth;
		// What runs over its edge doesn't count the room beyond: it stays as
		// wide on the right as on the left.
		const room = bare ? 0 : 16;
		if (wide > fitted + 1) d.body.style.zoom = String(Math.max(0.5, Math.floor(((size * fitted) / (wide + room)) * 1000) / 1000));
	}
	$effect(() => {
		void size;
		untrack(() => (fit(true), measure()));
	});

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
	let folded: { parts: Element[]; open: () => void } | null = null;
	function foldQuote(d: Document) {
		folded = null;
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
		folded = { parts: hidden, open: () => set(false) };
		start.parentElement.insertBefore(btn, wrap?.parentElement === start.parentElement ? wrap : start);
		set(true);
	}

	// Marked text can be quoted on its own: a button at its end, once the
	// marking is done.
	let mark = $state<{ x: number; y: number } | null>(null);
	let pressed = false;
	let wait: ReturnType<typeof setTimeout>;
	function marked() {
		clearTimeout(wait);
		wait = setTimeout(() => {
			const sel = frame?.contentDocument?.getSelection();
			if (!onquote || pressed || !sel?.rangeCount || sel.isCollapsed || !sel.toString().trim()) return void (mark = null);
			const rects = [...sel.getRangeAt(0).getClientRects()].filter((r) => r.width > 0);
			const r = rects.at(-1);
			if (r) mark = { x: Math.round(Math.max(0, Math.min(r.right, frame!.clientWidth - 110))), y: Math.round(r.bottom + 6) };
		}, 150);
	}
	const KEEP = /^(A|B|STRONG|I|EM|U|S|BR|P|DIV|UL|OL|LI)$/;
	/** The marked part, with links, lists and emphasis but not its layout. */
	function picked(): string {
		const sel = frame?.contentDocument?.getSelection();
		if (!sel?.rangeCount) return '';
		// Made in a document of its own, where pictures don't load.
		const apart = document.implementation.createHTMLDocument('');
		const part = apart.createElement('div');
		part.append(apart.importNode(sel.getRangeAt(0).cloneContents(), true));
		// Tables are layout or columns: their text reads better line by line.
		if (part.querySelector('table, tr, td')) return escapeHTML(sel.toString().trim()).replace(/\s*\n\s*/g, '<br>');
		for (const el of part.querySelectorAll('.petrel-dots, .petrel-quote-hidden, img, style, script')) el.remove();
		for (const el of [...part.querySelectorAll('*')]) {
			if (!KEEP.test(el.tagName)) el.replaceWith(...el.childNodes);
			else for (const a of [...el.attributes]) if (!(el.tagName === 'A' && a.name === 'href')) el.removeAttribute(a.name);
		}
		return part.innerHTML.trim();
	}
	function quote() {
		const html = picked();
		frame?.contentDocument?.getSelection()?.removeAllRanges();
		mark = null;
		if (html) onquote?.(html);
	}

	// The words searched for, marked by the browser over the text as it is.
	let ready = $state(0);
	$effect(() => {
		const w = frame?.contentWindow as (Window & typeof globalThis) | null | undefined;
		if (!ready || !w?.CSS?.highlights) return;
		if (find) return;
		const found = foundIn(w.document, words);
		// Found only in what was quoted: that opens, or nothing would show why.
		if (found.length && folded && found.every((r) => folded!.parts.some((p) => p.contains(r.startContainer)))) folded.open();
		if (found.length) w.CSS.highlights.set('petrel-found', new w.Highlight(...found));
		else w.CSS.highlights.delete('petrel-found');
	});

	// What is looked for in the conversation takes their place.
	$effect(() => {
		const w = frame?.contentWindow as (Window & typeof globalThis) | null | undefined;
		if (!ready || !w || !find) return;
		if (deep && folded && findIn(w.document, find).quoted) untrack(() => folded!.open());
		const found = findIn(w.document, find);
		if (found.ranges.length) w.CSS?.highlights?.set('petrel-found', new w.Highlight(...found.ranges));
		else w.CSS?.highlights?.delete('petrel-found');
		untrack(() => onfound?.(found));
		return () => untrack(() => onfound?.(null));
	});

	// The frame is a page of its own: what happens in it never reaches
	// Petrel. After a click into the text its shortcuts go on working, only
	// what moves through the text, marks or copies it stays the browser's.
	const OWN = /^(Arrow|Page|Home$|End$|Enter$|Tab$| $|Shift$|Control$|Alt$|Meta$)/;
	function passKey(e: KeyboardEvent) {
		if (e.isComposing || OWN.test(e.key)) return;
		const mod = e.metaKey || e.ctrlKey;
		if (mod && !['k', 'f'].includes(e.key.toLowerCase()) && !(e.ctrlKey && e.shiftKey && e.code.startsWith('Digit'))) return;
		const { key, code, shiftKey, altKey, ctrlKey, metaKey, repeat } = e;
		if (!frame?.dispatchEvent(new KeyboardEvent('keydown', { key, code, shiftKey, altKey, ctrlKey, metaKey, repeat, bubbles: true, cancelable: true }))) e.preventDefault();
	}
	/** Pictures that came with the message open large, as in Gmail: those
	 * worth it, not logos or what is a link. */
	function pictures(d: Document) {
		if (!onpicture) return;
		const cid = (img: HTMLImageElement) => (img.src.startsWith(location.origin + '/api/mail/attachment?') && /^cid:(.+)/.exec(new URL(img.src).searchParams.get('part') ?? '')?.[1]) || '';
		const large = (img: HTMLImageElement) => !!cid(img) && !img.closest('a[href]') && (img.width >= 200 || (img.width >= 60 && img.naturalWidth > img.width * 1.5));
		for (const img of d.images) {
			if (!large(img) || img.classList.contains('petrel-large')) continue;
			img.classList.add('petrel-large');
			img.tabIndex = 0;
			img.title ||= t('m.lb.open');
			const open = () => {
				const all = [...d.querySelectorAll<HTMLImageElement>('img.petrel-large')];
				onpicture(all.map(cid), all.indexOf(img));
			};
			img.addEventListener('click', open);
			img.addEventListener('keydown', (e) => e.key === 'Enter' && open());
		}
	}
	/** A click into the text is one beside any open menu: it closes. */
	function passClick() {
		// What the menus here and Tern's listen for.
		frame?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
		frame?.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
		window.dispatchEvent(new CustomEvent('petrel:closemenus'));
	}

	/** Hands plain text the theme's colors, which the frame can't see. */
	function paint() {
		const root = frame?.contentDocument?.documentElement;
		if (!plain || !root) return;
		const cs = getComputedStyle(frame!);
		for (const [to, from] of [['--fg', '--text'], ['--muted', '--text-2'], ['--line', '--border'], ['--link', '--accent-ink']]) root.style.setProperty(to, cs.getPropertyValue(from));
		root.style.colorScheme = cs.colorScheme;
	}
	// They change with the message open: at dusk, or in the settings.
	$effect(() => {
		const app = frame?.closest('.pm');
		if (!plain || !app) return;
		const seen = new MutationObserver(paint);
		seen.observe(app, { attributes: true, attributeFilter: ['data-mode', 'data-preset', 'style'] });
		const dusk = matchMedia('(prefers-color-scheme: dark)');
		dusk.addEventListener('change', paint);
		return () => (seen.disconnect(), dusk.removeEventListener('change', paint));
	});

	/** Mail that is dark already stays as it is in dark mode, as do its dark
	 * parts: turned around they'd glare. A light part inside one is turned. */
	function keepDark(d: Document) {
		if (plain || !dark) return;
		for (const el of d.querySelectorAll('.petrel-flip, .petrel-keep')) el.classList.remove('petrel-flip', 'petrel-keep');
		const width = d.body.clientWidth;
		const light = (c: string) => {
			const m = /^rgba?\(([\d.]+), ([\d.]+), ([\d.]+)(?:, ([\d.]+))?\)$/.exec(c);
			return m && Number(m[4] ?? 1) > 0.9 ? (0.2126 * +m[1] + 0.7152 * +m[2] + 0.0722 * +m[3]) / 255 : undefined;
		};
		const picture = (el: Element) => /^(IMG|PICTURE|VIDEO|SVG)$/i.test(el.tagName) || el.hasAttribute('background') || /background-image/i.test(el.getAttribute('style') ?? '');
		const walk = (el: HTMLElement, turned: boolean) => {
			if (picture(el)) {
				// Pictures turn back what is turned around them, and only that.
				if (!turned) el.classList.add('petrel-keep');
				if (el.tagName !== 'TABLE' && el.tagName !== 'TD' && el.tagName !== 'DIV') return;
				turned = false;
			} else {
				const l = light(getComputedStyle(el).backgroundColor);
				const box = el.getBoundingClientRect();
				if (l !== undefined && box.width >= width * 0.6 && box.height >= 24 && (turned ? l < 0.3 : l > 0.7)) {
					el.classList.add('petrel-flip');
					turned = !turned;
				}
			}
			for (const c of el.children) walk(c as HTMLElement, turned);
		};
		for (const c of d.body.children) walk(c as HTMLElement, true);
	}

	// A page counts as loaded once all its pictures are, and a sender can make
	// one take as long as they like. So it is set up as soon as its text is
	// there; until then it is inert, to the mouse and the keyboard.
	let done: Document | undefined;
	$effect(() => {
		void doc;
		let turn = 0;
		const look = () => {
			const d = frame?.contentDocument;
			if (d && d !== done && d.URL === 'about:srcdoc' && d.readyState !== 'loading') setup(d);
			else turn = requestAnimationFrame(look);
		};
		turn = requestAnimationFrame(look);
		return () => cancelAnimationFrame(turn);
	});
	function loaded() {
		const d = frame?.contentDocument;
		if (!d) return;
		if (d !== done) return setup(d);
		// Pictures have their size now.
		keepDark(d);
		for (const img of d.images) img.classList.toggle('petrel-blank', !img.naturalWidth);
		pictures(d);
		fit(true);
		measure();
	}

	/** All that opens a page: also a part of a picture. */
	const LINKS = 'a[href], area[href]';
	function setup(d: Document) {
		done = d;
		paint();

		for (const a of d.querySelectorAll(LINKS)) a.setAttribute('rel', 'noopener noreferrer');
		// A link whose text names another site than it opens asks first, and
		// so does every one in spam.
		const follow = async (e: MouseEvent) => {
			const a = (e.target as Element | null)?.closest?.(LINKS) as HTMLAnchorElement | HTMLAreaElement | null;
			if (!a || e.button > 1 || !/^https?:$/.test(a.protocol)) return;
			const shown = deceptiveLink(a.textContent?.trim() || (a.matches('area') ? a : a.querySelector('img[alt]'))?.getAttribute('alt') || '', a.href);
			if (!shown && !junk) return;
			e.preventDefault();
			const yes = await ask(shown ? t('m.r.linkTitle') : t('m.r.linkJunk'), { note: shown ? t('m.r.linkNote', { shown }) : t('m.r.linkJunkNote'), link: a.href, yes: t('m.r.linkOpen'), danger: true, careful: true });
			if (yes) window.open(a.href, '_blank', 'noopener,noreferrer');
		};
		d.addEventListener('keydown', passKey);
		d.addEventListener('pointerdown', passClick);
		// A file let go over the text would open here in its place.
		for (const w of ['dragover', 'drop'] as const) d.addEventListener(w, keepFiles);
		// Scrolling by hand over the text ends the scrolling Petrel does.
		for (const w of ['wheel', 'touchmove']) d.addEventListener(w, () => frame?.dispatchEvent(new WheelEvent('wheel', { bubbles: true })), { passive: true });
		d.addEventListener('click', follow);
		d.addEventListener('auxclick', follow);
		d.body.inert = false;
		d.addEventListener('selectionchange', marked);
		d.addEventListener('pointerdown', () => ((pressed = true), (mark = null)));
		d.addEventListener('pointerup', () => ((pressed = false), marked()));
		d.addEventListener('pointercancel', () => ((pressed = false), marked()));
		d.defaultView?.addEventListener('blur', () => ((pressed = false), (mark = null)));
		keepDark(d);
		foldQuote(d);
		ready++;
		measure();
		new ResizeObserver(measure).observe(d.documentElement);
		// Pictures not loaded for privacy aren't broken ones: their description
		// stands there, or their room stays empty.
		if (!images)
			for (const img of [...d.images]) {
				if (!/^(https?:)?\/\//i.test(img.getAttribute('src') ?? '')) continue;
				if (img.src.startsWith(location.origin + '/')) continue;
				const alt = img.alt.trim();
				if (!alt) {
					img.src = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7';
					continue;
				}
				const text = d.createElement('span');
				text.className = 'petrel-alt';
				text.textContent = alt;
				img.replaceWith(text);
			}
		for (const img of d.images) {
			// Without its picture only the description shows: that's text, and
			// turns light in dark mode like the rest.
			img.classList.toggle('petrel-blank', !img.naturalWidth);
			img.addEventListener('load', () => {
				img.classList.remove('petrel-blank');
				pictures(d);
				fit(true);
				measure();
			});
		}
		pictures(d);
		fit(true);
		measure();
	}
</script>

<div class="mbody-box">
<iframe
	bind:this={frame}
	class={['mbody', { paper: !plain, bare, dark: !plain && dark }]}
	title="Message"
	srcdoc={doc}
	sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox"
	referrerpolicy="no-referrer"
	style:height="{height}px"
	onload={loaded}
></iframe>
{#if mark}
	<button class="btn sm mquote" style:left="{mark.x}px" style:top="{mark.y}px" onmousedown={(e) => e.preventDefault()} onclick={quote} title={t('m.r.quoteHint')} data-testid="quote-marked"><Icon name="reply" size={14} />{t('m.r.quote')}</button>
{/if}
</div>

<style>
	.mbody-box {
		position: relative;
	}
	.mquote {
		position: absolute;
		z-index: 3;
		box-shadow: 0 4px 14px rgb(0 0 0 / 0.18);
	}
</style>
