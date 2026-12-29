<script lang="ts">
	// A chart from a PowerPoint or Word file, w by h points large.
	import { t } from '@ternkit/tern';
	import { draw, type Chart } from './chart';
	import { locale } from './util';

	let { chart, w, h }: { chart: Chart; w: number; h: number } = $props();
	const marks = $derived(draw(chart, w, h, locale()));
</script>

<svg viewBox="0 0 {w} {h}" role="img" aria-label={chart.title || t('m.lb.aChart')} data-testid="chart">
	{#each marks as m, i (i)}
		{#if 'text' in m}<text x={m.x} y={m.y} text-anchor={m.at} font-size={m.size} font-weight={m.bold ? 700 : undefined} fill={m.color}>{m.text}</text>
		{:else}<path d={m.d} fill={m.fill ?? 'none'} stroke={m.stroke} stroke-width={m.width} stroke-linejoin="round">{#if m.tip}<title>{m.tip}</title>{/if}</path>{/if}
	{/each}
</svg>

<style>
	svg { display: block; width: 100%; height: 100%; font-family: Arial, sans-serif; }
</style>
