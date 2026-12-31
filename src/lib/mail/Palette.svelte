<script lang="ts">
	import { keyOf, shown } from './keymap';
	import { i18n, t } from '@ternkit/tern';
	import { chooseLocale } from '$lib/shared.svelte';
	import { onMount } from 'svelte';
	import { formatAddresses } from './addresses';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import { keywordOf, ROLE_FOLDERS, type MailStore } from './store.svelte';
	import { folderTree } from './util';

	let { store }: { store: MailStore } = $props();

	type Cmd = { g: string; icon: string; label: string; sub?: string; kbd?: string; run: () => void };
	let q = $state('');
	let index = $state(0);
	let input = $state<HTMLInputElement>();
	let list = $state<HTMLElement>();
	const close = () => (store.ui.palette = false);

	// People whose name or address is typed.
	let people = $state<{ name?: string; email: string }[]>([]);
	let asking = 0;
	async function typed() {
		index = 0;
		const n = ++asking, value = q.trim();
		if (value.length < 2) return void (people = []);
		const found = await store.suggest(value);
		if (n === asking) people = found.filter((p) => p.email).slice(0, 5);
	}

	const commands = $derived.by<Cmd[]>(() => {
		const c: Cmd[] = [];
		const A = t('m.p.actions'), G = t('m.p.goto'), AP = t('m.p.appearance'), L = t('m.p.layout'), LG = t('m.p.language');
		c.push({ g: A, icon: 'pencil', label: t('m.compose'), kbd: shown(keyOf(store.prefs.keys, 'compose')).join(' '), run: () => store.compose() });
		c.push({ g: A, icon: 'external', label: t('m.h.composeApart'), kbd: shown(keyOf(store.prefs.keys, 'composeApart')).join(' '), run: () => store.composeApart() });
		c.push({ g: A, icon: 'calendar', label: t('cal.new'), run: () => { store.newEvent = { title: '', attendees: [], room: '' }; if (store.view !== 'calendar') store.showCalendar(); } });
		if (store.calendars.length) c.push({ g: A, icon: 'link', label: t('book.title'), run: () => (store.ui.booking = true) });
		c.push({ g: A, icon: 'checkSquare', label: t('m.p.newTask'), run: () => ((store.ui.tasks = true), requestAnimationFrame(() => requestAnimationFrame(() => document.querySelector<HTMLInputElement>('.tk-new input')?.focus()))) });
		c.push({ g: A, icon: 'sliders', label: t('m.s.title'), run: () => store.openSettings() });
		c.push({ g: A, icon: 'ban', label: t('m.sub.title'), run: () => (store.ui.subscriptions = true) });
		c.push({ g: A, icon: 'keyboard', label: t('m.h.title'), kbd: '?', run: () => (store.ui.help = true) });
		c.push({ g: A, icon: 'inbox', label: t('m.a.mailboxes'), run: () => (location.href = '/settings/mailboxes') });
		for (const f of ROLE_FOLDERS) c.push({ g: G, icon: f.icon, label: t('m.p.goTo', { x: t(`m.${f.id}`) }), run: () => store.go(f.id) });
		c.push({ g: G, icon: 'calendar', label: t('m.p.goTo', { x: t('cal.title') }), run: () => store.showCalendar() });
		c.push({ g: G, icon: 'contacts', label: t('m.p.goTo', { x: t('nav.contacts') }), kbd: 'G C', run: () => store.showContacts() });
		c.push({ g: G, icon: 'checkSquare', label: t('m.p.goTo', { x: t('m.tk.title') }), kbd: 'G K', run: () => (store.ui.tasks = true) });
		c.push({ g: G, icon: 'clip', label: t('m.p.goTo', { x: t('m.files.title') }), run: () => store.showFiles() });
		c.push({ g: G, icon: 'clock', label: t('m.p.goTo', { x: t('m.sl.title') }), run: () => (store.ui.scheduled = true) });
		c.push({ g: G, icon: 'bell', label: t('m.p.goTo', { x: t('m.fu.title') }), run: () => (store.ui.followUps = true) });
		for (const a of store.accounts)
			for (const x of folderTree(a.mailboxes)) c.push({ g: G, icon: 'folder', label: t('m.p.goTo', { x: x.path }), sub: store.accounts.length > 1 ? a.email : undefined, run: () => store.go(x.box.id, a.id) });
		for (const l of store.prefs.labels) c.push({ g: G, icon: 'tag', label: t('m.p.goTo', { x: l.name }), run: () => store.go('label:' + keywordOf(l.name)) });
		for (const s of store.prefs.searches ?? []) c.push({ g: G, icon: 'bookmark', label: t('m.p.goTo', { x: s.name }), sub: s.q, run: () => store.go('inbox', s.a, s.q) });
		for (const a of store.accounts) c.push({ g: G, icon: 'layers', label: t('m.p.goTo', { x: a.displayName || a.email }), run: () => store.go('inbox', a.id) });
		for (const [m, i] of [['light', 'sun'], ['dark', 'moon'], ['system', 'monitor']] as const)
			c.push({ g: AP, icon: i, label: t('m.p.mode', { x: t(`m.s.${m}`) }), run: () => store.setPref('mode', m) });
		for (const [id, n] of [['slate', 'Slate'], ['paper', 'Paper'], ['fjord', 'Fjord'], ['contrast', t('m.s.contrast')]] as const)
			c.push({ g: AP, icon: 'palette', label: t('m.p.theme', { x: n }), run: () => store.setPref('preset', id) });
		for (const v of ['right', 'below', 'off'] as const) c.push({ g: L, icon: 'layout', label: t('m.p.pane', { x: t(`m.s.${v}`) }), run: () => store.setPref('layout', v) });
		for (const v of ['compact', 'comfortable', 'spacious'] as const) c.push({ g: L, icon: 'rows', label: t('m.p.density', { x: t(`m.s.${v}`) }), run: () => store.setPref('density', v) });
		c.push({ g: L, icon: 'thread', label: t('m.p.threads'), run: () => store.setPref('threads', !store.prefs.threads) });
		for (const [v, n] of [['en', 'English'], ['de', 'Deutsch']]) if (i18n.locales.includes(v)) c.push({ g: LG, icon: 'globe', label: t('m.p.lang', { x: n }), run: () => chooseLocale(v) });
		c.push({ g: LG, icon: 'rtl', label: t('m.p.rtl'), run: () => store.setPref('rtl', !store.prefs.rtl) });
		for (const s of ['look', 'read', 'write', 'notify', 'calendar', 'labels', 'steps', 'boxes'] as const) c.push({ g: t('m.s.title'), icon: 'sliders', label: `${t('m.s.title')}: ${t(`m.s.at.${s}`)}`, run: () => store.openSettings(s) });
		const words = q.toLowerCase().trim().split(/\s+/).filter(Boolean);
		const found = c.filter((x) => words.every((w) => (x.label + ' ' + x.g).toLowerCase().includes(w)));
		if (!words.length) return found;
		for (const p of people) found.push({ g: t('m.p.people'), icon: 'pencil', label: t('m.p.writeTo', { x: p.name || p.email }), sub: p.name ? p.email : undefined, run: () => store.compose({ to: p.name ? formatAddresses([{ name: p.name, email: p.email }]) : p.email }) });
		// Whatever is typed can be looked for in the mail.
		const text = q.trim();
		found.push({ g: t('m.p.search'), icon: 'search', label: t('m.p.searchFor', { x: text }), run: () => store.go('inbox', store.account, text) });
		return found;
	});

	$effect(() => {
		void index;
		list?.querySelector('.p-item.on')?.scrollIntoView({ block: 'nearest' });
	});

	function run(i: number) {
		const c = commands[i];
		close();
		c?.run();
	}

	function keydown(e: KeyboardEvent) {
		const n = Math.max(commands.length, 1);
		if (e.key === 'ArrowDown') (e.preventDefault(), (index = (index + 1) % n));
		else if (e.key === 'ArrowUp') (e.preventDefault(), (index = (index - 1 + n) % n));
		else if (e.key === 'Enter') (e.preventDefault(), run(index));
		else if (e.key === 'Escape') (e.preventDefault(), close());
	}

	onMount(() => input?.focus());
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()}>
	<div class="palette" role="dialog" aria-modal="true" {@attach modal} aria-label={t('m.a.palette')}>
		<div class="p-input"><Icon name="command" /><input bind:this={input} bind:value={q} oninput={typed} onkeydown={keydown} placeholder={t('m.p.placeholder')} autocomplete="off" spellcheck="false" /><span class="kbd">Esc</span></div>
		<div class="p-list" bind:this={list}>
			{#each commands as c, i (i + c.label)}
				{#if i === 0 || commands[i - 1].g !== c.g}<div class="p-group">{c.g}</div>{/if}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<div class={['p-item', { on: i === index }]} role="option" aria-selected={i === index} tabindex="-1" onclick={() => run(i)} onmousemove={() => (index = i)}>
					<Icon name={c.icon} /><span class="p-name">{c.label}</span>{#if c.sub}<span class="p-sub">{c.sub}</span>{/if}{#if c.kbd}<span class="kbd">{c.kbd}</span>{/if}
				</div>
			{:else}
				<div class="p-empty">{t('m.p.empty')}</div>
			{/each}
		</div>
	</div>
</div>
