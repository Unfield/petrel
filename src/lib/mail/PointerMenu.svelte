<script module lang="ts">
	/** One entry; false or null is left out, 'line' sets off what follows. */
	export type MenuItem = { icon: string; label: string; run: () => unknown; danger?: boolean; disabled?: boolean } | 'line' | false | null | undefined;
</script>

<script lang="ts">
	// The menu of a right-click, where the pointer is.
	import type { Snippet } from 'svelte';
	import { atPointer } from './anchored';
	import Icon from './Icon.svelte';

	let { x, y, items, onclose, testid, below }: { x: number; y: number; items: MenuItem[]; onclose: () => void; testid: string; /** Below the entries: a row of colours. */ below?: Snippet } = $props();
	const shown = $derived(items.filter((i) => !!i).filter((i, n, all) => i !== 'line' || (n > 0 && n < all.length - 1)));
	const press = (run: () => unknown) => {
		// Closed first, what it is for would be gone.
		void run();
		onclose();
	};
</script>

<div class="pop-wrap at-pointer" {@attach atPointer(x, y, onclose)} data-testid={testid}>
	<div class="pop" role="menu">
		{#each shown as i, n (n)}
			{#if i === 'line'}<hr />
			{:else}<button role="menuitem" class={{ risky: i.danger }} disabled={i.disabled} onclick={() => press(i.run)}><Icon name={i.icon} size={16} />{i.label}</button>{/if}
		{/each}
		{#if below}<hr />{@render below()}{/if}
	</div>
</div>

<style>
	.at-pointer { position: fixed; z-index: 95; /* over a message that shows */ }
	.at-pointer .pop { position: static; }
	hr { border: 0; border-top: 1px solid var(--border); margin: 5px 4px; }
	.at-pointer .risky, .at-pointer .risky:hover { color: var(--danger); }
</style>
