<script lang="ts">
	// Every attachment in one place, newest first, as Outlook's Files: find a
	// file by name, sender or kind, open it, save it to keel Office or go to
	// the email it came with.
	import { goto, t, type MessageKey } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import AttachedMessage from './AttachedMessage.svelte';
	import { filePicker, openPicker } from './filepicker.svelte';
	import type { MailStore } from './store.svelte';
	import type { Attachment, Summary } from './types';
	import { display, fmtShort } from './util';

	let { store }: { store: MailStore } = $props();

	type Entry = { name: string; m: Summary };
	type Kind = 'all' | 'docs' | 'sheets' | 'slides' | 'pictures' | 'pdf' | 'other';
	const KINDS: Kind[] = ['all', 'docs', 'sheets', 'slides', 'pdf', 'pictures', 'other'];
	const EXT: Record<Exclude<Kind, 'all' | 'other'>, RegExp> = {
		docs: /\.(docx?|odt|rtf|txt|pages|md)$/i,
		sheets: /\.(xlsx?|ods|csv|numbers)$/i,
		slides: /\.(pptx?|odp|key)$/i,
		pdf: /\.pdf$/i,
		pictures: /\.(png|jpe?g|gif|webp|heic|svg|tiff?)$/i
	};
	const kindOf = (name: string): Kind => (Object.keys(EXT) as (keyof typeof EXT)[]).find((k) => EXT[k].test(name)) ?? 'other';

	let messages = $state<Summary[]>([]);
	// The server's total can count files it filters later (IMAP), so a
	// full page is what says there may be more.
	let more = $state(false);
	let loading = $state(false);
	let failed = $state('');
	let kind = $state<Kind>('all');
	let q = $state('');
	let busy = $state('');
	let attached = $state<{ messageId: string; part: string; name: string } | null>(null);

	async function load(next = false) {
		loading = true;
		failed = '';
		try {
			const res = await store.attachmentMessages(next ? messages.length : 0);
			messages = next ? [...messages, ...res.messages] : res.messages;
			more = res.messages.length >= 100;
		} catch (e) {
			failed = (e as Error).message;
		} finally {
			loading = false;
		}
	}
	$effect(() => {
		void store.account;
		load();
	});

	const entries = $derived.by(() => {
		const seen = new Set<string>();
		const out: Entry[] = [];
		for (const m of messages) {
			if (m.mailboxRole === 'trash' || m.mailboxRole === 'junk') continue;
			for (const name of m.files ?? []) {
				// One message's file once, even when the conversation forwards it again.
				const key = m.id + '\u0001' + name;
				if (seen.has(key)) continue;
				seen.add(key);
				out.push({ name, m });
			}
		}
		return out;
	});
	const shown = $derived.by(() => {
		const words = q.trim().toLowerCase();
		return entries.filter(
			(e) =>
				(kind === 'all' || kindOf(e.name) === kind) &&
				(!words || `${e.name} ${display(e.m.from[0])} ${e.m.from[0]?.email ?? ''} ${e.m.subject}`.toLowerCase().includes(words))
		);
	});

	/** The file itself, from its message. */
	async function attachment(e: Entry): Promise<Attachment> {
		const full = await store.fetchMessage(e.m.id);
		const a = full.attachments.find((x) => x.name === e.name && !(x.inline && x.cid)) ?? full.attachments.find((x) => x.name === e.name);
		if (!a) throw new Error(t('m.files.gone'));
		return a;
	}

	async function open(e: Entry) {
		// A tab can only open on the click itself: open it now, fill it later.
		const tab = /\.(pdf|png|jpe?g|gif|webp|txt)$/i.test(e.name) ? window.open('about:blank', '_blank') : null;
		busy = e.m.id + e.name;
		try {
			const a = await attachment(e);
			if (a.type === 'message/rfc822' || /\.eml$/i.test(a.name)) {
				const u = new URL(a.url, location.href).searchParams;
				attached = { messageId: u.get('id')!, part: u.get('part')!, name: a.name };
			} else if (tab) {
				tab.location.href = a.url;
			} else {
				const link = Object.assign(document.createElement('a'), { href: a.url + '&download=1', download: a.name });
				link.click();
			}
		} catch (err) {
			tab?.close();
			store.notify((err as Error).message, undefined, true);
		} finally {
			busy = '';
		}
	}

	function saveTo(e: Entry) {
		const file = attachment(e).then(async (a) => {
			const res = await fetch(a.url + '&download=1');
			if (!res.ok) throw new Error(res.statusText);
			return [{ name: a.name, type: a.type, data: await res.blob() }];
		});
		openPicker('save', file).then(
			(r) => r?.type === 'filepicker.saved' && store.notify(t('m.r.savedTo', { n: r.count, x: r.location || filePicker.name })),
			() => store.notify(t('m.c.popupBlocked'), undefined, true)
		);
	}

	async function showMail(e: Entry) {
		const folder = ['inbox', 'sent', 'archive', 'drafts'].includes(e.m.mailboxRole) ? e.m.mailboxRole : e.m.mailboxId;
		await goto(`/mail?folder=${encodeURIComponent(folder)}&account=${e.m.accountId}&open=${encodeURIComponent(e.m.id)}`);
		store.fromURL(new URL(location.href));
	}

	const ext = (name: string) => (name.includes('.') ? name.split('.').pop()!.toUpperCase().slice(0, 4) : '');
</script>

<section class="pane files" aria-label={t('m.files.title')}>
	<div class="files-head">
		<h2>{t('m.files.title')}</h2>
		{#if loading}<span class="spinner"></span>{/if}
		<span class="spacer"></span>
		<input class="files-search" type="search" bind:value={q} placeholder={t('m.files.search')} aria-label={t('m.files.search')} data-testid="files-search" />
	</div>
	<div class="chips">
		{#each KINDS as k (k)}
			<button class={['chip', { on: kind === k }]} onclick={() => (kind = k)} data-testid="files-kind-{k}">{t(`m.files.k_${k}` as MessageKey)}</button>
		{/each}
	</div>
	{#if failed}<div class="list-error"><Icon name="alert" size={16} />{failed}</div>{/if}
	<div class="files-grid" data-testid="files-grid">
		{#each shown as e (e.m.id + e.name)}
			<div class="fcard">
				<button class="fcard-main" onclick={() => open(e)} title={e.name} disabled={busy === e.m.id + e.name}>
					<span class="att-ic k-{kindOf(e.name)}">{ext(e.name)}</span>
					<span class="fcard-text">
						<b>{e.name}</b>
						<small>{display(e.m.from[0])} · {fmtShort(e.m.date)}</small>
						<small class="fcard-subj">{e.m.subject || t('m.noSubject')}</small>
					</span>
				</button>
				<div class="fcard-actions">
					<button class="btn sm" onclick={() => showMail(e)} data-testid="files-show-mail"><Icon name="mail" size={14} />{t('m.files.showMail')}</button>
					{#if filePicker.url}<button class="btn sm" onclick={() => saveTo(e)} title={t('m.r.saveTo', { x: filePicker.name })}><Icon name="folder" size={14} />{filePicker.name}</button>{/if}
				</div>
			</div>
		{:else}
			{#if !loading}<div class="empty"><div class="big"><Icon name="clip" size={28} /></div><b>{t('m.files.none')}</b></div>{/if}
		{/each}
	</div>
	{#if more && !loading}
		<div class="files-more"><button class="btn" onclick={() => load(true)}>{t('m.files.more')}</button></div>
	{/if}
</section>
{#if attached}<AttachedMessage {...attached} dark={store.dark} close={() => (attached = null)} />{/if}

<style>
	.files {
		display: flex;
		flex-direction: column;
		min-height: 0;
		overflow: auto;
	}
	.files-head {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 10px 14px;
		border-bottom: 1px solid var(--border);
	}
	.files-head h2 {
		font-size: 17px;
		margin: 0;
		font-weight: 650;
	}
	.files-search {
		width: min(280px, 50vw);
		height: 34px;
		padding: 0 12px;
		border-radius: 10px;
		border: 1px solid var(--border);
		background: var(--surface);
		color: var(--text);
		font: inherit;
	}
	.files-grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
		gap: 10px;
		padding: 4px 14px 16px;
	}
	.fcard {
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--surface);
		display: flex;
		flex-direction: column;
		min-width: 0;
	}
	.fcard-main {
		display: flex;
		gap: 10px;
		align-items: flex-start;
		padding: 10px;
		border: 0;
		background: none;
		text-align: start;
		color: inherit;
		font: inherit;
		cursor: pointer;
		border-radius: 12px 12px 0 0;
		min-width: 0;
	}
	.fcard-main:hover {
		background: var(--surface-2);
	}
	.fcard-text {
		display: flex;
		flex-direction: column;
		min-width: 0;
		gap: 2px;
	}
	.fcard-text b {
		font-size: 13px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.fcard-text small {
		color: var(--text-3);
		font-size: 12px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.fcard-actions {
		display: flex;
		gap: 6px;
		padding: 0 10px 10px;
		flex-wrap: wrap;
	}
	.att-ic.k-pictures {
		background: #8e4ec6;
	}
	.att-ic.k-docs {
		background: #3b6cf6;
	}
	.att-ic.k-sheets {
		background: #1f9d55;
	}
	.att-ic.k-slides {
		background: #e5732a;
	}
	.att-ic.k-other {
		background: #6b7280;
	}
	.files-more {
		display: flex;
		justify-content: center;
		padding: 0 0 20px;
	}
	.empty {
		grid-column: 1 / -1;
	}
</style>
