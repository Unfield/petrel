<script lang="ts">
	// Where an event is: the guests' addresses, places of other events and
	// the address book's, as one types.
	import { t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';

	let { store, value = $bindable(''), guests }: { store: MailStore; value: string; guests: string[] } = $props();

	type Place = { text: string; who?: string };
	let open = $state(false);
	let active = $state(-1);
	let past = $state<string[]>([]);
	/** Where I was before, the most often first: read once, when first asked for. */
	let before: Promise<string[]> | undefined;

	function used(): Promise<string[]> {
		const day = 864e5, now = Date.now();
		return (before ??= store.myEvents(new Date(now - 180 * day), new Date(now + 60 * day)).then(
			(list) => {
				const n = new Map<string, number>();
				for (const e of list) {
					const at = e.location?.trim();
					if (at && at.length < 200 && !/https?:/.test(at)) n.set(at, (n.get(at) ?? 0) + 1);
				}
				return [...n].sort((a, b) => b[1] - a[1]).map(([at]) => at);
			},
			() => ((before = undefined), [])
		));
	}
	function look() {
		open = true;
		active = -1;
		if (!store.peopleLoaded) void store.loadPeople();
		void used().then((l) => (past = l));
	}
	const people = $derived(store.people.filter((c) => c.saved && c.more?.address).map((c) => ({ text: c.more!.address.split(/\s*\n\s*/).filter(Boolean).join(', '), who: c.name || c.email, all: [c.email, ...(c.others ?? [])], company: c.company })));
	const options = $derived.by<Place[]>(() => {
		if (!open) return [];
		const words = value.toLowerCase().split(/\s+/).filter(Boolean);
		const fits = (s: string) => words.every((w) => s.toLowerCase().includes(w));
		const invited = people.filter((p) => p.all.some((a) => guests.includes(a)));
		const found: Place[] = [...invited, ...past.map((text) => ({ text })), ...(words.length ? people : [])];
		return found.filter((p, i) => p.text !== value.trim() && fits(`${p.text} ${p.who ?? ''} ${'company' in p ? p.company : ''}`) && found.findIndex((o) => o.text === p.text) === i).slice(0, 6);
	});
	function pick(p: Place) {
		value = p.text;
		open = false;
	}
	function keys(e: KeyboardEvent) {
		if (!options.length) return;
		if (e.key === 'ArrowDown') (e.preventDefault(), (active = (active + 1) % options.length));
		else if (e.key === 'ArrowUp') (e.preventDefault(), (active = active <= 0 ? options.length - 1 : active - 1));
		else if (e.key === 'Enter' && active >= 0) (e.preventDefault(), pick(options[active]));
		else if (e.key === 'Escape') (e.stopPropagation(), (open = false));
	}
</script>

<div class="place">
	<input
		bind:value
		onfocus={look}
		oninput={() => ((open = true), (active = -1))}
		onkeydown={keys}
		onblur={() => (open = false)}
		placeholder={t('cal.location')}
		aria-label={t('cal.location')}
		role="combobox"
		aria-expanded={options.length > 0}
		aria-controls="ev-places"
		aria-activedescendant={active >= 0 && options[active] ? `ev-place-${active}` : undefined}
		aria-autocomplete="list"
		autocomplete="off"
	/>
	{#if options.length}
		<ul class="opts" id="ev-places" role="listbox" aria-label={t('cal.location')}>
			{#each options as p, i (p.text)}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li id="ev-place-{i}" role="option" aria-selected={i === active} class={{ on: i === active }} onmousedown={(e) => e.preventDefault()} onclick={() => pick(p)}>
					<Icon name={p.who ? 'user' : 'clock'} size={15} /><span><b>{p.text}</b>{#if p.who}<small>{p.who}</small>{/if}</span>
				</li>
			{/each}
		</ul>
	{/if}
</div>

<style>
	.place { position: relative; display: grid; }
	/* As the dialog's other fields. */
	input { font: inherit; font-size: 14px; height: 36px; padding-inline: 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); min-width: 0; box-sizing: border-box; }
	input:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
	.opts { position: absolute; top: 100%; inset-inline: 0; margin: 4px 0 0; padding: 4px; list-style: none; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; box-shadow: 0 8px 24px rgb(0 0 0 / 0.18); z-index: 4; }
	li { display: flex; align-items: center; gap: 10px; min-height: 38px; padding: 4px 8px; box-sizing: border-box; border-radius: 7px; color: var(--text-3); font-size: 13px; cursor: pointer; }
	li.on, li:hover { background: var(--surface-2); }
	li span { min-width: 0; display: grid; }
	b, small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	b { font-weight: 500; color: var(--text); }
	small { font-size: 12px; }
</style>
