<script lang="ts">
	// The slides of a PowerPoint file, one below the other.
	import { t } from '@ternkit/tern';
	import Chart from './Chart.svelte';
	import type { Deck, SlideText } from './slides';

	let { deck }: { deck: Deck } = $props();
	const cqw = (n: number) => `${n.toFixed(3)}cqw`;
</script>

{#snippet words(x: SlideText)}
	{#each x.paras as p, i (i)}
		<p dir="auto" style:font-size={cqw(p.size)} style:line-height={p.line} style:text-align={p.align} style:margin-top={i ? cqw(p.before) : undefined} style:padding-inline-start={cqw(p.left)} style:text-indent={cqw(p.indent)}>{#if p.mark}<span class="mark" style:min-width={cqw(Math.max(-p.indent, 0))} style:color={p.markColor}>{p.mark}</span>{/if}{#each p.runs as r, j (j)}{#if r.text === '\n'}<br />{:else}<svelte:element
						this={r.href ? 'a' : 'span'}
						href={r.href}
						title={r.href}
						target={r.href ? '_blank' : undefined}
						rel={r.href ? 'noopener noreferrer' : undefined}
						class={{ b: r.b, i: r.i, u: r.u, s: r.s, up: r.up && r.up > 0, down: r.up && r.up < 0 }}
						style:font-size={cqw(r.up ? r.size * 0.66 : r.size)}
						style:color={r.color}
						style:font-family={r.font ? `"${r.font}", Arial, sans-serif` : undefined}>{r.text}</svelte:element>{/if}{/each}{#if !p.runs.length}&nbsp;{/if}</p>
	{/each}
{/snippet}

<ol data-testid="lightbox-slides">
	{#each deck.slides as s, n (n)}
		<li>
			<div class="slide" role="group" aria-label={t('m.lb.slide', { n: n + 1 })} style:aspect-ratio={deck.ratio} style:background={s.back}>
				{#each s.shapes as x, i (i)}
					<div class="shape" style:left="{x.x}%" style:top="{x.y}%" style:width="{x.w}%" style:height="{x.h}%" style:transform={x.turn}>
						{#if x.path}
							<svg viewBox={x.path.box} preserveAspectRatio="none" aria-hidden="true"><path d={x.path.d} fill={x.fill && x.path.fill && /^(rgb|#|[a-z]+$)/.test(x.fill) ? x.fill : 'none'} stroke={x.line ?? 'none'} vector-effect="non-scaling-stroke" style:stroke-width={x.line ? cqw(x.width ?? 0.1) : undefined} /></svg>
						{:else if x.fill || x.line}
							<div class="fill" style:background={x.fill} style:border-radius={x.round} style:clip-path={x.clip} style:border={x.line ? `${cqw(x.width ?? 0.1)} solid ${x.line}` : undefined}></div>
						{/if}
						{#if x.img}
							{const c = $derived(x.crop ?? [0, 0, 0, 0])}
							<div class="pic" style:border-radius={x.round} style:clip-path={x.clip}><img src={x.img} alt={x.alt ?? ''} loading="lazy" style:width="{100 / (1 - c[1] - c[3])}%" style:height="{100 / (1 - c[0] - c[2])}%" style:left="{(-c[3] / (1 - c[1] - c[3])) * 100}%" style:top="{(-c[0] / (1 - c[0] - c[2])) * 100}%" /></div>
						{/if}
						{#if x.text}<div class={["text", { nowrap: x.text.nowrap }]} style:justify-content={x.text.anchor} style:padding={x.text.inset.map(cqw).join(' ')}>{@render words(x.text)}</div>{/if}
						{#if x.chart && x.pt}<Chart chart={x.chart} w={x.pt[0]} h={x.pt[1]} />{:else if x.pt}<div class="chart">{t('m.lb.chart')}</div>{/if}
						{#if x.table}
							<table>
								<colgroup>{#each x.table.cols as c, j (j)}<col style:width="{c}%" />{/each}</colgroup>
								<tbody>
									{#each x.table.rows as r, j (j)}
										<tr style:height={cqw(r.h)}>{#each r.cells as c, k (k)}<td colspan={c.wide} rowspan={c.high} style:background={c.fill} style:vertical-align={c.text.anchor} style:padding={c.text.inset.map(cqw).join(' ')}>{@render words(c.text)}</td>{/each}</tr>
									{/each}
								</tbody>
							</table>
						{/if}
					</div>
				{/each}
			</div>
			<span class="n">{n + 1}</span>
		</li>
	{/each}
</ol>

<style>
	ol { list-style: none; margin: 0 auto; padding: 0; max-width: 960px; display: grid; gap: 20px; }
	li { display: grid; gap: 4px; }
	/* The colours are the file's, on its own background, also in the dark. */
	.slide { position: relative; overflow: hidden; container-type: inline-size; color: #000; color-scheme: light; box-shadow: 0 0 0 1px var(--border), 0 2px 10px rgb(0 0 0 / 0.12); font-family: Arial, sans-serif; content-visibility: auto; }
	.n { font-size: 12px; color: var(--text-2); text-align: center; }
	.shape { position: absolute; }
	.fill, .pic, .shape > svg { position: absolute; inset: 0; width: 100%; height: 100%; box-sizing: border-box; }
	svg { overflow: visible; }
	.pic { overflow: hidden; }
	.pic img { position: absolute; max-width: none; }
	.text { position: absolute; inset: 0; box-sizing: border-box; display: flex; flex-direction: column; }
	p { margin: 0; white-space: pre-wrap; overflow-wrap: break-word; }
	.nowrap p { white-space: pre; }
	.mark { display: inline-block; box-sizing: border-box; padding-inline-end: 0.35em; text-indent: 0; }
	a, span { text-indent: 0; }
	.b { font-weight: 700; }
	.i { font-style: italic; }
	.u { text-decoration: underline; }
	.s { text-decoration: line-through; }
	.up { vertical-align: super; }
	.down { vertical-align: sub; }
	table { width: 100%; border-collapse: collapse; table-layout: fixed; }
	td { border: 1px solid rgb(127 127 127 / 0.4); }
	.chart { position: absolute; inset: 0; display: grid; place-items: center; border: 1px dashed rgb(127 127 127 / 0.6); background: rgb(127 127 127 / 0.08); font-size: 1.6cqw; }
</style>
