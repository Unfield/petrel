<script lang="ts">
	// Files attached to a message, large, as Gmail shows them: pictures,
	// PDFs, text, tables, Word, Excel and PowerPoint files, videos and sound. Arrows and the arrow keys go
	// through them, Esc closes.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { Attachment } from './types';
	import Chart from './Chart.svelte';
	import Slides from './Slides.svelte';
	import type { Deck } from './slides';
	import type { Block, Doc, Run, Sheet } from './office';
	import { fmtSize, locale } from './util';
	import { filePicker } from './filepicker.svelte';
	import { editable, editCopy, keepFiles } from './provider';
	import type { MailStore } from './store.svelte';
	import { csv, decode, safeType, shownAs } from './viewer';

	let { files, index = $bindable(), close, store }: { files: Attachment[]; index: number; close: () => void; store?: MailStore } = $props();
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
	type Got = { url: string; src?: string; text?: string; rows?: string[][]; more?: boolean; failed?: boolean; doc?: Doc; deck?: Deck; names?: string[]; sheet?: Sheet; read?: (i: number) => Promise<Sheet> };
	let got = $state.raw<Got | null>(null);
	const here = $derived(got?.url === url ? got : null);
	$effect(() => {
		const [file, kind] = [a, as];
		if (!url || !file || !kind || kind === 'picture') return;
		const stop = new AbortController();
		let src = '';
		const pictures: string[] = [];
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
				} else if (kind === 'word' || kind === 'excel' || kind === 'slides') {
					const office = await import('./office');
					const keep = (b: Blob) => (stop.signal.aborted ? '' : pictures[pictures.push(URL.createObjectURL(b)) - 1]);
					if (kind !== 'excel') {
						const read = kind === 'word' ? { doc: await office.word(bytes, keep, locale()) } : { deck: await (await import('./slides')).slides(bytes, keep, locale()) };
						if (stop.signal.aborted) return;
						got = { url: file.url, ...read };
					} else {
						const { names, read } = await office.excel(bytes, keep, locale());
						const sheet = await read(0);
						if (!stop.signal.aborted) got = { url: file.url, names, sheet, read };
					}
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
			for (const s of [src, ...pictures]) if (s) URL.revokeObjectURL(s);
			got = null;
		};
	});
	let sheetAt = $state(0);
	let sheetBox = $state<HTMLDivElement>();
	let figureBox = $state<HTMLDivElement>();
	$effect(() => {
		void url;
		sheetAt = 0;
	});
	async function turnTo(i: number) {
		const was = here;
		if (!was?.read) return;
		sheetAt = i;
		try {
			const sheet = await was.read(i);
			if (got?.url === was.url && sheetAt === i) got = { ...was, sheet };
			sheetBox?.scrollTo(0, 0);
		} catch {
			got = { url: was.url, failed: true };
		}
	}
	const failed = $derived(!!a && (here?.failed || (!as && !!(url || a.type))));
	// The browser's own tab has its print and find.
	const tab = $derived(url && a && /^(image\/(png|jpe?g|gif|webp)|application\/pdf|text\/plain)$/i.test(a.type));
</script>

<!-- In the top layer, over whatever window it is opened from. -->
<div class="lb" popover="manual" {@attach (el: HTMLElement) => el.showPopover()} role="dialog" aria-modal="true" aria-label={a?.name} tabindex="-1" bind:this={box} onclick={(e) => e.target === e.currentTarget && close()} onkeydown={() => {}} data-testid="lightbox">
	<header>
		<span class="lb-name">{a?.name}<small>{a?.size ? fmtSize(a.size) : ''}{files.length > 1 ? `${a?.size ? ' · ' : ''}${index + 1}/${files.length}` : ''}</small></span>
		{#if a && url && store && editable(a.name)}<button class="lb-btn lb-edit" onclick={() => editCopy(store, a)} data-testid="lightbox-edit"><Icon name="edit" size={16} /><span>{t('m.r.editCopy', { x: filePicker.name })}</span></button>{/if}
		{#if a && url && store && filePicker.url}<button class="lb-btn" onclick={() => keepFiles(store, [a])} title={t('m.r.saveTo', { x: filePicker.name })} aria-label={t('m.r.saveTo', { x: filePicker.name })} data-testid="lightbox-save"><Icon name="folder" size={18} /></button>{/if}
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
	{:else if here?.doc}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="lb-sheet lb-desk" tabindex="0" role="document" aria-label={a?.name}>
			<div class="lb-paper" data-testid="lightbox-word">{@render written(here.doc.blocks)}{#if here.doc.notes.length}<div class="lb-notes">{#each here.doc.notes as n, i (i)}<div class="lb-item"><span class="lb-mark">{i + 1}</span><div>{@render written(n)}</div></div>{/each}</div>{/if}{#if here.doc.more}<p class="lb-more">{t('m.lb.start')}</p>{/if}</div>
			<p class="lb-more lb-simple">{t('m.lb.simple')}</p>
		</div>
	{:else if here?.deck}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="lb-sheet lb-desk" tabindex="0" role="document" aria-label={a?.name}>
			{#if here.deck.slides.length}<Slides deck={here.deck} />{:else}<p class="lb-more lb-simple">{t('m.lb.noSlides')}</p>{/if}
			{#if here.deck.more}<p class="lb-more lb-simple">{t('m.lb.start')}</p>{/if}
			<p class="lb-more lb-simple">{t('m.lb.simple')}</p>
		</div>
	{:else if here?.sheet}
		<div class="lb-sheet lb-book" data-testid="lightbox-excel">
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<div class="lb-cells" tabindex="0" role="document" aria-label={here.sheet.name} bind:this={sheetBox}>
				{#if here.sheet.rows.length}
					<table>
						<thead><tr><th></th>{#each here.sheet.cols as c (c)}<th scope="col">{c}</th>{/each}</tr></thead>
						<tbody>
							{#each here.sheet.rows as r (r.n)}
								<tr><th scope="row">{r.n}</th>{#each here.sheet.cols as c, i (c)}{const x = $derived(r.cells[i])}<td dir="auto" class={{ num: x?.num, strong: x?.b }}>{x?.text ?? ''}</td>{/each}</tr>
							{/each}
						</tbody>
					</table>
				{:else if !here.sheet.figures.length}<p class="lb-more">{t('m.lb.empty')}</p>{/if}
				{#if here.sheet.more}<p class="lb-more">{t('m.lb.part')}</p>{/if}
				{#if here.sheet.figures.length}
					<div class="lb-figures" bind:this={figureBox}>
						{#each here.sheet.figures as f, i (i)}
							{#if f.chart}<span class="lb-figure" style:width="{f.wide}pt" style:aspect-ratio="{f.wide} / {f.high}"><Chart chart={f.chart} w={f.wide} h={f.high} /></span>
							{:else}<img class="lb-figure" src={f.img} alt={f.alt} style:width="{f.wide}pt" />{/if}
						{/each}
					</div>
				{/if}
			</div>
			{const some = $derived((here.names?.length ?? 0) > 1)}
			{const charts = $derived(here.sheet.figures.filter((f) => f.chart).length)}
			{const drawn = $derived(here.sheet.rows.length ? charts || here.sheet.figures.length : 0)}
			{#if some || drawn}
				<div class="lb-foot">
					{#if some}
						<div class="lb-tabs" role="group" aria-label={t('m.lb.sheets')}>
							{#each here.names as name, i (i)}<button aria-pressed={sheetAt === i} onclick={() => turnTo(i)}>{name}</button>{/each}
						</div>
					{/if}
					{#if drawn}<button class="lb-jump" onclick={() => figureBox?.scrollIntoView({ block: 'start', inline: 'start', behavior: 'smooth' })}><Icon name="down" size={15} />{t(charts ? 'm.lb.toCharts' : 'm.lb.toPictures', { n: drawn })}</button>{/if}
				</div>
			{/if}
		</div>
	{:else}<span class="spinner"></span>{/if}
	<!-- The page's own is behind this window. -->
	{#if store?.toast}<div class={['lb-toast', { error: store.toast.error }]} role="status">{store.toast.msg}</div>{/if}
</div>

{#snippet words(runs: Run[])}
	{#each runs as r, i (i)}{#if r.img}<img class="lb-pic" src={r.img} alt="" width={r.wide} />{:else if r.chart}<span class="lb-chart" style:width="{r.wide}pt" style:aspect-ratio="{r.wide} / {r.high}"><Chart chart={r.chart} w={r.wide!} h={r.high!} /></span>{:else if r.note}<sup>{r.note}</sup>{:else if r.href}<a href={r.href} title={r.href} target="_blank" rel="noopener noreferrer" class={{ b: r.b, i: r.i }}>{r.text}</a>{:else}<span class={{ b: r.b, i: r.i, u: r.u, s: r.s }}>{r.text}</span>{/if}{/each}
{/snippet}

{#snippet written(blocks: Block[])}
	{#each blocks as b, i (i)}
		{#if b.k === 'table'}
			<div class="lb-wide"><table><tbody>{#each b.rows as r, j (j)}<tr>{#each r as c, n (n)}<td>{@render written(c)}</td>{/each}</tr>{/each}</tbody></table></div>
		{:else if b.level}
			<svelte:element this={`h${b.level}`} dir="auto" style:text-align={b.align}>{#if b.mark}{b.mark}&nbsp;{/if}{@render words(b.runs)}</svelte:element>
		{:else if b.mark}
			<p class="lb-item" dir="auto" style:margin-inline-start="{b.depth * 24}px"><span class="lb-mark">{b.mark}</span><span>{@render words(b.runs)}</span></p>
		{:else}<p dir="auto" style:text-align={b.align}>{@render words(b.runs)}</p>{/if}
	{/each}
{/snippet}

<style>
	.lb { position: fixed; inset: 0; width: 100vw; height: 100dvh; max-width: none; max-height: none; margin: 0; padding: 0; border: 0; color: #fff; overflow: hidden; z-index: 1000; background: rgb(0 0 0 / 0.86); display: grid; place-items: center; outline: none; }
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
	.lb-toast { position: absolute; bottom: 24px; left: 50%; translate: -50% 0; max-width: calc(100vw - 32px); box-sizing: border-box; padding: 13px 18px; border-radius: 14px; background: var(--text); color: var(--surface); box-shadow: 0 12px 40px rgb(0 0 0 / 0.4); font-size: 14px; font-weight: 550; }
	.lb-toast.error { background: #c9353a; color: #fff; }
	.lb-edit { width: auto; padding-inline: 14px; grid-auto-flow: column; gap: 8px; border-radius: 20px; font: inherit; font-size: 13px; font-weight: 600; }
	.lb-desk { background: var(--surface-2); padding: 24px 24px 8px; }
	.lb-paper { box-sizing: border-box; max-width: 820px; min-height: calc(100% - 50px); margin: 0 auto; padding: clamp(20px, 7%, 64px); background: var(--surface); border: 1px solid var(--border); border-radius: 4px; font-size: 15px; line-height: 1.55; overflow-wrap: break-word; }
	.lb-paper p { margin: 0 0 0.6em; min-height: 1em; white-space: pre-wrap; tab-size: 6; }
	.lb-paper :is(h1, h2, h3, h4, h5, h6) { margin: 1.1em 0 0.4em; line-height: 1.25; font-size: 1.1em; }
	.lb-paper h1 { font-size: 1.7em; }
	.lb-paper h2 { font-size: 1.35em; }
	.lb-paper > :first-child { margin-top: 0; }
	:global(.pm) .lb-paper a, .lb-paper a { color: var(--accent-ink); }
	.lb-paper td { border: 1px solid var(--border); white-space: normal; }
	.lb-paper table { border-collapse: collapse; }
	.lb-paper td :global(p:last-child) { margin: 0; }
	.lb-wide { overflow-x: auto; margin-bottom: 1em; }
	.lb-paper .lb-item { display: flex; gap: 8px; margin-bottom: 0.25em; }
	.lb-mark { flex: none; min-width: 18px; }
	.lb-notes { margin-top: 2em; padding-top: 1em; border-top: 1px solid var(--border); font-size: 13px; }
	.lb-pic { max-width: 100%; height: auto; max-height: none; box-shadow: none; border-radius: 0; background: none; vertical-align: middle; }
	.lb-chart { display: inline-block; max-width: 100%; background: #fff; }
	.b, .strong { font-weight: 650; }
	.i { font-style: italic; }
	.u { text-decoration: underline; }
	.s { text-decoration: line-through; }
	.lb-simple { text-align: center; }
	.lb-book { display: flex; flex-direction: column; overflow: hidden; }
	.lb-cells { flex: 1; min-height: 0; overflow: auto; outline-offset: -2px; }
	.lb-cells th { background: var(--surface-2); color: var(--text-2); font-weight: 500; text-align: center; z-index: 1; }
	.lb-cells tbody th { position: sticky; top: auto; inset-inline-start: 0; }
	.lb-cells thead th:first-child { inset-inline-start: 0; z-index: 2; }
	.lb-cells td { min-width: 48px; }
	.lb-figures { position: sticky; inset-inline-start: 0; box-sizing: border-box; width: 100%; display: flex; flex-wrap: wrap; align-items: flex-start; gap: 16px; padding: 20px; }
	.lb-cells .lb-figure { display: block; flex: none; box-sizing: border-box; max-width: 100%; max-height: none; border-radius: 0; box-shadow: none; }
	.lb-cells span.lb-figure { background: #fff; outline: 1px solid var(--border); }
	.lb-foot { display: flex; align-items: center; border-top: 1px solid var(--border); background: var(--surface-2); }
	.lb-tabs { flex: 1; min-width: 0; display: flex; gap: 4px; padding: 6px 8px; overflow-x: auto; }
	.lb-jump { display: inline-flex; align-items: center; gap: 6px; margin-inline-start: auto; white-space: nowrap; }
	.lb-tabs button, .lb-jump { flex: none; padding: 6px 14px; border: 0; border-radius: 6px; background: none; font: inherit; font-size: 13px; cursor: pointer; }
	.lb-tabs button:hover, .lb-jump:hover { background: var(--surface-3); }
	.lb-tabs button[aria-pressed='true'] { background: var(--surface); font-weight: 600; color: var(--accent-ink); box-shadow: 0 0 0 1px var(--border); }
	.lb-none { display: grid; justify-items: center; gap: 12px; color: #fff; padding: 24px; text-align: center; }
	.lb-none p { margin: 0; }
	.lb-nav { position: absolute; top: 50%; translate: 0 -50%; width: 48px; height: 48px; border-radius: 50%; border: 0; background: rgb(255 255 255 / 0.08); color: #fff; display: grid; place-items: center; cursor: pointer; }
	.lb-nav.prev { inset-inline-start: 11px; }
	.lb-nav.next { inset-inline-end: 11px; }
	@media (max-width: 720px) {
		.lb-toast { bottom: 76px; width: max-content; }
		.lb-edit { width: 40px; padding: 0; }
		.lb-edit span { display: none; }
		.lb-desk { padding: 0; }
		img, video { max-width: 100vw; }
		.lb-sheet { width: 100vw; height: calc(100dvh - 140px); margin: 0; border-radius: 0; }
		.lb-nav { top: auto; bottom: 12px; translate: none; }
	}
</style>
