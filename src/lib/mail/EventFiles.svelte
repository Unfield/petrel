<script lang="ts">
	// An event's files, as in Google Calendar and Outlook: links, picked in
	// the provider's files or pasted, and files that came inside an invitation.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import { filePicker, openPicker } from './filepicker.svelte';
	import type { MailStore } from './store.svelte';
	import type { EventFile } from './types';
	import { fmtSize } from './util';

	let { store, files = $bindable([]), event = '', editable = false }: { store: MailStore; files: EventFile[]; event?: string; editable?: boolean } = $props();
	let typing = $state(false);
	let link = $state('');
	let wrong = $state(false);
	const MOST = 20;
	const full = $derived(files.filter((f) => f.url).length >= MOST);

	function add(list: { name: string; url: string }[]) {
		const had = new Set(files.map((f) => f.url));
		files = [...files, ...list.filter((l) => /^https?:\/\//i.test(l.url) && !had.has(l.url) && had.add(l.url)).map(({ name, url }) => ({ name: name.slice(0, 255), url }))].slice(0, files.length + MOST);
	}
	async function pick() {
		let r;
		try {
			r = await openPicker('open');
		} catch {
			return store.notify(t('m.c.popupBlocked'), undefined, true);
		}
		if (r?.type === 'filepicker.links') add(r.links);
		// An event only keeps where a file is.
		else if (r?.type === 'filepicker.files') store.notify(t('cal.file.asLink', { x: filePicker.name }), undefined, true);
	}
	function enter() {
		let s = link.trim();
		if (!s) return void (typing = wrong = false);
		if (!/^[a-z][a-z0-9+.-]*:/i.test(s)) s = 'https://' + s;
		try {
			const u = new URL(s);
			if (!/^https?:$/.test(u.protocol) || !/\.|^localhost$/.test(u.hostname)) throw 0;
			const last = u.pathname.split('/').pop() ?? '';
			let name = u.hostname;
			if (last.includes('.')) name = last;
			try { name = decodeURIComponent(name); } catch {}
			add([{ name, url: u.href }]);
			link = '';
			typing = wrong = false;
		} catch {
			wrong = true;
		}
	}
	/** Takes a link still being typed; false when it isn't one. */
	export function flush(): boolean {
		if (typing) enter();
		return !wrong;
	}
	const focus = (el: HTMLElement) => el.focus();
</script>

{#if files.length}
	<ul class="ef" aria-label={t('cal.file.list')} data-testid="event-files">
		{#each files as f (f.url ?? f.id)}
			<li>
				<Icon name={f.url ? 'link' : 'file'} size={15} />
				<a href={f.url ?? `/api/cal/file?event=${encodeURIComponent(event)}&file=${f.id}`} target="_blank" rel="noopener noreferrer" title={f.url ?? f.name}>{f.name || t('cal.file.unnamed')}</a>
				{#if f.size}<span>{fmtSize(f.size)}</span>{/if}
				{#if editable && f.url}<button type="button" class="tb" onclick={() => (files = files.filter((x) => x !== f))} title={t('cal.file.remove')} aria-label="{t('cal.file.remove')}: {f.name}"><Icon name="x" size={14} /></button>{/if}
			</li>
		{/each}
	</ul>
{/if}
{#if editable}
	{#if typing}
		<div class="ef-type">
			<input type="url" bind:value={link} oninput={() => (wrong = false)} placeholder="https://" aria-label={t('cal.file.address')} aria-invalid={wrong} maxlength="2000" {@attach focus} onkeydown={(e) => { if (e.key === 'Enter') (e.preventDefault(), enter()); else if (e.key === 'Escape') (e.preventDefault(), e.stopPropagation(), (typing = wrong = false), (link = '')); }} />
			<button type="button" class="btn" onclick={enter}>{t('cal.file.add')}</button>
		</div>
		{#if wrong}<p class="ef-wrong" role="alert">{t('cal.file.wrong')}</p>{/if}
	{:else if !full}
		<div class="ef-add">
			{#if filePicker.url}<button type="button" class="btn sm" onclick={pick} data-testid="event-pick"><Icon name="folder" size={15} />{t('m.c.attachFrom', { x: filePicker.name })}</button>{/if}
			<button type="button" class="btn sm" onclick={() => (typing = true)}><Icon name="link" size={15} />{t('cal.file.link')}</button>
		</div>
	{/if}
{/if}

<style>
	.ef { list-style: none; margin: 0; padding: 0; display: grid; gap: 4px; }
	li { display: flex; align-items: center; gap: 8px; min-height: 32px; box-sizing: border-box; padding: 0 10px; border-radius: 9px; background: var(--surface-2); font-size: 13.5px; color: var(--text-2); }
	li :global(svg) { flex: none; margin: 0; }
	li:has(button) { padding-inline-end: 2px; }
	li a { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--accent-ink); }
	li span { margin-inline-start: auto; flex: none; font-size: 12.5px; color: var(--text-2); }
	li button { margin-inline-start: auto; }
	.ef-add { display: flex; flex-wrap: wrap; gap: 8px; }
	.ef-type { display: flex; gap: 8px; }
	.ef-type input { flex: 1; min-width: 0; box-sizing: border-box; height: 36px; padding-inline: 10px; font: inherit; font-size: 14px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); }
	.ef-type input[aria-invalid='true'] { border-color: var(--danger); }
	.ef-wrong { margin: 0; font-size: 13px; color: var(--danger); }
</style>
