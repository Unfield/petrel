<script lang="ts">
	// The calendar on paper: the shown days with everything on them, not
	// only what fits the screen. It's on the page while the browser prints.
	import { t } from '@ternkit/tern';
	import type { CalEvent, Contact, Task } from './types';
	import { locale } from './util';
	import { weekNumber } from './repeat';

	type Day = { d: Date; events: CalEvent[]; tasks: Task[]; birthdays: { c: Contact; age?: number }[]; holidays: string[] };
	let { title, days, columns, month, weeks }: { title: string; days: Day[]; columns: number; month?: number; weeks: boolean } = $props();

	const fmt = (o: Intl.DateTimeFormatOptions, d: Date) => new Intl.DateTimeFormat(locale(), o).format(d);
	const time = (s: string) => fmt({ hour: 'numeric', minute: '2-digit' }, new Date(s));
	const rows = $derived(Array.from({ length: Math.ceil(days.length / columns) }, (_, i) => days.slice(i * columns, (i + 1) * columns)).filter((r) => month === undefined || r.some((x) => x.d.getMonth() === month)));
	const listed = $derived(days.filter((x) => days.length === 1 || x.events.length || x.tasks.length || x.birthdays.length || x.holidays.length));
	/** Beside the app, which paper leaves out. */
	const outside = (el: HTMLElement) => {
		document.body.append(el);
		return () => el.remove();
	};
</script>

{#snippet things(x: Day, wide: boolean)}
	{#each x.holidays as h (h)}<p><b>{h}</b></p>{/each}
	{#each x.birthdays as b (b.c.email)}<p>🎂 {b.age ? t('cal.turns', { name: b.c.name || b.c.email, n: b.age }) : b.c.name || b.c.email}</p>{/each}
	{#each x.events as e (e.id + e.start)}<p class="ev-p" style:--c={e.color}><span>{e.allDay ? (wide ? t('cal.allDay') : '') : wide ? `${time(e.start)} – ${time(e.end)}` : time(e.start)}</span> <b>{e.title || t('cal.untitled')}</b>{#if e.location} <small>{e.location}</small>{/if}</p>{/each}
	{#each x.tasks as k (k.id)}<p>{k.done ? '☑' : '☐'} {k.title}</p>{/each}
{/snippet}

<div class={['cal-print', { grid: columns > 1 }]} {@attach outside}>
	<h1>{title}</h1>
	{#if columns > 1}
		<table>
			<thead><tr>{#each days.slice(0, columns) as x (+x.d)}<th>{fmt({ weekday: 'long' }, x.d)}</th>{/each}</tr></thead>
			<tbody>
				{#each rows as row (+row[0].d)}
					<tr class={{ tall: rows.length === 1 }}>
						{#each row as x, i (+x.d)}
							<td class={{ other: month !== undefined && x.d.getMonth() !== month }}><div class="n">{x.d.getDate()}{#if weeks && i === 0}<i>{t('cal.weekShort', { n: weekNumber(x.d) })}</i>{/if}</div>{@render things(x, false)}</td>
						{/each}
					</tr>
				{/each}
			</tbody>
		</table>
	{:else}
		{#each listed as x (+x.d)}
			<section>{#if days.length > 1}<h2>{fmt({ weekday: 'long', day: 'numeric', month: 'long' }, x.d)}</h2>{/if}{@render things(x, true)}</section>
		{:else}<p>{t('cal.nothing')}</p>{/each}
	{/if}
</div>

<style>
	.cal-print { display: none; }
	@page { margin: 12mm; }
	@page wide { size: landscape; margin: 10mm; }
	@media print {
		:global(html:has(.cal-print)), :global(body:has(.cal-print)) { background: #fff !important; height: auto !important; overflow: visible !important; }
		:global(body:has(.cal-print) > :not(.cal-print)) { display: none !important; }
		.cal-print { display: block; color: #111; font: 10pt/1.35 ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif; print-color-adjust: exact; -webkit-print-color-adjust: exact; }
		.grid { page: wide; font-size: 8.5pt; }
		h1 { font-size: 15pt; margin: 0 0 4mm; }
		h2 { font-size: 11pt; margin: 0 0 1mm; }
		table { width: 100%; border-collapse: collapse; table-layout: fixed; }
		th { text-align: start; font-size: 8pt; font-weight: 600; color: #555; padding: 1mm; }
		td { border: .3mm solid #bbb; vertical-align: top; padding: 1mm; height: 24mm; overflow-wrap: anywhere; }
		.tall td { height: 150mm; }
		td.other { color: #777; background: #f6f6f6; }
		tr, section { break-inside: avoid; }
		.n { display: flex; justify-content: space-between; font-weight: 700; margin-bottom: .5mm; }
		.n i { font-style: normal; font-weight: 400; color: #777; font-size: 7pt; }
		p { margin: 0 0 .8mm; }
		.ev-p { border-inline-start: .8mm solid var(--c); padding-inline-start: 1mm; }
		.ev-p span { color: #555; }
		small { color: #555; font-size: .92em; }
		section { margin-bottom: 4mm; }
		section .ev-p { display: grid; grid-template-columns: 38mm minmax(0, 1fr) auto; gap: 3mm; }
	}
</style>
