<script lang="ts">
	// Whether I'm free at a time, or what I have then.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	let { titles, test }: { titles: string[]; test: string } = $props();
</script>

{#if titles.length}
	<span class="conflict" data-testid="{test}-conflict"><Icon name="alert" size={14} />{t('cal.conflict', { x: titles.join(', ') })}</span>
{:else}
	<span class="free" data-testid="{test}-free">{t('cal.noConflict')}</span>
{/if}

<style>
	.conflict { display: inline-flex; align-items: center; gap: 6px; color: var(--tern-warning); }
	.free { color: var(--text-3); }
</style>
