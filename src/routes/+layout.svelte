<script lang="ts">
	import '@ternkit/tern/ui/theme.css';
	import '$lib/petrel.css';
	import { Toaster } from '@ternkit/tern/ui';
	import Tips from '$lib/Tips.svelte';
	import { onMount, untrack } from 'svelte';
	import { brand } from '$lib/brand.svelte';
	import { shared, syncShared, type Theme } from '$lib/shared.svelte';
	import type { LayoutProps } from './$types';

	let { children, data }: LayoutProps = $props();
	// The same on every request, so it's set once, on the server too.
	untrack(() => (brand.name = data.name || 'Petrel'));
	// The theme other apps share (PETREL_SHARED_THEME_COOKIE), from the
	// first byte: the marker below sets it through petrel.css.
	$effect.pre(() => {
		shared.cfg = data.shared ?? null;
		if (shared.cfg) shared.theme = (data.theme ?? '') as Theme | '';
	});
	onMount(() => {
		const sync = () => document.visibilityState === 'visible' && syncShared();
		document.addEventListener('visibilitychange', sync);
		addEventListener('focus', sync);
		return () => {
			document.removeEventListener('visibilitychange', sync);
			removeEventListener('focus', sync);
		};
	});
	// On the server the module state is empty: the page data says it.
	const pinned = $derived(!data.shared ? '' : shared.cfg ? shared.theme : (data.theme ?? ''));
</script>

{#if pinned === 'light' || pinned === 'dark'}<span hidden data-shared-theme={pinned}></span>{/if}
{@render children()}

<Toaster />
<Tips />

<style>
	:global(body) {
		margin: 0;
		font-family: var(--tern-font);
		color: var(--tern-fg);
		background: var(--tern-bg);
	}
</style>
