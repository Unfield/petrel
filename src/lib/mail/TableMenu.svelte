<script lang="ts">
	// Insert a table by picking its size, or change the one the cursor is in.
	import { t } from '@ternkit/tern';
	import { anchored } from './anchored';
	import Icon from './Icon.svelte';
	import { addColumn, addRow, putCursor, remove } from './table';

	let { button, cell, insert, changed, close }: { button: () => HTMLElement | undefined; cell: HTMLTableCellElement | null; insert: (rows: number, cols: number) => void; changed: () => void; close: () => void } = $props();

	const ROWS = 6, COLS = 8;
	let at = $state({ r: 1, c: 1 });
	let grid = $state<HTMLElement>();

	function keys(e: KeyboardEvent) {
		const d = ({ ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] } as Record<string, [number, number]>)[e.key];
		if (!d) return;
		e.preventDefault();
		at = { r: Math.min(ROWS, Math.max(1, at.r + d[0])), c: Math.min(COLS, Math.max(1, at.c + d[1])) };
		grid?.querySelectorAll('button')[(at.r - 1) * COLS + at.c - 1]?.focus();
	}
	const run = (fn: (c: HTMLTableCellElement) => void) => () => {
		if (cell) fn(cell);
		changed();
		close();
	};
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="pop table-pop" popover="manual" role="menu" tabindex="-1" aria-label={t('m.c.table.title')} onmousedown={(e) => e.preventDefault()} {@attach anchored(button, close, true)} data-testid="table-menu">
	{#if cell}
		<button role="menuitem" onclick={run((c) => putCursor(addRow(c).cells[0]))}><Icon name="plus" size={16} />{t('m.c.table.addRow')}</button>
		<button role="menuitem" onclick={run(addColumn)}><Icon name="plus" size={16} />{t('m.c.table.addColumn')}</button>
		<hr />
		<button role="menuitem" onclick={run((c) => remove(c, 'row'))}><Icon name="minus" size={16} />{t('m.c.table.removeRow')}</button>
		<button role="menuitem" onclick={run((c) => remove(c, 'column'))}><Icon name="minus" size={16} />{t('m.c.table.removeColumn')}</button>
		<button role="menuitem" class="danger" onclick={run((c) => remove(c, 'table'))}><Icon name="trash" size={16} />{t('m.c.table.remove')}</button>
	{:else}
		<div class="pop-title">{t('m.c.table.size', at)}</div>
		<div class="grid" role="presentation" style:--cols={COLS} bind:this={grid} onkeydown={keys}>
			{#each { length: ROWS * COLS }, i (i)}
				{const r = Math.floor(i / COLS) + 1}
				{const c = (i % COLS) + 1}
				<button class={['size', { on: r <= at.r && c <= at.c }]} role="menuitem" tabindex={r === at.r && c === at.c ? 0 : -1} aria-label={t('m.c.table.size', { r, c })} onpointerenter={() => (at = { r, c })} onclick={() => insert(r, c)} {@attach (el) => void (i === 0 && el.focus())}></button>
			{/each}
		</div>
	{/if}
</div>

<style>
	.table-pop { position: fixed; inset: auto; margin: 0; min-width: 0; color: inherit; }
	.grid { display: grid; grid-template-columns: repeat(var(--cols), 22px); gap: 4px; padding: 2px 10px 10px; }
	.grid .size { width: 22px; height: 22px; min-height: 0; padding: 0; border: 1px solid var(--border); border-radius: 5px; background: var(--surface); }
	.grid .size.on { border-color: var(--accent); background: var(--accent-soft); }
	hr { border: 0; border-top: 1px solid var(--border); margin: 5px 4px; }
	.danger, .danger:hover { color: var(--danger); }
</style>
