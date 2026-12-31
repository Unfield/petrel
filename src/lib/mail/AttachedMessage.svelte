<script lang="ts">
	// A message attached to another (an .eml file, as "forward as
	// attachment" sends it), opened in Petrel as Gmail and Outlook do,
	// instead of downloading it.
	import { t } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import Lightbox from './Lightbox.svelte';
	import MessageBody from './MessageBody.svelte';
	import { filePicker } from './filepicker.svelte';
	import { editable, editCopy, keepFiles } from './provider';
	import type { MailStore } from './store.svelte';
	import { viewable } from './viewer';
	import type { Address, Attachment } from './types';
	import { fmtLong, fmtSize, fileExt, readSize } from './util';

	type View = { subject: string; from: Address[]; to: Address[]; cc: Address[]; date: string; body: { html: string; plain: boolean; hasRemote: boolean }; attachments: Attachment[] };
	let { messageId, part, name, store, dark = false, close }: { store: MailStore; messageId: string; part: string; name: string; dark?: boolean; close: () => void } = $props();

	let v = $state<View | null>(null);
	let failed = $state(false);
	let images = $state(false);
	let lightbox = $state<{ files: Attachment[]; index: number } | null>(null);
	function show(e: MouseEvent, a: Attachment) {
		if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0 || !viewable(a)) return;
		e.preventDefault();
		const files = (v?.attachments ?? []).filter(viewable);
		lightbox = { files, index: files.indexOf(a) };
	}
	const people = (as: Address[]) => as.map((a) => (a.name ? `${a.name} <${a.email}>` : a.email)).join(', ');

	$effect(() => {
		const url = `/api/mail/attached?id=${encodeURIComponent(messageId)}&part=${encodeURIComponent(part)}`;
		fetch(url)
			.then((r) => (r.ok ? r.json() : Promise.reject()))
			.then((x: View) => (v = x))
			.catch(() => (failed = true));
		const key = (e: KeyboardEvent) => e.key === 'Escape' && !lightbox && (e.stopPropagation(), close());
		addEventListener('keydown', key, true);
		return () => removeEventListener('keydown', key, true);
	});
	const download = $derived(`/api/mail/attachment?id=${encodeURIComponent(messageId)}&part=${encodeURIComponent(part)}&download=1`);
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap am-wrap" onclick={(e) => e.target === e.currentTarget && close()}>
	<div class="help am" role="dialog" aria-modal="true" {@attach modal} aria-label={v?.subject || name} data-testid="attached-message">
		<div class="help-head">
			<h2>{v ? v.subject || t('m.noSubject') : name}</h2>
			<a class="icon-btn" href={download} download={name} title={t('m.a.download')} aria-label={t('m.a.download')}><Icon name="download" /></a>
			<button class="icon-btn" onclick={close} aria-label={t('m.lb.close')}><Icon name="x" /></button>
		</div>
		{#if failed}
			<p class="am-note">{t('m.am.failed')}</p>
		{:else if !v}
			<p class="am-note">{t('m.am.loading')}</p>
		{:else}
			<dl class="am-head">
				{#if v.from.length}<dt>{t('m.am.from')}</dt><dd>{people(v.from)}</dd>{/if}
				{#if v.to.length}<dt>{t('m.am.to')}</dt><dd>{people(v.to)}</dd>{/if}
				{#if v.cc.length}<dt>{t('m.am.cc')}</dt><dd>{people(v.cc)}</dd>{/if}
				{#if v.date && !v.date.startsWith('0001')}<dt>{t('m.am.date')}</dt><dd>{fmtLong(v.date)}</dd>{/if}
			</dl>
			{#if v.body.hasRemote && !images}
				<div class="img-banner am-banner">
					<Icon name="shield" size={16} /><span style="flex:1;min-width:180px">{t('m.imgBlocked')}</span>
					<button class="btn" onclick={() => (images = true)}>{t('m.showImages')}</button>
				</div>
			{/if}
			<div class="am-body"><MessageBody html={v.body.html} plain={v.body.plain} {images} {messageId} {dark} size={readSize(store.prefs)} /></div>
			{#if v.attachments.length}
				{#if filePicker.url}
					<div class="atts-save am-atts"><button class="btn sm" onclick={() => keepFiles(store, v?.attachments ?? [])}><Icon name="folder" size={14} />{t(v.attachments.length > 1 ? 'm.r.saveAllTo' : 'm.r.saveTo', { x: filePicker.name })}</button></div>
				{/if}
				<div class="atts am-atts">
					{#each v.attachments as a (a.id)}
						{const ext = $derived(fileExt(a.name))}
						<a class="att" href={a.url + '&download=1'} download={a.name} title={viewable(a) ? a.name : `${t('m.a.download')} ${a.name}`} onclick={(e) => show(e, a)}>
							<span class={['att-ic', { img: a.type.startsWith('image/'), doc: !a.type.startsWith('image/') && a.type !== 'application/pdf' }]}>{#if ext}{ext}{:else}<Icon name="file" size={16} />{/if}</span>
							<span style="min-width:0"><div class="att-name">{a.name}</div><div class="att-size">{fmtSize(a.size)}</div></span>
						</a>
						{#if editable(a.name)}<button class="btn sm" onclick={() => editCopy(store, a)} title={t('m.r.editCopyHint')}><Icon name="edit" size={14} />{t('m.r.editCopy', { x: filePicker.name })}</button>{/if}
					{/each}
				</div>
			{/if}
		{/if}
	</div>
</div>
{#if lightbox}<Lightbox files={lightbox.files} bind:index={lightbox.index} close={() => (lightbox = null)} {store} />{/if}

<style>
	.am-wrap {
		padding-top: 6vh;
	}
	.am {
		width: min(820px, 100%);
		max-height: 88vh;
		display: flex;
		flex-direction: column;
	}
	.am > :not(.help-head) {
		overflow: auto;
	}
	.am-head {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 4px 14px;
		margin: 0;
		padding: 14px 22px;
		border-bottom: 1px solid var(--border);
		font-size: 13px;
	}
	.am-head dt {
		color: var(--text-3);
	}
	.am-head dd {
		margin: 0;
		overflow-wrap: anywhere;
	}
	.am-note {
		margin: 0;
		padding: 22px;
		color: var(--text-3);
	}
	.am-banner {
		margin: 12px 22px 0;
	}
	.am-body {
		padding: 14px 22px;
		flex: 1;
		min-height: 120px;
	}
	.am-atts {
		padding: 0 22px 18px;
	}
	.atts-save.am-atts {
		padding-bottom: 8px;
	}
	.atts.am-atts {
		align-items: center;
	}
	.am-atts .att {
		color: inherit;
		text-decoration: none;
	}
</style>
