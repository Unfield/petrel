<script lang="ts">
	// Who someone is at a glance: the picture they put up in keel, over
	// their initials, which stay until it is there or when it can't be had.
	import type { Snippet } from 'svelte';
	import type { MailStore } from './store.svelte';
	import { hue, initials } from './util';

	type Props = { store: MailStore; email: string; name?: string; class?: string; size?: string; plain?: boolean; children?: Snippet };
	/** plain: initials only, where the sender may not be who they say. */
	let { store, email, name = '', class: klass = '', size, plain = false, children }: Props = $props();
	const src = $derived(plain ? '' : store.picture(email));
	let failed = $state('');
</script>

<span class={['av', klass]} style:--avatar={size} style:--h={hue(email)}>{initials(name || email)}{#if src && src !== failed}<img {src} alt="" decoding="async" draggable="false" onerror={() => (failed = src)} />{/if}{@render children?.()}</span>

<style>
	img { position: absolute; inset: 0; width: 100%; height: 100%; border-radius: 50%; object-fit: cover; }
</style>
