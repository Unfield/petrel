<script lang="ts">
	// A small month in the sidebar, to go to a day of the calendar. Days with
	// something on them have a dot, holidays are red.
	import { i18n, t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import { holidaysOn } from './holidays';
	import type { MailStore } from './store.svelte';
	import type { CalEvent } from './types';
	import { holidayName, locale, weekStartsOn, ymd } from './util';

	let { store }: { store: MailStore } = $props();
	const first = $derived(weekStartsOn(i18n.locale));
	// The month shown: follows the calendar, and pages on its own.
	let page = $derived(new Date(store.calDate.getFullYear(), store.calDate.getMonth(), 1));
	const days = $derived.by(() => {
		const lead = (page.getDay() - first + 7) % 7;
		return Array.from({ length: 42 }, (_, i) => new Date(page.getFullYear(), page.getMonth(), 1 - lead + i));
	});
	let events = $state.raw<CalEvent[]>([]);
	$effect(() => {
		void store.calendarTurn, store.eventsChanged;
		const from = days[0], to = new Date(from.getFullYear(), from.getMonth(), from.getDate() + 42);
		if (!store.calendars.length) return;
		let stale = false;
		// Paging on asks for the month one stays at.
		const h = setTimeout(() => store.loadEvents(from, to).then((l) => stale || (events = l.filter((e) => !e.place)), () => {}), 250);
		return () => ((stale = true), clearTimeout(h));
	});
	/** How many events each day has. */
	const busy = $derived.by(() => {
		const out = new Map<string, number>();
		for (const e of events) {
			if (e.cancelled || store.hiddenCalendars.has(e.calendar) || store.isRemoved(e) || e.attendees?.some((a) => a.status === 'DECLINED' && store.isMe(a.email))) continue;
			const end = new Date(e.end), first = days[0], last = days[41];
			let d = new Date(Math.max(+new Date(e.start), +first));
			d = new Date(d.getFullYear(), d.getMonth(), d.getDate());
			do {
				out.set(ymd(d), (out.get(ymd(d)) ?? 0) + 1);
				d = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1);
			} while (d < end && d <= last);
		}
		return out;
	});
	const holiday = (d: Date) => (store.hiddenCalendars.has('holidays') ? '' : holidaysOn(store.prefs.holidays, d).map(holidayName).join(', '));
	const same = (a: Date, b: Date) => a.toDateString() === b.toDateString();
	const now = new Date();
	const turn = (n: number) => (page = new Date(page.getFullYear(), page.getMonth() + n, 1));
	function pick(d: Date) {
		store.calDate = d;
		store.ui.drawer = false;
	}
</script>

<div class="mini" data-testid="mini-month">
	<div class="mini-head">
		<b>{new Intl.DateTimeFormat(locale(), { month: 'long', year: 'numeric' }).format(page)}</b>
		<button onclick={() => turn(-1)} aria-label={t('cal.prev')}><Icon name="left" size={15} /></button>
		<button onclick={() => turn(1)} aria-label={t('cal.next')}><Icon name="right" size={15} /></button>
	</div>
	<div class="mini-grid">
		{#each days.slice(0, 7) as d (+d)}<span class="dw">{new Intl.DateTimeFormat(locale(), { weekday: 'narrow' }).format(d)}</span>{/each}
		{#each days as d (+d)}
			{const n = $derived(busy.get(ymd(d)) ?? 0)}
			{const off = $derived(holiday(d))}
			<button
				class={{ off, busy: n, other: d.getMonth() !== page.getMonth(), today: same(d, now), on: same(d, store.calDate) }}
				title={off || undefined}
				aria-label={[new Intl.DateTimeFormat(locale(), { dateStyle: 'full' }).format(d), off, n ? t('cal.count', { n }) : ''].filter(Boolean).join(', ')}
				aria-current={same(d, now) ? 'date' : undefined}
				data-day={+d}
				onclick={() => pick(d)}>{d.getDate()}</button
			>
		{/each}
	</div>
</div>

<style>
	.mini { padding: 8px 8px 10px; }
	.mini-head { display: flex; align-items: center; padding-inline-start: 7px; font-size: 13px; margin-bottom: 4px; }
	.mini-head b { flex: 1; font-weight: 620; }
	.mini-head button { width: 28px; height: 28px; }
	.mini-grid { display: grid; grid-template-columns: repeat(7, 1fr); justify-items: center; }
	.dw { font-size: 10.5px; color: var(--text-3); padding: 3px 0; }
	button { border: 0; background: none; color: var(--text); font: inherit; font-size: 12px; width: 28px; height: 28px; border-radius: 50%; cursor: pointer; display: grid; place-items: center; padding: 0; }
	.mini-grid button { position: relative; }
	.busy::after { content: ''; position: absolute; bottom: 3px; width: 4px; height: 4px; border-radius: 50%; background: var(--accent-ink); }
	.busy.today::after { background: currentColor; }
	.busy.other::after { background: var(--text-3); }
	button:hover { background: var(--surface-3); }
	.off { color: var(--danger); }
	.other { color: var(--text-3); }
	.on { background: var(--accent-soft); color: var(--accent-ink); font-weight: 650; }
	.today { background: var(--accent-fill); color: var(--accent-fg); font-weight: 650; }
</style>
