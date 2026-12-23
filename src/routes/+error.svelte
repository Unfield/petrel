<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { page, t } from '@ternkit/tern';
	import { Button } from '@ternkit/tern/ui';
</script>

<svelte:head>
	<title>{page.status} · {brand.name}</title>
</svelte:head>

<main class="error">
	<p class="status">{page.status}</p>
	<h1>{page.status === 404 ? t('acc.error.notFound') : t('acc.error.failed')}</h1>
	{#if page.error?.message && page.status !== 404}<p>{page.error.message}</p>{/if}
	<Button href="/">{t('acc.error.home')}</Button>
</main>

<style>
	.error {
		display: grid;
		justify-items: center;
		gap: 0.75rem;
		min-height: 70vh;
		align-content: center;
		padding: 1rem;
		text-align: center;
	}
	.status {
		margin: 0;
		color: var(--tern-muted);
		font-weight: 600;
	}
	h1 {
		margin: 0;
		font-size: 1.5rem;
	}
	p {
		margin: 0;
	}
</style>
