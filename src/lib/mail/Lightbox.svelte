<script lang="ts">
	// Files attached to a message, large, as Gmail shows them: pictures,
	// PDFs, text, tables, videos and sound. Arrows and the arrow keys go
	// through them, Esc closes.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { Attachment } from './types';
	import { fmtSize } from './util';
	import { csv, decode, safeType, shownAs } from './viewer';

	let { files, index = $bindable(), close }: { files: Attachment[]; index: number; close: () => void } = $props();
	const a = $derived(files[index]);
	const as = $derived(a ? shownAs(a) : null);
	const url = $derived(a?.url ?? '');
	let box = $state<HTMLDivElement>();

	const go = (d: number) => (index = (index + d + files.length) % files.length);
	$effect(() => {
		box?.focus();
		const key = (e: KeyboardEvent) => {
			// A video's own arrows go through the video.
			const playing = e.target instanceof HTMLMediaElement;
			if (e.key === 'Escape') (e.stopPropagation(), close());
			else if (e.key === 'ArrowRight' && files.length > 1 && !playing) go(1);
			else if (e.key === 'ArrowLeft' && files.length > 1 && !playing) go(-1);
			else if (box?.contains(e.target as Node) && e.key.length === 1 && !e.metaKey && !e.ctrlKey) e.stopPropagation(); // not the mail's shortcuts
		};
		addEventListener('keydown', key, true);
		return () => removeEventListener('keydown', key, true);
	});

	// All but pictures are fetched and shown from here: the server says no
	// page may frame its answers, and that nothing but pictures, PDFs and
	// plain text is to be opened.
	const TEXT = 500_000;
	const ROWS = 1000;
	type Got = { url: string; src?: string; text?: string; rows?: string[][]; more?: boolean; failed?: boolean };
	let got = $state.raw<Got | null>(null);
	const here = $derived(got?.url === url ? got : null);
	$effect(() => {
		const [file, kind] = [a, as];
		if (!url || !file || !kind || kind === 'picture') return;
		const stop = new AbortController();
		let src = '';
		void (async () => {
			try {
				const r = await fetch(file.url, { signal: stop.signal });
				if (!r.ok) throw new Error();
				const bytes = await r.arrayBuffer();
				if (stop.signal.aborted) return;
				if (kind === 'text' || kind === 'table') {
					const all = decode(bytes);
					if (kind === 'table') got = { url: file.url, ...csv(all, ROWS) };
					else got = { url: file.url, text: all.slice(0, TEXT), more: all.length > TEXT };
				} else {
					src = URL.createObjectURL(new Blob([bytes], { type: safeType(file, kind) }));
					got = { url: file.url, src };
				}
			} catch {
				if (!stop.signal.aborted) got = { url: file.url, failed: true };
			}
		})();
		return () => {
			stop.abort();
			if (src) URL.revokeObjectURL(src);
			got = null;
		};
	});
	const failed = $derived(!!a && (here?.failed || (!as && !!(url || a.type))));
	// The browser's own tab has its print and find.
	const tab = $derived(url && a && /^(image\/(png|jpe?g|gif|webp)|application\/pdf|text\/plain)$/i.test(a.type));
</script>

<div class="lb" role="dialog" aria-modal="true" aria-label={a?.name} tabindex="-1" bind:this={box} onclick={(e) => e.target === e.currentTarget && close()} onkeydown={() => {}} data-testid="lightbox">
	<header>
		<span class="lb-name">{a?.name}<small>{a?.size ? fmtSize(a.size) : ''}{files.length > 1 ? `${a?.size ? ' · ' : ''}${index + 1}/${files.length}` : ''}</small></span>
		{#if tab}<a class="lb-btn" href={url} target="_blank" rel="noopener" title={t('m.lb.tab')} aria-label={t('m.lb.tab')}><Icon name="external" size={18} /></a>{/if}
		<a class="lb-btn" href={url ? url + '&download=1' : undefined} download={a?.name} title={t('m.a.download')} aria-label={t('m.a.download')}><Icon name="download" size={18} /></a>
		<button class="lb-btn" onclick={close} title={t('m.lb.close')} aria-label={t('m.lb.close')} data-testid="lightbox-close"><Icon name="x" size={18} /></button>
	</header>
	{#if files.length > 1}
		<button class="lb-nav prev" onclick={() => go(-1)} aria-label={t('m.lb.prev')}><Icon name="left" size={22} /></button>
		<button class="lb-nav next" onclick={() => go(1)} aria-label={t('m.lb.next')}><Icon name="right" size={22} /></button>
	{/if}
	{#if failed}
		<div class="lb-none" role="alert"><p>{t('m.lb.failed')}</p>{#if url}<a class="btn" href={url + '&download=1'} download={a?.name}><Icon name="download" size={16} />{t('m.a.download')}</a>{/if}</div>
	{:else if url && as === 'picture'}<img src={url} alt={a?.name} />
	{:else if here?.src && as === 'pdf'}<iframe class="lb-sheet" src={here.src + '#navpanes=0'} title={a?.name}></iframe>
	{:else if here?.src && as === 'video'}
		<!-- svelte-ignore a11y_media_has_caption -->
		<video src={here.src} controls playsinline onerror={() => (got = { url, failed: true })}></video>
	{:else if here?.src && as === 'audio'}<audio src={here.src} controls onerror={() => (got = { url, failed: true })}></audio>
	{:else if here?.text !== undefined}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="lb-sheet lb-text" tabindex="0" role="document" aria-label={a?.name}><pre dir="auto">{here.text}</pre>{#if here.more}<p class="lb-more">{t('m.lb.start')}</p>{/if}</div>
	{:else if here?.rows}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="lb-sheet" tabindex="0" role="document" aria-label={a?.name}>
			<table>
				<thead><tr>{#each here.rows[0] ?? [] as c, i (i)}<th dir="auto">{c}</th>{/each}</tr></thead>
				<tbody>{#each here.rows.slice(1) as r, i (i)}<tr>{#each r as c, j (j)}<td dir="auto" class={{ num: /^\s*[-+]?[\d.,]+\s*[%€$£]?\s*$/.test(c) }}>{c}</td>{/each}</tr>{/each}</tbody>
			</table>
			{#if here.more}<p class="lb-more">{t('m.lb.rows', { n: ROWS })}</p>{/if}
		</div>
	{:else}<span class="spinner"></span>{/if}
</div>

<style>
	.lb { position: fixed; inset: 0; z-index: 1000; background: rgb(0 0 0 / 0.86); display: grid; place-items: center; outline: none; }
	header { position: absolute; top: 0; inset-inline: 0; display: flex; align-items: center; gap: 6px; padding: 12px 16px; color: #fff; background: linear-gradient(rgb(0 0 0 / 0.5), transparent); }
	.lb-name { flex: 1; min-width: 0; font-size: 14px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.lb-name small { font-weight: 400; opacity: 0.7; margin-inline-start: 10px; }
	.lb-btn { width: 40px; height: 40px; flex: none; display: grid; place-items: center; border-radius: 50%; border: 0; background: none; color: #fff; cursor: pointer; }
	.lb-btn:hover, .lb-nav:hover { background: rgb(255 255 255 / 0.15); }
	img, video { max-width: calc(100vw - 140px); max-height: calc(100dvh - 120px); object-fit: contain; border-radius: 4px; box-shadow: 0 8px 40px rgb(0 0 0 / 0.5); background: #fff; }
	video { background: #000; }
	audio { width: min(480px, 90vw); }
	.lb-sheet { box-sizing: border-box; width: min(1100px, 100vw - 140px); height: calc(100dvh - 84px); margin-top: 60px; border: 0; border-radius: 8px; background: var(--surface); color: var(--text); overflow: auto; }
	.lb-sheet:focus-visible { outline: 2px solid var(--accent); }
	.lb-text { padding: 20px 24px; }
	pre { margin: 0; font: 13px/1.55 ui-monospace, 'SF Mono', Menlo, Consolas, monospace; white-space: pre-wrap; overflow-wrap: anywhere; }
	table { border-collapse: separate; border-spacing: 0; font-size: 13px; }
	th, td { padding: 6px 12px; text-align: start; vertical-align: top; border-bottom: 1px solid var(--border); border-inline-end: 1px solid var(--border); max-width: 32rem; white-space: pre-wrap; overflow-wrap: break-word; }
	th { position: sticky; top: 0; background: var(--surface-2); font-weight: 600; white-space: nowrap; }
	.num { text-align: end; font-variant-numeric: tabular-nums; white-space: nowrap; }
	.lb-more { margin: 0; padding: 14px 12px; color: var(--text-2); font-size: 13px; }
	.lb-none { display: grid; justify-items: center; gap: 12px; color: #fff; padding: 24px; text-align: center; }
	.lb-none p { margin: 0; }
	.lb-nav { position: absolute; top: 50%; translate: 0 -50%; width: 48px; height: 48px; border-radius: 50%; border: 0; background: rgb(255 255 255 / 0.08); color: #fff; display: grid; place-items: center; cursor: pointer; }
	.lb-nav.prev { inset-inline-start: 11px; }
	.lb-nav.next { inset-inline-end: 11px; }
	@media (max-width: 720px) {
		img, video { max-width: 100vw; }
		.lb-sheet { width: 100vw; height: calc(100dvh - 140px); margin: 0; border-radius: 0; }
		.lb-nav { top: auto; bottom: 12px; translate: none; }
	}
</style>
