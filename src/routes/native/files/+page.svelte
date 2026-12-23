<script lang="ts">
	import { brand } from '$lib/brand.svelte';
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
	let phase = $state<'ready' | 'busy' | 'saved' | 'edited' | 'failed' | 'picked'>('ready');
	let where = $state('');
	let count = $state(0);
	let error = $state('');

	/** Picking for the app: each file becomes the user's upload, then the
	 * app takes them when it's back in front. */
	async function pick() {
		phase = 'busy';
		error = '';
		let r;
		try {
			r = await openPicker('open');
		} catch {
			phase = 'failed';
			return;
		}
		const base = '/api/native/picked?t=' + encodeURIComponent(data.token);
		try {
			let links: { name: string; url: string }[] = [];
			if (r?.type === 'filepicker.files') {
				for (const f of r.files) {
					const res = await fetch(base + '&name=' + encodeURIComponent(f.name), { method: 'POST', headers: { 'Content-Type': f.type || 'application/octet-stream' }, body: f.data });
					if (!res.ok) throw new Error((await res.json().catch(() => null))?.message || res.statusText);
				}
				count = r.files.length;
			} else if (r?.type === 'filepicker.links') {
				links = r.links;
				count = r.links.length;
			} else {
				phase = 'ready';
				return;
			}
			const res = await fetch(base + '&done=1', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ links }) });
			if (!res.ok) throw new Error(res.statusText);
			phase = 'picked';
			// Straight back to the app, which picks them up.
			location.href = 'petrel://picked';
		} catch (e) {
			error = (e as Error).message;
			phase = 'ready';
		}
	}

	async function go() {
		if (data.mode === 'open') return pick();
		phase = 'busy';
		const file = fetch('/api/native/file?t=' + encodeURIComponent(data.token)).then(async (res) => {
			if (!res.ok) throw new Error(res.statusText);
			return [{ name: data.name, type: data.type || 'application/octet-stream', data: await res.blob() }];
		});
		try {
			const r = await openPicker(data.mode === 'edit' ? 'edit' : data.mode === 'invoice' ? 'invoice' : 'save', file);
			if (r?.type === 'filepicker.saved') {
				where = r.location || data.picker;
				phase = r.edited ? 'edited' : 'saved';
			} else phase = 'ready';
		} catch {
			phase = 'failed';
		}
	}
</script>

<svelte:head><title>{data.mode === 'open' ? t('native.files.pick', { x: data.picker }) : data.name} · {brand.name}</title></svelte:head>

<main class="center">
	{#if data.mode === 'open'}<p class="name">{t('native.files.pickTitle', { x: data.picker })}</p>{:else}<p class="name">{data.name}</p>{/if}
	{#if phase === 'picked'}
		<p>{t('native.files.picked', { n: count })}</p>
		<a href="petrel://picked">{t('native.open')}</a>
	{:else if phase === 'saved'}
		<p>{data.mode === 'invoice' ? t('native.files.invoiced', { x: where }) : t('native.files.saved', { x: where })}</p>
		<p class="hint">{t('native.files.back')}</p>
	{:else if phase === 'edited'}
		<p>{t('native.files.edited', { x: data.picker })}</p>
		<p class="hint">{t('native.files.back')}</p>
	{:else}
		<Button onclick={go} disabled={phase === 'busy'} data-testid="files-go">
			{data.mode === 'open' ? t('native.files.pick', { x: data.picker }) : data.mode === 'edit' ? t('native.files.edit', { x: data.picker }) : data.mode === 'invoice' ? t('native.files.invoice', { x: data.picker }) : t('native.files.save', { x: data.picker })}
		</Button>
		{#if phase === 'failed'}<p class="hint">{t('native.files.blocked')}</p>{/if}
		{#if error}<p class="hint" role="alert">{error}</p>{/if}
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
