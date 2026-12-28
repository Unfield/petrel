<script lang="ts">
	// A picture in the text of a message being written: its size (also by
	// dragging its corners), a
	// description for who can't see it, and removing it, as in Gmail.
	import { t } from '@ternkit/tern';
	import { anchored } from './anchored';
	import Icon from './Icon.svelte';

	let { img, changed, close }: { img: HTMLImageElement; changed: () => void; close: () => void } = $props();

	// Widths that fit a phone and a normal reading pane.
	const SIZES = [['small', 240], ['medium', 480], ['original', 0]] as const;
	// svelte-ignore state_referenced_locally
	let width = $state(+(img.getAttribute('width') ?? 0));
	// svelte-ignore state_referenced_locally
	let alt = $state(img.alt);

	function size(w: number) {
		width = w;
		img.removeAttribute('height');
		if (img.style.height) img.style.height = 'auto';
		// Outlook goes by the attribute, others by the style.
		if (w) img.setAttribute('width', String(w));
		else img.removeAttribute('width');
		img.style.width = w ? `${w}px` : '';
		changed();
	}
	/** The picture on the screen, and how much of it the window's scrolling
	 * text hides, for the frame around it. */
	let at = $state({ x: 0, y: 0, w: 0, h: 0, clip: '' });
	function follow() {
		const r = img.getBoundingClientRect();
		let box = img.parentElement;
		while (box && !/auto|scroll/.test(getComputedStyle(box).overflowY)) box = box.parentElement;
		const b = box?.getBoundingClientRect() ?? new DOMRect(0, 0, innerWidth, innerHeight);
		const cut = [r.top - b.top, b.right - r.right, b.bottom - r.bottom, r.left - b.left].map((x) => `${Math.max(-8, -x)}px`);
		at = { x: r.x, y: r.y, w: r.width, h: r.height, clip: `inset(${cut.join(' ')})` };
	}
	function frame(el: HTMLElement) {
		el.showPopover?.();
		follow();
		const sizes = new ResizeObserver(follow);
		sizes.observe(img);
		addEventListener('scroll', follow, true);
		addEventListener('resize', follow);
		return () => (sizes.disconnect(), removeEventListener('scroll', follow, true), removeEventListener('resize', follow));
	}

	let dragging = $state(false);
	/** Never wider than the text, nor too small to take hold of. */
	const fit = (w: number) => {
		const line = img.closest('div')!;
		const s = getComputedStyle(line);
		return Math.round(Math.max(32, Math.min(w, line.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight))));
	};
	/** The menu comes along to where the picture now ends. */
	const settle = () => window.dispatchEvent(new Event('resize'));
	function drag(e: PointerEvent, side: 1 | -1) {
		if (e.button) return;
		e.preventDefault();
		const handle = e.currentTarget as HTMLElement;
		const from = e.clientX, was = img.getBoundingClientRect().width;
		handle.setPointerCapture(e.pointerId);
		dragging = true;
		const move = (e: PointerEvent) => size(fit(was + (e.clientX - from) * side));
		const end = () => {
			handle.removeEventListener('pointermove', move);
			handle.removeEventListener('lostpointercapture', end);
			dragging = false;
			settle();
		};
		handle.addEventListener('pointermove', move);
		handle.addEventListener('lostpointercapture', end);
	}
	function step(e: KeyboardEvent) {
		const by = { ArrowRight: 10, ArrowUp: 10, ArrowLeft: -10, ArrowDown: -10 }[e.key];
		if (!by) return;
		e.preventDefault();
		size(fit(at.w + by));
		settle();
	}
	function describe() {
		img.alt = alt.trim();
		changed();
	}
	function remove() {
		img.remove();
		changed();
		close();
	}
</script>

<div class="pop pic-pop" popover="manual" role="dialog" aria-label={t('m.c.pic.title')} {@attach anchored(() => img, close)} data-testid="picture-menu">
	<div class="frame" popover="manual" style:left="{at.x}px" style:top="{at.y}px" style:width="{at.w}px" style:height="{at.h}px" style:clip-path={at.clip} {@attach frame}>
		{#each [-1, 1] as const as side (side)}
			<button class={['grip', { left: side < 0 }]} role="slider" tabindex={side < 0 ? -1 : 0} aria-label={t('m.c.pic.size')} aria-valuenow={Math.round(at.w)} aria-valuemin={32} aria-valuemax={Math.max(32, Math.round(img.naturalWidth))} onpointerdown={(e) => drag(e, side)} onkeydown={step}></button>
		{/each}
		{#if dragging}<span class="now">{Math.round(at.w)} × {Math.round(at.h)}</span>{/if}
	</div>
	<div class="sizes">
		{#each SIZES as [k, w] (k)}
			<!-- A picture smaller than that has only its own size. -->
			{#if !w || img.naturalWidth > w}<button class={['chip', { on: width === w }]} aria-pressed={width === w} onclick={() => size(w)}>{t(`m.c.pic.${k}`)}</button>{/if}
		{/each}
		<button class="tb" onclick={remove} title={t('m.c.pic.remove')} aria-label={t('m.c.pic.remove')}><Icon name="trash" size={16} /></button>
	</div>
	<input bind:value={alt} oninput={describe} onkeydown={(e) => e.key === 'Enter' && close()} placeholder={t('m.c.pic.alt')} aria-label={t('m.c.pic.alt')} />
</div>

<style>
	.pic-pop {
		position: fixed;
		inset: auto;
		margin: 0;
		width: 320px;
		max-width: calc(100vw - 16px);
		box-sizing: border-box;
		padding: 10px;
		color: inherit;
	}
	.frame {
		position: fixed;
		inset: auto;
		margin: 0;
		padding: 0;
		border: 0;
		box-sizing: border-box;
		overflow: visible;
		background: none;
		outline: 2px solid var(--accent);
		pointer-events: none;
	}
	.frame .grip {
		position: absolute;
		inset-block-end: -7px;
		right: -7px;
		width: 14px;
		height: 14px;
		padding: 0;
		border: 2px solid var(--surface);
		border-radius: 50%;
		background: var(--accent);
		cursor: nwse-resize;
		pointer-events: auto;
		touch-action: none;
	}
	.frame .grip.left {
		right: auto;
		left: -7px;
		cursor: nesw-resize;
	}
	.now {
		position: absolute;
		inset-block-end: 8px;
		right: 12px;
		padding: 2px 8px;
		border-radius: 6px;
		background: rgb(0 0 0 / 0.7);
		color: #fff;
		font-size: 12px;
		white-space: nowrap;
	}
	.sizes {
		display: flex;
		align-items: center;
		gap: 6px;
	}
	.sizes .tb {
		margin-inline-start: auto;
	}
	input {
		width: 100%;
		height: 34px;
		margin-top: 8px;
		box-sizing: border-box;
		padding-inline: 10px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--surface-2);
		color: var(--text);
		font: inherit;
		font-size: 14px;
	}
</style>
