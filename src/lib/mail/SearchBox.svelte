<script lang="ts">
	// The search box in the top bar. While typing it suggests people, past
	// and saved searches and search words, as Gmail's does.
	import { keyOf, shown } from './keymap';
	import { t } from '@ternkit/tern';
	import Avatar from './Avatar.svelte';
	import Icon from './Icon.svelte';
	import SearchOptions from './SearchOptions.svelte';
	import { lastToken, operators, replaceLast, word } from './searchQuery';
	import { ROLE_FOLDERS, type MailStore } from './store.svelte';

	let { store, disabled = false, input = $bindable() }: { store: MailStore; disabled?: boolean; input?: HTMLInputElement } = $props();

	type Option = { key: string; icon?: string; title: string; sub?: string; email?: string; run: () => void };
	let open = $state(false);
	let at = $state(-1);
	let people = $state<{ name?: string; email: string }[]>([]);
	let timer: ReturnType<typeof setTimeout>;
	let asking = 0;
	// In words; the search box shows how it is written.
	const hints = [['m.so.unread', 'is:unread'], ['m.so.attachment', 'has:attachment'], ['m.so.starred', 'is:starred'], ['m.so.from', 'from:']] as const;

	function search(q: string) {
		clearTimeout(timer);
		store.search = q;
		store.checked.clear();
		void store.loadList();
		if (q) store.rememberSearch();
		open = false;
		at = -1;
		input?.focus();
	}
	/** Goes on typing with q, such as "from:". */
	function write(q: string) {
		store.search = q;
		at = -1;
		input?.focus();
		typed();
	}
	function typed() {
		open = true;
		at = -1;
		clearTimeout(timer);
		timer = setTimeout(() => {
			store.checked.clear();
			void store.loadList();
		}, 300);
		void suggest();
	}
	/** Whom the word being typed may be: a name, or what follows from: or to:. */
	async function suggest() {
		const n = ++asking;
		const { key, value } = lastToken(store.search);
		if (value.length < 2 || (key && key !== 'from' && key !== 'to')) return void (people = []);
		await new Promise((r) => setTimeout(r, 120));
		if (n !== asking) return;
		const found = await store.suggest(value);
		if (n === asking) people = found.filter((p) => p.email).slice(0, 5);
	}

	const options = $derived.by((): Option[] => {
		const q = store.search.trim();
		if (!q) return (store.prefs.recentSearches ?? []).map((r) => ({ key: 'r:' + r, icon: 'clock', title: r, run: () => search(r) }));
		const { key, value } = lastToken(store.search);
		const low = q.toLowerCase();
		const out: Option[] = [];
		const saved = (store.prefs.searches ?? []).filter((s) => (s.name + ' ' + s.q).toLowerCase().includes(low) && s.q !== q).slice(0, 3);
		for (const s of saved) out.push({ key: 's:' + s.q, icon: 'bookmark', title: s.name, sub: s.name === s.q ? undefined : s.q, run: () => search(s.q) });
		for (const r of (store.prefs.recentSearches ?? []).filter((r) => r.toLowerCase().includes(low) && r !== q && !saved.some((s) => s.q === r)).slice(0, 3))
			out.push({ key: 'r:' + r, icon: 'clock', title: r, run: () => search(r) });
		if (!key && value.length > 1)
			for (const o of operators.filter((o) => o.startsWith(value.toLowerCase())).slice(0, 4))
				out.push({ key: 'o:' + o, icon: 'filter', title: o, run: () => (o.endsWith(':') ? write(replaceLast(store.search, o)) : search(replaceLast(store.search, o))) });
		// Folders by name, the user's own too.
		if (key === 'in') {
			const roles = { inbox: 'inbox', sent: 'sent', drafts: 'drafts', archive: 'archive', trash: 'trash', junk: 'spam' } as const;
			const seen = new Set<string>();
			for (const a of store.accounts)
				for (const b of a.mailboxes) {
					const role = b.role in roles ? (b.role as keyof typeof roles) : null;
					const name = role ? t(`m.${role}`) : b.name;
					const q = `in:${role ? roles[role] : word(b.name)}`;
					if (seen.has(q) || seen.size > 7 || !(name + ' ' + b.name + ' ' + q.slice(3)).toLowerCase().includes(value.toLowerCase())) continue;
					seen.add(q);
					out.push({ key: 'f:' + q, icon: role ? (ROLE_FOLDERS.find((f) => f.id === role)?.icon ?? 'folder') : 'folder', title: name, sub: q, run: () => search(replaceLast(store.search, q)) });
				}
		}
		for (const p of people) out.push({ key: 'p:' + p.email, email: p.email, title: p.name || p.email, sub: p.name ? p.email : undefined, run: () => search(replaceLast(store.search, `${key || 'from'}:${word(p.email)}`)) });
		return out;
	});

	function keydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			if (!open) return void (open = true);
			if (!options.length) return;
			e.preventDefault();
			const step = e.key === 'ArrowDown' ? 1 : -1;
			at = at < 0 && step < 0 ? options.length - 1 : at + step >= options.length ? -1 : Math.max(-1, at + step);
		} else if (e.key === 'Enter') {
			if (open && at >= 0 && options[at]) {
				e.preventDefault();
				options[at].run();
			} else {
				search(store.search.trim());
				// The keys are for the results now; / comes back here.
				if (store.search) input?.blur();
			}
		} else if (e.key === 'Escape') {
			e.stopPropagation();
			if (open && store.search) open = false;
			else {
				if (store.search) search('');
				open = false;
				input?.blur();
			}
		}
	}
</script>

<!-- Clicks on the box, outside its buttons and panels, go to the field. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="msearch" onclick={(e) => (e.target === e.currentTarget || (e.target as Element).closest('svg:not(button svg)')) && input?.focus()}>
	<Icon name="search" />
	<input
		bind:this={input}
		type="search"
		role="combobox"
		aria-label={t('m.search')}
		aria-expanded={open && options.length > 0}
		aria-controls="search-suggestions"
		aria-activedescendant={open && at >= 0 ? 'search-opt-' + at : undefined}
		aria-autocomplete="list"
		bind:value={store.search}
		oninput={typed}
		onfocus={() => (open = !store.search)}
		onblur={() => ((open = false), (at = -1))}
		onkeydown={keydown}
		placeholder={t('m.search')}
		autocomplete="off"
		spellcheck="false"
		{disabled}
	/>
	{#if open && (!store.search || options.length)}
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div class="pop search-pop" onmousedown={(e) => e.preventDefault()} data-testid="search-suggestions">
			{#if !store.search.trim() && options.length}
				<div class="pop-title search-pop-head">{t('m.recent')}<button class="cc-toggle" onclick={() => store.setPref('recentSearches', [])}>{t('m.recentClear')}</button></div>
			{/if}
			<div role="listbox" id="search-suggestions" aria-label={t('m.search')}>
				{#each options as o, i (o.key)}
					<button role="option" id="search-opt-{i}" aria-selected={i === at} class={['s-opt', { on: i === at }]} tabindex="-1" onclick={o.run}>
						{#if o.email}<Avatar {store} email={o.email} name={o.title} size="28px" />{:else}<span class="s-ic"><Icon name={o.icon!} size={16} /></span>{/if}
						<span class="search-q">{o.title}</span>{#if o.sub}<span class="s-sub">{o.sub}</span>{/if}
					</button>
				{/each}
			</div>
			{#if !store.search.trim()}
				<div class="pop-title">{t('m.searchHints')}</div>
				<div class="search-hints">
					{#each hints as [label, h] (h)}<button class="chip" onclick={() => (h.endsWith(':') ? write(h) : search(h))} title={h}>{t(label)}{h.endsWith(':') ? ' …' : ''}</button>{/each}
				</div>
			{/if}
		</div>
	{/if}
	{#if store.search}<button class="icon-btn sm" onclick={() => search('')} aria-label={t('m.a.clear')}><Icon name="x" /></button>{/if}
	{#if !store.search}<kbd class="kbd">{shown(keyOf(store.prefs.keys, 'search')).join(' ')}</kbd>{/if}
	{#if !disabled}<SearchOptions {store} query={store.search} onsearch={search} />{/if}
</div>

<style>
	.s-opt { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 40px; padding: 5px 10px; border: 0; border-radius: 8px; background: none; color: var(--text); font: inherit; font-size: 14px; text-align: start; cursor: pointer; }
	.s-opt:hover, .s-opt.on { background: var(--surface-2); }
	.search-hints .chip { font-family: inherit; }
	.s-ic { width: 28px; display: grid; place-items: center; color: var(--text-3); flex: none; }
	.s-sub { color: var(--text-3); font-size: 12.5px; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
