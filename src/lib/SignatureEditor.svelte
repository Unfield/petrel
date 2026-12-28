<script lang="ts">
	import { t } from '@ternkit/tern';
	import { onMount } from 'svelte';
	import Icon from './mail/Icon.svelte';
	import { isPicture, pictureURL } from './mail/util';

	// A small rich-text field for signatures: bold, italic, underline,
	// colour, lists, links and a logo. It posts its HTML as a hidden input; the server
	// sanitizes it.
	let { name, value = '', label }: { name: string; value?: string; label: string } = $props();

	let box = $state<HTMLDivElement>();
	let html = $state('');

	onMount(() => {
		html = value;
		if (box) box.innerHTML = value;
	});

	// Paste HTML as it is, inline styles and tables included, instead of
	// letting the browser rewrite it. HTML source pasted as text, such as a
	// signature copied from a generator, is pasted as HTML too. The server
	// decides what stays; this only strips what must never run here.
	function paste(e: ClipboardEvent) {
		const data = e.clipboardData;
		if (!data || !box) return;
		let src = data.getData('text/html');
		if (!src) {
			const text = data.getData('text/plain').trim();
			if (/^<([a-z][a-z0-9]*)\b[^>]*>[\s\S]*<\/\1\s*>$/i.test(text) || /^<(img|br|hr)\b[^>]*>$/i.test(text)) src = text;
		}
		if (!src) return;
		const doc = new DOMParser().parseFromString(src, 'text/html');
		doc.body.querySelectorAll('script, style, meta, link, iframe, object, embed, form, base').forEach((n) => n.remove());
		for (const el of doc.body.querySelectorAll('*')) {
			for (const a of [...el.attributes]) {
				const url = /^(href|src)$/i.test(a.name) && /^\s*(javascript|vbscript|data):/i.test(a.value);
				// Embedded images stay: signatures copied from other mail apps carry their logos so.
				const image = el.tagName === 'IMG' && a.name.toLowerCase() === 'src' && /^data:image\/(png|jpe?g|gif|webp);base64,/i.test(a.value);
				if (/^on/i.test(a.name) || (url && !image)) el.removeAttribute(a.name);
			}
		}
		const sel = getSelection();
		if (!sel || !sel.rangeCount || !box.contains(sel.anchorNode)) return;
		e.preventDefault();
		const range = sel.getRangeAt(0);
		range.deleteContents();
		const frag = document.createDocumentFragment();
		while (doc.body.firstChild) frag.appendChild(document.adoptNode(doc.body.firstChild));
		const last = frag.lastChild;
		range.insertNode(frag);
		if (last) {
			range.setStartAfter(last);
			range.collapse(true);
			sel.removeAllRanges();
			sel.addRange(range);
		}
		html = box.innerHTML;
	}

	// Where the text was marked, while the address or the colour is chosen.
	let range: Range | null = null;
	function keep() {
		const sel = getSelection();
		if (sel?.rangeCount && box?.contains(sel.anchorNode)) range = sel.getRangeAt(0).cloneRange();
	}
	function back() {
		box?.focus();
		const sel = getSelection();
		if (!range || !sel) return;
		sel.removeAllRanges();
		sel.addRange(range);
	}
	const taken = () => (html = box?.innerHTML ?? '');

	function fmt(cmd: string, value?: string) {
		box?.focus();
		document.execCommand('styleWithCSS', false, 'true');
		document.execCommand(cmd, false, value);
		taken();
	}

	let linking = $state(false);
	let url = $state('');
	function askLink() {
		keep();
		const at = range?.startContainer.parentElement?.closest('a');
		url = at && box?.contains(at) ? (at.getAttribute('href') ?? '') : '';
		linking = !linking;
	}
	function link() {
		linking = false;
		back();
		let to = url.trim();
		if (!to) return fmt('unlink');
		if (/^[^\s@/:]+@[^\s@]+\.[^\s@]+$/.test(to)) to = 'mailto:' + to;
		else if (!/^(https?:|mailto:|tel:)/i.test(to)) to = 'https://' + to;
		if (range?.collapsed) {
			const a = Object.assign(document.createElement('a'), { href: to, textContent: url.trim() });
			fmt('insertHTML', a.outerHTML);
		} else fmt('createLink', to);
	}

	let file = $state<HTMLInputElement>();
	async function picture(f: File | undefined) {
		if (file) file.value = '';
		if (!f || !isPicture(f)) return;
		// A logo, not a poster: twice as sharp as it's shown.
		const src = await pictureURL(f, 480);
		const img = new Image();
		img.src = src;
		await img.decode().catch(() => {});
		img.width = Math.min(240, img.naturalWidth || 240);
		img.alt = f.name.replace(/\.[^.]+$/, '');
		back();
		fmt('insertHTML', img.outerHTML);
	}
</script>

<div class="sig">
	<div class="bar" role="toolbar" aria-label={t('acc.box.format')}>
		<button type="button" onclick={() => fmt('bold')} title={t('m.c.bold')} aria-label={t('m.c.bold')}><Icon name="bold" size={16} /></button>
		<button type="button" onclick={() => fmt('italic')} title={t('m.c.italic')} aria-label={t('m.c.italic')}><Icon name="italic" size={16} /></button>
		<button type="button" onclick={() => fmt('underline')} title={t('m.c.underline')} aria-label={t('m.c.underline')}><u>U</u></button>
		<label class="color" title={t('m.c.color')}><b>A</b><input type="color" aria-label={t('m.c.color')} onpointerdown={keep} onchange={(e) => (back(), fmt('foreColor', e.currentTarget.value))} /></label>
		<button type="button" onclick={() => fmt('insertUnorderedList')} title={t('m.c.list')} aria-label={t('m.c.list')}><Icon name="list" size={16} /></button>
		<button type="button" class={{ on: linking }} onpointerdown={(e) => e.preventDefault()} onclick={askLink} title={t('m.c.link')} aria-label={t('m.c.link')} aria-expanded={linking}><Icon name="link" size={16} /></button>
		<button type="button" onpointerdown={(e) => e.preventDefault()} onclick={() => (keep(), file?.click())} title={t('acc.box.picture')} aria-label={t('acc.box.picture')}><Icon name="image" size={16} /></button>
		<button type="button" onclick={() => fmt('removeFormat')} title={t('acc.box.plain')} aria-label={t('acc.box.plain')}><Icon name="textFormat" size={16} /></button>
		<input bind:this={file} type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden onchange={(e) => picture(e.currentTarget.files?.[0])} data-testid="sig-picture" />
	</div>
	{#if linking}
		<div class="link">
			<input type="text" bind:value={url} placeholder="example.com" aria-label={t('acc.box.linkTo')} {@attach (el) => el.focus()} onkeydown={(e) => (e.key === 'Enter' ? (e.preventDefault(), link()) : e.key === 'Escape' && ((linking = false), back()))} />
			<button type="button" onclick={link}>{t('acc.box.linkSet')}</button>
		</div>
	{/if}
	<div
		bind:this={box}
		class="edit"
		contenteditable="true"
		role="textbox"
		aria-multiline="true"
		aria-label={label}
		tabindex="0"
		oninput={() => (html = box?.innerHTML ?? '')}
		onpaste={paste}
	></div>
	<input type="hidden" {name} value={html} />
</div>

<style>
	.sig {
		border: 1px solid var(--tern-border);
		border-radius: var(--tern-radius, 8px);
		overflow: hidden;
		background: var(--tern-surface);
		color: var(--tern-fg);
	}
	.bar .on { background: var(--tern-muted-bg, rgb(128 128 128 / 0.15)); }
	.bar button, .color { display: inline-grid; place-items: center; font-size: 0.95rem; }
	.color { position: relative; min-width: 28px; height: 28px; border-radius: 6px; border-bottom: 3px solid var(--tern-accent); }
	.color input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
	.link { display: flex; gap: 6px; padding: 6px; border-bottom: 1px solid var(--tern-border); }
	.link input { flex: 1; min-width: 0; height: 32px; padding: 0 10px; font: inherit; font-weight: 400; border: 1px solid var(--tern-border-strong); border-radius: 6px; background: var(--tern-surface); color: inherit; }
	.link button { border: 0; background: none; font: inherit; font-weight: 600; color: var(--tern-accent); cursor: pointer; }
	.edit :global(img) { max-width: 100%; height: auto; }
	.bar {
		display: flex;
		gap: 2px;
		padding: 4px;
		border-bottom: 1px solid var(--tern-border);
	}
	.bar button {
		border: 0;
		background: none;
		color: inherit;
		min-width: 28px;
		height: 28px;
		border-radius: 6px;
		cursor: pointer;
	}
	.bar button:hover {
		background: var(--tern-muted-bg, rgb(128 128 128 / 0.15));
	}
	.edit {
		min-height: 5.5rem;
		padding: 0.6rem 0.75rem;
		outline: none;
		line-height: 1.45;
		font-weight: 400;
		font-size: 0.95rem;
	}
	/* The ring goes round the whole field, toolbar included, like Tern's
	   inputs; an inset ring on the text area alone missed the corners. */
	.sig:has(.edit:focus-visible) {
		border-color: var(--tern-accent);
		box-shadow: 0 0 0 3px color-mix(in oklch, var(--tern-ring) 30%, transparent);
	}
</style>
