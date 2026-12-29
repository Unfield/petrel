<script lang="ts">
	// The whole year at a glance: twelve small months, with a dot under each
	// day for the calendars that have something on it.
	import { i18n, t } from '@ternkit/tern';
	import { locale, weekStartsOn, ymd } from './util';

	type Busy = { colors: string[]; names: string[] };
	let { year, busy, onday, onmonth }: { year: number; /** By day, as 2026-12-31. */ busy: Map<string, Busy>; onday: (d: Date) => void; onmonth: (d: Date) => void } = $props();

	const first = $derived(weekStartsOn(i18n.locale));
	const today = ymd(new Date());
	const months = $derived(
		Array.from({ length: 12 }, (_, m) => {
			const start = new Date(year, m, 1);
			const count = new Date(year, m + 1, 0).getDate();
			return { start, lead: (start.getDay() - first + 7) % 7, days: Array.from({ length: count }, (_, i) => new Date(year, m, i + 1)) };
		})
	);
	// Any week, for its days' names: 2023 began on a Sunday.
	const week = $derived(Array.from({ length: 7 }, (_, i) => new Date(2023, 0, 1 + first + i)));
	const fmt = (o: Intl.DateTimeFormatOptions, d: Date) => new Intl.DateTimeFormat(locale(), o).format(d);
	const full = (d: Date, b?: Busy) => fmt({ dateStyle: 'full' }, d) + (b ? ': ' + b.names.slice(0, 6).join(', ') + (b.names.length > 6 ? ' … ' + t('cal.more', { n: b.names.length - 6 }) : '') : '');
	const now = new Date();
	/** On a phone the months stand below each other: this one comes first. */
	const here = (m: Date) => (el: HTMLElement) => {
		if (m.getFullYear() === now.getFullYear() && m.getMonth() === now.getMonth()) el.scrollIntoView({ block: 'nearest' });
	};
</script>

<div class="cy" data-testid="cal-year">
	{#each months as m (+m.start)}
		<section class={['cy-month', { now: m.start.getFullYear() === now.getFullYear() && m.start.getMonth() === now.getMonth() }]} {@attach here(m.start)}>
			<button class="cy-name" onclick={() => onmonth(m.start)}>{fmt({ month: 'long' }, m.start)}</button>
			<div class="cy-grid">
				{#each week as d (+d)}<span class="cy-dow" aria-hidden="true">{fmt({ weekday: 'narrow' }, d)}</span>{/each}
				{#each m.days as d, i (+d)}
					{const b = $derived(busy.get(ymd(d)))}
					<button class={['cy-day', { today: ymd(d) === today }]} style:grid-column-start={i ? undefined : m.lead + 1} title={b ? full(d, b) : undefined} aria-label={full(d, b)} aria-current={ymd(d) === today ? 'date' : undefined} onclick={() => onday(d)}
						><b>{d.getDate()}</b><span class="cy-dots">{#each b?.colors.slice(0, 3) ?? [] as c (c)}<i style:background={c}></i>{/each}</span></button
					>
				{/each}
			</div>
		</section>
	{/each}
</div>

<style>
	.cy { flex: 1; min-height: 0; overflow: auto; display: grid; grid-template-columns: repeat(auto-fill, minmax(232px, 1fr)); gap: 8px; padding: 12px; align-content: start; }
	.cy-month { border-radius: 12px; padding: 8px 8px 10px; }
	.cy-name { border: 0; background: none; color: var(--text); font: inherit; font-weight: 650; font-size: 14.5px; padding: 4px 8px; border-radius: 8px; cursor: pointer; }
	.cy-name:hover { background: var(--surface-2); }
	.cy-month.now .cy-name { color: var(--accent-ink); }
	.cy-grid { display: grid; grid-template-columns: repeat(7, 1fr); justify-items: center; }
	.cy-dow { font-size: 10.5px; color: var(--text-3); padding: 4px 0; }
	.cy-day { width: 30px; height: 34px; border: 0; padding: 0; background: none; color: var(--text-2); font: inherit; font-size: 12.5px; border-radius: 9px; cursor: pointer; display: grid; justify-items: center; align-content: center; gap: 1px; }
	.cy-day:hover { background: var(--surface-2); color: var(--text); }
	.cy-day b { font-weight: 450; width: 22px; line-height: 22px; border-radius: 50%; text-align: center; }
	.cy-day.today b { background: var(--accent-fill); color: var(--accent-fg); font-weight: 650; }
	.cy-dots { display: flex; gap: 2px; height: 5px; }
	.cy-dots i { width: 5px; height: 5px; border-radius: 50%; }
	/* Too small for a finger to hit a day: a tap opens the month. */
	@container cal (max-width: 640px) {
		.cy { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 4px; padding: 8px; }
		.cy-month { position: relative; padding: 6px 4px 8px; }
		.cy-name::after { content: ''; position: absolute; inset: 0; }
		.cy-day { width: 100%; height: 26px; font-size: 11px; pointer-events: none; }
		.cy-day b { width: 19px; line-height: 19px; }
		.cy-dots { height: 4px; }
		.cy-dots i { width: 4px; height: 4px; }
	}
</style>
