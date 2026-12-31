<script lang="ts">
	// Gmail's search options: a form under the search box that writes the
	// search for the user, and reads it back when opened again.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import { blankFields, FILE_KINDS, fromQuery, toQuery, type SearchFields } from './searchQuery';
	import type { MailStore } from './store.svelte';

	let { store, query, onsearch }: { store: MailStore; query: string; onsearch: (q: string) => void } = $props();
	const ROLES = [['inbox', 'inbox'], ['sent', 'sent'], ['drafts', 'drafts'], ['archive', 'archive'], ['spam', 'junk'], ['trash', 'trash']] as const;
	const own = $derived([...new Set(store.accounts.flatMap((a) => a.mailboxes.filter((b) => !b.role).map((b) => b.name)))]);
	let open = $state(false);
	let f = $state<SearchFields>(blankFields());
	let wrap = $state<HTMLDivElement>();
	let first = $state<HTMLInputElement>();

	function toggle() {
		if (open) return void (open = false);
		f = fromQuery(query);
		open = true;
		queueMicrotask(() => first?.focus());
	}
	function submit(e: SubmitEvent) {
		e.preventDefault();
		open = false;
		onsearch(toQuery(f));
	}
	function clear() {
		f = blankFields();
	}
	function outside(e: PointerEvent) {
		if (open && wrap && !wrap.contains(e.target as Node)) open = false;
	}
</script>

<svelte:window onpointerdown={outside} onkeydown={(e) => open && e.key === 'Escape' && (open = false)} />

<div class="so" bind:this={wrap}>
	<button type="button" class={['icon-btn sm', { on: open }]} onclick={toggle} title={t('m.so.title')} aria-label={t('m.so.title')} aria-expanded={open} data-testid="search-options"><Icon name="filter" /></button>
	{#if open}
		<form class="pop so-pop" onsubmit={submit} data-testid="search-options-panel">
			<label><span>{t('m.so.from')}</span><input bind:this={first} bind:value={f.from} autocomplete="off" /></label>
			<label><span>{t('m.so.to')}</span><input bind:value={f.to} autocomplete="off" /></label>
			<label><span>{t('m.so.subject')}</span><input bind:value={f.subject} autocomplete="off" /></label>
			<label><span>{t('m.so.words')}</span><input bind:value={f.words} autocomplete="off" /></label>
			<label><span>{t('m.so.without')}</span><input bind:value={f.without} autocomplete="off" /></label>
			<label>
				<span>{t('m.so.folder')}</span>
				<select bind:value={f.folder}>
					<option value="">{t('m.all')}</option>
					{#each ROLES as [id, name] (id)}<option value={id}>{t(`m.${name}`)}</option>{/each}
					<option value="anywhere">{t('m.so.anywhere')}</option>
					{#each own as name (name)}<option value={name}>{name}</option>{/each}
					{#if f.folder && f.folder !== 'anywhere' && !ROLES.some(([id]) => id === f.folder) && !own.includes(f.folder)}<option value={f.folder}>{f.folder}</option>{/if}
				</select>
			</label>
			<label>
				<span>{t('m.so.within')}</span>
				<select bind:value={f.within}>
					<option value="">{t('m.so.anyTime')}</option>
					<option value="1d">{t('m.so.day')}</option>
					<option value="7d">{t('m.so.week')}</option>
					<option value="1m">{t('m.so.month')}</option>
					<option value="1y">{t('m.so.year')}</option>
					<option value="range">{t('m.so.range')}</option>
				</select>
			</label>
			{#if f.within === 'range'}
				<div class="field days"><span></span><span class="size-row"><input type="date" bind:value={f.from1} max={f.to1 || undefined} aria-label={t('m.so.firstDay')} /><span class="unit">–</span><input type="date" bind:value={f.to1} min={f.from1 || undefined} aria-label={t('m.so.lastDay')} /></span></div>
			{/if}
			<label>
				<span>{t('m.so.file')}</span>
				<select bind:value={f.file}>
					<option value="">{t('m.so.anyFile')}</option>
					<option value="attachment">{t('m.so.attachment')}</option>
					{#each FILE_KINDS as k (k)}<option value={k}>{t(`m.so.kinds.${k}`)}</option>{/each}
				</select>
			</label>
			<div class="field">
				<span>{t('m.so.size')}</span>
				<span class="size-row">
					<select bind:value={f.size} aria-label={t('m.so.size')}>
						<option value="">{t('m.so.anySize')}</option>
						<option value="larger">{t('m.so.larger')}</option>
						<option value="smaller">{t('m.so.smaller')}</option>
					</select>
					{#if f.size}<input bind:value={f.mb} inputmode="decimal" aria-label="MB" /><span class="unit">MB</span>{/if}
				</span>
			</div>
			<div class="field">
				<span></span>
				<div class="checks">
					<label class="check"><input type="checkbox" bind:checked={f.unread} />{t('m.so.unread')}</label>
					<label class="check"><input type="checkbox" bind:checked={f.starred} />{t('m.so.starred')}</label>
				</div>
			</div>
			<div class="foot">
				<button type="button" class="btn" onclick={clear}>{t('m.so.clear')}</button>
				<button type="submit" class="btn primary" data-testid="search-options-go">{t('m.so.search')}</button>
			</div>
		</form>
	{/if}
</div>

<style>
	.so { position: relative; display: flex; }
	.so .on { background: var(--surface-2); color: var(--text); }
	.so-pop { inset-inline-start: auto; inset-inline-end: -10px; top: calc(100% + 14px); width: min(480px, 92vw); max-width: none; max-height: calc(100dvh - 90px); overflow-y: auto; padding: 14px 16px; display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; color: var(--text); cursor: default; }
	label:not(.check), .field { display: grid; grid-template-columns: 8.5rem minmax(0, 1fr); align-items: center; gap: 10px; font-size: 13.5px; }
	label > span:first-child, .field > span:first-child { color: var(--text-2); }
	input:not([type='checkbox']), select { font: inherit; font-size: 14px; height: 34px; padding-inline: 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); min-width: 0; width: 100%; box-sizing: border-box; }
	input:focus, select:focus { outline: 2px solid var(--accent); outline-offset: -1px; }
	.size-row { display: flex; gap: 8px; align-items: center; }
	.size-row select { flex: 1; }
	.size-row input:not([type='date']) { flex: 0 0 5rem; }
	.size-row input[type='date'] { flex: 1; padding-inline: 8px 4px; }
	.unit { color: var(--text-3); font-size: 13px; }
	.checks { display: flex; flex-wrap: wrap; gap: 8px 16px; padding-top: 2px; }
	.check { display: flex; align-items: center; gap: 6px; font-size: 13.5px; }
	.foot { display: flex; justify-content: flex-end; gap: 8px; padding-top: 4px; }
	@media (max-width: 560px) {
		.so-pop { position: fixed; inset-inline: 8px; top: 62px; width: auto; max-height: calc(100dvh - 80px); }
		label:not(.check), .field { grid-template-columns: 6.5rem minmax(0, 1fr); }
		.days { grid-template-columns: minmax(0, 1fr); }
		.days > span:first-child { display: none; }
	}
</style>
