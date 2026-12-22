<script lang="ts">
	// The native app's attachment, put into the provider's file picker
	// (keel Office) from the browser, where the user is signed in there.
	// The picker is a popup, which needs a click to open.
	import { t } from '@ternkit/tern';
	import { Button } from '@ternkit/tern/ui';
	import { filePicker, openPicker } from '$lib/mail/filepicker.svelte';

	let { data } = $props();
	$effect.pre(() => {
		filePicker.name = data.picker;
		filePicker.url = data.url;
	});
	let phase = $state<'ready' | 'busy' | 'saved' | 'edited' | 'failed'>('ready');
	let where = $state('');

	async function go() {
		phase = 'busy';
		const file = fetch('/api/native/file?t=' + encodeURIComponent(data.token)).then(async (res) => {
			if (!res.ok) throw new Error(res.statusText);
			return [{ name: data.name, type: data.type || 'application/octet-stream', data: await res.blob() }];
		});
		try {
			const r = await openPicker(data.mode === 'edit' ? 'edit' : 'save', file);
			if (r?.type === 'filepicker.saved') {
				where = r.location || data.picker;
				phase = r.edited ? 'edited' : 'saved';
			} else phase = 'ready';
		} catch {
			phase = 'failed';
		}
	}
</script>

<svelte:head><title>{data.name} · Petrel</title></svelte:head>

<main class="center">
	<p class="name">{data.name}</p>
	{#if phase === 'saved'}
		<p>{t('native.files.saved', { x: where })}</p>
		<p class="hint">{t('native.files.back')}</p>
	{:else if phase === 'edited'}
		<p>{t('native.files.edited', { x: data.picker })}</p>
		<p class="hint">{t('native.files.back')}</p>
	{:else}
		<Button onclick={go} disabled={phase === 'busy'} data-testid="files-go">
			{data.mode === 'edit' ? t('native.files.edit', { x: data.picker }) : t('native.files.save', { x: data.picker })}
		</Button>
		{#if phase === 'failed'}<p class="hint">{t('native.files.blocked')}</p>{/if}
	{/if}
</main>

<style>
	.center {
		display: grid;
		place-items: center;
		align-content: center;
		gap: 1rem;
		min-height: 60vh;
		padding: 1.5rem;
		text-align: center;
	}
	.name {
		font-weight: 600;
		word-break: break-word;
	}
	.hint {
		color: var(--text-3, #6b7280);
		font-size: 14px;
	}
</style>
