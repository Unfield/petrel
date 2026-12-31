<script lang="ts">
	// The address book, beside the mail: people on the left, one of them on
	// the right, with the mail exchanged with them.
	import { t } from '@ternkit/tern';
	import { onMount, untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { birthdayText, readBirthday, writeBirthday } from './birthday';
	import { apartPairs, byWeight, duplicates, foldIn } from './duplicates';
	import Avatar from './Avatar.svelte';
	import Icon from './Icon.svelte';
	import PointerMenu from './PointerMenu.svelte';
	import { ask } from './question.svelte';
	import type { MailStore } from './store.svelte';
	import type { Contact, ContactDetails, ProfileCard, Summary } from './types';
	import { display, fmtShort, locale } from './util';

	let { store }: { store: MailStore } = $props();

	const blank = (email = '', name = ''): Contact => ({ email, name, phone: '', company: '', notes: '', groups: [], saved: false, uses: 0 });
	const noMore = (): ContactDetails => ({ phones: [], title: '', address: '', website: '' });
	const nameOf = (c: { name?: string; email: string }) => c.name || c.email;
	const has = (c: Contact, g: string) => (c.groups ?? []).some((x) => x.toLowerCase() === g.toLowerCase());

	let group = $state('');
	let menu = $state('');
	let searchInput = $state<HTMLInputElement>();
	let file = $state<HTMLInputElement>();
	let list = $state<HTMLElement>();

	onMount(() => {
		void store.loadPeople();
		store.viewKeys = keys;
		const close = () => (menu = '');
		window.addEventListener('petrel:closemenus', close);
		return () => {
			store.viewKeys = null;
			window.removeEventListener('petrel:closemenus', close);
		};
	});

	// ─── The list ──────────────────────────────────────────

	const everyone = $derived(store.people.filter((c) => !store.leaving.has(c.email)));
	const known = $derived(new Set(everyone));
	const groups = $derived.by(() => {
		const by = new Map<string, { name: string; n: number }>();
		for (const c of everyone)
			for (const g of c.saved ? (c.groups ?? []) : []) {
				const k = g.toLowerCase();
				const x = by.get(k);
				if (x) x.n++;
				else by.set(k, { name: g, n: 1 });
			}
		return [...by.values()].sort((a, b) => a.name.localeCompare(b.name));
	});
	// A group whose last member left is gone.
	const shownGroup = $derived(groups.find((g) => g.name.toLowerCase() === group.toLowerCase()));

	// Who the server finds beyond the list: more people from mail, and the
	// company's directory.
	let found = $state<{ q: string; list: Contact[]; directory: Contact[] }>({ q: '', list: [], directory: [] });
	const q = $derived(store.peopleSearch.trim());
	$effect(() => {
		const asked = q;
		if (!asked) return;
		const timer = setTimeout(async () => {
			try {
				const r = await store.findPeople(asked);
				if (asked === q) found = { q: asked, list: [...r.saved, ...r.learned], directory: (r.directory ?? []).map((d) => blank(d.email.toLowerCase(), d.name)) };
			} catch {
				// What's loaded is still searched.
			}
		}, 200);
		return () => clearTimeout(timer);
	});
	const matches = (c: Contact) => {
		const text = `${c.name} ${c.email} ${c.company} ${c.phone} ${(c.groups ?? []).join(' ')} ${(c.others ?? []).join(' ')} ${c.more ? `${c.more.phones.join(' ')} ${c.more.title} ${c.more.address}` : ''}`.toLowerCase();
		return q.toLowerCase().split(/\s+/).every((w) => text.includes(w));
	};
	const listed = $derived.by(() => {
		if (!q) return everyone;
		const mine = everyone.filter(matches);
		const have = new Set(mine.map((c) => c.email));
		return found.q === q ? [...mine, ...found.list.filter((c) => !have.has(c.email) && !store.leaving.has(c.email))] : mine;
	});
	const saved = $derived(listed.filter((c) => c.saved && (!shownGroup || has(c, shownGroup.name))));
	const learned = $derived(shownGroup ? [] : listed.filter((c) => !c.saved));
	const directory = $derived(q && found.q === q && !shownGroup ? found.directory : []);
	const letter = (c: Contact) => {
		const l = nameOf(c).normalize('NFD')[0]?.toUpperCase() ?? '#';
		return /\p{L}/u.test(l) ? l : '#';
	};
	type Section = { title: string; people: Contact[] };
	const sections = $derived.by(() => {
		const out: Section[] = [];
		const sorted = [...saved].sort((a, b) => nameOf(a).localeCompare(nameOf(b), undefined, { sensitivity: 'base' }));
		for (const c of sorted) {
			const l = letter(c);
			if (out.at(-1)?.title === l) out.at(-1)!.people.push(c);
			else out.push({ title: l, people: [c] });
		}
		if (learned.length) out.push({ title: t('acc.c.learned'), people: learned });
		if (directory.length) out.push({ title: t('acc.c.directory'), people: directory });
		return out;
	});
	const order = $derived(sections.flatMap((s) => s.people));

	// ─── The person ────────────────────────────────────────

	const person = $derived(store.person ? (everyone.find((c) => c.email === store.person) ?? order.find((c) => c.email === store.person) ?? (store.peopleLoaded && !store.leaving.has(store.person) ? blank(store.person) : undefined)) : undefined);
	// A further address leads to whom it belongs.
	$effect(() => {
		const at = store.person;
		const c = at && everyone.find((x) => x.others?.includes(at));
		if (c) store.openPerson(c.email, false);
	});
	const addresses = $derived(person ? [person.email, ...(person.others ?? [])] : []);
	const addressKey = $derived(addresses.join(' '));

	// ─── Duplicates ────────────────────────────────────────

	const alike = $derived(duplicates(everyone, store.prefs.apart ?? []));
	let sorting = $state(false);
	let merging = $state(false);
	async function sort() {
		menu = '';
		if (!(await leave())) return;
		store.openPerson('');
		sorting = true;
	}
	async function merge(list: Contact[], open = false) {
		if (merging) return;
		merging = true;
		if (await store.mergePeople(list)) {
			picked.clear();
			if (open) store.openPerson(list[0].email);
		}
		merging = false;
	}
	const keepApart = (list: Contact[]) => store.setPref('apart', [...new Set([...(store.prefs.apart ?? []), ...apartPairs(list)])].slice(-1000));
	$effect(() => {
		if (store.person) sorting = false;
	});

	let mail = $state<{ of: string; list: Summary[] } | null>(null);
	let card = $state<ProfileCard | null>(null);
	$effect(() => {
		const email = store.person;
		const account = store.accounts[0]?.id;
		mail = card = null;
		if (!email || !account) return;
		void addressKey;
		store.mailWith(untrack(() => (addresses[0] === email ? addresses : [email]))).then(
			(l) => email === store.person && (mail = { of: email, list: l }),
			() => email === store.person && (mail = { of: email, list: [] })
		);
		untrack(() => store.card(account, email)).then((c) => email === store.person && (card = c));
	});
	const role = $derived(card?.found && (card.job_title || card.department) ? [card.job_title, card.department].filter(Boolean).join(' · ') : (person?.more?.title ?? ''));
	const website = $derived(person?.more?.website ? (/^https?:\/\//i.test(person.more.website) ? person.more.website : 'https://' + person.more.website) : '');
	const company = $derived(person?.company || (card?.found ? card.company : '') || '');
	const phones = $derived([...new Set([person?.phone, ...(person?.more?.phones ?? []), card?.found ? card.phone : '', card?.found ? card.mobile : ''].filter((x): x is string => !!x))]);

	const address = (c: { name?: string; email: string }) => (c.name ? `${c.name.replace(/[",<>]/g, '')} <${c.email}>` : c.email);
	const write = (to: Contact[]) => to.length && store.accounts.length && store.compose({ to: to.map(address).join(', ') + ', ' });
	function newEvent(c: Contact) {
		store.newEvent = { title: '', attendees: [c.email], room: '' };
		store.showCalendar();
	}

	// ─── Editing ───────────────────────────────────────────

	let editing = $state<Contact | null>(null);
	/** The birthday's parts, as they're typed. */
	let born = $state({ day: '', month: '', year: '' });
	const MONTHS = Array.from({ length: 12 }, (_, i) => new Intl.DateTimeFormat(locale(), { month: 'long' }).format(new Date(2000, i, 1)));
	function setBorn() {
		if (editing) editing.birthday = writeBirthday(born.day.trim(), born.month, born.year.trim()) || undefined;
	}
	let was = $state('');
	let before = '';
	let wrong = $state('');
	const wrongDay = $derived(!!wrong && wrong === t('e.birthday'));
	let saving = $state(false);
	let addingGroup = $state('');

	async function dropGroup(name: string) {
		if (await ask(t('acc.c.dropGroupSure', { x: name }), { yes: t('acc.c.dropGroup') })) void store.renameGroup(name, '');
	}
	/** Leaves the form, asking first if something would be lost. */
	async function leave(): Promise<boolean> {
		if (editing && JSON.stringify(editing) !== before && !(await ask(t('acc.c.unsaved'), { yes: t('m.ask.discard'), no: t('m.ask.keep'), danger: true }))) return false;
		editing = null;
		return true;
	}
	function edit(c: Contact) {
		sorting = false;
		editing = { ...$state.snapshot(c), groups: [...(c.groups ?? [])], others: [...(c.others ?? [])], more: { ...noMore(), ...$state.snapshot(c.more), phones: [...(c.more?.phones ?? [])] } };
		const b = readBirthday(c.birthday);
		born = { day: b ? String(b.day) : '', month: b ? String(b.month) : '', year: b?.year ? String(b.year) : '' };
		was = c.email;
		before = JSON.stringify(editing);
		wrong = addingGroup = '';
	}
	async function add() {
		if (!(await leave())) return;
		// What was searched for in vain is likely who to add.
		const fromSearch = q && !order.length ? (q.includes('@') ? blank(q) : blank('', store.peopleSearch.trim())) : blank();
		edit({ ...fromSearch, groups: shownGroup ? [shownGroup.name] : [] });
		was = '';
	}
	function joinGroup() {
		const g = addingGroup.replace(/,/g, ' ').trim();
		if (editing && g && !has(editing, g)) editing.groups.push(g);
		addingGroup = '';
	}
	/** The further address becomes the one the contact goes by. */
	function makeMain(i: number) {
		if (!editing?.others) return;
		const old = editing.email;
		editing.email = editing.others[i];
		editing.others[i] = old;
	}
	/** In bytes, as the server keeps them. */
	const MAX_NOTES = 4000;
	/** Who has an address typed here: the two can become one from the form. */
	const holder = $derived.by(() => {
		if (!editing || !wrong || wrongDay) return undefined;
		const those = store.holders(editing, was);
		return those.length === 1 ? those[0] : undefined;
	});
	async function mergeInto(h: Contact) {
		if (!editing || saving) return;
		joinGroup();
		saving = true;
		const c = $state.snapshot(editing) as Contact;
		c.others = (c.others ?? []).map((x) => x.trim()).filter(Boolean);
		try {
			let open = h.email;
			if (was) {
				// Theirs come with them; the address wanted as the main one stays that.
				const theirs = [h.email, ...(h.others ?? [])];
				const main = c.email.trim().toLowerCase();
				const mine = { ...c, email: theirs.includes(main) ? was : main, others: c.others.filter((x) => !theirs.includes(x.toLowerCase()) && x.toLowerCase() !== was) };
				await store.savePerson(mine, was);
				const list = theirs.includes(main) ? [h, mine] : [mine, h];
				open = list[0].email;
				was = mine.email; // saved, should the merging fail
				before = JSON.stringify(editing);
				if (!(await store.mergePeople(list))) return;
			} else {
				const old = $state.snapshot(h) as Contact;
				const both = foldIn(old, c);
				if (new TextEncoder().encode(both.notes ?? '').length > MAX_NOTES) throw new Error(t('e.mergeNotes'));
				await store.savePerson(both, old.email);
				store.notify(t('acc.c.addedTo', { x: nameOf(old) }), async () => {
					await store.savePerson(old, old.email).catch((err) => store.notify((err as Error).message, undefined, true));
				});
			}
			editing = null;
			store.openPerson(open, false);
		} catch (err) {
			wrong = (err as Error).message;
		} finally {
			saving = false;
		}
	}
	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!editing || saving) return;
		joinGroup();
		saving = true;
		wrong = '';
		try {
			const c = $state.snapshot(editing);
			c.others = c.others?.map((x) => x.trim()).filter(Boolean);
			const email = c.email.trim().toLowerCase();
			// The form goes at once, unless it likely needs a word: a day there
			// isn't, or an address someone else has.
			const sure = (!c.birthday || !!readBirthday(c.birthday)) && !store.taken(c, was);
			const saved = store.savePerson(c, was, !was);
			if (sure) {
				const form = { c, was, before, born: { ...born }, person: store.person };
				editing = null;
				store.openPerson(email, false);
				void saved.catch((err) => {
					const said = (err as Error).message;
					if (editing) return store.notify(said, undefined, true);
					// Not lost: it opens again, as it was typed.
					if (store.person === email) store.openPerson(form.person, false);
					({ was, before, born } = form);
					editing = { ...c, others: c.others ?? [], more: { ...noMore(), ...c.more } };
					wrong = said;
				});
				return;
			}
			await saved;
			editing = null;
			store.openPerson(email, false);
		} catch (err) {
			wrong = (err as Error).message;
		} finally {
			saving = false;
		}
	}
	/** Keeps someone from mail or the directory, with what's known of them. */
	async function keep(c: Contact) {
		try {
			await store.savePerson({ ...$state.snapshot(c), company, phone: phones[0] ?? '', more: { ...noMore(), phones: phones.slice(1), title: card?.found ? (card.job_title ?? '') : '' }, name: c.name || (card?.found ? (card.name ?? '') : '') });
			store.notify(t('card.added', { x: nameOf(c) }));
		} catch (err) {
			store.notify((err as Error).message, undefined, true);
		}
	}

	// ─── Selecting ─────────────────────────────────────────

	const picked = new SvelteSet<string>();
	let anchor = '';
	const chosen = $derived(everyone.filter((c) => picked.has(c.email)));
	function pick(e: MouseEvent, c: Contact) {
		const rows = order.filter((x) => known.has(x));
		const [a, b] = [rows.findIndex((x) => x.email === anchor), rows.findIndex((x) => x.email === c.email)];
		if (e.shiftKey && a >= 0) for (const x of rows.slice(Math.min(a, b), Math.max(a, b) + 1)) picked.add(x.email);
		else if (picked.has(c.email)) picked.delete(c.email);
		else picked.add(c.email);
		anchor = c.email;
	}
	/** Shift and an arrow select on from the open one, as in the list of mail. */
	async function extend(by: number) {
		if (person && known.has(person)) picked.add(person.email);
		await step(by);
		if (person && known.has(person)) picked.add((anchor = person.email));
	}
	// Right-click, for one of them or for all that are selected.
	let menuFor = $state.raw<{ who: Contact[]; x: number; y: number } | null>(null);
	function context(e: MouseEvent, c: Contact) {
		if (e.shiftKey) return; // the browser's own
		e.preventDefault();
		window.dispatchEvent(new CustomEvent('petrel:closemenus'));
		const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
		menuFor = { who: picked.has(c.email) ? chosen : [c], x: e.clientX || r.left + 12, y: e.clientY || r.bottom };
	}
	async function editThis(c: Contact) {
		if (!(await leave())) return;
		store.openPerson(c.email);
		edit(c);
	}
	async function open(e: MouseEvent, c: Contact) {
		if (e.shiftKey || e.metaKey || e.ctrlKey) {
			// From the open one, if none was selected yet.
			if (e.shiftKey && !picked.size) anchor = store.person;
			return known.has(c) && pick(e, c);
		}
		if (await leave()) store.openPerson(c.email);
	}
	function remove(who: Contact[]) {
		if (!who.length) return;
		// The next one takes their place, as in the list of mail.
		const gone = new Set(who.map((c) => c.email));
		if (gone.has(store.person)) {
			const at = order.findIndex((c) => c.email === store.person);
			const next = wide ? (order.slice(at + 1).find((c) => !gone.has(c.email)) ?? order.slice(0, at).findLast((c) => !gone.has(c.email))) : undefined;
			store.openPerson(next?.email ?? '', false);
		}
		editing = null;
		picked.clear();
		store.removePeople([...gone], t('acc.c.removed', { n: gone.size }));
	}
	async function toGroup(g: string) {
		const name = g.replace(/,/g, ' ').trim();
		if (!name) return;
		menu = '';
		addingGroup = '';
		await store.groupPeople(chosen.map((c) => c.email), name, !chosen.every((c) => has(c, name)));
	}

	let renaming = $state<string | null>(null);
	async function rename() {
		const to = renaming?.replace(/,/g, ' ').trim();
		renaming = null;
		if (!to || !shownGroup || to === shownGroup.name) return;
		const was = shownGroup.name;
		const done = store.renameGroup(was, to);
		group = to;
		if (!(await done) && group === to) group = was;
	}
	const focus = (el: HTMLInputElement) => el.focus();

	// Beside each other where there's room, else one at a time.
	let width = $state(1000);
	const wide = $derived(width >= 720);
	const detail = $derived(!!editing || !!person || sorting);

	async function step(by: number) {
		if (!order.length || !(await leave())) return;
		const at = order.findIndex((c) => c.email === store.person);
		const next = order[at < 0 ? 0 : Math.max(0, Math.min(order.length - 1, at + by))];
		store.openPerson(next.email, !store.person);
		requestAnimationFrame(() => list?.querySelector(`[data-email="${CSS.escape(next.email)}"]`)?.scrollIntoView({ block: 'nearest' }));
	}
	function keys(e: KeyboardEvent): boolean {
		const on = picked.size ? chosen : person && known.has(person) ? [person] : [];
		if (e.metaKey || e.ctrlKey) {
			if (e.shiftKey || e.key.toLowerCase() !== 'a' || editing || sorting) return false;
			e.preventDefault();
			for (const c of order) if (known.has(c)) picked.add(c.email);
			return true;
		}
		const k: Record<string, () => unknown> = {
			'/': () => searchInput?.focus(),
			j: () => step(1),
			ArrowDown: () => (e.shiftKey ? extend(1) : step(1)),
			k: () => step(-1),
			ArrowUp: () => (e.shiftKey ? extend(-1) : step(-1)),
			x: () => person && known.has(person) && (picked.has(person.email) ? picked.delete(person.email) : picked.add(person.email)),
			e: () => person && !editing && edit(person),
			n: () => add(),
			c: () => (on.length ? write(on) : store.accounts.length && store.compose()),
			'#': () => remove(on),
			Delete: () => remove(on)
		};
		if (e.key === 'Escape') {
			if (renaming !== null) renaming = null;
			else if (editing) void leave();
			else if (picked.size) picked.clear();
			else if (store.person) store.openPerson('');
			else if (sorting) sorting = false;
			else return false;
			return true;
		}
		if (!k[e.key]) return false;
		e.preventDefault();
		k[e.key]();
		return true;
	}
</script>

{#snippet avatar(c: Contact, lg = false)}
	<Avatar {store} email={c.email} name={nameOf(c)} class={lg ? 'huge' : ''}>{#if !lg}<span class="chk"><Icon name="check" size={16} /></span>{/if}</Avatar>
{/snippet}

<div class={['contacts', { wide, detail }]} bind:clientWidth={width}>
	{#if wide || !detail}
	<section class="pane people" aria-label={t('acc.c.title')}>
		<div class={['list-head', { bulk: picked.size }]}>
			{#if picked.size}
				<button class="tb" onclick={() => picked.clear()} title={t('acc.c.clear')} aria-label={t('acc.c.clear')}><Icon name="x" /></button>
				<span class="bulk-count">{t('acc.c.picked', { n: picked.size })}</span>
				<span class="spacer"></span>
				<button class="tb" onclick={() => write(chosen)} disabled={!store.accounts.length} title={t('acc.c.write')} aria-label={t('acc.c.write')}><Icon name="mail" /></button>
				<div class="pop-wrap">
					<button class="tb" onclick={(e) => (e.stopPropagation(), (menu = menu === 'group' ? '' : 'group'))} title={t('acc.c.group')} aria-label={t('acc.c.group')} aria-expanded={menu === 'group'}><Icon name="tag" /></button>
					{#if menu === 'group'}
						<div class="pop end" role="menu">
							{#each groups as g (g.name)}
								{const on = $derived(chosen.every((c) => has(c, g.name)))}
								<button class="lbl" role="menuitemcheckbox" aria-checked={on} onclick={() => toGroup(g.name)}><span class={['box', { on }]} style:--c="var(--accent)">{#if on}<Icon name="check" size={12} />{/if}</span>{g.name}</button>
							{/each}
							<form onsubmit={(e) => (e.preventDefault(), toGroup(addingGroup))}><input class="newlabel" bind:value={addingGroup} placeholder={t('acc.c.newGroup')} aria-label={t('acc.c.newGroup')} maxlength="60" /></form>
						</div>
					{/if}
				</div>
				{#if chosen.length > 1 && chosen.length <= 20 && chosen.every((c) => c.saved)}<button class="tb" disabled={merging} onclick={() => merge(byWeight(chosen), wide)} title={t('acc.c.merge')} aria-label={t('acc.c.merge')}><Icon name="merge" /></button>{/if}
				<button class="tb" onclick={() => remove(chosen)} title={t('acc.c.remove')} aria-label={t('acc.c.remove')}><Icon name="trash" /></button>
			{:else}
				<div class="lh-title">
					<div class="list-title">{t('acc.c.title')}</div>
					{#if everyone.some((c) => c.saved)}<div class="list-sub">{t('acc.c.inGroup', { n: everyone.filter((c) => c.saved).length })}</div>{/if}
				</div>
				<span class="spacer"></span>
				<button class="tb" onclick={add} title={t('acc.c.add')} aria-label={t('acc.c.add')} data-testid="contact-add"><Icon name="userPlus" /></button>
				<div class="pop-wrap">
					<button class="tb" onclick={(e) => (e.stopPropagation(), (menu = menu === 'more' ? '' : 'more'))} title={t('acc.c.more')} aria-label={t('acc.c.more')} aria-expanded={menu === 'more'}><Icon name="more" /></button>
					{#if menu === 'more'}
						<div class="pop end" role="menu">
							<button role="menuitem" onclick={sort} data-testid="contacts-duplicates"><Icon name="merge" size={16} />{t('acc.c.dupes')}{#if alike.length} <span class="n">{alike.length}</span>{/if}</button>
							<button role="menuitem" onclick={() => ((menu = ''), file?.click())}><Icon name="upload" size={16} />{t('acc.c.import')}</button>
							<a role="menuitem" href="/api/contacts/export" download="contacts.vcf" onclick={() => (menu = '')}><Icon name="download" size={16} />{t('acc.c.export')}</a>
						</div>
					{/if}
				</div>
			{/if}
			<input
				bind:this={file}
				type="file"
				accept=".vcf,.csv,text/vcard,text/x-vcard,text/csv"
				hidden
				data-testid="contacts-file"
				onchange={(e) => {
					const f = e.currentTarget.files?.[0];
					e.currentTarget.value = '';
					if (f) void store.importPeople(f);
				}}
			/>
		</div>
		<label class="find">
			<Icon name="search" size={15} />
			<input bind:this={searchInput} bind:value={store.peopleSearch} type="search" placeholder={t('acc.c.search')} aria-label={t('acc.c.search')} onkeydown={(e) => {
				if (e.key === 'Escape') (e.stopPropagation(), (store.peopleSearch = ''), e.currentTarget.blur());
				else if (e.key === 'Enter' && order.length) (e.currentTarget.blur(), void leave().then((ok) => ok && store.openPerson(order[0].email)));
				else if (e.key === 'ArrowDown') (e.preventDefault(), e.currentTarget.blur(), step(store.person ? 1 : 0));
			}} data-testid="contacts-search" />
		</label>
		{#if groups.length}
			<div class="chips" role="group" aria-label={t('acc.c.groups')}>
				<button class={['chip', { on: !shownGroup }]} aria-pressed={!shownGroup} onclick={() => (group = '')}>{t('acc.c.all')}</button>
				{#each groups as g (g.name)}
					<button class={['chip', { on: g === shownGroup }]} aria-pressed={g === shownGroup} onclick={() => (group = g === shownGroup ? '' : g.name)}><span class="g-name" title={g.name}>{g.name}</span> <span class="n">{g.n}</span></button>
				{/each}
			</div>
		{/if}
		{#if shownGroup}
			<div class="group-bar">
				{#if renaming !== null}
					<form onsubmit={(e) => (e.preventDefault(), rename())}><input {@attach focus} bind:value={renaming} onblur={rename} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (renaming = null))} aria-label={t('acc.c.renameGroup')} maxlength="60" /></form>
				{:else}
					<span>{t('acc.c.inGroup', { n: shownGroup.n })}</span>
					<span class="spacer"></span>
					<button class="btn sm" disabled={!store.accounts.length} onclick={() => write(everyone.filter((c) => c.saved && has(c, shownGroup.name)))}><Icon name="mail" size={14} />{t('acc.c.writeGroup', { x: shownGroup.name })}</button>
					<button class="tb" onclick={() => (renaming = shownGroup.name)} title={t('acc.c.renameGroup')} aria-label={t('acc.c.renameGroup')}><Icon name="edit" size={16} /></button>
					<button class="tb" onclick={() => dropGroup(shownGroup.name)} title={t('acc.c.dropGroup')} aria-label={t('acc.c.dropGroup')}><Icon name="trash" size={16} /></button>
				{/if}
			</div>
		{/if}
		<div class={['list', { selecting: picked.size }]} bind:this={list} data-testid="contacts-list">
			{#each sections as s (s.title)}
				<h3>{s.title}</h3>
				<ul>
					{#each s.people as c (c.email)}
						<li class={['row who', { checked: picked.has(c.email), open: c.email === store.person }]} data-email={c.email} oncontextmenu={(e) => context(e, c)}>
							{#if known.has(c)}
								<button class="av-btn" role="checkbox" aria-checked={picked.has(c.email)} aria-label={t('acc.c.pick', { x: nameOf(c) })} onclick={(e) => pick(e, c)}>{@render avatar(c)}</button>
							{:else}{@render avatar(c)}{/if}
							<button class="who-main" aria-current={c.email === store.person} onmousedown={(e) => e.shiftKey && e.preventDefault()} onclick={(e) => open(e, c)} ondblclick={(e) => !(e.shiftKey || e.metaKey || e.ctrlKey) && known.has(c) && editThis(c)}>
								<b>{nameOf(c)}</b>
								{#if c.name || c.company}<small>{[c.name ? c.email : '', c.company].filter(Boolean).join(' · ')}</small>{/if}
							</button>
						</li>
					{/each}
				</ul>
			{:else}
				{#if store.peopleLoaded}
					<div class="empty">
						<div class="big"><Icon name="contacts" size={28} /></div>
						<b>{q ? t('acc.c.noMatch') : t('acc.c.noneTitle')}</b>
						{#if !q}<span>{t('acc.c.none')}</span>{/if}
						<button class="btn" onclick={add}><Icon name="userPlus" size={16} />{t('acc.c.add')}</button>
					</div>
				{:else}
					{#each Array(8) as _, i (i)}
						<div class="row skeleton"><span class="av"></span><div class="r-main"><i style:width="{35 + ((i * 17) % 30)}%"></i><i style:width="{50 + ((i * 13) % 35)}%"></i></div></div>
					{/each}
				{/if}
			{/each}
		</div>
	</section>
	{/if}

	{#if wide || detail}
	<section class="pane person" aria-label={editing ? t('acc.c.editTitle') : person ? nameOf(person) : t('acc.c.title')} data-testid="contact">
		{#if editing}
			<form class="form" onsubmit={save}>
				<h2>{was ? t('acc.c.editTitle') : t('acc.c.add')}</h2>
				<label>{t('acc.c.name')}<input {@attach focus} bind:value={editing.name} autocomplete="off" maxlength="200" /></label>
				<label>{t('acc.c.mail')}<input type="email" bind:value={editing.email} required spellcheck="false" autocomplete="off" aria-invalid={!!wrong && !wrongDay} /></label>
				{#each editing.others ?? [] as _, i (i)}
					<div class="more-mail">
						<input type="email" bind:value={editing.others![i]} aria-label={t('acc.c.otherMail')} spellcheck="false" autocomplete="off" maxlength="254" />
						<button type="button" class="tb" disabled={!editing.others![i].trim()} onclick={() => makeMain(i)} title={t('acc.c.makeMain')} aria-label={t('acc.c.makeMain')}><Icon name="star" size={16} /></button>
						<button type="button" class="tb" onclick={() => editing?.others?.splice(i, 1)} title={t('acc.c.dropMail')} aria-label={t('acc.c.dropMail')}><Icon name="x" size={16} /></button>
					</div>
				{/each}
				{#if (editing.others?.length ?? 0) < 20}<button type="button" class="link add-mail" onclick={() => editing && (editing.others = [...(editing.others ?? []), ''])}><Icon name="plus" size={14} />{t('acc.c.addMail')}</button>{/if}
				{#if wrong && !wrongDay}<p class="wrong" role="alert">{wrong}</p>{/if}
				{#if holder}
					{const h = $derived(holder)}
					<button type="button" class="btn sm merge-with" disabled={saving} onclick={() => mergeInto(h)} data-testid="merge-with"><Icon name="merge" size={16} />{t('acc.c.mergeWith', { x: nameOf(h) })}</button>
				{/if}
				<label>{t('acc.c.phone')}<input type="tel" bind:value={editing.phone} autocomplete="off" maxlength="50" /></label>
				{#each editing.more!.phones as _, i (i)}
					<div class="more-mail">
						<input type="tel" bind:value={editing.more!.phones[i]} aria-label={t('acc.c.otherPhone')} autocomplete="off" maxlength="50" />
						<button type="button" class="tb" onclick={() => editing?.more?.phones.splice(i, 1)} title={t('acc.c.dropPhone')} aria-label={t('acc.c.dropPhone')}><Icon name="x" size={16} /></button>
					</div>
				{/each}
				{#if editing.more!.phones.length < 20}<button type="button" class="link add-mail" onclick={() => editing?.more?.phones.push('')}><Icon name="plus" size={14} />{t('acc.c.addPhone')}</button>{/if}
				<div class="two">
					<label>{t('acc.c.company')}<input bind:value={editing.company} autocomplete="off" maxlength="200" /></label>
					<label>{t('acc.c.jobTitle')}<input bind:value={editing.more!.title} autocomplete="off" maxlength="200" /></label>
				</div>
				<label>{t('acc.c.address')}<textarea class="addr" rows="3" bind:value={editing.more!.address} autocomplete="off" maxlength="500"></textarea></label>
				<label>{t('acc.c.website')}<input inputmode="url" bind:value={editing.more!.website} spellcheck="false" autocapitalize="off" autocomplete="off" maxlength="300" /></label>
				<fieldset data-testid="contact-birthday">
					<legend>{t('acc.c.birthday')}</legend>
					<div class="born">
						<input inputmode="numeric" maxlength="2" bind:value={born.day} oninput={setBorn} placeholder={t('acc.c.day')} aria-label={t('acc.c.day')} />
						<select bind:value={born.month} onchange={setBorn} aria-label={t('acc.c.month')}><option value="">{t('acc.c.month')}</option>{#each MONTHS as m, i (i)}<option value={String(i + 1)}>{m}</option>{/each}</select>
						<input inputmode="numeric" maxlength="4" bind:value={born.year} oninput={setBorn} placeholder={t('acc.c.yearShort')} aria-label={t('acc.c.year')} />
					</div>
				</fieldset>
				{#if wrongDay}<p class="wrong" role="alert">{wrong}</p>{/if}
				<fieldset>
					<legend>{t('acc.c.groups')}</legend>
					<div class="pills">
						{#each [...new Set([...groups.map((g) => g.name), ...editing.groups])] as g (g)}
							{const on = $derived(has(editing, g))}
							<button type="button" class={['chip', { on }]} aria-pressed={on} onclick={() => editing && (editing.groups = on ? editing.groups.filter((x) => x.toLowerCase() !== g.toLowerCase()) : [...editing.groups, g])}>{#if on}<Icon name="check" size={12} />{/if}{g}</button>
						{/each}
						<input class="new-group" bind:value={addingGroup} placeholder={t('acc.c.newGroup')} aria-label={t('acc.c.newGroup')} maxlength="60" onkeydown={(e) => e.key === 'Enter' && addingGroup.trim() && (e.preventDefault(), joinGroup())} />
					</div>
				</fieldset>
				<label>{t('acc.c.notes')}<textarea rows="4" bind:value={editing.notes} maxlength="4000"></textarea></label>
				<div class="acts">
					<button class="btn primary" type="submit" disabled={saving}>{t('acc.settings.save')}</button>
					<button class="btn" type="button" onclick={leave}>{t('acc.box.cancel')}</button>
				</div>
			</form>
		{:else if person}
			<div class="person-head">
				{#if !wide}<button class="tb" onclick={() => store.openPerson('')} title={t('acc.c.back')} aria-label={t('acc.c.back')}><Icon name="back" /></button>{/if}
				<span class="spacer"></span>
				{#if person.saved}
					<button class="btn sm" onclick={() => edit(person)}><Icon name="edit" size={14} />{t('acc.c.edit')}</button>
				{:else}
					<button class="btn sm primary" onclick={() => keep(person)}><Icon name="userPlus" size={14} />{t('card.addContact')}</button>
				{/if}
				{#if known.has(person)}<button class="tb" onclick={() => remove([person])} title={t('acc.c.remove')} aria-label={t('acc.c.remove')}><Icon name="trash" /></button>{/if}
			</div>
			<div class="person-body">
				<div class="hero">
					{@render avatar(person, true)}
					<div>
						<h2>{nameOf(person)}</h2>
						{#if role || company}<p>{[role, company].filter(Boolean).join(' · ')}</p>{/if}
						{#if !person.saved}<p class="quiet">{t('acc.c.notSaved')}</p>{/if}
					</div>
				</div>
				<div class="acts">
					<button class="btn primary" onclick={() => write([person])} disabled={!store.accounts.length}><Icon name="mail" size={16} />{t('acc.c.writeTo')}</button>
					{#if store.canTask}<button class="btn" onclick={() => newEvent(person)}><Icon name="calendar" size={16} />{t('acc.c.event')}</button>{/if}
					{#if phones[0]}<a class="btn" href="tel:{phones[0].replace(/[^+\d]/g, '')}"><Icon name="phone" size={16} />{t('acc.c.call')}</a>{/if}
				</div>
				<ul class="facts">
					{#each addresses as a (a)}<li><Icon name="mail" size={16} /><span>{a}</span>{#if addresses.length > 1}<button class="tb" disabled={!store.accounts.length} title={t('acc.c.writeAt', { x: a })} aria-label={t('acc.c.writeAt', { x: a })} onclick={() => write([{ ...person, email: a }])}><Icon name="pencil" size={15} /></button>{/if}<button class="tb" title={t('card.copy')} aria-label={t('card.copy')} onclick={() => void navigator.clipboard?.writeText(a).then(() => store.notify(t('card.copied')))}><Icon name="copy" size={15} /></button></li>{/each}
					{#each phones as p (p)}<li><Icon name="phone" size={16} /><a href="tel:{p.replace(/[^+\d]/g, '')}">{p}</a></li>{/each}
					{#if card?.found && card.office}<li><Icon name="pin" size={16} /><span>{card.office}</span></li>{/if}
					{#if person.more?.address}<li><Icon name="pin" size={16} /><span class="addr-text">{person.more.address}</span><a class="map" href="https://www.openstreetmap.org/search?query={encodeURIComponent(person.more.address.replace(/\n+/g, ', '))}" target="_blank" rel="noopener noreferrer">{t('cal.map')}</a></li>{/if}
					{#if website}<li><Icon name="globe" size={16} /><a href={website} target="_blank" rel="noopener noreferrer">{person.more?.website.replace(/^https?:\/\//i, '').replace(/\/$/, '')}</a></li>{/if}
					{#if person.birthday}<li><Icon name="cake" size={16} /><span>{birthdayText(person.birthday)}</span></li>{/if}
					{#if person.groups?.length}<li><Icon name="tag" size={16} /><span class="pills">{#each person.groups as g (g)}<button class="chip" onclick={() => ((group = g), (store.peopleSearch = ''), !wide && store.openPerson(''))}>{g}</button>{/each}</span></li>{/if}
				</ul>
				{#if person.notes}<div class="notes"><h3>{t('acc.c.notes')}</h3><p>{person.notes}</p></div>{/if}
				{#if store.accounts.length}
					<div class="mails-head"><h3>{t('acc.c.recent')}</h3>{#if mail?.list.length}<button class="link" onclick={() => store.go('inbox', 'all', person.email)}>{t('acc.c.mails')}</button>{/if}</div>
					{#if !mail}<span class="spinner"></span>
					{:else}
						<ul class="mails">
							{#each mail.list as m (m.id)}
								<li><button onclick={async () => (await leave()) && store.showMessage(m)}>
									<Icon name={m.mailboxRole === 'sent' ? 'send' : 'mail'} size={15} />
									<span class="m-text"><b>{m.subject || t('m.noSubject')}</b><small>{m.mailboxRole === 'sent' ? '' : display(m.from[0]) + ' · '}{m.preview}</small></span>
									<time datetime={m.date}>{fmtShort(m.date)}</time>
								</button></li>
							{:else}<li class="quiet">{t('acc.c.noMail')}</li>{/each}
						</ul>
					{/if}
				{/if}
			</div>
		{:else if sorting}
			<div class="person-head">
				<button class="tb" onclick={() => (sorting = false)} title={t('acc.c.back')} aria-label={t('acc.c.back')}><Icon name={wide ? 'x' : 'back'} /></button>
				<h2 class="dupes-title">{t('acc.c.dupes')}</h2>
			</div>
			<div class="person-body" data-testid="duplicates">
				{#if alike.length}<p class="quiet">{t('acc.c.dupesHint')}</p>{/if}
				{#each alike as g (g.map((c) => c.email).join(' '))}
					<div class="dupe">
						{#each g as c (c.email)}
							<button class="dupe-one" onclick={() => store.openPerson(c.email)}>{@render avatar(c)}<span class="m-text"><b>{nameOf(c)}</b><small>{[c.email, ...(c.others ?? []), c.phone, c.company].filter(Boolean).join(' · ')}</small></span></button>
						{/each}
						<div class="acts">
							<button class="btn primary sm" disabled={merging || g.length > 20} onclick={() => merge(g)}>{t('acc.c.merge')}</button>
							<button class="btn sm" onclick={() => keepApart(g)}>{t('acc.c.apart')}</button>
						</div>
					</div>
				{:else}<div class="empty"><div class="big"><Icon name="check" size={28} /></div><b>{t('acc.c.dupesNone')}</b></div>{/each}
			</div>
		{:else}
			<div class="empty"><div class="big"><Icon name="contacts" size={28} /></div><b>{t('acc.c.pickOne')}</b></div>
		{/if}
	</section>
	{/if}
</div>

{#if menuFor}
	{const m = $derived(menuFor)}
	<PointerMenu
		x={m.x}
		y={m.y}
		testid="contact-menu"
		onclose={() => (menuFor = null)}
		items={[
			{ icon: 'mail', label: t('acc.c.write'), disabled: !store.accounts.length, run: () => write(m.who) },
			m.who.length === 1 && { icon: 'edit', label: t('acc.c.edit'), run: () => editThis(m.who[0]) },
			m.who.every((c) => known.has(c)) && 'line',
			m.who.every((c) => known.has(c)) && { icon: 'trash', label: t('acc.c.remove'), danger: true, run: () => remove(m.who) }
		]}
	/>
{/if}

<style>
	.contacts { display: grid; grid-template-columns: minmax(0, 1fr); min-height: 0; min-width: 0; height: 100%; }
	.contacts.wide { grid-template-columns: minmax(280px, 380px) minmax(0, 1fr); gap: 10px; }
	.contacts :global(ul) { list-style: none; margin: 0; padding: 0; }
	.pop.end { inset-inline: auto 0; }
	.find { display: flex; align-items: center; gap: 8px; margin: 10px 12px 2px; padding-inline: 12px; height: 36px; flex: none; border: 1px solid var(--border); border-radius: 10px; color: var(--text-3); }
	.find:focus-within { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
	.find input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--text); font: inherit; }
	.chip .n { opacity: .65; font-weight: 450; }
	.chips { border-bottom: 0; }
	.group-bar { display: flex; align-items: center; gap: 4px; padding: 0 8px 8px 14px; font-size: 12.5px; color: var(--text-3); }
	.group-bar form { flex: 1; }
	.group-bar input { width: 100%; }
	.btn.sm { height: 30px; padding-inline: 11px; font-size: 12.5px; }
	.btn:disabled { opacity: .5; cursor: default; }
	.list h3 { margin: 0; padding: 12px 14px 4px; font-size: 12px; font-weight: 650; color: var(--text-3); }
	li.row.who.who:not(#_) { cursor: default; padding-block: 0; border-bottom: 0; }
	.who-main { min-width: 0; display: grid; align-content: center; gap: 1px; min-height: calc(var(--avatar) + 2 * var(--row-py)); border: 0; background: none; color: inherit; font: inherit; text-align: start; cursor: pointer; padding: 0; }
	.who-main:focus-visible { outline-offset: -2px; }
	.who-main > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.who-main b { font-weight: 600; }
	.who-main small { color: var(--text-3); font-size: 12.5px; }
	.empty .btn { margin-top: 10px; }

	.person-head { display: flex; align-items: center; gap: 4px; padding: 8px 12px; min-height: 58px; border-bottom: 1px solid var(--border); flex: none; }
	.person-body, .form { overflow: auto; padding: 24px; flex: 1; min-height: 0; }
	.person-body > *, .form > * { max-width: 640px; }
	.hero { display: flex; gap: 18px; align-items: center; }
	.hero > div { min-width: 0; }
	.contacts :global(.av.huge) { --avatar: 72px; }
	h2 { margin: 0; font-size: 21px; font-weight: 680; letter-spacing: -.015em; overflow-wrap: anywhere; }
	.hero p { margin: 3px 0 0; color: var(--text-2); overflow-wrap: anywhere; }
	.pills .chip, .form .chip { max-width: 100%; height: auto; min-height: 28px; padding-block: 3px; border-radius: 14px; white-space: normal; overflow-wrap: anywhere; text-align: start; }
	.g-name { display: inline-block; max-width: 180px; overflow: hidden; text-overflow: ellipsis; vertical-align: bottom; }
	.quiet, .hero p.quiet { color: var(--text-3); font-size: 13px; }
	.acts { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 18px; }
	.acts .btn { font-weight: 500; }
	.facts { margin-top: 20px !important; border: 1px solid var(--border); border-radius: 12px; }
	.facts li { display: flex; align-items: center; gap: 12px; min-height: 44px; padding: 4px 6px 4px 14px; color: var(--text-3); }
	.facts li + li { border-top: 1px solid var(--border); }
	.facts span, .facts a { color: var(--text); min-width: 0; overflow-wrap: anywhere; flex: 1; }
	.facts .addr-text { white-space: pre-line; padding-block: 8px; line-height: 1.45; }
	.facts .map { flex: none; padding: 8px; color: var(--accent-ink); }
	.pills { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
	.notes h3, .mails-head h3 { margin: 0; font-size: 13px; font-weight: 650; color: var(--text-2); }
	.notes { margin-top: 22px; }
	.notes p { margin: 6px 0 0; white-space: pre-wrap; overflow-wrap: anywhere; }
	.mails-head { display: flex; justify-content: space-between; align-items: center; margin-top: 24px; min-height: 28px; }
	.link { border: 0; background: none; color: var(--accent-ink); font: inherit; font-size: 13px; font-weight: 550; cursor: pointer; padding: 4px; }
	@media (pointer: coarse) { .link { padding: 9px 6px; } }
	.mails li button { width: 100%; display: flex; gap: 12px; align-items: center; padding: 9px 10px; margin-inline: -10px; width: calc(100% + 20px); border: 0; border-radius: 10px; background: none; color: var(--text-3); font: inherit; text-align: start; cursor: pointer; }
	.mails li button:hover { background: var(--surface-2); }
	.m-text { flex: 1; min-width: 0; display: grid; }
	.m-text > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.m-text b { font-weight: 550; color: var(--text); font-size: 13.5px; }
	.m-text small, .mails time { font-size: 12.5px; }
	.mails time { white-space: nowrap; }

	.form { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; align-content: start; }
	.form label, .form legend { display: grid; gap: 6px; font-size: 13px; font-weight: 550; color: var(--text-2); }
	.form legend { padding: 0; margin-bottom: 8px; }
	.form fieldset { border: 0; padding: 0; margin: 0; min-width: 0; }
	.form input, .form textarea, .group-bar input { font: inherit; font-weight: 400; min-height: 40px; padding: 0 12px; border-radius: 10px; border: 1px solid var(--border); background: var(--surface); color: var(--text); min-width: 0; }
	.form input:focus-visible, .form textarea:focus-visible, .group-bar input:focus-visible { outline: 0; border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
	.more-mail { display: flex; align-items: center; gap: 4px; margin-top: -8px; }
	.more-mail input { flex: 1; }
	.add-mail { justify-self: start; display: inline-flex; align-items: center; gap: 6px; margin-top: -10px; }
	h2.dupes-title { font-size: 16px; }
	.dupe { margin-top: 16px; padding: 8px 14px 14px; border: 1px solid var(--border); border-radius: 12px; }
	.dupe-one { display: flex; align-items: center; gap: 12px; width: 100%; padding: 8px 0; border: 0; background: none; color: var(--text-3); font: inherit; text-align: start; cursor: pointer; }
	.dupe .acts { margin-top: 8px; }
	.born { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.6fr) minmax(0, 1.4fr); gap: 8px; }
	.form .born select { font: inherit; font-weight: 400; height: 40px; padding: 0 10px; border-radius: 10px; border: 1px solid var(--border); background: var(--surface); color: var(--text); min-width: 0; }
	.form textarea { padding-block: 10px; resize: vertical; }
	.form .new-group, .group-bar input { min-height: 30px; font-size: 12.5px; }
	.form .new-group { width: 130px; border-radius: 999px; }
	.two { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(200px, 100%), 1fr)); gap: 16px; }
	.wrong { margin: -8px 0 0; color: var(--danger); font-size: 13px; }
	.merge-with { justify-self: start; max-width: 100%; margin-top: -4px; }
	.form .acts { margin-top: 4px; }
	@media (max-width: 720px) {
		.person-body, .form { padding: 18px 16px 40px; }
		.contacts :global(.av.huge) { --avatar: 56px; }
		h2 { font-size: 18px; }
	}
</style>
