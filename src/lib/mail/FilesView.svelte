<script lang="ts">
	// Every attachment in one place, newest first, as Outlook's Files: find a
	// file by name, sender or kind, look at it, send it on, save it to keel
	// Office or go to the email it came with.
	import { onMount } from 'svelte';
	import { SvelteMap, SvelteSet } from 'svelte/reactivity';
	import { t, type MessageKey } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import Lightbox from './Lightbox.svelte';
	import PointerMenu from './PointerMenu.svelte';
	import { viewable } from './viewer';
	import AttachedMessage from './AttachedMessage.svelte';
	import { filePicker } from './filepicker.svelte';
	import { editable, editCopy, keepFiles } from './provider';
	import type { MailStore } from './store.svelte';
	import type { Attachment, Summary } from './types';
	import { dateGroup, display, fmtLong, fmtShort, locale, fileExt, ymd } from './util';

	let { store }: { store: MailStore } = $props();

	type Entry = { name: string; m: Summary };
	type Kind = 'all' | 'docs' | 'sheets' | 'slides' | 'pictures' | 'pdf' | 'other';
	const KINDS: Kind[] = ['all', 'docs', 'sheets', 'slides', 'pdf', 'pictures', 'other'];
	const EXT: Record<Exclude<Kind, 'all' | 'other'>, RegExp> = {
		docs: /\.(docx?|odt|rtf|txt|pages|md)$/i,
		sheets: /\.(xlsx?|ods|csv|numbers)$/i,
		slides: /\.(pptx?|odp|key)$/i,
		pdf: /\.pdf$/i,
		pictures: /\.(png|jpe?g|gif|webp|heic|svg|tiff?)$/i
	};
	const kindOf = (name: string): Kind => (Object.keys(EXT) as (keyof typeof EXT)[]).find((k) => EXT[k].test(name)) ?? 'other';

	let messages = $state<Summary[]>([]);
	// The server's total can count files it filters later (IMAP), so a
	// full page is what says there may be more.
	let more = $state(false);
	let loading = $state(false);
	let failed = $state('');
	let kind = $state<Kind>('all');
	let q = $state('');
	let busy = $state('');
	let attached = $state<{ messageId: string; part: string; name: string } | null>(null);

	// How the files are shown is kept in this browser.
	type Look = { list: boolean; sort: 'newest' | 'oldest' | 'name' | 'sender' };
	const SORTS = ['newest', 'oldest', 'name', 'sender'] as const;
	const LOOK = 'petrel_files';
	let look = $state<Look>({ list: false, sort: 'newest' });
	function setLook(l: Partial<Look>) {
		look = { ...look, ...l };
		try {
			localStorage.setItem(LOOK, JSON.stringify(look));
		} catch {
			// Private windows may refuse.
		}
	}

	let token = 0;
	async function load(next = false) {
		const mine = ++token;
		loading = true;
		failed = '';
		try {
			const res = await store.attachmentMessages(next ? messages.length : 0);
			if (mine !== token) return;
			messages = next ? [...messages, ...res.messages] : res.messages;
			more = res.messages.length >= 100;
		} catch (e) {
			if (mine === token) failed = (e as Error).message;
		} finally {
			if (mine === token) loading = false;
		}
	}
	$effect(() => {
		void store.account;
		messages = [];
		reach = STEP;
		load();
	});

	// A search goes on through older mail by itself until it has a screen
	// of files, up to so many messages; then it asks.
	const STEP = 500;
	let reach = $state(STEP);
	const looking = $derived(kind !== 'all' || !!q.trim());
	$effect(() => {
		if (!looking || !more || loading || failed || shown.length >= 24 || messages.length >= reach) return;
		const wait = setTimeout(() => load(true), 250);
		return () => clearTimeout(wait);
	});
	const back = $derived(messages.reduce((min, m) => (m.date < min ? m.date : min), messages[0]?.date ?? ''));

	const entries = $derived.by(() => {
		const seen = new Set<string>();
		const out: Entry[] = [];
		for (const m of messages) {
			if (m.mailboxRole === 'trash' || m.mailboxRole === 'junk') continue;
			for (const name of m.files ?? []) {
				// One message's file once, even when the conversation forwards it again.
				const key = m.id + '\u0001' + name;
				if (seen.has(key)) continue;
				seen.add(key);
				out.push({ name, m });
			}
		}
		return out;
	});
	const shown = $derived.by(() => {
		const words = q.toLowerCase().split(/\s+/).filter(Boolean);
		const out = entries.filter((e) => {
			if (kind !== 'all' && kindOf(e.name) !== kind) return false;
			const hay = `${e.name} ${display(e.m.from[0])} ${e.m.from[0]?.email ?? ''} ${e.m.subject}`.toLowerCase();
			return words.every((w) => hay.includes(w));
		});
		const newest = (a: Entry, b: Entry) => +new Date(b.m.date) - +new Date(a.m.date);
		const by = { newest, oldest: (a: Entry, b: Entry) => newest(b, a), name: (a: Entry, b: Entry) => a.name.localeCompare(b.name, undefined, { numeric: true }) || newest(a, b), sender: (a: Entry, b: Entry) => display(a.m.from[0]).localeCompare(display(b.m.from[0])) || newest(a, b) };
		return out.sort(by[look.sort]);
	});
	const headOf = (e: Entry) => (look.sort === 'name' ? '' : look.sort === 'sender' ? display(e.m.from[0]) : dateGroup(e.m.date));

	// Pictures show themselves, once they come into view. Their messages are
	// fetched for it a few at a time.
	const none = (name: string): Attachment => ({ id: '', name, type: '', size: 0, url: '' }) as Attachment;
	const keyOf = (e: Entry) => e.m.id + '\u0001' + e.name;
	const SHOWN = /\.(png|jpe?g|gif|webp)$/i;
	const PICTURE = /^image\/(png|jpe?g|gif|webp)$/;
	const pics = new SvelteMap<string, Attachment | null>();
	const queue: Entry[] = [];
	let running = 0;
	async function work() {
		if (running >= 3) return;
		const e = queue.shift();
		if (!e) return;
		running++;
		try {
			await picture(e);
		} finally {
			running--;
			void work();
		}
	}
	async function picture(e: Entry) {
		const k = keyOf(e);
		if (pics.has(k)) return;
		try {
			const a = await attachment(e);
			pics.set(k, PICTURE.test(a.type) ? a : null);
		} catch {
			pics.set(k, null);
		}
	}
	function preview(e: Entry) {
		return (el: HTMLElement) => {
			if (!SHOWN.test(e.name)) return;
			const io = new IntersectionObserver(
				(seen) => {
					if (!seen.some((x) => x.isIntersecting)) return;
					io.disconnect();
					queue.push(e);
					void work();
				},
				{ rootMargin: '200px' }
			);
			io.observe(el);
			return () => {
				io.disconnect();
				const i = queue.indexOf(e);
				if (i >= 0) queue.splice(i, 1);
			};
		};
	}
	// A big photo is no thumbnail: it waits until it's opened.
	const thumb = (e: Entry) => {
		const a = pics.get(keyOf(e));
		return a && a.size < 6 << 20 ? a.url : '';
	};

	// Looking at one goes on to the next of the list that can be shown.
	const canShow = (e: Entry) => viewable({ name: e.name, type: '' });
	const looked = new SvelteMap<string, Attachment>();
	async function fetchFor(e: Entry) {
		const k = keyOf(e);
		if (looked.has(k)) return;
		try {
			looked.set(k, pics.get(k) ?? (await attachment(e)));
		} catch {
			looked.set(k, { ...none(e.name), type: 'gone' });
		}
	}
	let lightbox = $state<{ list: Entry[]; index: number } | null>(null);
	const boxed = $derived((lightbox?.list ?? []).map((e) => looked.get(keyOf(e)) ?? none(e.name)));
	$effect(() => {
		if (!lightbox) return;
		const { list, index } = lightbox;
		for (const i of [index, index + 1, index - 1]) if (list[i]) void fetchFor(list[i]);
	});

	/** The file itself, from its message. */
	async function attachment(e: Entry): Promise<Attachment> {
		const full = await store.fetchMessage(e.m.id);
		const a = full.attachments.find((x) => x.name === e.name && !(x.inline && x.cid)) ?? full.attachments.find((x) => x.name === e.name);
		if (!a) throw new Error(t('m.files.gone'));
		return a;
	}

	async function open(e: Entry) {
		if (canShow(e)) {
			const list = shown.filter(canShow);
			return void (lightbox = { list, index: list.indexOf(e) });
		}
		// A tab can only open on the click itself: open it now, fill it later.
		const tab = /\.pdf$/i.test(e.name) ? window.open('about:blank', '_blank') : null;
		busy = keyOf(e);
		try {
			const a = await attachment(e);
			if (a.type === 'message/rfc822' || /\.eml$/i.test(a.name)) {
				const u = new URL(a.url, location.href).searchParams;
				attached = { messageId: u.get('id')!, part: u.get('part')!, name: a.name };
			} else if (tab) {
				tab.location.href = a.url;
			} else {
				save(a);
			}
		} catch (err) {
			tab?.close();
			store.notify((err as Error).message, undefined, true);
		} finally {
			busy = '';
		}
	}

	const save = (a: Attachment) => Object.assign(document.createElement('a'), { href: a.url + '&download=1', download: a.name }).click();
	/** Does something with the file once its message is here. */
	async function withFile(e: Entry, then: (a: Attachment) => void) {
		busy = keyOf(e);
		try {
			then(await attachment(e));
		} catch (err) {
			store.notify((err as Error).message, undefined, true);
		} finally {
			busy = '';
		}
	}
	const some = (n: number) => t('m.files.picked', { n });
	/** Does something with several files, once their messages are here. */
	async function withFiles(list: Entry[], then: (all: Attachment[]) => unknown) {
		if (list.length === 1) return withFile(list[0], (a) => void then([a]));
		working = true;
		try {
			const all: Attachment[] = [];
			for (const e of list) all.push(await attachment(e));
			await then(all);
		} catch (err) {
			store.notify((err as Error).message, undefined, true);
		} finally {
			working = false;
		}
	}
	const send = (list: Entry[]) =>
		withFiles(list, (all) => {
			const key = Date.now();
			store.compose({ accountId: list[0].m.accountId, subject: all.length === 1 ? all[0].name.replace(/\.[^.]+$/, '') : '', attachments: all.map((a, i) => ({ key: key + i, name: a.name, size: a.size, type: a.type, message: list[i].m.id, part: a.id })) });
			picked.clear();
		});
	const keep = (list: Entry[]) => keepFiles(store, (async () => { const all = []; for (const e of list) all.push(await attachment(e)); return all; })());

	/** One file as it is, several as a ZIP. */
	async function download(list: Entry[]) {
		if (list.length === 1) return withFile(list[0], save);
		working = true;
		try {
			const res = await fetch('/api/mail/attachments', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(list.map((e) => ({ id: e.m.id, name: e.name }))) });
			if (!res.ok) throw new Error((await res.json().catch(() => null))?.message ?? res.statusText);
			const zip = await res.blob();
			// Its end says how many files are in it, if it came whole.
			const end = new DataView(await zip.slice(-22).arrayBuffer());
			const got = end.byteLength === 22 && end.getUint32(0, true) === 0x06054b50 ? end.getUint16(10, true) : 0;
			if (!got) throw new Error(t('m.files.zipFailed'));
			const href = URL.createObjectURL(zip);
			Object.assign(document.createElement('a'), { href, download: `${t('m.files.title')} ${ymd(new Date())}.zip` }).click();
			setTimeout(() => URL.revokeObjectURL(href), 60_000);
			if (got < list.length) store.notify(t('m.files.zipSome', { n: got, all: list.length }), undefined, true);
			else picked.clear();
		} catch (err) {
			store.notify((err as Error).message, undefined, true);
		} finally {
			working = false;
		}
	}

	// Several at once: the box on each, Ctrl and Shift with a click, or X
	// and Ctrl+A.
	const picked = new SvelteSet<string>();
	let working = $state(false);
	let anchor = '';
	/** In the order shown; one a search hides isn't meant. */
	const chosen = $derived(picked.size ? shown.filter((e) => picked.has(keyOf(e))) : []);
	function pick(e: Entry, range = false) {
		const k = keyOf(e);
		const [a, b] = [shown.findIndex((x) => keyOf(x) === anchor), shown.findIndex((x) => keyOf(x) === k)];
		if (range && a >= 0) for (const x of shown.slice(Math.min(a, b), Math.max(a, b) + 1)) picked.add(keyOf(x));
		else if (!picked.delete(k)) picked.add(k);
		anchor = k;
	}
	const click = (ev: MouseEvent, e: Entry) => (ev.shiftKey || ev.metaKey || ev.ctrlKey ? pick(e, ev.shiftKey) : open(e));

	let menuFor = $state.raw<{ e: Entry; list: Entry[]; x: number; y: number } | null>(null);
	function context(ev: MouseEvent, e: Entry) {
		if (ev.shiftKey) return; // the browser's own
		ev.preventDefault();
		window.dispatchEvent(new CustomEvent('petrel:closemenus'));
		const r = (ev.currentTarget as HTMLElement).getBoundingClientRect();
		menuFor = { e, list: picked.has(keyOf(e)) ? chosen : [e], x: ev.clientX || r.left + 12, y: ev.clientY || r.top + 40 };
	}

	// The keyboard: / searches, the arrows (J and K) go through the files.
	let grid = $state<HTMLElement>();
	let search = $state<HTMLInputElement>();
	function keys(e: KeyboardEvent): boolean {
		if (lightbox || attached) return true;
		if (e.key === 'Escape' && chosen.length) {
			picked.clear();
			return true;
		}
		if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'a') {
			e.preventDefault();
			for (const x of shown) picked.add(keyOf(x));
			return true;
		}
		if (e.metaKey || e.ctrlKey || e.altKey) return false;
		if (e.key === 'x') {
			const card = document.activeElement?.closest<HTMLElement>('.fcard');
			const on = card && shown[Number(card.dataset.i)];
			if (on) pick(on);
			return !!on;
		}
		if (e.key === 'Escape') {
			if (!q) return false;
			q = '';
			return true;
		}
		if (e.key === '/') {
			e.preventDefault();
			search?.focus();
			return true;
		}
		const step: Record<string, [number, number]> = { ArrowRight: [1, 0], ArrowLeft: [-1, 0], ArrowDown: [0, 1], ArrowUp: [0, -1], j: [1, 0], k: [-1, 0] };
		const [x, y] = step[e.key] ?? [0, 0];
		if (!x && !y) return false;
		e.preventDefault();
		const all = [...(grid?.querySelectorAll<HTMLElement>('.fcard-main') ?? [])];
		const i = all.indexOf(document.activeElement?.closest('.fcard')?.querySelector<HTMLElement>('.fcard-main') as HTMLElement);
		let to = i < 0 ? all[0] : all[i + x];
		if (i >= 0 && y) {
			// The nearest one of the next row, which a heading may shorten.
			const at = all[i].getBoundingClientRect();
			const rows = all.map((el) => ({ el, r: el.getBoundingClientRect() })).filter(({ r }) => (y > 0 ? r.top > at.top + 4 : r.top < at.top - 4));
			const top = y > 0 ? Math.min(...rows.map(({ r }) => r.top)) : Math.max(...rows.map(({ r }) => r.top));
			to = rows.filter(({ r }) => Math.abs(r.top - top) < 4).sort((a, b) => Math.abs(a.r.left - at.left) - Math.abs(b.r.left - at.left))[0]?.el;
		}
		// Shift takes them along, as in the list of mail.
		if (e.shiftKey && to) {
			for (const el of [all[i], to]) {
				const on = shown[Number(el?.closest<HTMLElement>('.fcard')?.dataset.i ?? -1)];
				if (on) picked.add((anchor = keyOf(on)));
			}
		}
		to?.focus();
		to?.scrollIntoView({ block: 'nearest' });
		return true;
	}
	onMount(() => {
		try {
			const l = JSON.parse(localStorage.getItem(LOOK) ?? '{}');
			look = { list: l.list === true, sort: SORTS.includes(l.sort) ? l.sort : 'newest' };
		} catch {
			// As it comes.
		}
		store.viewKeys = keys;
		return () => (store.viewKeys = null);
	});
</script>

<section class="pane files" aria-label={t('m.files.title')}>
	{#if chosen.length}
	<div class="files-head picked" data-testid="files-picked">
		<button class="icon-btn" onclick={() => picked.clear()} title={t('acc.c.clear')} aria-label={t('acc.c.clear')}><Icon name="x" size={18} /></button>
		<b role="status">{some(chosen.length)}</b>
		{#if working}<span class="spinner"></span>{/if}
		<span class="spacer"></span>
		<button class="btn" disabled={working} onclick={() => download(chosen)}><Icon name="download" size={16} /><span>{t('m.a.download')}</span></button>
		<button class="btn" disabled={working || !store.accounts.length} onclick={() => send(chosen)}><Icon name="send" size={16} /><span>{t('m.files.sendShort')}</span></button>
		{#if filePicker.url}<button class="btn" disabled={working} onclick={() => keep(chosen)}><Icon name="folder" size={16} /><span>{t('m.r.saveTo', { x: filePicker.name })}</span></button>{/if}
	</div>
	{:else}
	<div class="files-head">
		<h2>{t('m.files.title')}</h2>
		{#if loading}<span class="spinner"></span>{/if}
		<span class="spacer"></span>
		<label class="files-search"><Icon name="search" size={16} /><input type="search" bind:this={search} bind:value={q} placeholder={t('m.files.search')} aria-label={t('m.files.search')} onkeydown={(e) => e.key === 'ArrowDown' && (search?.blur(), keys(e))} data-testid="files-search" /></label>
		<select value={look.sort} onchange={(e) => setLook({ sort: e.currentTarget.value as Look['sort'] })} aria-label={t('m.files.sort')} title={t('m.files.sort')} data-testid="files-sort">
			{#each SORTS as x (x)}<option value={x}>{t(`m.files.s_${x}`)}</option>{/each}
		</select>
		<button class="icon-btn" onclick={() => setLook({ list: !look.list })} title={look.list ? t('m.files.asCards') : t('m.files.asList')} aria-label={look.list ? t('m.files.asCards') : t('m.files.asList')} data-testid="files-layout"><Icon name={look.list ? 'apps' : 'rows'} size={18} /></button>
	</div>
	{/if}
	<div class="chips">
		{#each KINDS as k (k)}
			<button class={['chip', { on: kind === k }]} aria-pressed={kind === k} onclick={() => (kind = k)} data-testid="files-kind-{k}">{t(`m.files.k_${k}` as MessageKey)}</button>
		{/each}
	</div>
	{#if failed}<div class="list-error" role="alert"><Icon name="alert" size={16} /><span>{failed}</span><button class="btn sm" onclick={() => load()}>{t('m.net.retry')}</button></div>{/if}
	<div class={['files-grid', { rows: look.list, picking: chosen.length }]} bind:this={grid} data-testid="files-grid">
		{#each shown as e, i (keyOf(e))}
			{const head = $derived(headOf(e))}
			{const src = $derived(thumb(e))}
			{#if head && (i === 0 || head !== headOf(shown[i - 1]))}<h3>{head}</h3>{/if}
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div class={['fcard', { pic: SHOWN.test(e.name), picked: picked.has(keyOf(e)) }]} data-i={i} oncontextmenu={(ev) => context(ev, e)} {@attach preview(e)}>
				<button class="fcard-box" role="checkbox" aria-checked={picked.has(keyOf(e))} aria-label={t('m.files.pick', { x: e.name })} onmousedown={(ev) => ev.shiftKey && ev.preventDefault()} onclick={(ev) => pick(e, ev.shiftKey)}><span>{#if picked.has(keyOf(e))}<Icon name="check" size={14} />{/if}</span></button>
				<button class="fcard-main" onmousedown={(ev) => ev.shiftKey && ev.preventDefault()} onclick={(ev) => click(ev, e)} title={e.name} disabled={busy === keyOf(e)}>
					<span class="fcard-top">
						{#if src}<img {src} alt="" loading="lazy" onerror={() => pics.set(keyOf(e), null)} />{:else}<span class="att-ic k-{kindOf(e.name)}">{#if fileExt(e.name)}{fileExt(e.name)}{:else}<Icon name="file" size={18} />{/if}</span>{/if}
					</span>
					<span class="fcard-text">
						<b>{e.name}</b>
						<small class="fcard-from">{display(e.m.from[0])}<i>{' · ' + fmtShort(e.m.date)}</i></small>
						<small class="fcard-subj">{e.m.subject || t('m.noSubject')}</small>
					</span>
					<time datetime={e.m.date} title={fmtLong(e.m.date)}>{fmtShort(e.m.date)}</time>
				</button>
				<div class="fcard-actions">
					<button class="icon-btn sm" onclick={() => store.showMessage(e.m)} title={t('m.files.showMail')} aria-label={t('m.files.showMail')} data-testid="files-show-mail"><Icon name="mail" size={16} /></button>
					<button class="icon-btn sm" onclick={() => withFile(e, save)} title={t('m.a.download')} aria-label={t('m.a.download')} data-testid="files-download"><Icon name="download" size={16} /></button>
					<button class="icon-btn sm" onclick={() => send([e])} title={t('m.files.send')} aria-label={t('m.files.send')} data-testid="files-send"><Icon name="send" size={16} /></button>
					{#if editable(e.name)}<button class="icon-btn sm" onclick={() => editCopy(store, attachment(e))} title={t('m.r.editCopy', { x: filePicker.name })} aria-label={t('m.r.editCopy', { x: filePicker.name })} data-testid="files-edit"><Icon name="edit" size={16} /></button>{/if}
					{#if filePicker.url}<button class="icon-btn sm" onclick={() => keepFiles(store, attachment(e).then((a) => [a]))} title={t('m.r.saveTo', { x: filePicker.name })} aria-label={t('m.r.saveTo', { x: filePicker.name })}><Icon name="folder" size={16} /></button>{/if}
				</div>
			</div>
		{:else}
			{#if !loading && !(looking && more && messages.length < reach)}<div class="empty"><div class="big"><Icon name="clip" size={28} /></div><b>{t('m.files.none')}</b></div>{/if}
		{/each}
	</div>
	{#if more && looking}
		<div class="files-more" role="status">
			<span>{loading || messages.length < reach && shown.length < 24 ? t('m.files.looking') : t('m.files.back', { x: new Date(back).toLocaleDateString(locale(), { dateStyle: 'long' }) })}</span>
			{#if !loading && (messages.length >= reach || shown.length >= 24)}<button class="btn" onclick={() => ((reach = messages.length + STEP), load(true))} data-testid="files-older">{t('m.files.older')}</button>{/if}
		</div>
	{:else if more && !loading}
		<div class="files-more"><button class="btn" onclick={() => load(true)}>{t('m.files.more')}</button></div>
	{/if}
</section>
{#if lightbox}<Lightbox files={boxed} bind:index={lightbox.index} close={() => (lightbox = null)} {store} />{/if}
{#if menuFor}
	{const m = $derived(menuFor)}
	<PointerMenu
		x={m.x}
		y={m.y}
		testid="file-menu"
		onclose={() => (menuFor = null)}
		items={[
			m.list.length === 1 && { icon: 'file', label: t('m.files.open'), run: () => open(m.e) },
			m.list.length === 1 && { icon: 'mail', label: t('m.files.showMail'), run: () => store.showMessage(m.e.m) },
			m.list.length === 1 && 'line',
			{ icon: 'download', label: t('m.a.download') + (m.list.length > 1 ? ` (${m.list.length})` : ''), run: () => download(m.list) },
			{ icon: 'send', label: t('m.files.send'), run: () => send(m.list) },
			m.list.length === 1 && editable(m.e.name) && { icon: 'edit', label: t('m.r.editCopy', { x: filePicker.name }), run: () => editCopy(store, attachment(m.e)) },
			!!filePicker.url && { icon: 'folder', label: t('m.r.saveTo', { x: filePicker.name }), run: () => keep(m.list) }
		]}
	/>
{/if}
{#if attached}<AttachedMessage {...attached} {store} dark={store.dark} close={() => (attached = null)} />{/if}

<style>
	.files {
		display: flex;
		flex-direction: column;
		min-height: 0;
		overflow: auto;
	}
	.files-head {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 10px 14px;
		min-height: 57px;
		box-sizing: border-box;
		border-bottom: 1px solid var(--border);
	}
	.files-head.picked { position: sticky; top: 0; z-index: 3; background: var(--surface); }
	.files-head h2 {
		font-size: 17px;
		margin: 0;
		font-weight: 650;
	}
	.files-search { display: flex; align-items: center; gap: 8px; flex: 0 1 280px; min-width: 0; height: 36px; padding: 0 11px; border-radius: 10px; border: 1px solid var(--border); color: var(--text-3); }
	.files-search:focus-within { border-color: var(--accent); }
	.files-search input { flex: 1; min-width: 0; border: 0; background: none; outline: none; color: var(--text); font: inherit; font-size: 13.5px; }
	.files-head select { height: 36px; padding: 0 8px; border-radius: 10px; border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-size: 13.5px; }
	.files-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 12px; padding: 4px 14px 16px; }
	h3 { grid-column: 1 / -1; margin: 10px 0 0; font-size: 12.5px; font-weight: 620; color: var(--text-3); }
	.fcard { position: relative; border: 1px solid var(--border); border-radius: 12px; background: var(--surface); min-width: 0; overflow: hidden; }
	.fcard:hover { border-color: color-mix(in oklab, var(--accent) 40%, var(--border)); }
	.fcard-main { display: flex; flex-direction: column; width: 100%; padding: 0; border: 0; background: none; text-align: start; color: inherit; font: inherit; cursor: pointer; }
	.fcard:has(.fcard-main:focus-visible) { outline: 2px solid var(--accent); outline-offset: 1px; }
	.fcard-main:focus-visible { outline: none; }
	.fcard-box { position: absolute; z-index: 1; top: 0; inset-inline-start: 0; width: 40px; height: 40px; display: grid; place-items: center; padding: 0; border: 0; background: none; cursor: pointer; opacity: 0; }
	.fcard-box span { display: grid; place-items: center; width: 20px; height: 20px; border-radius: 6px; border: 1.5px solid var(--text-3); background: var(--surface); color: var(--accent-fg); }
	.fcard:hover .fcard-box, .picking .fcard-box, .fcard-box:focus-visible { opacity: 1; }
	.fcard-box:focus-visible { outline: none; }
	.fcard-box:focus-visible span { outline: 2px solid var(--accent); outline-offset: 1px; }
	.fcard.picked { border-color: var(--accent); box-shadow: inset 0 0 0 1px var(--accent); }
	.fcard.picked .fcard-text { background: var(--accent-soft); }
	.fcard.picked .fcard-box span { background: var(--accent-fill); border-color: var(--accent-fill); }
	.rows .fcard-box { position: static; flex: none; width: 32px; }
	.rows .fcard.picked { background: var(--accent-soft); box-shadow: none; }
	.rows .fcard.picked .fcard-text { background: none; }
	.fcard-top { display: grid; place-items: center; height: 116px; background: var(--surface-2); border-bottom: 1px solid var(--border); overflow: hidden; }
	.fcard-top img { width: 100%; height: 100%; object-fit: cover; min-height: 0; }
	.fcard-top .att-ic { width: 46px; height: 46px; font-size: 11.5px; border-radius: 11px; }
	.fcard-text { display: flex; flex-direction: column; min-width: 0; width: 100%; gap: 2px; padding: 9px 11px 11px; }
	.fcard-text > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.fcard-text b { font-size: 13px; }
	.fcard-text small { color: var(--text-3); font-size: 12px; }
	.fcard-text i { font-style: normal; }
	time { display: none; color: var(--text-3); font-size: 12px; }
	.fcard-actions { position: absolute; top: 8px; inset-inline-end: 8px; display: flex; gap: 2px; padding: 2px; border-radius: 10px; background: var(--surface); box-shadow: 0 1px 6px rgb(0 0 0/.18); opacity: 0; }
	.fcard:hover .fcard-actions, .fcard:focus-within .fcard-actions { opacity: 1; }

	/* With some selected, what's above the list is for all of them. */
	.files-grid.picking .fcard .fcard-actions { opacity: 0; pointer-events: none; }

	.files-grid.rows { display: block; }
	.rows h3 { margin: 14px 0 6px; }
	.rows .fcard { display: flex; align-items: center; border-width: 0 0 1px; border-radius: 0; }
	.rows .fcard:hover { background: var(--surface-2); }
	.rows .fcard-main { flex: 1; min-width: 0; flex-direction: row; align-items: center; gap: 12px; padding: 7px 6px; }
	.rows .fcard-top { width: 36px; height: 36px; flex: none; border: 0; border-radius: 9px; }
	.rows .fcard-top .att-ic { width: 36px; height: 36px; font-size: 9.5px; border-radius: 9px; }
	.rows .fcard-text { flex: 1; display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr) minmax(0, 2fr); gap: 14px; align-items: center; padding: 0; }
	.rows .fcard-text i { display: none; }
	.rows time { display: block; flex: none; width: 82px; text-align: end; }
	.rows .fcard-actions { position: static; background: none; box-shadow: none; }

	@media (hover: none) {
		.fcard-box { opacity: 1; }
		.fcard-actions { opacity: 1; }
		/* Always there, so under the picture rather than on it. */
		.files-grid:not(.rows) .fcard-actions { position: static; justify-content: space-around; border-top: 1px solid var(--border); border-radius: 0; background: none; box-shadow: none; }
	}
	@media (max-width: 720px) {
		.files { padding-bottom: calc(76px + env(safe-area-inset-bottom)); }
		.files-head { flex-wrap: wrap; }
		.files-head.picked { flex-wrap: nowrap; }
		.files-head.picked .btn span { display: none; }
		.files-search { order: 1; flex: 1 0 100%; height: 42px; }
		.files-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
		.rows .fcard-text { grid-template-columns: minmax(0, 1fr); gap: 1px; }
		.rows .fcard-text i { display: inline; }
		.rows .fcard-subj, .rows time, .rows .fcard-actions > :not(:first-child) { display: none; }
	}
	.att-ic.k-pictures {
		background: #8e4ec6;
	}
	.att-ic.k-docs {
		background: #3b6cf6;
	}
	.att-ic.k-sheets {
		background: #1f9d55;
	}
	.att-ic.k-slides {
		background: #e5732a;
	}
	.att-ic.k-other {
		background: #6b7280;
	}
	.files-more {
		display: flex;
		align-items: center;
		gap: 12px;
		font-size: 13px;
		color: var(--text-3);
		justify-content: center;
		padding: 0 0 20px;
	}
	.empty {
		grid-column: 1 / -1;
	}
</style>
