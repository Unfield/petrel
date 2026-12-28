<script lang="ts">
	// The question asked with ask(), over everything else.
	import { t } from '@ternkit/tern';
	import { asked } from './question.svelte';

	const open = (el: HTMLDialogElement) => {
		el.showModal();
		el.querySelector<HTMLElement>('[data-first]')?.focus();
		return () => el.close();
	};
	function parts(link: string): [string, string, string] {
		try {
			const u = new URL(link);
			const rest = u.pathname + u.search + u.hash;
			return [u.protocol + '//', u.host, rest === '/' ? '' : rest.length > 160 ? rest.slice(0, 160) + '…' : rest];
		} catch {
			return ['', link, ''];
		}
	}
</script>

{#if asked.q}
	{const q = $derived(asked.q)}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
	<dialog
		class="ask-box"
		role="alertdialog"
		tabindex="-1"
		aria-labelledby="ask-title"
		aria-describedby={q.note || q.link ? 'ask-note' : undefined}
		data-testid="ask"
		{@attach open}
		oncancel={(e) => (e.preventDefault(), q.done(false))}
		onkeydown={(e) => e.stopPropagation()}
		onclick={(e) => (e.stopPropagation(), e.target === e.currentTarget && q.done(false))}
	>
		<div class="in">
			<h2 id="ask-title">{q.title}</h2>
			<div id="ask-note">
				{#if q.note}<p>{q.note}</p>{/if}
				{#if q.link}{const [a, host, b] = $derived(parts(q.link))}<p class="link" dir="ltr">{a}<b>{host}</b>{b}</p>{/if}
			</div>
			<div class="foot">
				<button class="btn" data-first={q.careful || undefined} onclick={() => q.done(false)}>{q.no ?? t('acc.box.cancel')}</button>
				<button class={['btn', q.danger ? 'risk' : 'primary']} data-first={!q.careful || undefined} onclick={() => q.done(true)}>{q.yes}</button>
			</div>
		</div>
	</dialog>
{/if}

<style>
	.ask-box { width: min(420px, calc(100vw - 32px)); padding: 0; border: 1px solid var(--border); border-radius: 16px; background: var(--surface); color: var(--text); box-shadow: 0 20px 60px rgb(0 0 0 / 0.3); outline: 0; }
	.ask-box::backdrop { background: rgb(0 0 0 / 0.32); }
	.in { padding: 20px; }
	h2 { margin: 0; font-size: 17px; font-weight: 650; line-height: 1.35; overflow-wrap: anywhere; }
	p { margin: 8px 0 0; font-size: 14px; line-height: 1.5; color: var(--text-2); }
	.link { padding: 9px 12px; border-radius: 9px; background: var(--surface-2); font-size: 13px; overflow-wrap: anywhere; color: var(--text-2); }
	.link b { color: var(--text); }
	.foot { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 8px; margin-top: 18px; }
	.foot .risk { background: light-dark(#c4181d, #d9363b); border-color: transparent; color: #fff; }
	.foot .risk:hover { filter: brightness(1.08); }
	@media (max-width: 480px) {
		.foot { flex-direction: column-reverse; }
		.foot .btn { justify-content: center; height: 42px; }
	}
	@media (prefers-reduced-motion: no-preference) {
		.ask-box { animation: ask-in 0.14s ease-out; }
		@keyframes ask-in { from { opacity: 0; transform: translateY(6px) scale(0.985); } }
	}
</style>
