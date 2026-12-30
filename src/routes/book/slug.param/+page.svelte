<script lang="ts">
	// A booking page: a day, a time, a name, and it is in the owner's
	// calendar. Times show in the visitor's own time zone.
	import { onMount } from 'svelte';
	import { i18n, t } from '@ternkit/tern';
	import { Alert, Button } from '@ternkit/tern/ui';
	import { brand } from '$lib/brand.svelte';
	import Icon from '$lib/mail/Icon.svelte';
	import { locale, weekStartsOn } from '$lib/mail/util';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	// The server doesn't know the visitor's zone: the page's, until then.
	let picked = $state('');
	const zone = $derived(picked || data.zone);
	let zones = $state.raw<string[]>([]);
	onMount(() => {
		picked = Intl.DateTimeFormat().resolvedOptions().timeZone || data.zone;
		zones = [...new Set([picked, data.zone, ...(Intl.supportedValuesOf?.('timeZone') ?? [])])].sort();
	});

	let gone = $state.raw<string[]>([]); // taken since the page came
	const slots = $derived(data.slots.filter((s) => !gone.includes(s)));
	const days = $derived.by(() => {
		const day = new Intl.DateTimeFormat('en-CA', { timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit' });
		const map = new Map<string, string[]>();
		for (const s of slots) {
			const k = day.format(new Date(s));
			map.set(k, [...(map.get(k) ?? []), s]);
		}
		return map;
	});
	// Days are dates without a time: noon UTC, shown in UTC.
	const date = (k: string) => new Date(k + 'T12:00:00Z');
	const key = (d: Date) => d.toISOString().slice(0, 10);
	const fmt = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(locale(), o);

	let chosen = $state('');
	const day = $derived(days.has(chosen) ? chosen : ([...days.keys()][0] ?? ''));
	let turned = $state('');
	const month = $derived(turned || (day || key(new Date())).slice(0, 7));
	const months = $derived([...new Set([...days.keys()].map((k) => k.slice(0, 7)))]);
	const first = $derived(weekStartsOn(i18n.locale));
	const grid = $derived.by(() => {
		const d = date(month + '-01');
		const lead = (d.getUTCDay() - first + 7) % 7;
		const count = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 0)).getUTCDate();
		return { lead, days: Array.from({ length: count }, (_, i) => `${month}-${String(i + 1).padStart(2, '0')}`) };
	});
	const weekdays = $derived(Array.from({ length: 7 }, (_, i) => fmt({ weekday: 'short', timeZone: 'UTC' }).format(new Date(Date.UTC(2027, 0, 3 + first + i)))));
	function turn(by: number) {
		const d = date(month + '-01');
		turned = key(new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + by, 1, 12))).slice(0, 7);
	}

	const time = (s: string | number) => fmt({ hour: 'numeric', minute: '2-digit', timeZone: zone }).format(new Date(s));
	const when = (s: string, end: string | number = +new Date(s) + data.minutes * 60000) => `${fmt({ weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: zone }).format(new Date(s))}, ${time(s)}–${time(end)}`;

	let slot = $state('');
	let busy = $state(false);
	let error = $state('');
	let done = $state.raw<{ start: string; invited: boolean; email: string; token: string; what: 'done' | 'moved' | 'off' } | null>(null);
	// Come by the link of a booking: that first, times only to move it.
	const mine = $derived(data.booking);
	let moving = $state(false);
	let sure = $state(false);

	async function send(path: string, body: unknown) {
		const res = await fetch(path, { method: 'POST', headers: { accept: 'application/json', 'content-type': 'application/json' }, body: JSON.stringify(body) });
		return { res, out: await res.json().catch(() => ({})) };
	}
	async function change(cancel: boolean) {
		busy = true;
		error = '';
		try {
			const { res, out } = await send('/api/book/change', { slug: data.slug, token: mine!.token, zone, ...(cancel ? { cancel } : { start: slot }) });
			if (res.ok) done = { ...out, email: mine!.email, what: cancel ? 'off' : 'moved' };
			else {
				error = out.message || t('book.failed');
				if (res.status === 409 && !cancel) {
					gone = [...gone, slot];
					slot = '';
				}
			}
		} catch {
			error = t('book.failed');
		}
		busy = false;
	}
	// A page of its own, not this one with what it holds.
	const visit = (e: MouseEvent) => (e.preventDefault(), (location.href = (e.currentTarget as HTMLAnchorElement).href));

	async function book(e: SubmitEvent) {
		e.preventDefault();
		const f = new FormData(e.currentTarget as HTMLFormElement);
		const email = String(f.get('email')).trim();
		busy = true;
		error = '';
		try {
			const { res, out } = await send('/api/book', { slug: data.slug, start: slot, name: f.get('name'), email, note: f.get('note'), zone });
			if (!res.ok) {
				error = out.message || t('book.failed');
				if (res.status === 409) {
					gone = [...gone, slot];
					slot = '';
				}
			} else done = { ...out, email, what: 'done' };
		} catch {
			error = t('book.failed');
		}
		busy = false;
	}
	const focus = (el: HTMLElement) => el.focus();
</script>

<svelte:head>
	<title>{data.title} · {brand.name}</title>
	<meta name="robots" content="noindex" />
</svelte:head>

<main>
	<div class="card">
		<header>
			{#if data.owner}<span class="owner">{data.owner}</span>{/if}
			<h1>{data.title}</h1>
			<ul>
				<li><Icon name="clock" size={17} />{t('book.minutes', { n: data.minutes })}</li>
				{#if data.video}<li><Icon name="video" size={17} />{t('cal.videoCall')}</li>{/if}
				{#if data.location}<li><Icon name="pin" size={17} />{data.location}</li>{/if}
			</ul>
			{#if data.note}<p class="note">{data.note}</p>{/if}
		</header>

		{#if done}
			<section class="done" role="status" data-testid="booked">
				<span class="tick"><Icon name="check" size={26} /></span>
				<h2 tabindex="-1" {@attach focus}>{t(`book.${done.what}`)}</h2>
				{#if done.what === 'off'}
					<p class="hint">{t('book.offNote')}</p>
					<a href="/book/{data.slug}" onclick={visit}>{t('book.again')}</a>
				{:else}
					<p><b>{when(done.start)}</b><br /><span class="zone">{zone}</span></p>
					<p class="hint">{done.invited ? t('book.invited', { x: done.email }) : t('book.notInvited')}</p>
					<a href="/book/{data.slug}?booking={done.token}" onclick={visit}>{t('book.change')}</a>
				{/if}
			</section>
		{:else if mine?.gone}
			<section class="done" role="status">
				<h2>{t('book.goneTitle')}</h2>
				<p class="hint">{t('book.goneNote')}</p>
				<a href="/book/{data.slug}" onclick={visit}>{t('book.again')}</a>
			</section>
		{:else if mine && !moving}
			<section class="mine" data-testid="mine">
				<h2>{t('book.yours')}</h2>
				<p class="at"><b>{when(mine.start, mine.end)}</b><br /><span class="zone">{zone}</span></p>
				{#if error}<Alert tone="danger" live>{error}</Alert>{/if}
				{#if mine.past}
					<p class="hint">{t('book.past')}</p>
				{:else if sure}
					<p>{t('book.sure', { x: data.owner || data.title })}</p>
					<div class="acts"><Button variant="danger" disabled={busy} onclick={() => change(true)}>{t('book.cancelYes')}</Button><Button variant="secondary" disabled={busy} onclick={() => (sure = false)}>{t('book.keep')}</Button></div>
				{:else}
					<div class="acts">{#if data.slots.length}<Button onclick={() => ((moving = true), (error = ''))}>{t('book.move')}</Button>{/if}<Button variant="secondary" onclick={() => (sure = true)}>{t('book.cancel')}</Button></div>
				{/if}
			</section>
		{:else if slot && mine}
			<section class="who">
				<button class="back" onclick={() => ((slot = ''), (error = ''))}><Icon name="left" size={17} />{t('book.back')}</button>
				<p class="at"><s>{when(mine.start, mine.end)}</s><br /><b>{when(slot)}</b><br /><span class="zone">{zone}</span></p>
				{#if error}<Alert tone="danger" live>{error}</Alert>{/if}
				<Button disabled={busy} onclick={() => change(false)}>{t('book.moveHere')}</Button>
			</section>
		{:else if slot}
			<section class="who">
				<button class="back" onclick={() => ((slot = ''), (error = ''))}><Icon name="left" size={17} />{t('book.back')}</button>
				<p class="at"><b>{when(slot)}</b><br /><span class="zone">{zone}</span></p>
				<form onsubmit={book}>
					<label>{t('book.name')}<input name="name" required maxlength="100" autocomplete="name" {@attach focus} /></label>
					<label>{t('book.email')}<input name="email" type="email" required maxlength="254" autocomplete="email" /></label>
					<label>{t('book.note')}<textarea name="note" rows="3" maxlength="1000"></textarea></label>
					{#if error}<Alert tone="danger" live>{error}</Alert>{/if}
					<Button type="submit" disabled={busy}>{busy ? t('book.booking') : t('book.book')}</Button>
				</form>
			</section>
		{:else}
			<section class="pick">
				{#if mine}<div class="wide"><button class="back" onclick={() => ((moving = false), (error = ''))}><Icon name="left" size={17} />{t('book.yours')}</button></div>{/if}
				{#if error}<div class="wide"><Alert tone="danger" live>{error}</Alert></div>{/if}
				{#if data.failed}
					<p class="empty" role="status">{t('book.away')}</p>
				{:else if !slots.length}
					<p class="empty" role="status">{t('book.none')}</p>
				{:else}
					<div class="month">
						<div class="month-head">
							<h2 aria-live="polite">{fmt({ month: 'long', year: 'numeric', timeZone: 'UTC' }).format(date(month + '-01'))}</h2>
							<button onclick={() => turn(-1)} disabled={month <= months[0]} aria-label={t('book.before')}><Icon name="left" size={18} /></button>
							<button onclick={() => turn(1)} disabled={month >= months[months.length - 1]} aria-label={t('book.after')}><Icon name="right" size={18} /></button>
						</div>
						<div class="days">
							{#each weekdays as w (w)}<span class="wd" aria-hidden="true">{w}</span>{/each}
							{#each grid.days as k, i (k)}
								<button
									class={{ on: k === day }}
									style:grid-column-start={i ? undefined : grid.lead + 1}
									disabled={!days.has(k)}
									aria-pressed={k === day}
									aria-label={fmt({ weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' }).format(date(k))}
									onclick={() => ((chosen = k), (error = ''))}>{i + 1}</button
								>
							{/each}
						</div>
					</div>
					<div class="times">
						<h2>{fmt({ weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' }).format(date(day))}</h2>
						<div class="slots" data-testid="slots">
							{#each days.get(day) ?? [] as s (s)}<button onclick={() => ((slot = s), (error = ''))}>{time(s)}</button>{/each}
						</div>
					</div>
					<label class="zones"><Icon name="globe" size={16} /><span>{t('book.zone')}</span>
						<select bind:value={() => zone, (z) => (picked = z)}>{#each zones.length ? zones : [zone] as z (z)}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}</select>
					</label>
				{/if}
			</section>
		{/if}
	</div>
</main>

<style>
	main { box-sizing: border-box; min-height: 100vh; padding: clamp(0rem, 6vw, 4.5rem) clamp(0rem, 4vw, 2rem); display: grid; justify-items: center; align-content: start; }
	.card { box-sizing: border-box; width: min(100%, 58rem); display: grid; grid-template-columns: 17rem minmax(0, 1fr); background: var(--tern-surface); border: 1px solid var(--tern-border); border-radius: 18px; overflow: hidden; }
	header, section { padding: 1.75rem; min-width: 0; }
	header { border-inline-end: 1px solid var(--tern-border); }
	h1 { margin: 0.25rem 0 1rem; font-size: 1.5rem; line-height: 1.25; letter-spacing: -0.02em; overflow-wrap: anywhere; }
	h2 { margin: 0; font-size: 1rem; }
	.owner, .zone, .hint { color: var(--tern-muted); }
	header ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.6rem; }
	header li { display: flex; gap: 0.6rem; align-items: center; color: var(--tern-muted); overflow-wrap: anywhere; min-width: 0; }
	.note { margin: 1.25rem 0 0; white-space: pre-line; line-height: 1.5; overflow-wrap: anywhere; }
	.pick { display: grid; grid-template-columns: minmax(0, 1.35fr) minmax(0, 1fr); gap: 1.25rem 2rem; align-content: start; min-height: 24rem; }
	.wide, .empty, .zones { grid-column: 1 / -1; }
	.empty { margin: 0; align-self: center; text-align: center; color: var(--tern-muted); }
	.month-head { display: flex; align-items: center; gap: 0.25rem; margin-bottom: 0.75rem; }
	.month-head h2 { flex: 1; }
	button { font: inherit; color: inherit; cursor: pointer; }
	.month-head button { display: grid; place-items: center; width: 2.25rem; height: 2.25rem; border: 0; border-radius: 50%; background: none; }
	.month-head button:hover:not(:disabled) { background: var(--tern-surface-2); }
	button:disabled { cursor: default; color: var(--tern-muted); }
	.month-head button:disabled { visibility: hidden; }
	.days { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 0.25rem; justify-items: center; }
	.wd { font-size: 0.78rem; color: var(--tern-muted); padding-block: 0.35rem; }
	.days button { width: min(100%, 2.6rem); aspect-ratio: 1; padding: 0; border: 0; border-radius: 50%; background: none; font-variant-numeric: tabular-nums; }
	.days button:not(:disabled) { background: var(--tern-accent-soft); color: var(--tern-accent-hover); font-weight: 650; }
	.days button:hover:not(:disabled) { outline: 2px solid var(--tern-accent); }
	.days button.on:not(:disabled) { background: var(--tern-accent); color: var(--tern-accent-fg); }
	button:focus-visible, .zones select:focus-visible { outline: 2px solid var(--tern-ring); outline-offset: 2px; }
	.times h2 { min-height: 2.25rem; display: flex; align-items: center; margin-bottom: 0.75rem; }
	.slots { display: grid; gap: 0.5rem; max-height: 19rem; overflow-y: auto; padding: 2px; }
	.slots button { min-height: 2.75rem; border: 1px solid var(--tern-border-strong); border-radius: 10px; background: none; color: var(--tern-accent-hover); font-weight: 600; font-variant-numeric: tabular-nums; }
	.slots button:hover { border-color: var(--tern-accent); background: var(--tern-accent-soft); }
	.zones { display: flex; align-items: center; gap: 0.5rem; color: var(--tern-muted); font-size: 0.875rem; padding-top: 1rem; border-top: 1px solid var(--tern-border); }
	.zones select { min-width: 0; font: inherit; color: var(--tern-fg); background: var(--tern-surface); border: 1px solid var(--tern-border); border-radius: 8px; min-height: 2.25rem; padding-inline: 0.5rem; }
	.back { display: inline-flex; align-items: center; gap: 0.35rem; margin: -0.35rem 0 1rem -0.5rem; padding: 0.35rem 0.6rem 0.35rem 0.4rem; border: 0; border-radius: 8px; background: none; color: var(--tern-muted); }
	.back:hover { background: var(--tern-surface-2); color: var(--tern-fg); }
	.at { margin: 0 0 1.25rem; line-height: 1.5; }
	form { display: grid; gap: 1rem; max-width: 28rem; }
	form label { display: grid; gap: 0.375rem; font-weight: 550; font-size: 0.9rem; }
	input, textarea { box-sizing: border-box; width: 100%; min-height: 2.75rem; padding: 0.6rem 0.75rem; font: inherit; font-size: 1rem; font-weight: 400; border: 1px solid var(--tern-border-strong); border-radius: 10px; background: var(--tern-surface); color: var(--tern-fg); resize: vertical; }
	input:focus, textarea:focus { outline: 2px solid var(--tern-ring); outline-offset: 1px; }
	.done { display: grid; justify-items: center; align-content: center; text-align: center; min-height: 20rem; gap: 0.75rem; }
	.done h2 { font-size: 1.35rem; outline: none; }
	.done p { margin: 0; line-height: 1.5; overflow-wrap: anywhere; }
	.mine h2 { font-size: 1.2rem; margin-bottom: 0.75rem; }
	.acts { display: flex; flex-wrap: wrap; gap: 0.6rem; margin-top: 1rem; }
	.wide .back { margin-bottom: 0; }
	s { color: var(--tern-muted); }
	.done a { color: var(--tern-accent-hover); font-weight: 600; padding: 0.4rem; }
	.tick { display: grid; place-items: center; width: 3.25rem; height: 3.25rem; border-radius: 50%; background: var(--tern-accent-soft); color: var(--tern-accent); }
	@media (max-width: 820px) {
		.card { grid-template-columns: minmax(0, 1fr); }
		header { border-inline-end: 0; border-bottom: 1px solid var(--tern-border); }
	}
	@media (max-width: 560px) {
		main { padding: 0; }
		.card { border: 0; border-radius: 0; min-height: 100vh; align-content: start; }
		header, section { padding: 1.25rem; }
		.pick { grid-template-columns: minmax(0, 1fr); }
		.days button { width: 2.75rem; }
		.slots { grid-template-columns: repeat(3, minmax(0, 1fr)); max-height: none; }
	}
</style>
