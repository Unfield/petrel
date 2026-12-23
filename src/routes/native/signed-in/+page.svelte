<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { t } from '@ternkit/tern';
	import { Button } from '@ternkit/tern/ui';

	let { data } = $props();

	// The system's sign-in window closes on this address and gives it to
	// the app. A full page load, as the router doesn't follow other schemes.
	$effect(() => {
		location.replace(data.url);
	});
</script>

<svelte:head><title>{t('native.title')} · {brand.name}</title></svelte:head>

<main class="center">
	<p>{t('native.title')}</p>
	<Button href={data.url}>{t('native.open')}</Button>
</main>

<style>
	.center {
		display: grid;
		place-items: center;
		align-content: center;
		gap: 1rem;
		min-height: 60vh;
	}
</style>
