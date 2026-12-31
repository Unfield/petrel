<script lang="ts">
	// Another time for an event someone else organizes, with a word to them.
	import { timeList } from './timelist';
	import { t } from '@ternkit/tern';
	import { untrack } from 'svelte';
	import Overlaps from './Overlaps.svelte';
	import type { MailStore } from './store.svelte';
	import type { CalEvent, Proposal } from './types';
	import { timeSpan, ymd } from './util';

	let { store, event: ev, send }: { store: MailStore; event: CalEvent; send: (p: Proposal) => Promise<unknown> } = $props();

	const hm = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
	let other = $state(untrack(() => ({ date: ymd(new Date(ev.start)), start: hm(new Date(ev.start)), end: hm(new Date(ev.end)), note: '' })));
	let busy = $state(false);
	const chosen = $derived.by(() => {
		if (!other.date || !other.start || !other.end) return null;
		const from = new Date(`${other.date}T${other.start}`), to = new Date(`${other.date}T${other.end}`);
		if (to <= from) to.setDate(to.getDate() + 1); // past midnight
		return { from, to };
	});
	const same = $derived(!!chosen && +chosen.from === +new Date(ev.start) && +chosen.to === +new Date(ev.end));
	/** The end keeps its distance to the start. */
	function setStart(v: string) {
		if (!chosen || !v) return;
		const length = +chosen.to - +chosen.from;
		other.start = v;
		other.end = hm(new Date(+new Date(`${other.date}T${v}`) + length));
	}
	// What I have at that time.
	let clash = $state<string[] | null>(null);
	$effect(() => {
		const at = chosen;
		clash = null;
		if (!at || same) return;
		let on = true;
		const h = setTimeout(async () => {
			const list = await store.myEvents(at.from, at.to).catch(() => null);
			if (on && list) clash = [...new Set(list.filter((e) => !e.allDay && e.show !== 'free' && e.uid !== ev.uid && new Date(e.start) < at.to && new Date(e.end) > at.from).map((e) => e.title || t('cal.untitled')))];
		}, 300);
		return () => ((on = false), clearTimeout(h));
	});
	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!chosen || same || busy) return;
		busy = true;
		await send({ start: chosen.from.toISOString(), end: chosen.to.toISOString(), note: other.note.trim(), when: `${timeSpan(chosen.from, chosen.to)} (${Intl.DateTimeFormat().resolvedOptions().timeZone})` });
		busy = false;
	}
</script>

<form class="other" onsubmit={submit} data-testid="propose-form">
	<div class="fields">
		<input type="date" required bind:value={other.date} aria-label={t('cal.starts')} />
		<span class="times"><input type="time" required value={other.start} onchange={(e) => setStart(e.currentTarget.value)} aria-label={t('cal.startTime')} {@attach timeList()} /> – <input type="time" required bind:value={other.end} aria-label={t('cal.endTime')} {@attach timeList(() => other.start)} /></span>
	</div>
	{#if clash}<Overlaps titles={clash} test="propose" />{/if}
	<textarea rows="2" maxlength="2000" bind:value={other.note} placeholder={t('cal.proposeNote')} aria-label={t('cal.proposeNote')}></textarea>
	<div class="fields"><button class="btn primary sm" disabled={busy || !chosen || same}>{t('cal.proposeSend')}</button></div>
</form>

<style>
	.other { display: grid; gap: 8px; margin-top: 10px; max-width: 460px; font-size: 13px; }
	.fields, .times { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
	.times { flex-wrap: nowrap; }
	.other input, .other textarea { font: inherit; font-size: 14px; box-sizing: border-box; min-width: 0; padding: 0 10px; height: 36px; border: 1px solid var(--border); border-radius: 9px; background: var(--surface); color: var(--text); }
	.other textarea { width: 100%; height: auto; padding-block: 8px; resize: vertical; }
	@media (max-width: 720px) { .other input, .other textarea { font-size: 16px; } }
</style>
