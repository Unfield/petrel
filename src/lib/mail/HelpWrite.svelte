<script lang="ts">
	// Help me write, as Gmail: the browser's on-device model writes the
	// email from a few words; shown only where the browser has one.
	import { i18n, t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import { canWrite, writeMail } from './translate';

	let { context, insert }: { context: () => { quoted: string; draft: string }; insert: (text: string) => void } = $props();

	const available = typeof window !== 'undefined' && canWrite();
	let open = $state(false);
	let btn = $state<HTMLButtonElement>();
	let pop = $state<HTMLDivElement>();
	let ask = $state('');
	let busy = $state(false);
	let failed = $state(false);

	async function write(e: SubmitEvent) {
		e.preventDefault();
		if (!ask.trim() || busy) return;
		busy = true;
		failed = false;
		try {
			const c = context();
			const text = await writeMail(ask.trim(), c.quoted, c.draft, i18n.locale || navigator.language);
			if (!text) throw new Error('empty');
			insert(text);
			open = false;
			ask = '';
		} catch {
			failed = true;
		} finally {
			busy = false;
		}
	}

	$effect(() => {
		if (!open || !pop || !btn) return;
		const p = pop, b = btn;
		p.showPopover?.();
		p.querySelector('textarea')?.focus();
		const place = () => {
			const r = b.getBoundingClientRect();
			const w = p.offsetWidth, h = p.offsetHeight;
			p.style.left = `${Math.round(Math.max(8, Math.min(r.left, innerWidth - w - 8)))}px`;
			p.style.top = `${Math.round(Math.max(8, r.top - h - 8))}px`;
		};
		place();
		const ro = new ResizeObserver(place);
		ro.observe(p);
		const away = (e: MouseEvent) => !busy && !p.contains(e.target as Node) && !b.contains(e.target as Node) && (open = false);
		const esc = (e: KeyboardEvent) => e.key === 'Escape' && !busy && (open = false);
		addEventListener('resize', place);
		addEventListener('mousedown', away, true);
		addEventListener('keydown', esc);
		return () => {
			ro.disconnect();
			removeEventListener('resize', place);
			removeEventListener('mousedown', away, true);
			removeEventListener('keydown', esc);
			if (p.isConnected) p.hidePopover?.();
		};
	});
</script>

{#if available}
	<button class={['tb', { on: open }]} bind:this={btn} onmousedown={(e) => e.preventDefault()} onclick={() => (open = !open)} title={t('m.hw.title')} aria-label={t('m.hw.title')} aria-expanded={open} data-testid="help-write"><Icon name="sparkles" size={17} /></button>
	{#if open}
		<div class="pop hw-pop" bind:this={pop} popover="manual" role="dialog" aria-label={t('m.hw.title')} tabindex="-1" data-testid="help-write-pop">
			<div class="pop-title">{t('m.hw.title')}</div>
			<form onsubmit={write}>
				<textarea bind:value={ask} rows="3" maxlength="1000" placeholder={t('m.hw.placeholder')} aria-label={t('m.hw.title')} disabled={busy} onkeydown={(e) => e.key === 'Enter' && (e.metaKey || e.ctrlKey) && e.currentTarget.form?.requestSubmit()}></textarea>
				{#if failed}<div class="hw-err">{t('m.hw.failed')}</div>{/if}
				<div class="hw-foot">
					<span class="hw-hint">{t('m.hw.hint')}</span>
					<button class="btn primary" type="submit" disabled={busy || !ask.trim()} data-testid="help-write-go">{busy ? t('m.hw.writing') : t('m.hw.write')}</button>
				</div>
			</form>
		</div>
	{/if}
{/if}

<style>
	.pop.hw-pop { position: fixed; inset: auto; margin: 0; width: 360px; min-width: 0; color: inherit; padding: 10px 12px; }
	.hw-pop .pop-title { padding: 0 0 8px; }
	textarea { width: 100%; box-sizing: border-box; resize: vertical; min-height: 72px; padding: 8px 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-size: 13.5px; }
	textarea:focus { outline: 2px solid var(--focus, var(--accent)); outline-offset: -1px; }
	.hw-err { color: var(--danger); font-size: 12.5px; margin-top: 6px; }
	.hw-foot { display: flex; align-items: center; gap: 8px; margin-top: 10px; }
	.hw-hint { flex: 1; font-size: 12px; color: var(--text-3); }
</style>
