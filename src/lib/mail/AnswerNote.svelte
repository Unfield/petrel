<script lang="ts">
	// A word to the organizer, sent along with my answer to an invitation;
	// after one that is given already, on its own.
	import { t } from '@ternkit/tern';

	let { note = $bindable(''), answered, busy = false, onsend, onclose }: { note?: string; /** I answered before: the note can go with that answer. */ answered: boolean; busy?: boolean; onsend: () => void; onclose: () => void } = $props();
	const focus = (el: HTMLTextAreaElement) => el.focus();
	function keys(e: KeyboardEvent) {
		if (e.key === 'Escape') onclose();
		else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && answered && note.trim() && !busy) onsend();
		else return;
		e.preventDefault();
		e.stopPropagation();
	}
</script>

<div class="answer-note" data-testid="answer-note">
	<textarea {@attach focus} rows="2" maxlength="2000" bind:value={note} onkeydown={keys} placeholder={t('cal.note.hint')} aria-label={t('cal.note.hint')}></textarea>
	{#if answered}<button class="btn primary sm" disabled={busy || !note.trim()} onclick={onsend}>{t('cal.note.send')}</button>
	{:else}<span>{t('cal.note.how')}</span>{/if}
</div>

<style>
	.answer-note { display: grid; justify-items: start; gap: 6px; margin-top: 8px; max-width: 460px; font-size: 13px; }
	textarea { font: inherit; font-size: 14px; box-sizing: border-box; width: 100%; padding: 8px 10px; border: 1px solid var(--border); border-radius: 9px; background: var(--surface); color: var(--text); resize: vertical; }
	span { color: var(--text-3); }
	@media (max-width: 720px) { textarea { font-size: 16px; } }
</style>
