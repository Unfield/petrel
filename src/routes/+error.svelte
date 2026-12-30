<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { page, t } from '@ternkit/tern';
	import { Button } from '@ternkit/tern/ui';
	import Logo from '$lib/Logo.svelte';

	const missing = $derived(page.status === 404);
	const signedIn = $derived(!!(page.data as { user?: unknown } | undefined)?.user);
</script>

<svelte:head>
	<title>{page.status} · {brand.name}</title>
</svelte:head>

<main class="error">
	<Logo size={56} />
	<h1>{t(missing ? 'acc.error.notFound' : 'acc.error.failed')}</h1>
	<p>{missing ? t('acc.error.notFoundNote') : page.error?.message || t('acc.error.failedNote')}</p>
	<div class="ways">
		{#if !missing}<Button onclick={() => location.reload()}>{t('acc.error.again')}</Button>{/if}
		<Button href={signedIn ? '/mail' : '/'} variant={missing ? 'primary' : 'secondary'}>{t(signedIn ? 'home.openMail' : 'acc.error.home')}</Button>
	</div>
	<p class="status">{t('acc.error.code', { n: page.status })}</p>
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
	.ways {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 0.5rem;
		margin-top: 0.5rem;
	}
	.status {
		font-size: 0.8125rem;
	}
	h1 {
		margin: 0;
		font-size: 1.5rem;
	}
	p {
		margin: 0;
		max-width: 28rem;
		color: var(--tern-muted);
		line-height: 1.5;
	}
</style>
