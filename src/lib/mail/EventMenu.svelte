<script lang="ts">
	// Right-click on an event, as in Google Calendar and Outlook.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';

	let {
		x,
		y,
		readonly,
		copies,
		answers,
		onanswer,
		onedit,
		onduplicate,
		ondelete,
		onclose
	}: {
		x: number;
		y: number;
		/** From a calendar subscribed to: it can only be copied. */
		readonly: boolean;
		copies: boolean;
		/** An invitation to me. */
		answers: boolean;
		onanswer: (s: 'accepted' | 'tentative' | 'declined') => void;
		onedit: () => void;
		onduplicate: () => void;
		ondelete: () => void;
		onclose: () => void;
	} = $props();

	const place = (el: HTMLElement) => {
		const r = el.getBoundingClientRect();
		el.style.left = Math.max(8, Math.min(x, innerWidth - r.width - 8)) + 'px';
		el.style.top = Math.max(8, y + r.height > innerHeight - 8 ? y - r.height : y) + 'px';
		const off = () => onclose();
		for (const w of ['petrel:closemenus', 'blur', 'resize', 'wheel']) window.addEventListener(w, off, { passive: true });
		return () => {
			for (const w of ['petrel:closemenus', 'blur', 'resize', 'wheel']) window.removeEventListener(w, off);
		};
	};
	const run = (fn: () => void) => () => {
		// Closed first, it wouldn't know its event any more.
		fn();
		onclose();
	};
</script>

<div class="pop-wrap event-menu" {@attach place} data-testid="event-menu">
	<div class="pop" role="menu">
		{#if answers}
			<button role="menuitem" onclick={run(() => onanswer('accepted'))}><Icon name="check" size={16} />{t('cal.accept')}</button>
			<button role="menuitem" onclick={run(() => onanswer('tentative'))}><Icon name="clock" size={16} />{t('cal.maybe')}</button>
			<button role="menuitem" onclick={run(() => onanswer('declined'))}><Icon name="x" size={16} />{t('cal.decline')}</button>
			<hr />
		{/if}
		{#if !readonly}<button role="menuitem" onclick={run(onedit)}><Icon name="edit" size={16} />{t('cal.edit')}</button>{/if}
		{#if copies}<button role="menuitem" onclick={run(onduplicate)}><Icon name="copy" size={16} />{readonly ? t('cal.feed.copy') : t('cal.duplicate')}</button>{/if}
		{#if !readonly}<hr /><button role="menuitem" class="danger" onclick={run(ondelete)}><Icon name="trash" size={16} />{t('cal.delete')}</button>{/if}
	</div>
</div>

<style>
	.event-menu { position: fixed; z-index: 61; }
	.event-menu .pop { position: static; }
	hr { border: 0; border-top: 1px solid var(--border); margin: 5px 4px; }
	.danger, .danger:hover { color: var(--danger); }
</style>
