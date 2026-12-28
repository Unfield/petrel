<script lang="ts">
	// A repetition of one's own: every two weeks on Tuesday and Thursday,
	// the last Friday of the month, until a day or so many times.
	import { i18n, t } from '@ternkit/tern';
	import { nthOf, nthText, ruleText, weekdayName, weekdayOf } from './repeat';
	import type { RepeatRule } from './types';
	import { weekStartsOn, ymd } from './util';

	let { rule = $bindable(), start }: { rule: RepeatRule; start: Date } = $props();
	const FREQS = ['daily', 'weekly', 'monthly', 'yearly'] as const;
	const days = $derived(weekStartsOn(i18n.locale) === 1 ? [0, 1, 2, 3, 4, 5, 6] : [6, 0, 1, 2, 3, 4, 5]);
	const chosen = $derived(rule.days?.length ? rule.days : [weekdayOf(start)]);
	const at = $derived(nthOf(start));

	function freq(f: RepeatRule['freq']) {
		rule = { freq: f, interval: rule.interval, until: rule.until, count: rule.count };
	}
	function toggle(d: number) {
		const next = chosen.includes(d) ? chosen.filter((x) => x !== d) : [...chosen, d].sort();
		if (next.length) rule.days = next;
	}
	function ends(how: string) {
		rule.count = how === 'count' ? 10 : undefined;
		// Three months on, to begin with.
		rule.until = how === 'until' ? ymd(new Date(start.getFullYear(), start.getMonth() + 3, start.getDate())) : undefined;
	}
</script>

<div class="rule" role="group" aria-label={t('cal.repeat')} data-testid="ev-rule">
	<div class="ev-row">
		<label class="every">{t('cal.rule.every.label')} <input type="number" min="1" max="99" bind:value={() => rule.interval, (n) => (rule.interval = Math.min(99, Math.max(1, Math.round(n || 1))))} /></label>
		<select value={rule.freq} onchange={(e) => freq(e.currentTarget.value as RepeatRule['freq'])} aria-label={t('cal.rule.unit.label')}>
			{#each FREQS as f (f)}<option value={f}>{t(`cal.rule.unit.${f}`, { n: rule.interval })}</option>{/each}
		</select>
		{#if rule.freq === 'monthly'}
			<select value={String(rule.nth ?? 0)} onchange={(e) => (rule.nth = Number(e.currentTarget.value) || undefined)} aria-label={t('cal.rule.when')}>
				<option value="0">{t('cal.rule.onDay', { n: start.getDate() })}</option>
				{#if at.n < 5}<option value={String(at.n)}>{nthText(at.n, start)}</option>{/if}
				{#if at.last}<option value="-1">{nthText(-1, start)}</option>{/if}
			</select>
		{/if}
	</div>
	{#if rule.freq === 'weekly'}
		<div class="days">
			{#each days as d (d)}<button type="button" class={{ on: chosen.includes(d) }} aria-pressed={chosen.includes(d)} aria-label={weekdayName(d, 'long')} title={weekdayName(d, 'long')} onclick={() => toggle(d)}>{weekdayName(d, 'short').slice(0, 2)}</button>{/each}
		</div>
	{/if}
	<div class="ev-row">
		<select value={rule.until ? 'until' : rule.count ? 'count' : ''} onchange={(e) => ends(e.currentTarget.value)} aria-label={t('cal.rule.ends')}>
			<option value="">{t('cal.rule.never')}</option>
			<option value="until">{t('cal.rule.until')}</option>
			<option value="count">{t('cal.rule.after')}</option>
		</select>
		{#if rule.until}<input type="date" min={ymd(start)} bind:value={() => rule.until, (v) => v && (rule.until = v)} aria-label={t('cal.rule.until')} />{/if}
		{#if rule.count}<label class="every"><input type="number" min="1" max="999" bind:value={() => rule.count, (n) => (rule.count = Math.min(999, Math.max(1, Math.round(n || 1))))} aria-label={t('cal.rule.after')} /> {t('cal.rule.timesUnit', { n: rule.count })}</label>{/if}
	</div>
	<p>{ruleText(rule, start)}</p>
</div>

<style>
	.rule { display: grid; gap: 8px; padding: 10px 12px; border: 1px solid var(--border); border-radius: 12px; }
	.ev-row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; font-size: 14px; }
	.every { display: flex; align-items: center; gap: 8px; }
	.rule input, .rule select { font: inherit; font-size: 14px; height: 36px; box-sizing: border-box; padding-inline: 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); min-width: 0; }
	.rule input[type='number'] { width: 68px; }
	.days { display: flex; gap: 6px; flex-wrap: wrap; }
	.days button { width: 36px; height: 36px; padding: 0; border: 1px solid var(--border); border-radius: 50%; background: var(--surface); color: var(--text-2); font: inherit; font-size: 13px; cursor: pointer; }
	.days button:hover { background: var(--surface-2); }
	.days button.on { background: var(--accent-fill); border-color: var(--accent-fill); color: var(--accent-fg); font-weight: 600; }
	p { margin: 0; font-size: 12.5px; color: var(--text-3); }
</style>
