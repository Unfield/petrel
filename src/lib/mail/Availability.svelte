<script lang="ts">
	// Share availability, as Outlook: free times from the calendar, picked
	// and put into the message as a list.
	import { t } from '@ternkit/tern';
	import { dayLabel, freeTimes, rangeLabel, type Free } from './availability';
	import { dayOff } from './holidays';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { BookingPage } from './types';
	import { locale } from './util';

	/** With a button of its own, or at the one given. */
	let { store, insert, button }: { store: MailStore; insert: (html: string) => void; button?: () => HTMLElement | undefined } = $props();

	let open = $state(false);
	let btn = $state<HTMLButtonElement>();
	let pop = $state<HTMLDivElement>();
	let days = $state<Free[][] | null>(null);
	let failed = $state(false);
	let min = $state(30);
	let events: Parameters<typeof freeTimes>[0] = [];
	const closed = (d: Date) => dayOff(store.prefs.holidays, d);
	const picked = $state<Record<string, boolean>>({});
	const key = (f: Free) => f.start.toISOString();

	export async function toggle() {
		if (open) return void (open = false);
		open = true;
		days = null;
		failed = false;
		for (const k of Object.keys(picked)) delete picked[k];
		void store.loadBookings();
		try {
			const now = new Date();
			events = await store.myEvents(now, new Date(now.getTime() + 15 * 86400000));
			days = freeTimes(events, now, 5, min, from, to, store.prefs.workDays, closed);
		} catch {
			failed = true;
		}
	}
	function setMin(m: number) {
		min = m;
		days = freeTimes(events, new Date(), 5, min, from, to, store.prefs.workDays, closed);
		for (const k of Object.keys(picked)) delete picked[k];
	}
	function add() {
		const loc = locale();
		const rows = (days ?? [])
			.map((d) => ({ day: d[0].start, times: d.filter((f) => picked[key(f)]) }))
			.filter((d) => d.times.length)
			.map((d) => `<li>${dayLabel(d.day, loc)}: ${d.times.map((f) => rangeLabel(f, loc)).join(', ')}</li>`);
		if (!rows.length) return;
		const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
		insert(`<div>${t('m.av.intro', { tz })}</div><ul>${rows.join('')}</ul><br>`);
		open = false;
	}
	const pages = $derived((store.bookings ?? []).filter((b) => b.active));
	const esc = (s: string) => s.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);
	function addPage(b: BookingPage) {
		insert(`<div>${t('book.offer')} <a href="${esc(store.bookingURL(b))}">${esc(b.title)}</a></div><br>`);
		open = false;
	}
	const from = $derived(store.prefs.workStart ?? 9);
	const to = $derived(store.prefs.workEnd ?? 17);
	const count = $derived(Object.values(picked).filter(Boolean).length);

	$effect(() => {
		const b = btn ?? button?.();
		if (!open || !pop || !b) return;
		const p = pop;
		p.showPopover?.();
		const place = () => {
			const r = b.getBoundingClientRect();
			p.style.maxHeight = `${Math.max(200, r.top - 16)}px`;
			const w = p.offsetWidth, h = p.offsetHeight;
			p.style.left = `${Math.round(Math.max(8, Math.min(r.left, innerWidth - w - 8)))}px`;
			p.style.top = `${Math.round(Math.max(8, r.top - h - 8))}px`;
		};
		place();
		const ro = new ResizeObserver(place);
		ro.observe(p);
		const away = (e: MouseEvent) => !p.contains(e.target as Node) && !b.contains(e.target as Node) && (open = false);
		const esc = (e: KeyboardEvent) => e.key === 'Escape' && (open = false);
		addEventListener('resize', place);
		addEventListener('mousedown', away, true);
		addEventListener('keydown', esc);
		return () => {
			ro.disconnect();
			removeEventListener('resize', place);
			removeEventListener('mousedown', away, true);
			removeEventListener('keydown', esc);
			if (p.isConnected) p.hidePopover?.();
		};
	});
</script>

{#if !button}<button class={['tb', { on: open }]} bind:this={btn} onmousedown={(e) => e.preventDefault()} onclick={toggle} title={t('m.av.title')} aria-label={t('m.av.title')} aria-expanded={open} data-testid="availability"><Icon name="calendar" size={17} /></button>{/if}
{#if open}
	<div class="pop av-pop" bind:this={pop} popover="manual" role="dialog" aria-label={t('m.av.title')} tabindex="-1" data-testid="availability-pop">
		<div class="av-head">
			<span class="pop-title">{t('m.av.title')}</span>
			<div class="av-len" role="group" aria-label={t('m.av.length')}>
				{#each [30, 60] as m (m)}
					<button class={{ on: min === m }} aria-pressed={min === m} onclick={() => setMin(m)}>{t('m.av.min', { n: m })}</button>
				{/each}
			</div>
		</div>
		{#if failed}
			<div class="av-empty">{t('m.av.failed')}</div>
		{:else if days === null}
			<div class="av-empty">…</div>
		{:else if !days.length}
			<div class="av-empty">{t('m.av.none', { from, to })}</div>
		{:else}
			{#each days as d (d[0].start.toISOString())}
				<div class="av-day">{dayLabel(d[0].start, locale())}</div>
				<div class="av-times">
					{#each d as f (key(f))}
						<button class={['av-chip', { on: picked[key(f)] }]} aria-pressed={!!picked[key(f)]} onclick={() => (picked[key(f)] = !picked[key(f)])}>{rangeLabel(f, locale())}</button>
					{/each}
				</div>
			{/each}
		{/if}
		<div class="av-foot">
			<span class="av-hint">{t('m.av.hint')}</span>
			<button class="btn primary" disabled={!count} onclick={add} data-testid="availability-insert">{t('m.av.insert')}</button>
		</div>
		{#if pages.length}
			<div class="av-pages">
				<span class="av-hint">{t('book.orLink')}</span>
				{#each pages as b (b.id)}<button class="av-page" onclick={() => addPage(b)}><Icon name="link" size={15} /><span>{b.title}</span></button>{/each}
			</div>
		{/if}
	</div>
{/if}

<style>
	.pop.av-pop { position: fixed; inset: auto; margin: 0; width: 340px; min-width: 0; color: inherit; overflow-y: auto; padding: 10px 12px; }
	.av-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 2px; }
	.av-head .pop-title { padding: 0; margin: 0; }
	.av-len { display: flex; gap: 2px; background: var(--surface-2); border-radius: 8px; padding: 2px; }
	.av-len button { border: 0; background: none; font: inherit; font-size: 12px; padding: 3px 9px; border-radius: 6px; color: var(--text-2); cursor: pointer; }
	.av-len button.on { background: var(--surface); color: var(--text); box-shadow: 0 1px 2px rgb(0 0 0 / 0.12); }
	.av-day { font-size: 12px; font-weight: 600; margin: 12px 0 6px; color: var(--text-3); }
	.av-times { display: flex; flex-wrap: wrap; gap: 6px; }
	.av-chip { border: 1px solid var(--border); background: none; color: var(--text); font: inherit; font-size: 13px; border-radius: 999px; padding: 4px 11px; cursor: pointer; font-variant-numeric: tabular-nums; }
	.av-chip:hover { background: var(--surface-2); }
	.av-chip.on { background: var(--accent-fill); border-color: var(--accent); color: var(--accent-fg); }
	.av-empty { padding: 12px 0; color: var(--text-3); font-size: 13px; }
	.av-pages { display: grid; justify-items: start; gap: 2px; margin-top: 12px; padding-top: 10px; border-top: 1px solid var(--border); }
	.av-page { display: flex; align-items: center; gap: 8px; width: 100%; min-width: 0; min-height: 34px; padding: 4px 8px; margin-inline: -8px; border: 0; border-radius: 8px; background: none; font: inherit; font-size: 13.5px; cursor: pointer; text-align: start; }
	.av-page:hover { background: var(--surface-2); }
	.av-page span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.av-foot { display: flex; align-items: center; gap: 8px; margin-top: 14px; }
	.av-hint { flex: 1; font-size: 12px; color: var(--text-3); }
</style>
