<script lang="ts">
	// Booking pages, as Google Calendar's appointment schedules: times others
	// pick from by a link. Made, changed and switched off here.
	import { timeList } from './timelist';
	import { t } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import { ask } from './question.svelte';
	import { WORKDAYS, weekdayName } from './repeat';
	import type { MailStore } from './store.svelte';
	import type { BookingPage } from './types';
	import { weekStartsOn } from './util';
	import { i18n } from '@ternkit/tern';

	let { store }: { store: MailStore } = $props();
	const close = () => (store.ui.booking = false);
	// svelte-ignore state_referenced_locally
	void store.loadBookings();
	const here = Intl.DateTimeFormat().resolvedOptions().timeZone;
	const zones = [...new Set([here, ...(Intl.supportedValuesOf?.('timeZone') ?? [])])].sort();
	const cals = $derived(store.calendars.filter((c) => !c.shared && !store.accountById(c.account)?.shared));
	const calName = (id: string) => store.calendars.find((c) => c.id === id)?.name ?? '';

	let ed = $state<BookingPage | null>(null);
	let busy = $state(false);
	let error = $state('');

	// Hours count from Sunday; the list starts as weeks do here.
	const order = $derived(Array.from({ length: 7 }, (_, i) => (weekStartsOn(i18n.locale) + i) % 7));
	const nameOf = (d: number) => weekdayName((d + 6) % 7, 'long');
	const clock = (m: number) => (m >= 1440 ? '23:59' : `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`);
	const minutes = (v: string) => (v === '23:59' ? 1440 : Number(v.slice(0, 2)) * 60 + Number(v.slice(3, 5)));

	function fresh() {
		const { workStart = 9, workEnd = 17, workDays } = store.prefs;
		const worked = workDays?.length ? workDays : WORKDAYS;
		error = '';
		ed = {
			id: 0, slug: '', active: true, title: '', note: '', location: '', video: false, minutes: 30, buffer: 0, notice: 4, horizon: 30, zone: here,
			calendar: cals.find((c) => c.id === store.prefs.lastCalendar)?.id ?? cals[0]?.id ?? '',
			hours: Array.from({ length: 7 }, (_, d) => ({ on: worked.includes((d + 6) % 7), from: workStart * 60, to: workEnd * 60 }))
		};
	}
	async function attempt(fn: () => Promise<unknown>) {
		busy = true;
		error = '';
		try {
			await fn();
		} catch (e) {
			error = (e as Error).message;
		}
		busy = false;
	}
	function save(e: SubmitEvent) {
		e.preventDefault();
		void attempt(async () => {
			await store.saveBooking($state.snapshot(ed)!);
			ed = null;
		});
	}
	async function drop(b: BookingPage) {
		if (await ask(t('book.dropAsk', { x: b.title }), { yes: t('book.drop'), danger: true })) await attempt(() => store.dropBooking(b.id));
	}
	const options = (list: number[], now: number) => [...new Set([...list, now])].sort((a, b) => a - b);
	const hours = (n: number) => (n === 0 ? t('book.any') : n % 24 ? t('book.hours', { n }) : t('book.days', { n: n / 24 }));
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && !ed && close()} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), ed ? (ed = null) : close())}>
	<div class="help bk" role="dialog" aria-modal="true" {@attach modal} aria-label={t('book.title')} data-testid="booking">
		<div class="help-head"><h2>{ed ? (ed.id ? t('book.edit') : t('book.new')) : t('book.title')}</h2><button class="icon-btn" onclick={close} aria-label={t('cal.share.close')}><Icon name="x" /></button></div>
		{#if ed}
			<form class="bk-body" onsubmit={save}>
				<label>{t('book.name1')}<input bind:value={ed.title} required maxlength="100" placeholder={t('book.namePh')} {@attach (el) => el.focus()} /></label>
				<div class="bk-two">
					<label>{t('book.length')}<select bind:value={ed.minutes}>{#each options([15, 20, 30, 45, 60, 90, 120], ed.minutes) as n (n)}<option value={n}>{t('book.minutes', { n })}</option>{/each}</select></label>
					<label>{t('book.into')}<select bind:value={ed.calendar} required>{#each cals as c (c.id)}<option value={c.id}>{c.name} · {c.email}</option>{/each}</select></label>
				</div>
				<fieldset>
					<legend>{t('book.when')}</legend>
					{#each order as d (d)}
						{const h = $derived(ed.hours[d])}
						<div class="bk-day">
							<label class="bk-on"><input type="checkbox" bind:checked={h.on} />{nameOf(d)}</label>
							{#if h.on}
								<input type="time" required value={clock(h.from)} onchange={(e) => (h.from = minutes(e.currentTarget.value))} aria-label={t('book.from', { x: nameOf(d) })} {@attach timeList()} />
								<span aria-hidden="true">–</span>
								<input type="time" required value={clock(h.to)} onchange={(e) => (h.to = minutes(e.currentTarget.value))} aria-label={t('book.to', { x: nameOf(d) })} {@attach timeList(() => clock(h.from))} />
							{:else}<span class="bk-off">{t('book.unavailable')}</span>{/if}
						</div>
					{/each}
				</fieldset>
				<div class="bk-two">
					<label>{t('book.zone')}<select bind:value={ed.zone}>{#each zones.includes(ed.zone) ? zones : [ed.zone, ...zones] as z (z)}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}</select></label>
					<label>{t('book.buffer')}<select bind:value={ed.buffer}>{#each options([0, 5, 10, 15, 30, 60], ed.buffer) as n (n)}<option value={n}>{n ? t('book.minutes', { n }) : t('book.noBuffer')}</option>{/each}</select></label>
					<label>{t('book.notice')}<select bind:value={ed.notice}>{#each options([0, 1, 4, 24, 48, 168], ed.notice) as n (n)}<option value={n}>{hours(n)}</option>{/each}</select></label>
					<label>{t('book.horizon')}<select bind:value={ed.horizon}>{#each options([7, 14, 30, 60, 90], ed.horizon) as n (n)}<option value={n}>{t('book.days', { n })}</option>{/each}</select></label>
				</div>
				<label>{t('book.place')}<input bind:value={ed.location} maxlength="200" /></label>
				{#if store.calendars.find((c) => c.id === ed?.calendar)?.meetings}<label class="bk-on"><input type="checkbox" bind:checked={ed.video} />{t('book.video')}</label>{/if}
				<label>{t('book.about')}<textarea bind:value={ed.note} rows="3" maxlength="1000"></textarea></label>
				{#if error}<p class="bk-error" role="alert">{error}</p>{/if}
				<div class="bk-foot">
					<button type="button" class="btn" onclick={() => ((ed = null), (error = ''))}>{t('acc.box.cancel')}</button>
					<button class="btn primary" disabled={busy}>{t('book.save')}</button>
				</div>
			</form>
		{:else}
			<div class="bk-body">
				<p class="bk-hint">{t('book.hint')}</p>
				{#if store.bookings === null}
					<p class="bk-hint">{store.bookingsFailed || '…'}</p>
				{:else if store.bookings.length}
					<ul>
						{#each store.bookings as b (b.id)}
							<li class={{ off: !b.active }}>
								<div class="bk-what"><b>{b.title}</b><span>{t('book.minutes', { n: b.minutes })} · {b.active ? calName(b.calendar) || t('book.noCal') : t('book.closed')}</span></div>
								<div class="bk-tools">
									<button class="btn" disabled={!b.active} onclick={() => store.copyBooking(b)}><Icon name="link" size={16} />{t('book.copy')}</button>
									<a class={['tb', { dead: !b.active }]} href={b.active ? `/book/${b.slug}` : undefined} target="_blank" rel="noopener" title={t('book.open')} aria-label={t('book.open')}><Icon name="external" size={17} /></a>
									<button class="tb" onclick={() => ((error = ''), (ed = $state.snapshot(b)))} title={t('book.edit')} aria-label={t('book.edit')}><Icon name="edit" size={17} /></button>
									<button class="tb" onclick={() => drop(b)} title={t('book.drop')} aria-label={t('book.drop')}><Icon name="trash" size={17} /></button>
									<input type="checkbox" role="switch" checked={b.active} disabled={busy} onchange={(e) => { const active = e.currentTarget.checked; void attempt(() => store.saveBooking({ ...b, active })); }} aria-label={t('book.active', { x: b.title })} title={t('book.active', { x: b.title })} />
								</div>
							</li>
						{/each}
					</ul>
				{/if}
				{#if error}<p class="bk-error" role="alert">{error}</p>{/if}
				{#if cals.length}<button class="btn primary bk-new" onclick={fresh}>{t('book.new')}</button>{:else}<p class="bk-hint">{t('book.noCals')}</p>{/if}
			</div>
		{/if}
	</div>
</div>

<style>
	.modal-wrap { padding-top: 7vh; }
	.bk { width: min(600px, 100%); display: flex; flex-direction: column; max-height: 86vh; }
	.bk-body { padding: 16px 22px 20px; display: flex; flex-direction: column; gap: 14px; overflow-y: auto; min-height: 0; }
	.bk-hint, .bk-error { margin: 0; font-size: 13.5px; line-height: 1.45; color: var(--text-2); }
	.bk-error { color: var(--danger); }
	ul { list-style: none; margin: 0; padding: 0; }
	li { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 12px; padding: 10px 0; border-top: 1px solid var(--border); }
	.bk-what { flex: 1 1 180px; min-width: 0; display: grid; }
	.bk-what b, .bk-what span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.bk-what span { font-size: 13px; color: var(--text-2); }
	.off .bk-what b { color: var(--text-2); }
	.bk-tools { display: flex; align-items: center; gap: 4px; }
	.bk-tools .btn { display: inline-flex; align-items: center; gap: 6px; }
	.dead { pointer-events: none; color: var(--text-3); }
	.bk-tools input { width: 18px; height: 18px; margin-inline-start: 6px; accent-color: var(--accent); }
	.bk-new { align-self: flex-start; }
	label { display: grid; gap: 5px; font-size: 13px; font-weight: 600; min-width: 0; }
	input:not([type=checkbox]), select, textarea { box-sizing: border-box; width: 100%; min-height: 38px; padding: 7px 10px; font: inherit; font-size: 14px; font-weight: 400; color: var(--text); background: var(--surface); border: 1px solid var(--border); border-radius: 10px; resize: vertical; }
	.bk-two { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
	fieldset { border: 0; margin: 0; padding: 0; display: grid; gap: 4px; min-width: 0; }
	legend { padding: 0 0 5px; font-size: 13px; font-weight: 600; }
	.bk-day { display: flex; align-items: center; gap: 8px; min-height: 38px; }
	.bk-on { display: flex; align-items: center; gap: 8px; font-weight: 400; font-size: 14px; cursor: pointer; }
	.bk-on input { accent-color: var(--accent); width: 16px; height: 16px; margin: 0; }
	.bk-day .bk-on { flex: 1; }
	.bk-day input[type=time] { width: 134px; }
	.bk-off { color: var(--text-2); font-size: 14px; }
	.bk-foot { display: flex; justify-content: flex-end; gap: 8px; }
	@media (max-width: 560px) {
		.bk-body { padding: 14px 16px 18px; }
		.bk-two { grid-template-columns: minmax(0, 1fr); }
		.bk-day input[type=time] { width: 112px; padding-inline: 6px; }
	}
</style>
