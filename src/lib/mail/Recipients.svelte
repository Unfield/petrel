<script lang="ts">
	// One address line (To, Cc or Bcc): every recipient is a chip, as in Gmail
	// and Outlook. The message keeps the line as text; what is being typed is
	// its end, so nothing typed is ever left out.
	import { t } from '@ternkit/tern';
	import { tick } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { emailsOn, formatAddress, isEmail, meant, parseAddress, splitAddresses } from './addresses';
	import { anchored } from './anchored';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';

	type Option = { name?: string; email: string; learned?: boolean; members?: { name?: string; email: string }[] };
	let {
		store,
		id,
		label,
		value,
		outside = [],
		onchange,
		ontake
	}: {
		store: MailStore;
		id: string;
		label: string;
		value: string;
		/** Those outside my company, while colleagues are on it too. */
		outside?: string[];
		onchange: (value: string) => void;
		/** Chips from another line were dropped here: that line gives them up. */
		ontake?: (from: string, addresses: string[]) => void;
	} = $props();

	let root = $state<HTMLDivElement>();
	let input = $state<HTMLInputElement>();
	let term = $state('');
	let within = $state(false);
	let over = $state(false);
	let options = $state<Option[]>([]);
	let active = $state(0);
	let timer: ReturnType<typeof setTimeout>;

	// The line may change from outside too (an @mention adds someone).
	const typing = $derived(term && value.endsWith(term) ? term : '');
	const chips = $derived(splitAddresses(typing ? value.slice(0, -typing.length) : value));
	// Fewer on a phone; one that can't be sent to is always in sight.
	const phone = new MediaQuery('max-width: 720px');
	const few = $derived(phone.current ? 2 : 4);
	const shown = $derived(within || chips.length <= few || chips.slice(few - 1).some((c) => !isEmail(parseAddress(c).email)) ? chips : chips.slice(0, few - 1));

	/** The same address can be on a line twice, in a draft or a link. */
	const keyed = $derived(shown.map((c, i) => ({ c, key: `${shown.slice(0, i).filter((x) => x === c).length}:${c}` })));

	export function focus() {
		input?.focus();
	}

	function set(list: string[], rest = '') {
		term = rest;
		onchange(list.length ? list.join(', ') + ', ' + rest : rest);
	}
	/** Adds what was typed, pasted or chosen, each person once. */
	function add(text: string[], rest = '') {
		const have = new Set(chips.map((c) => parseAddress(c).email.toLowerCase()));
		const list = [...chips];
		for (const x of text) {
			const e = parseAddress(x).email.toLowerCase();
			if (!e || have.has(e)) continue;
			have.add(e);
			list.push(formatAddress(parseAddress(x)));
		}
		set(list, rest);
	}
	function commit() {
		clearTimeout(timer);
		options = [];
		if (typing.trim()) add(splitAddresses(typing));
	}

	function typed(v: string) {
		const text = v.trimStart();
		// A separator ends an address, unless it is inside a quoted name.
		if (/[,;]\s*$/.test(text) && splitAddresses(text + 'x').length > splitAddresses(text).length) {
			clearTimeout(timer);
			options = [];
			add(splitAddresses(text));
			// All at once, as phones and dictation write it: the field hasn't
			// changed for Svelte, and would keep the text.
			if (input && !typing) input.value = '';
			return;
		}
		set(chips, text);
		clearTimeout(timer);
		const q = text.trim();
		if (!q) return void (options = []);
		timer = setTimeout(async () => {
			const found = await store.suggest(q);
			if (typing.trim() !== q || !within) return;
			const have = new Set(chips.map((c) => parseAddress(c).email.toLowerCase()));
			options = found.filter((o) => o.members || !have.has(o.email.toLowerCase()));
			active = 0;
		}, 120);
	}
	function choose(o: Option) {
		clearTimeout(timer);
		options = [];
		add((o.members ?? [o]).map(formatAddress));
		input?.focus();
	}

	/** Learned from a message, perhaps mistyped: not suggested again. */
	function forget(o: Option) {
		options = options.filter((x) => x !== o);
		active = Math.max(0, Math.min(active, options.length - 1));
		void store.forget(o.email);
		input?.focus();
	}
	/** The provider's name was mistyped: takes the right one. */
	function fix(i: number, email: string) {
		input?.focus();
		const { name } = parseAddress(chips[i]);
		set(chips.map((c, n) => (n === i ? formatAddress({ name, email }) : c)), typing);
	}

	function keys(e: KeyboardEvent) {
		if (e.isComposing) return;
		const plain = !e.metaKey && !e.ctrlKey && !e.altKey;
		if (options.length && plain) {
			if (e.key === 'ArrowDown') return (e.preventDefault(), void (active = (active + 1) % options.length));
			if (e.key === 'ArrowUp') return (e.preventDefault(), void (active = (active - 1 + options.length) % options.length));
			if (e.key === 'Delete' && e.shiftKey && options[active]?.learned) return (e.preventDefault(), forget(options[active]));
			if (e.key === 'Escape') return (e.stopPropagation(), void (options = []));
			// A whole address typed out is meant as it is.
			if ((e.key === 'Enter' || (e.key === 'Tab' && !e.shiftKey)) && !isEmail(typing.trim())) return (e.preventDefault(), choose(options[active]));
		}
		if (e.key === 'Enter' && plain) (e.preventDefault(), commit());
		else if (e.key === ' ' && isEmail(typing.trim())) (e.preventDefault(), commit());
		else if (!typing && chips.length && (e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'a') (e.preventDefault(), pickAll());
		else if (!typing && chips.length && (e.key === 'Backspace' || (e.key === 'ArrowLeft' && plain))) (e.preventDefault(), focusChip(chips.length - 1));
	}

	function pasted(e: ClipboardEvent) {
		const text = e.clipboardData?.getData('text/plain') ?? '';
		const list = splitAddresses(text);
		if (!list.length || (list.length < 2 && !isEmail(parseAddress(text).email))) return;
		e.preventDefault();
		clearTimeout(timer);
		options = [];
		add([...splitAddresses(typing), ...list]);
	}

	// ─── Chips ────────────────────────────────────────────
	/** The chips picked together, from one to another; and the one whose menu is open. */
	let picked = $state<{ from: number; to: number } | null>(null);
	let menu = $state(-1);
	const isPicked = (i: number) => !!picked && i >= Math.min(picked.from, picked.to) && i <= Math.max(picked.from, picked.to);
	function pickAll() {
		if (!chips.length) return;
		picked = { from: 0, to: chips.length - 1 };
		focusChip(chips.length - 1);
	}
	function removePicked() {
		input?.focus();
		set(chips.filter((_, i) => !isPicked(i)), typing);
		picked = null;
	}
	/** The address, or those picked, for the clipboard. */
	function copy(e: ClipboardEvent, cut = false) {
		const i = [...(root?.querySelectorAll('.rcpt') ?? [])].indexOf(document.activeElement!);
		if (i < 0 || !e.clipboardData) return;
		e.preventDefault();
		e.clipboardData.setData('text/plain', chips.filter((_, n) => (picked ? isPicked(n) : n === i)).join(', '));
		if (!cut) return;
		if (picked) removePicked();
		else void remove(i);
	}
	const focusChip = (i: number) => root?.querySelectorAll<HTMLElement>('.rcpt')[i]?.focus();
	// The field takes the focus first: a focused chip that goes away would
	// look like leaving the line.
	async function remove(i: number, back = true) {
		input?.focus();
		set(chips.filter((_, n) => n !== i), typing);
		if (!back) return;
		await tick();
		if (chips.length) focusChip(Math.min(i, chips.length - 1));
		else input?.focus();
	}
	/** Back to text, to correct it. */
	async function edit(i: number) {
		menu = -1;
		input?.focus();
		const text = chips[i];
		const rest = chips.filter((_, n) => n !== i);
		set(typing.trim() ? [...rest, ...splitAddresses(typing)] : rest, text);
		await tick();
		input?.focus();
		input?.select();
	}
	function chipKeys(e: KeyboardEvent, i: number) {
		if (e.target !== e.currentTarget) return;
		if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'a') return (e.preventDefault(), pickAll());
		if (e.metaKey || e.ctrlKey || e.altKey) return;
		menu = -1;
		if (e.shiftKey && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) {
			e.preventDefault();
			const to = Math.max(0, Math.min(chips.length - 1, i + (e.key === 'ArrowLeft' ? -1 : 1)));
			picked = { from: picked?.from ?? i, to };
			return focusChip(to);
		}
		if (picked && (e.key === 'Backspace' || e.key === 'Delete')) return (e.preventDefault(), removePicked());
		if (e.key === 'Escape' && picked) e.stopPropagation();
		if (e.key !== 'Shift') picked = null;
		if (e.key === 'Backspace' || e.key === 'Delete') (e.preventDefault(), void remove(i));
		else if (e.key === 'Enter' || e.key === 'F2') (e.preventDefault(), void edit(i));
		else if (e.key === 'ArrowLeft') (e.preventDefault(), focusChip(Math.max(0, i - 1)));
		else if (e.key === 'ArrowRight') (e.preventDefault(), i === chips.length - 1 ? input?.focus() : focusChip(i + 1));
		else if (e.key.length === 1) input?.focus(); // typing goes on in the field
	}

	/** Been in: the field keeps its room then, so nothing moves under a click. */
	let used = $state(false);
	const DRAG = 'application/x-petrel-address';
	function dropped(e: DragEvent) {
		over = false;
		const raw = e.dataTransfer?.getData(DRAG);
		if (!raw) return;
		e.preventDefault();
		e.stopPropagation();
		const { from, addresses } = JSON.parse(raw) as { from: string; addresses: string[] };
		if (from === id) return;
		add(addresses, typing);
		ontake?.(from, addresses);
	}
	/** Takes hold of a chip, or of all those picked with it. */
	function dragged(e: DragEvent, i: number) {
		menu = -1;
		const addresses = isPicked(i) ? chips.filter((_, n) => isPicked(n)) : [chips[i]];
		e.dataTransfer?.setData(DRAG, JSON.stringify({ from: id, addresses }));
		e.dataTransfer?.setData('text/plain', addresses.join(', '));
		if (addresses.length < 2) return;
		// How many there are: the browser would show the one alone.
		const el = document.createElement('div');
		el.className = 'drag-count';
		el.textContent = t('m.c.recipients', { n: addresses.length });
		root?.append(el);
		e.dataTransfer?.setDragImage(el, -12, -8);
		setTimeout(() => el.remove());
	}
	/** Where a pick with Shift begins: the chip clicked before. */
	let anchor = 0;
	function clicked(e: MouseEvent, i: number) {
		if (e.shiftKey) {
			menu = -1;
			picked = { from: Math.min(picked?.from ?? anchor, chips.length - 1), to: i };
			return focusChip(i);
		}
		anchor = i;
		picked = null;
		menu = menu === i ? -1 : i;
	}
	function left(e: FocusEvent) {
		if (root?.contains(e.relatedTarget as Node)) return;
		within = false;
		picked = null;
		menu = -1;
		commit();
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div
	class="ac"
	bind:this={root}
	onfocusin={() => (within = used = true)}
	onfocusout={left}
	ondragover={(e) => e.dataTransfer?.types.includes(DRAG) && (e.preventDefault(), e.stopPropagation(), (over = true))}
	ondragleave={(e) => !root?.contains(e.relatedTarget as Node) && (over = false)}
	ondrop={dropped}
	oncopy={(e) => copy(e)}
	oncut={(e) => copy(e, true)}
	onpaste={(e) => e.target !== input && (input?.focus(), pasted(e))}
>
	<div class={['rcpts', { over, used, line: phone.current && shown.length < chips.length }]} onclick={(e) => e.target === e.currentTarget && input?.focus()}>
	{#each keyed as { c, key }, i (key)}
		{const a = $derived(parseAddress(c))}
		{const bad = $derived(!isEmail(a.email))}
		{const right = $derived(meant(a.email))}
		{const out = $derived(outside.includes(a.email.toLowerCase()))}
		<span
			class={['rcpt', { bad, out, picked: isPicked(i) }]}
			role="button"
			tabindex="-1"
			title={bad ? t('m.c.badAddress', { x: a.email }) : (a.name ? `${a.name} <${a.email}>` : a.email) + (out ? ' · ' + t('card.external') : '')}
			draggable="true"
			aria-haspopup="menu"
			onclick={(e) => clicked(e, i)}
			ondragstart={(e) => dragged(e, i)}
			onkeydown={(e) => chipKeys(e, i)}
			ondblclick={() => edit(i)}
		>
			{#if bad}<Icon name="alert" size={13} />{/if}<span class="who">{a.name || a.email}</span>
			<button tabindex="-1" onclick={(e) => (e.stopPropagation(), (menu = -1), (picked = null), remove(i, false), input?.focus())} aria-label={t('m.c.removeRecipient', { x: a.name || a.email })}><Icon name="x" size={12} /></button>
		</span>
		{#if menu === i}
			<div class="pop chip-menu" popover="manual" role="menu" tabindex="-1" data-testid="chip-menu" onmousedown={(e) => e.preventDefault()} {@attach anchored(() => root?.querySelectorAll<HTMLElement>('.rcpt')[i], () => (menu = -1), false, true)}>
				<div class="chip-who">{#if a.name}<b>{a.name}</b>{/if}<span>{a.email}</span>{#if out}<em>{t('card.external')}</em>{/if}</div>
				<button role="menuitem" onclick={() => ((menu = -1), void navigator.clipboard?.writeText(a.email).then(() => store.notify(t('card.copied'))))}><Icon name="copy" size={16} />{t('card.copy')}</button>
				<button role="menuitem" onclick={() => edit(i)}><Icon name="pencil" size={16} />{t('m.c.editRecipient')}</button>
				<button role="menuitem" onclick={() => ((menu = -1), remove(i, false), input?.focus())}><Icon name="x" size={16} />{t('m.c.dropRecipient')}</button>
			</div>
		{/if}
		{#if right}<button class="meant" onmousedown={(e) => e.preventDefault()} onclick={() => fix(i, right)} data-testid="meant"><Icon name="alert" size={13} />{t('m.c.meant', { x: right })}</button>{/if}
	{/each}
	{#if shown.length < chips.length}
		<button class="rest" onmousedown={(e) => (e.preventDefault(), input?.focus())} onclick={() => input?.focus()} title={chips.slice(shown.length).map((x) => parseAddress(x).name || parseAddress(x).email).join(', ')}>{t('m.c.moreRecipients', { n: chips.length - shown.length })}</button>
	{/if}
	<input
		{id}
		bind:this={input}
		value={typing}
		oninput={(e) => typed(e.currentTarget.value)}
		onkeydown={keys}
		onpaste={pasted}
		aria-label={label}
		aria-autocomplete="list"
		autocomplete="off"
		autocapitalize="off"
		spellcheck="false"
		inputmode="email"
	/>
	</div>
	{#if options.length}
		<div class="ac-list" role="listbox">
			{#each options as o, i (o.members ? 'g:' + o.name : o.email)}
				<div class={['opt', { on: i === active }]} role="presentation">
				<button class={{ on: i === active, group: o.members }} role="option" aria-selected={i === active} tabindex="-1" onpointermove={() => (active = i)} onmousedown={(e) => (e.preventDefault(), choose(o))}>
					{#if o.members}
						<Icon name="user" size={15} /><b>{o.name}</b><span>{t('m.c.groupOf', { n: o.members.length })}</span>
					{:else}
						<b>{o.name || o.email}</b>{#if o.name}<span>{o.email}</span>{/if}
					{/if}
				</button>
				{#if o.learned}<button class="forget" tabindex="-1" title={t('m.c.forget')} aria-label={t('m.c.forgetX', { x: o.email })} onmousedown={(e) => (e.preventDefault(), forget(o))}><Icon name="x" size={14} /></button>{/if}
				</div>
			{/each}
		</div>
	{/if}
</div>

<style>
	/* Many recipients scroll here; the suggestions hang outside. */
	.rcpts {
		flex: 1;
		min-width: 0;
		display: flex;
		max-height: 139px;
		overflow-y: auto;
		flex-wrap: wrap;
		align-items: center;
		gap: 4px;
		min-height: 43px;
		padding-block: 6px;
		box-sizing: border-box;
		cursor: text;
	}
	.rcpts.over {
		background: var(--accent-soft);
		border-radius: 8px;
	}
	.rcpts input {
		flex: 1 1 90px;
		height: 28px;
	}
	/* No empty line of its own below full ones until it's needed. */
	.rcpts:not(.used) .rcpt ~ input {
		flex-basis: 12px;
		min-width: 0;
	}
	/* Folded up on a phone: one line. */
	.rcpts.line {
		flex-wrap: nowrap;
	}
	.rcpts.line .rcpt {
		min-width: 0;
	}
	.rcpts.line .rest {
		flex: none;
	}
	.rcpts.line .rcpt ~ input {
		flex: 1 1 0;
		width: 0;
		min-width: 0;
	}
	.rcpt {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		max-width: 100%;
		height: 28px;
		box-sizing: border-box;
		padding-inline: 10px 4px;
		border-radius: 999px;
		border: 1px solid var(--border);
		background: var(--surface-2);
		color: var(--text);
		font-size: 13.5px;
		cursor: default;
		user-select: none;
	}
	.ac :global(.drag-count) {
		position: fixed;
		top: -100px;
		left: 0;
		padding: 5px 12px;
		border-radius: 999px;
		background: var(--accent-fill);
		color: var(--accent-fg);
		font-size: 14px;
		font-weight: 600;
		white-space: nowrap;
	}
	.rcpt .who {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.chip-menu {
		position: fixed;
		inset: auto;
		margin: 0;
		min-width: 230px;
		max-width: min(340px, calc(100vw - 16px));
		color: inherit;
	}
	.chip-who {
		display: grid;
		gap: 1px;
		padding: 8px 10px;
		margin-bottom: 4px;
		border-bottom: 1px solid var(--border);
		font-size: 13.5px;
		overflow-wrap: anywhere;
		user-select: text;
	}
	.chip-who span,
	.chip-who em {
		color: var(--text-3);
		font-size: 13px;
		font-style: normal;
	}
	.rcpt.picked,
	.rcpt:focus {
		outline: none;
		background: var(--accent-soft);
		border-color: var(--accent);
	}
	.rcpt.out {
		border-color: color-mix(in oklab, #d97706 55%, var(--border));
		background: color-mix(in oklab, #d97706 12%, var(--surface));
	}
	.rcpt.bad {
		color: var(--danger);
		border-color: var(--danger);
	}
	.rcpt button {
		display: grid;
		place-items: center;
		width: 20px;
		height: 20px;
		flex: none;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: none;
		color: var(--text-3);
		cursor: pointer;
	}
	.rcpt button:hover {
		background: color-mix(in oklab, var(--text) 12%, transparent);
		color: var(--text);
	}
	.meant {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		min-height: 28px;
		padding-inline: 8px;
		border: 0;
		border-radius: 8px;
		background: color-mix(in oklab, #d97706 14%, transparent);
		color: var(--text);
		font: inherit;
		font-size: 13px;
		text-align: start;
		cursor: pointer;
	}
	.meant:hover {
		background: color-mix(in oklab, #d97706 24%, transparent);
	}
	.opt {
		display: flex;
		align-items: center;
		border-radius: 8px;
	}
	.opt.on {
		background: var(--accent-soft);
	}
	.opt > button {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.opt .forget {
		width: 32px;
		height: 32px;
		flex: none;
		margin-inline-end: 4px;
		padding: 0;
		place-items: center;
		color: var(--text-3);
	}
	.opt .forget:hover {
		color: var(--text);
		background: color-mix(in oklab, var(--text) 10%, transparent);
	}
	.rest {
		height: 28px;
		padding-inline: 8px;
		border: 0;
		border-radius: 999px;
		background: none;
		color: var(--text-2);
		font: inherit;
		font-size: 13px;
		cursor: pointer;
	}
	.rest:hover {
		background: var(--surface-2);
	}
</style>
