<script lang="ts">
	// One address line (To, Cc or Bcc): every recipient is a chip, as in Gmail
	// and Outlook. The message keeps the line as text; what is being typed is
	// its end, so nothing typed is ever left out.
	import { t } from '@ternkit/tern';
	import { tick } from 'svelte';
	import { emailsOn, formatAddress, isEmail, meant, parseAddress, splitAddresses } from './addresses';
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
		/** A chip from another line was dropped here: that line gives it up. */
		ontake?: (from: string, address: string) => void;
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
	const FEW = 4;
	const shown = $derived(within || chips.length <= FEW ? chips : chips.slice(0, FEW - 1));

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
		input?.focus();
		const text = chips[i];
		const rest = chips.filter((_, n) => n !== i);
		set(typing.trim() ? [...rest, ...splitAddresses(typing)] : rest, text);
		await tick();
		input?.focus();
		input?.select();
	}
	function chipKeys(e: KeyboardEvent, i: number) {
		if (e.metaKey || e.ctrlKey || e.altKey) return;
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
		const { from, address } = JSON.parse(raw) as { from: string; address: string };
		if (from === id) return;
		add([address], typing);
		ontake?.(from, address);
	}
	function left(e: FocusEvent) {
		if (root?.contains(e.relatedTarget as Node)) return;
		within = false;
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
>
	<div class={['rcpts', { over, used }]} onclick={(e) => e.target === e.currentTarget && input?.focus()}>
	{#each shown as c, i (c)}
		{const a = $derived(parseAddress(c))}
		{const bad = $derived(!isEmail(a.email))}
		{const right = $derived(meant(a.email))}
		{const out = $derived(outside.includes(a.email.toLowerCase()))}
		<span
			class={['rcpt', { bad, out }]}
			role="button"
			tabindex="-1"
			title={bad ? t('m.c.badAddress', { x: a.email }) : (a.name ? `${a.name} <${a.email}>` : a.email) + (out ? ' · ' + t('card.external') : '')}
			draggable="true"
			ondragstart={(e) => (e.dataTransfer?.setData(DRAG, JSON.stringify({ from: id, address: c })), e.dataTransfer?.setData('text/plain', c))}
			onkeydown={(e) => chipKeys(e, i)}
			ondblclick={() => edit(i)}
		>
			{#if bad}<Icon name="alert" size={13} />{/if}<span class="who">{a.name || a.email}</span>
			<button tabindex="-1" onclick={(e) => (e.stopPropagation(), remove(i, false), input?.focus())} aria-label={t('m.c.removeRecipient', { x: a.name || a.email })}><Icon name="x" size={12} /></button>
		</span>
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
	.rcpt .who {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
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
