<script lang="ts">
	import { t } from '@ternkit/tern';
	import { onMount } from 'svelte';

	// A small rich-text field for signatures and vacation replies: bold,
	// italic, links. It posts its HTML as a hidden input; the server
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

	function fmt(cmd: string) {
		box?.focus();
		if (cmd === 'createLink') {
			const url = prompt('URL', 'https://');
			if (url && /^(https?:|mailto:)/i.test(url)) document.execCommand('createLink', false, url);
		} else document.execCommand(cmd);
		html = box?.innerHTML ?? '';
	}
</script>

<div class="sig">
	<div class="bar" role="toolbar" aria-label={t('acc.box.format')}>
		<button type="button" onclick={() => fmt('bold')} aria-label={t('m.c.bold')}><b>B</b></button>
		<button type="button" onclick={() => fmt('italic')} aria-label={t('m.c.italic')}><i>I</i></button>
		<button type="button" onclick={() => fmt('createLink')} aria-label={t('m.c.link')}>🔗</button>
		<button type="button" onclick={() => fmt('removeFormat')} aria-label={t('acc.box.plain')}>T̸</button>
	</div>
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
	}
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
