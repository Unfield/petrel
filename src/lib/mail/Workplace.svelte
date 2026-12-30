<script lang="ts">
	// Where I work on which days, as Google's working location: the office, at
	// home or anywhere else, for the days picked or every week from then on.
	import { t } from '@ternkit/tern';
	import { untrack } from 'svelte';
	import { anchored } from './anchored';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { CalEvent, WorkPlace } from './types';
	import { WORK_ICONS } from './workplace';
	import { locale, ymd } from './util';

	let { store, days, day, places, at, onclose }: { store: MailStore; days: Date[]; /** The one it was opened for. */ day: Date; places: Map<string, CalEvent>; at: HTMLElement; onclose: () => void } = $props();

	let on = $state(untrack(() => [ymd(day)]));
	let weekly = $state(false);
	const chosen = $derived(days.filter((d) => on.includes(ymd(d))));
	const now = $derived(chosen.map((d) => places.get(ymd(d))));
	/** The one place of all days picked. */
	const same = $derived.by(() => {
		const [first] = now;
		return first && now.every((e) => e?.place === first.place && e?.title === first.title) ? first : undefined;
	});
	let other = $state(untrack(() => { const e = places.get(ymd(day)); return (e?.place === 'other' && e.title) || ''; }));
	const fmt = (o: Intl.DateTimeFormatOptions, d: Date) => new Intl.DateTimeFormat(locale(), o).format(d);

	function toggle(d: Date) {
		const k = ymd(d);
		const next = on.includes(k) ? on.filter((x) => x !== k) : [...on, k];
		if (next.length) on = next; // one stays, or it would be about nothing
	}
	function set(place: WorkPlace, title: string) {
		const list = chosen.map((d) => ({ day: d, was: places.get(ymd(d)) }));
		const every = weekly;
		onclose();
		void store.setWorkplace(list, place, title, every);
	}
	function remove() {
		const list = now.filter((e) => !!e);
		const every = weekly;
		onclose();
		store.removeEvents(list.map((e) => ({ id: e.id, occurrence: e.occurrence, scope: e.occurrence ? (every ? 'following' : 'this') : '' })), t('cal.wp.removed'));
	}
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="pop workplace" popover="manual" role="dialog" tabindex="-1" aria-label={t('cal.wp.title')} onkeydown={(e) => e.stopPropagation()} {@attach (el) => untrack(() => anchored(() => at, onclose, false, true)(el))} {@attach (el) => untrack(() => el.querySelector<HTMLElement>('[data-place]')?.focus())} data-testid="workplace">
	<div class="pop-title">{t('cal.wp.title')}</div>
	{#if days.length > 1}
		<div class="days" role="group" aria-label={t('cal.wp.days')}>
			{#each days as d (+d)}<button aria-pressed={on.includes(ymd(d))} aria-label={fmt({ weekday: 'long', day: 'numeric', month: 'long' }, d)} onclick={() => toggle(d)}>{fmt({ weekday: 'short' }, d)}</button>{/each}
		</div>
	{/if}
	{#each ['office', 'home'] as const as p (p)}
		<button class="lbl" data-place={p} aria-pressed={same?.place === p} onclick={() => set(p, t(`cal.wp.${p}`))}><Icon name={WORK_ICONS[p]} size={17} /><span class="grow">{t(`cal.wp.${p}`)}</span>{#if same?.place === p}<Icon name="check" size={16} />{/if}</button>
	{/each}
	<form onsubmit={(e) => { e.preventDefault(); if (other.trim()) set('other', other.trim()); }}>
		<Icon name="pin" size={17} /><input bind:value={other} maxlength="100" placeholder={t('cal.wp.other')} aria-label={t('cal.wp.other')} />{#if other.trim()}<button class="tb" title={t('cal.wp.save')} aria-label={t('cal.wp.save')}><Icon name="check" size={16} /></button>{/if}
	</form>
	<hr />
	<label><input type="checkbox" bind:checked={weekly} />{chosen.length === 1 ? t('cal.wp.every', { day: fmt({ weekday: 'long' }, chosen[0]) }) : t('cal.wp.weekly')}</label>
	{#if now.some(Boolean)}<button class="lbl" onclick={remove}><Icon name="trash" size={17} />{t('cal.wp.remove')}</button>{/if}
</div>

<style>
	.workplace { position: fixed; inset: auto; margin: 0; width: 264px; color: inherit; outline: 0; }
	.days { display: flex; gap: 3px; padding: 2px 8px 8px; }
	.days button { flex: 1 1 0; min-width: 0; height: 30px; padding: 0; border: 1px solid var(--border); border-radius: 8px; background: none; color: var(--text-2); font: inherit; font-size: 12px; cursor: pointer; }
	.days button[aria-pressed='true'] { background: var(--accent-fill); border-color: transparent; color: var(--accent-fg); font-weight: 600; }
	.grow { flex: 1; }
	form { display: flex; align-items: center; gap: 10px; padding: 0 4px 0 10px; min-height: 38px; color: var(--text-2); }
	form input { flex: 1; min-width: 0; height: 30px; padding: 0 8px; border: 1px solid var(--border); border-radius: 8px; background: var(--surface-2); color: var(--text); font: inherit; font-size: 13.5px; }
	label { display: flex; align-items: center; gap: 10px; min-height: 34px; padding: 4px 10px; font-size: 13.5px; color: var(--text-2); cursor: pointer; }
	label input { width: 16px; height: 16px; margin: 0 1px; accent-color: var(--accent); }
	@media (max-width: 720px) { form input { font-size: 16px; } }
</style>
