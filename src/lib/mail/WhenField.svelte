<script lang="ts">
	// A field for a time in words, on top of the menus to snooze and to send
	// later: "Fri 9 am", "3 days", "morgen 14:30".
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import { typing } from './focus';
	import { locale } from './util';
	import { typedWhen } from './when';

	let { onpick }: { onpick: (d: Date) => void } = $props();
	let q = $state('');
	const when = $derived(q.trim() ? typedWhen(q) : null);
	const label = $derived(when?.toLocaleString(locale(), { weekday: 'short', day: 'numeric', month: 'short', year: when.getFullYear() === new Date().getFullYear() ? undefined : 'numeric', hour: 'numeric', minute: '2-digit' }));

	function key(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'Enter') {
			e.preventDefault();
			e.stopPropagation();
			if (when) onpick(when);
		} else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			// On to the times below.
			const all = [...((e.currentTarget as HTMLElement).closest('.pop')?.querySelectorAll<HTMLElement>('button') ?? [])];
			e.preventDefault();
			e.stopPropagation();
			all.at(e.key === 'ArrowDown' ? 0 : -1)?.focus();
		}
	}
</script>

<input class="newlabel" {@attach typing} bind:value={q} onkeydown={key} placeholder={t('m.a.typeWhenEx')} aria-label={t('m.a.typeWhen')} maxlength="60" autocomplete="off" spellcheck="false" data-testid="when-field" />
{#if when}
	<button class="lbl typed" role="menuitem" onclick={() => onpick(when)}><Icon name="clock" size={16} />{label}</button>
{:else if q.trim()}
	<div class="none" role="status">{t('m.a.noWhen')}</div>
{/if}

<style>
	.typed { background: var(--surface-2); color: var(--text); font-weight: 550; }
	.none { padding: 6px 12px 8px; color: var(--text-3); font-size: 13px; }
</style>
