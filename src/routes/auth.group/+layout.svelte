<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import Logo from '$lib/Logo.svelte';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<div class="auth">
	<a class="brand" href="/"><Logo size={36} icon />{brand.name}</a>
	<main>
		{@render children()}
	</main>
</div>

<style>
	.auth {
		display: grid;
		justify-items: center;
		align-content: start;
		gap: 2rem;
		min-height: 100vh;
		padding: 3rem 1rem;
		box-sizing: border-box;
	}
	.brand {
		display: inline-flex;
		align-items: center;
		gap: 0.625rem;
		font-weight: 700;
		letter-spacing: -0.02em;
		font-size: 1.25rem;
		color: var(--tern-fg);
		text-decoration: none;
	}
	main {
		display: grid;
		justify-items: center;
		width: 100%;
	}
</style>
