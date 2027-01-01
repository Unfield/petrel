<script lang="ts">
	import { keyOf, shown } from './keymap';
	import { t, type MessageKey } from '@ternkit/tern';
	import { tick, untrack } from 'svelte';
	import { SvelteMap, SvelteSet } from 'svelte/reactivity';
	import { canSuggest, canSummarize, canTranslate, plainText, suggestReplies, summarizeHtml, translateHtml } from './translate';
	import { filePicker } from './filepicker.svelte';
	import { editable, editCopy, fileInvoice, handOver, keepFiles } from './provider';
	import { anchored } from './anchored';
	import { codeIn, linesOf } from './code';
	import Compose from './Compose.svelte';
	import Avatar from './Avatar.svelte';
	import Icon from './Icon.svelte';
	import InviteCard from './InviteCard.svelte';
	import Lightbox from './Lightbox.svelte';
	import { shownAs, viewable } from './viewer';
	import AttachedMessage from './AttachedMessage.svelte';
	import { canSpeak, pauseSpeaking, readableText, speak, speech, stopSpeaking } from './speak.svelte';
	import LabelMenu from './LabelMenu.svelte';
	import MoveMenu from './MoveMenu.svelte';
	import { Find } from './find.svelte';
	import FindBar from './FindBar.svelte';
	import MessageBody from './MessageBody.svelte';
	import { marked, markedWords } from './searchQuery';
	import PersonCard from './PersonCard.svelte';
	import SnoozeMenu from './SnoozeMenu.svelte';
	import type { MailStore } from './store.svelte';
	import type { Attachment, Message, Summary, DraggedPart } from './types';
	import { PART_TYPE, type Attachment as Att, type Summary as Sum } from './types';
	import { display, escapeHTML, fmtAgo, fmtDay, fmtShort, fmtSize, locale, fileExt, readSize, inText, isMac } from './util';

	// Messages shown with their own light colors in dark mode.
	const original = new SvelteSet<string>();
	// Messages shown translated by the browser (Chrome's built-in
	// Translator, on the device): the text and the language it came from.
	const translated = new SvelteMap<string, { text: string; from: string }>();
	let translatingId = $state('');
	async function translate(id: string) {
		const full = store.full.get(id);
		if (!full || translatingId) return;
		translatingId = id;
		try {
			const r = await translateHtml(full.subject, full.body.html, locale());
			if (r === 'same') store.notify(t('m.tr.same'));
			else translated.set(id, r);
		} catch (e) {
			store.notify(t('m.tr.failed', { x: (e as Error).message }), undefined, true);
		} finally {
			translatingId = '';
		}
	}
	// Smart Reply: short answers to the message replies go to, written on
	// the device (Chrome's Prompt API); not for newsletters or my own mail.
	const smart = new SvelteMap<string, string[]>();
	$effect(() => {
		const a = answer ?? last;
		if (!a || smart.has(a.id) || !canSuggest() || isMe(a.from[0]?.email) || a.mailboxRole === 'drafts' || a.mailboxRole === 'sent') return;
		const full = store.full.get(a.id);
		if (!full || full.unsubscribe || full.pgp?.encrypted) return;
		smart.set(a.id, []);
		suggestReplies(display(a.from[0]), full.subject, plainText(full.body.html), locale())
			.then((r) => smart.set(a.id, r))
			.catch(() => {});
	});
	// Read aloud; it stops when another conversation opens or the reader goes.
	function readAloud(m: Summary) {
		const full = store.full.get(m.id);
		if (!full) return;
		const head = [display(m.from[0]), full.subject].filter(Boolean).map((x) => (/[.!?…]$/.test(x) ? x : x + '.')).join(' ');
		void speak(m.id, head + '\n' + readableText(full.body.html), locale());
	}
	$effect(() => {
		void it?.id;
		return () => speech.id && stopSpeaking();
	});
	// Key points written on the device (Chrome's Summarizer).
	const summaries = new SvelteMap<string, { text?: string; error?: string }>();
	async function summarize(id: string) {
		const full = store.full.get(id);
		if (!full || summaries.has(id)) return;
		summaries.set(id, {});
		try {
			summaries.set(id, { text: await summarizeHtml(full.subject, full.body.html, locale()) });
		} catch (e) {
			summaries.set(id, { error: (e as Error).message });
		}
	}
	const langName = (code: string) => {
		try {
			return new Intl.DisplayNames([locale()], { type: 'language' }).of(code) ?? code;
		} catch {
			return code;
		}
	};

	let { store, mobile }: { store: MailStore; mobile: boolean } = $props();

	let menuFor = $state(''); // the message whose menu is open
	const menuBtns: Record<string, HTMLElement | null> = {};
	const details = new SvelteSet<string>(); // messages whose From, To and date are shown in full
	const people = (l?: { name?: string; email: string }[]) => (l ?? []).map((a) => (a.name ? `${a.name} <${a.email}>` : a.email)).join(', ');
	/** Unread again from this message on: to go on reading there later. */
	function unreadFrom(i: number) {
		menuFor = '';
		if (!it) return;
		const ids = it.msgs.slice(i).filter((m) => m.mailboxRole !== 'sent').map((m) => m.id);
		for (const id of ids) store.expanded.delete(id);
		store.setSeen(ids, false);
		store.close();
	}

	const it = $derived(store.conversation());
	// What the bar acts on: the conversation's messages in the folder shown.
	const own = $derived(store.item(store.openId));
	const idx = $derived(it ? store.items.findIndex((i) => i.id === it.id) : -1);
	const flagged = $derived(!!own?.msgs.some((m) => m.flagged));
	const account = $derived(it ? store.accountById(it.latest.accountId) : undefined);
	const role = $derived(it?.latest.mailboxRole ?? '');
	const offList = $derived(store.prefs.layout === 'off' || mobile);
	let moveOpen = $state(false);
	let stepsOpen = $state(false);
	let labelOpen = $state(false);
	let snoozeOpen = $state(false);
	let moreOpen = $state(false);
	let reactFor = $state(''); // the message whose emoji picker is open
	const EMOJI = ['👍', '❤️', '😂', '😮', '😢', '🙏'];
	let pass = $state('');
	let savingAtts = $state(false);
	// What can be shown opens in the lightbox, PDFs on phones in a tab of
	// their own; anything else is downloaded.
	let lightbox = $state<{ files: Attachment[]; index: number } | null>(null);
	/** The pictures in the text of a message, large. */
	function enlarge(m: Message, cids: string[], index: number) {
		const files = cids.map((c) => m.attachments.find((a) => a.cid === c));
		const at = files[index];
		if (!at) return;
		const known = [...new Set(files.filter((a) => !!a))];
		lightbox = { files: known, index: known.indexOf(at) };
	}
	// An attached message (.eml) opens in Petrel, as Gmail does.
	let attached = $state<{ messageId: string; part: string; name: string } | null>(null);
	function show(a: Attachment, files: Attachment[], e?: MouseEvent) {
		if (e && (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0)) return;
		const q = new URL(a.url, location.href).searchParams;
		if ((a.type === 'message/rfc822' || /\.eml$/i.test(a.name)) && !q.has('pgp') && q.get('id') && q.get('part')) {
			e?.preventDefault();
			attached = { messageId: q.get('id')!, part: q.get('part')!, name: a.name };
		} else if (viewable(a)) {
			e?.preventDefault();
			const list = files.filter(viewable);
			lightbox = { files: list, index: list.indexOf(a) };
		} else if (a.type === 'application/pdf') {
			e?.preventDefault();
			window.open(a.url, '_blank', 'noopener');
		}
	}
	// A file chip clicked in the list: its file, once the message is here.
	$effect(() => {
		const want = store.wantFile;
		if (!want || !it) return;
		for (const m of [...it.msgs].reverse()) {
			const full = store.full.get(m.id);
			if (!full) continue;
			const files = full.attachments.filter((x) => !inText(full.body.html, x));
			const a = files.find((x) => x.name === want);
			if (!a) continue;
			store.wantFile = null;
			// A tab can only open on a click: other files are shown in place.
			if (viewable(a)) show(a, files);
			else
				requestAnimationFrame(() => {
					const el = document.querySelector<HTMLElement>(`[data-att="${CSS.escape(a.id)}"]`);
					el?.scrollIntoView({ block: 'center' });
					el?.focus({ preventScroll: true });
				});
			return;
		}
		// Not a file of its own after all, as winmail.dat, once unpacked.
		if (it.msgs.every((m) => store.full.has(m.id))) store.wantFile = null;
	});

	// Saves attachments to the provider's file picker (keel Office).
	async function saveToPicker(files: { name: string; type: string; url: string }[]) {
		savingAtts = true;
		await keepFiles(store, files);
		savingAtts = false;
	}
	// Invoices (PDF, e-invoice XML) go to the provider's invoices (keel), in
	// the same popup as a save: mode=invoice. Only when the operator turned
	// it on (PETREL_FILES_INVOICES).
	const INVOICE = /\.(pdf|xml)$/i;
	const INVOICE_MAX = 25 * 1024 * 1024;
	/** The whole message as an .eml file, kept with the provider (keel Office). */
	async function saveMessage(m: { id: string; subject: string }) {
		const name = (m.subject || t('m.noSubject')).replace(/[\\/:*?"<>|\u0000-\u001f]+/g, ' ').replace(/\s+/g, ' ').trim().slice(0, 120) + '.eml';
		const file = fetch('/api/mail/raw?download=1&id=' + encodeURIComponent(m.id)).then(async (res) => {
			if (!res.ok) throw new Error(res.statusText);
			return [{ name, type: 'message/rfc822', data: await res.blob() }];
		});
		const r = await handOver(store, 'save', file);
		if (r) store.notify(t('m.r.messageSaved', { x: r.location || filePicker.name }));
	}
	async function unlock() {
		if (pass && (await store.unlock(pass))) pass = '';
	}
	$effect(() => {
		const close = () => ((moveOpen = labelOpen = snoozeOpen = moreOpen = false), (reactFor = ''));
		// V, L and B open these menus, when nothing is selected in the list.
		const show = (e: Event) => {
			if (store.checked.size || !store.openId) return;
			const which = (e as CustomEvent<string>).detail;
			close();
			moveOpen = which === 'move';
			labelOpen = which === 'label';
			snoozeOpen = which === 'snooze';
		};
		window.addEventListener('petrel:menu', show);
		window.addEventListener('petrel:closemenus', close);
		return () => (window.removeEventListener('petrel:closemenus', close), window.removeEventListener('petrel:menu', show));
	});
	const keywords = $derived([...new Set(it?.msgs.flatMap((m) => m.keywords) ?? [])]);
	let scroller = $state<HTMLElement>();

	$effect(() => {
		// A new conversation starts at its first unread or newest message, as
		// in Gmail; one message, or the first, at the top.
		void store.openId;
		scroller?.scrollTo(0, 0);
		menuFor = '';
		startAt = 0;
		newestAt = '';
		toStart();
	});
	$effect(() => {
		// Its messages from other folders came: stay at the start, unless
		// something was scrolled to by then.
		void it?.msgs.length;
		// One that just came in doesn't move what's being read.
		const last = untrack(() => it?.msgs.at(-1));
		const came = !!newestAt && !!last && last.id !== newestAt && !last.seen && !untrack(() => isMe(last.from[0]?.email));
		newestAt = last?.id ?? '';
		// From then on what's being read stays put, whatever else comes.
		if (came) startAt = -Infinity;
		if (scroller && Math.abs(scroller.scrollTop - startAt) < 2) toStart();
	});
	let startAt = 0;
	let newestAt = '';
	function toStart() {
		requestAnimationFrame(() => {
			if (!scroller) return;
			const all = [...scroller.querySelectorAll<HTMLElement>('.msg')];
			const at = all.findIndex((x) => !x.classList.contains('collapsed'));
			if (at > 0) scroller.scrollTop += all[at].getBoundingClientRect().top - scroller.getBoundingClientRect().top - 12;
			startAt = scroller.scrollTop;
		});
	}
	$effect(() => {
		void store.openId;
		moveOpen = labelOpen = snoozeOpen = moreOpen = false;
	});

	const isOpen = (m: Summary, i: number, n: number) => i === n - 1 || !m.seen || store.expanded.has(m.id);
	/** Read messages between the first and the next open one fold into one line. */
	const hidden = $derived.by(() => {
		if (!it || it.msgs.length < 4 || store.expanded.has(it.id + ':all')) return 0;
		const n = it.msgs.findIndex((m, i) => i > 0 && isOpen(m, i, it.msgs.length)) - 1;
		return n > 1 ? n : 0;
	});
	const inlined = $derived(store.inlineReply(it));
	const isMe = (email?: string) => store.isMe(email);

	// Messages that joined the conversation while it's open and haven't been
	// on screen: a button leads to them, and only seeing them makes them read.
	let fresh = $state.raw<string[]>([]);
	let knownIn = '';
	let known = new Set<string>();
	$effect(() => {
		const id = store.openId ?? '';
		const msgs = it?.msgs ?? [];
		untrack(() => {
			if (knownIn !== id || !it) {
				knownIn = it ? id : '';
				known = new Set(msgs.map((m) => m.id));
				fresh = [];
				now = '';
				return;
			}
			const came = msgs.filter((m) => !known.has(m.id));
			for (const m of came) known.add(m.id);
			// Not the older ones from other folders, nor what one sent.
			const newest = Math.max(0, ...msgs.filter((m) => !came.includes(m)).map((m) => +new Date(m.date)));
			const news = came.filter((m) => !m.seen && +new Date(m.date) >= newest && m.mailboxId === it.latest.mailboxId && !isMe(m.from[0]?.email));
			if (!news.length) return;
			// What was the newest stays open: it may be the one being read.
			const before = msgs.filter((m) => !news.includes(m)).at(-1);
			if (before) store.expanded.add(before.id);
			for (const m of news) expand(m);
			fresh = [...fresh, ...news.map((m) => m.id)];
		});
	});
	/** Of those, the ones on screen just now: no button has to lead to them. */
	let inView = $state.raw<string[]>([]);
	const arrived = $derived((it?.msgs ?? []).filter((m) => fresh.includes(m.id) && !inView.includes(m.id)));
	/** On an article: once it's been on screen for a moment, in a window that's
	 * looked at, it's no longer new. Only passing by, as while the texts above
	 * it still load and push it down, isn't seeing it. */
	const untilSeen = (id: string) => (el: HTMLElement) => {
		let on = false;
		let timer: ReturnType<typeof setTimeout> | undefined;
		const check = () => {
			clearTimeout(timer);
			const others = inView.filter((x) => x !== id);
			inView = on ? [...others, id] : others;
			if (on && !document.hidden) timer = setTimeout(seen, 500);
		};
		const seen = () => {
			fresh = fresh.filter((x) => x !== id);
			const wait = store.prefs.markRead ?? 0;
			const open = store.openId;
			if (wait === 0) store.setSeen([id], true, false);
			else if (wait > 0) setTimeout(() => store.openId === open && store.setSeen([id], true, false), wait * 1000);
		};
		const io = new IntersectionObserver(([e]) => ((on = e.isIntersecting), check()), { root: scroller, rootMargin: '0px 0px -70px' });
		io.observe(el);
		document.addEventListener('visibilitychange', check);
		return () => {
			clearTimeout(timer);
			inView = untrack(() => inView).filter((x) => x !== id);
			io.disconnect();
			document.removeEventListener('visibilitychange', check);
		};
	};
	const articleOf = (id: string) => scroller?.querySelector<HTMLElement>(`.msg[data-mid="${CSS.escape(id)}"]`);
	function goTo(id: string) {
		const el = articleOf(id);
		if (!el || !scroller) return;
		const top = scroller.scrollTop + el.getBoundingClientRect().top - scroller.getBoundingClientRect().top - 12;
		scroller.scrollTo({ top, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
	}
	/** Goes to a message and stays with it while what's around it loads and
	 * grows, unless one scrolls meanwhile. */
	let letGo = () => {};
	function stayAt(id: string) {
		letGo();
		goTo(id);
		const box = scroller;
		if (!box?.firstElementChild) return;
		const sized = new ResizeObserver(() => goTo(id));
		const own = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const;
		const timer = setTimeout(() => letGo(), 1500);
		const stop = () => {
			letGo = () => {};
			clearTimeout(timer);
			sized.disconnect();
			for (const e of own) removeEventListener(e, stop, true);
		};
		letGo = stop;
		sized.observe(box.firstElementChild);
		for (const e of own) addEventListener(e, stop, { capture: true, passive: true });
	}
	$effect(() => {
		void store.openId;
		return () => letGo();
	});

	// N and P go through the conversation's messages, as in Gmail.
	let now = $state('');
	async function step(by: number) {
		if (!it || !scroller) return;
		const all = it.msgs.filter((m) => !store.full.get(m.id)?.reaction && !store.full.get(m.id)?.readReceipt);
		let at = all.findIndex((m) => m.id === now);
		if (at < 0) {
			// From the open one at the top of what's shown: the one being read.
			const edge = scroller.getBoundingClientRect().top + 24;
			at = all.findIndex((m) => {
				const el = articleOf(m.id);
				return !!el && !el.classList.contains('collapsed') && el.getBoundingClientRect().bottom > edge;
			});
			if (at < 0) at = all.length - 1;
		}
		const m = all[at + by];
		if (!m) return;
		const i = it.msgs.indexOf(m);
		if (i > 0 && i <= hidden) store.expanded.add(it.id + ':all');
		now = m.id;
		expand(m);
		await tick();
		stayAt(m.id);
	}
	$effect(() => {
		const go = (e: Event) => void step((e as CustomEvent<number>).detail);
		window.addEventListener('petrel:message', go);
		return () => window.removeEventListener('petrel:message', go);
	});
	/** A click on an open message's head, beside its buttons, folds it. */
	function fold(e: MouseEvent, m: Summary) {
		if ((e.target as Element).closest('button, a, input, [role=button], [role=dialog], [popover]') || getSelection()?.toString()) return;
		store.expanded.delete(m.id);
	}
	/** The conversation's name: without the Re: and Fwd: of its newest message. */
	const title = $derived.by(() => {
		const s = (it && (answer ?? it.latest).subject) || '';
		return (it && it.msgs.length > 1 && s.replace(/^((re|fwd?|aw|wg)\s*:\s*)+/i, '')) || s;
	});

	/** What was searched for, marked in what it found. */
	const words = $derived(markedWords(store.shown, true));
	const titleWords = $derived(markedWords(store.shown));

	// Finding something in the conversation: all of it is opened for that,
	// and folded again after, but for the message it was found in.
	const find = new Find(() => it?.msgs.map((m) => m.id) ?? []);
	let wereOpen: Set<string> | null = null;
	async function startFind() {
		if (!it) return;
		const marked = [getSelection(), ...[...(scroller?.querySelectorAll('iframe') ?? [])].map((f) => f.contentDocument?.getSelection())].map((s) => s?.toString().trim() ?? '').find((s) => s && s.length < 80 && !s.includes('\n')) ?? '';
		find.open = true;
		await tick();
		window.dispatchEvent(new CustomEvent('petrel:findfocus', { detail: marked }));
	}
	function endFind() {
		const on = find.hits[find.index]?.id;
		if (wereOpen) for (const id of [...store.expanded]) if (!wereOpen.has(id) && id !== on && !(on && id.endsWith(':all'))) store.expanded.delete(id);
		wereOpen = null;
		find.close();
		(document.activeElement as HTMLElement | null)?.blur();
	}
	$effect(() => {
		const go = () => void startFind();
		window.addEventListener('petrel:find', go);
		window.addEventListener('petrel:findend', endFind);
		return () => (window.removeEventListener('petrel:find', go), window.removeEventListener('petrel:findend', endFind));
	});
	// It ends with another conversation, not when this one's messages come.
	const at = $derived(it?.id);
	$effect(() => {
		void at;
		return () => untrack(() => ((wereOpen = null), find.close()));
	});
	$effect(() => {
		if (!find.query) return;
		untrack(() => {
			wereOpen ??= new Set(store.expanded);
			store.expandAll();
		});
	});
	// The messages come one after the other: what is shown stays in view.
	$effect(() => {
		void find.hits;
		void find.index;
		if (!find.query) return;
		const settled = setTimeout(() => {
			if (!find.hits.length && find.quoted) find.deep = true;
			else if (scroller) find.show(scroller);
		}, 60);
		return () => clearTimeout(settled);
	});

	function expand(m: Summary) {
		store.expanded.add(m.id);
		store.load(m.id);
	}

	function imagesOn(m: Summary) {
		const from = m.from[0]?.email ?? '';
		return store.shownImages.has(m.id) || store.prefs.images.includes(from);
	}

	/** An attachment dragged out: to the desktop it's saved (in Chrome and
	 * Edge), onto a message being written it's attached. */
	/** The files that can be taken out of a message: not out of one that is
	 * signed or sealed, and the original needs a trash to go to. */
	function removable(m: Sum): Att[] {
		const full = store.full.get(m.id);
		if (!full || full.pgp || full.smime || full.signed || m.mailboxRole === 'trash' || m.mailboxRole === 'drafts' || store.accountById(m.accountId)?.protocol === 'pop3') return [];
		return full.attachments.filter((a) => !a.inline && !inText(full.body.html, a) && !(full.invite && a.type.startsWith('text/calendar')));
	}
	/** The rest of the conversation is being asked for again. */
	let asking = $state(false);
	function dragPart(e: DragEvent, message: string, a: Attachment) {
		if (!e.dataTransfer) return;
		const type = a.type || 'application/octet-stream';
		const part: DraggedPart = { message, part: a.id, name: a.name, size: a.size, type };
		e.dataTransfer.effectAllowed = 'copy';
		e.dataTransfer.setData(PART_TYPE, JSON.stringify(part));
		e.dataTransfer.setData('DownloadURL', `${type.split(';')[0]}:${a.name.replace(/[:/\\]/g, '_')}:${new URL(a.url + '&download=1', location.href)}`);
	}
	/** The ways to answer a message, the usual one first. */
	const ways = (m: Summary): ('reply' | 'replyAll')[] => (m.to.length + m.cc.length < 2 ? ['reply'] : store.prefs.replyAll ? ['replyAll', 'reply'] : ['reply', 'replyAll']);
	const reply = (m: Summary, mode: 'reply' | 'replyAll' | 'forward') => store.reply(m, mode);

	const items = $derived(it ? [it.id] : []);
	const last = $derived(it?.msgs[it.msgs.length - 1]);
	// My reactions on their way, until their messages are in the conversation.
	const pending = $derived(store.reacting.filter((p) => it?.msgs.some((m) => m.id === p.to) && !it.msgs.some((m) => isMe(m.from[0]?.email) && store.full.get(m.id)?.reaction === p.emoji && +new Date(m.date) > p.at - 2000)));

	// Replies answer the newest message that isn't an emoji reaction or read receipt.
	const answer = $derived(it ? store.replyTarget(it) : undefined);
</script>

<section class="pane reader-pane" aria-label="Reading pane">
	{#if !it}
		<div class="reader-empty">
			<div class="mark">
				<svg width="56" height="56" viewBox="0 0 64 64" aria-hidden="true"
					><path d="M6 31c8.5-7.5 17.5-7 26 3.5C40.5 24 49.5 23.5 58 31c-8.6-2.4-17 .8-26 10.8C23 31.8 14.6 28.6 6 31z" fill="var(--accent)" opacity=".8" /><path
						d="M14 50c3-2.6 6-2.6 9 0s6 2.6 9 0 6-2.6 9 0 6 2.6 9 0"
						fill="none"
						stroke="var(--accent)"
						stroke-width="3.6"
						stroke-linecap="round"
						opacity=".4"
					/></svg
				>
			</div>
			<b>{t('m.reader.empty')}</b><span>{t('m.reader.emptySub', { next: shown(keyOf(store.prefs.keys, 'next')).join(' '), prev: shown(keyOf(store.prefs.keys, 'prev')).join(' ') })}</span>
		</div>
	{:else}
		<div class="reader-head">
			{#if offList}<button class="tb" onclick={() => store.close()} title={t('m.a.back')}><Icon name="back" /></button><span class="tb-sep wide"></span>{/if}
			{#if role === 'trash' || role === 'junk' || role === 'archive'}
				<button class="tb" onclick={() => store.restore(items)} title={t('m.a.restore')}><Icon name="inbox" /></button>
			{:else}
				<button class="tb" onclick={() => store.archive(items)} title="{t('m.a.archive')} (E)"><Icon name="archive" /></button>
			{/if}
			<button class="tb" onclick={() => store.trash(items)} title="{store.inTrash ? t('m.a.deleteForever') : t('m.a.delete')} (#)"><Icon name="trash" /></button>
			<button class="tb" onclick={() => (store.setSeen((own ?? it).msgs.map((m) => m.id), false), offList && store.close())} title={t('m.a.unread')}><Icon name="mail" /></button>
			<button class="tb wide" onclick={() => store.junk(items)} title={role === 'junk' ? t('m.a.notJunk') : t('m.a.junk')}><Icon name="spam" /></button>
			<div class="pop-wrap">
				<button class="tb" onclick={() => ((moveOpen = !moveOpen), (labelOpen = snoozeOpen = moreOpen = false))} title="{t('m.a.moveTo')} (V)" aria-expanded={moveOpen}><Icon name="folder" /></button>
				{#if moveOpen}<MoveMenu {store} {items} onclose={() => (moveOpen = false)} />{/if}
			</div>
			<div class="pop-wrap">
				<button class="tb" onclick={() => ((labelOpen = !labelOpen), (moveOpen = snoozeOpen = moreOpen = false))} title="{t('m.a.label')} (L)" aria-expanded={labelOpen}><Icon name="tag" /></button>
				{#if labelOpen}<LabelMenu {store} {items} onclose={() => (labelOpen = false)} />{/if}
			</div>
			{#if store.prefs.quickSteps?.length}
				<div class="pop-wrap">
					<button class="tb" onclick={() => ((stepsOpen = !stepsOpen), (moveOpen = labelOpen = snoozeOpen = moreOpen = false))} title={t('m.qs.title')} aria-expanded={stepsOpen} data-testid="quick-steps"><Icon name="bolt" /></button>
					{#if stepsOpen}
						<div class="pop" role="menu">
							<div class="pop-title">{t('m.qs.title')}</div>
							{#each store.prefs.quickSteps as s, i (i)}
								<button role="menuitem" onclick={() => ((stepsOpen = false), store.quickStep(items, s))}><Icon name="bolt" size={16} />{s.name}{#if i < 9}<span class="kbd" style="margin-inline-start:auto">⌃⇧{i + 1}</span>{/if}</button>
							{/each}
							<button role="menuitem" onclick={() => ((stepsOpen = false), store.openSettings('steps'))}><Icon name="sliders" size={16} />{t('m.qs.manage')}</button>
						</div>
					{/if}
				</div>
			{/if}
			{#if role !== 'snoozed'}
				<div class="pop-wrap">
					<button class="tb" onclick={() => ((snoozeOpen = !snoozeOpen), (moveOpen = labelOpen = moreOpen = false))} title="{t('m.a.snooze')} (B)" aria-expanded={snoozeOpen}><Icon name="clock" /></button>
					{#if snoozeOpen}<SnoozeMenu {store} {items} onclose={() => (snoozeOpen = false)} />{/if}
				</div>
			{/if}
			<span class="spacer"></span>
			{#if idx >= 0}
				<span class="pos wide">{idx + 1} / {store.items.length}</span>
				<button class="tb wide" onclick={() => store.step(-1)} disabled={idx <= 0} title="{t('m.a.prev')} (K)"><Icon name="up" /></button>
				<button class="tb wide" onclick={() => store.step(1)} disabled={idx >= store.items.length - 1} title="{t('m.a.next')} (J)"><Icon name="down" /></button>
			{/if}
			<button class={['tb', { on: flagged }]} onclick={() => store.toggleFlag(it.id)} title="{flagged ? t('m.a.unstar') : t('m.a.star')} (S)"><Icon name="star" filled={flagged} /></button>
			{#if last}
				<div class="pop-wrap">
					<button class="tb" onclick={() => ((moreOpen = !moreOpen), (moveOpen = labelOpen = snoozeOpen = false))} title={t('m.a.more')} aria-expanded={moreOpen}><Icon name="more" /></button>
					{#if moreOpen}
						<div class="pop pop-end more-pop" role="menu">
							<!-- On a phone the bar has no room for it. -->
							<button role="menuitem" class="narrow" onclick={() => ((moreOpen = false), store.junk(items))} data-testid="more-junk"><Icon name="spam" size={16} />{role === 'junk' ? t('m.a.notJunk') : t('m.a.junk')}</button>
							<button role="menuitem" onclick={() => ((moreOpen = false), store.addTask(answer ?? last))} data-testid="add-task"><Icon name="checkSquare" size={16} />{t('m.tk.add')}</button>
							{#if it.msgs.length > 1}
								<button role="menuitem" onclick={() => ((moreOpen = false), store.expandAll())} data-testid="expand-all"><Icon name="down" size={16} />{t('m.a.expandAll')}<span class="kbd" style="margin-inline-start:auto">{shown(keyOf(store.prefs.keys, 'expandAll')).join(' ')}</span></button>
								<button role="menuitem" onclick={() => ((moreOpen = false), store.collapseAll())} data-testid="collapse-all"><Icon name="up" size={16} />{t('m.a.collapseAll')}<span class="kbd" style="margin-inline-start:auto">{shown(keyOf(store.prefs.keys, 'collapseAll')).join(' ')}</span></button>
							{/if}
							<button role="menuitem" onclick={() => ((moreOpen = false), void startFind())} data-testid="find-open"><Icon name="search" size={16} />{t('m.find.title')}<span class="kbd" style="margin-inline-start:auto">{isMac() ? '⌘F' : 'Ctrl+F'}</span></button>
							{#if !store.solo}<button role="menuitem" onclick={() => ((moreOpen = false), store.openWindow(it.id))} data-testid="open-window"><Icon name="external" size={16} />{t('m.a.window')}</button>{/if}
							<a role="menuitem" href="/mail/print?id={encodeURIComponent(last.id)}{imagesOn(last) ? '&images=1' : ''}" target="_blank" rel="noopener" onclick={() => (moreOpen = false)}><Icon name="printer" size={16} />{t('m.r.print')}</a>
							{#if it.msgs.length > 1}
								<a role="menuitem" href="/mail/print?{it.msgs.map((x) => 'id=' + encodeURIComponent(x.id)).join('&')}{imagesOn(last) ? '&images=1' : ''}" target="_blank" rel="noopener" onclick={() => (moreOpen = false)} data-testid="print-all"><Icon name="printer" size={16} />{t('m.r.printAll', { n: it.msgs.length })}</a>
								{#if role !== 'trash' && role !== 'junk'}<button role="menuitem" onclick={() => ((moreOpen = false), store.cleanUp(it.id))} title={t('m.a.cleanUpHint')} data-testid="clean-up"><Icon name="sparkles" size={16} />{t('m.a.cleanUp')}</button>{/if}
							{/if}
							<hr />
							{#if canSummarize()}
								<button role="menuitem" onclick={() => ((moreOpen = false), summarize(last.id))} data-testid="summarize"><Icon name="sparkles" size={16} />{t('m.sum.summarize')}</button>
							{/if}
							{#if canSpeak()}
								<button role="menuitem" onclick={() => ((moreOpen = false), speech.id ? stopSpeaking() : readAloud(answer ?? last))} data-testid="read-aloud"><Icon name="speaker" size={16} />{speech.id ? t('m.speak.stop') : t('m.speak.read')}</button>
							{/if}
							{#if canTranslate()}
								<button role="menuitem" onclick={() => ((moreOpen = false), translate(last.id))} data-testid="translate"><Icon name="globe" size={16} />{t('m.tr.translate')}</button>
							{/if}
							<hr />
							<a role="menuitem" href="/original?id={encodeURIComponent(last.id)}" target="_blank" rel="noopener" onclick={() => (moreOpen = false)}><Icon name="code" size={16} />{t('m.r.source')}</a>
							<button role="menuitem" onclick={() => ((moreOpen = false), store.forwardAsAttachment([answer ?? last]))} data-testid="fwd-att"><Icon name="clip" size={16} />{t('m.a.forwardAtt')}</button>
							<a role="menuitem" href="/api/mail/raw?id={encodeURIComponent(last.id)}&download=1" download="message.eml" onclick={() => (moreOpen = false)}><Icon name="download" size={16} />{t('m.r.download')}</a>
							{#if filePicker.url}
								<button role="menuitem" onclick={() => ((moreOpen = false), saveMessage(last))} data-testid="save-message"><Icon name="folder" size={16} />{t('m.r.saveMessage', { x: filePicker.name })}</button>
							{/if}
							<button role="menuitem" onclick={() => ((moreOpen = false), store.eventFrom(last))}><Icon name="calendar" size={16} />{t('m.r.createEvent')}</button>
							<hr />
							{#if store.isPinned(it) || it.msgs.some((m) => m.mailboxRole === 'inbox')}
								<button role="menuitem" onclick={() => ((moreOpen = false), store.pin(items, !store.isPinned(it)))} data-testid="pin"><Icon name="pushpin" size={16} />{store.isPinned(it) ? t('m.a.unpin') : t('m.a.pin')}</button>
							{/if}
							{#if store.isMuted(it)}
								<button role="menuitem" onclick={() => ((moreOpen = false), store.unmute(items))}><Icon name="bell" size={16} />{t('m.a.unmute')}</button>
							{:else}
								<button role="menuitem" onclick={() => ((moreOpen = false), store.mute(items))}><Icon name="bellOff" size={16} />{t('m.a.mute')}<span class="kbd" style="margin-inline-start:auto">{shown(keyOf(store.prefs.keys, 'mute')).join(' ')}</span></button>
							{/if}
							{#if last.from[0] && !isMe(last.from[0].email)}
								{const who = $derived(last.from[0].name || last.from[0].email)}
								<hr />
								<button role="menuitem" onclick={() => ((moreOpen = false), (store.sweeping = { email: last.from[0].email, name: last.from[0].name ?? '', account: last.accountId }))} data-testid="open-sweep"><Icon name="sparkles" size={16} />{t('m.r.sweep', { x: who })}</button>
								<a role="menuitem" href="/settings/mailboxes/{last.accountId}?filter={encodeURIComponent(last.from[0].email)}" onclick={() => (moreOpen = false)}><Icon name="filter" size={16} />{t('m.r.filterLike')}</a>
								<button role="menuitem" onclick={() => ((moreOpen = false), store.block(last))}><Icon name="ban" size={16} />{t('m.r.block', { email: last.from[0].email })}</button>
							{/if}
						</div>
					{/if}
				</div>
			{/if}
		</div>
		{#if find.open}<FindBar {find} onclose={endFind} />{/if}
		<div class="reader-scroll" bind:this={scroller}>
			<div class="reader-inner">
				<div class="subject-line">
					<div style="flex:1;min-width:0">
						<h1>{#each marked(title || t('m.noSubject'), titleWords) as p, i (i)}{#if p.hit}<mark class="hit">{p.text}</mark>{:else}{p.text}{/if}{/each}</h1>
						{#if (account && store.accounts.length > 1) || keywords.length || store.isMuted(it)}
							<div class="lchips">
								{#if account && store.accounts.length > 1}<span class="lchip" style:--c={account.color}>{account.displayName || account.email}</span>{/if}
								{#each keywords as k (k)}<button class="lchip" style:--c={store.labelColor(k)} onclick={() => store.go('label:' + k)}>{store.labelName(k)}</button>{/each}
								{#if store.isMuted(it)}<button class="lchip muted" style:--c="#8a8f98" title={t('m.a.unmute')} onclick={() => store.unmute(items)}><Icon name="bellOff" size={12} />{t('m.r.muted')}</button>{/if}
							</div>
						{/if}
					</div>
				</div>

				{#if store.partial === it.id}
					<div class="msg-error thread-part" role="status" data-testid="thread-partial"><Icon name="alert" size={16} /><span>{t('m.r.partial')}</span><button class="btn sm" disabled={asking} onclick={async () => { asking = true; await store.restOfThread(); asking = false; }}>{t('m.net.retry')}</button></div>
				{/if}
				{#each it.msgs as m, i (m.id)}
					{const s = $derived(m.from[0] ?? { email: '?' })}
					{const full = $derived(store.full.get(m.id))}
					{#if i > 0 && i <= hidden}
						{#if i === 1}
							<div class="earlier"><button onclick={() => store.expanded.add(it.id + ':all')}>{t('m.earlier', { n: hidden })}</button></div>
						{/if}
					{:else if full?.reaction}
						<div class="reaction-row" data-testid="reaction">
							<span class="reaction-emoji">{full.reaction}</span>
							<span>{isMe(s.email) ? t('m.react.you') : t('m.react.reacted', { name: display(s) })}</span>
							<time datetime={m.date} title={new Date(m.date).toLocaleString(locale())}>{fmtShort(m.date)}</time>
						</div>
					{:else if full?.readReceipt}
						<div class="reaction-row" data-testid="read-receipt">
							<span class="receipt-tick"><Icon name="check" size={16} /></span>
							<span>{isMe(s.email) ? t('m.rcpt.youRead') : t('m.rcpt.read', { name: display(s) })}</span>
							<time datetime={m.date} title={new Date(m.date).toLocaleString(locale())}>{fmtShort(m.date)}</time>
						</div>
					{:else if !isOpen(m, i, it.msgs.length)}
						<article class="msg collapsed" data-mid={m.id}>
							<button class="msg-head" onclick={() => expand(m)}>
								<Avatar {store} email={s.email} name={s.name} class="lg" plain={m.mailboxRole === 'junk'} />
								<div class="mh-who"><b>{display(s)}</b><div class="mh-snip">{m.preview}</div></div>
								<div class="mh-side">{#if m.hasAttachment}<Icon name="clip" size={14} />{/if}<time>{fmtShort(m.date)}</time></div>
							</button>
						</article>
					{:else}
						{const foldable = $derived(i < it.msgs.length - 1)}
						<article class={['msg', { now: now === m.id }]} data-mid={m.id} {@attach fresh.includes(m.id) && untilSeen(m.id)}>
							<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
							<header class={['msg-head', { foldable }]} onclick={foldable ? (e) => fold(e, m) : undefined}>
								<Avatar {store} email={s.email} name={s.name} class="lg" plain={m.mailboxRole === 'junk' || !!full?.spoofed} />
								<div class="mh-who">
									<div>
										<PersonCard {store} accountId={m.accountId} person={s} plain={m.mailboxRole === 'junk' || !!full?.spoofed}><b>{display(s)}</b></PersonCard> <span class="mh-email" title={s.email}>&lt;{s.email}&gt;</span>
										<!-- In a narrow pane, beside the name. -->
										<time class="mh-near" datetime={m.date} title={new Date(m.date).toLocaleString(locale())}>{fmtShort(m.date)}</time>
										{#if (full ?? m).important}<span class="imp-chip" title={t('m.r.importantSub')}><Icon name="important" size={12} />{t('m.r.important')}</span>{/if}
										{#if full?.unsubscribe}{#if store.leftList.has(m.id)}<span class="unsub left" role="status">{t('m.sub.left')}</span>{:else}<button class="unsub" onclick={() => store.unsubscribe({ id: m.id, email: s.email })}>{t('m.r.unsubscribe')}</button>{/if}{/if}
									</div>
									<button class="mh-to" onclick={() => (details.has(m.id) ? details.delete(m.id) : details.add(m.id))} aria-expanded={details.has(m.id)} title={t('m.r.details')} data-testid="details"><span>{t('m.toLine', { x: [...m.to, ...m.cc].map((a) => (isMe(a.email) ? t('m.me') : display(a))).join(', ') || '—' })}</span><Icon name={details.has(m.id) ? 'up' : 'down'} size={13} /></button>
								</div>
								<div class="mh-side">
									<time class="mh-far" datetime={m.date} title={new Date(m.date).toLocaleString(locale())}>{fmtDay(m.date)}{#if fmtAgo(m.date)}<span class="mh-ago">{` (${fmtAgo(m.date)})`}</span>{/if}</time>
									{const usual = $derived(ways(m)[0])}
									<button class="tb" onclick={() => reply(m, usual)} title={t(`m.a.${usual}`)}><Icon name={usual} /></button>
									<button class="tb mh-far" onclick={() => reply(m, 'forward')} title={t('m.a.forward')}><Icon name="forward" /></button>
									{#if store.dark && full && !full.body.plain}
										{const orig = $derived(original.has(m.id))}
										<button class="tb" onclick={() => (orig ? original.delete(m.id) : original.add(m.id))} title={orig ? t('m.r.darkBody') : t('m.r.lightBody')} aria-pressed={orig} data-testid="body-light"><Icon name={orig ? 'moon' : 'sun'} /></button>
									{/if}
									{#if !full?.reaction && !isMe(s.email)}
										<div class="pop-wrap">
											<button class="tb" onclick={() => (reactFor = reactFor === m.id ? '' : m.id)} title={t('m.react.add')} aria-expanded={reactFor === m.id} data-testid="react"><Icon name="smile" /></button>
											{#if reactFor === m.id}
												<div class="pop pop-end emoji-pop" role="menu">
													{#each EMOJI as e (e)}<button role="menuitem" onclick={() => ((reactFor = ''), store.react(m, e))} aria-label={e}>{e}</button>{/each}
												</div>
											{/if}
										</div>
									{/if}
									<button class="tb" bind:this={menuBtns[m.id]} onclick={() => (menuFor = menuFor === m.id ? '' : m.id)} title={t('m.r.messageMenu')} aria-expanded={menuFor === m.id} data-testid="message-menu"><Icon name="more" /></button>
									{#if menuFor === m.id}
										{const id = $derived(encodeURIComponent(m.id))}
										<div class="pop msg-menu" popover="manual" role="menu" tabindex="-1" {@attach anchored(() => menuBtns[m.id], () => (menuFor = ''))}>
											<button role="menuitem" onclick={() => ((menuFor = ''), reply(m, 'reply'))}><Icon name="reply" size={16} />{t('m.a.reply')}</button>
											{#if m.to.length + m.cc.length > 1}<button role="menuitem" onclick={() => ((menuFor = ''), reply(m, 'replyAll'))}><Icon name="replyAll" size={16} />{t('m.a.replyAll')}</button>{/if}
											<button role="menuitem" onclick={() => ((menuFor = ''), reply(m, 'forward'))}><Icon name="forward" size={16} />{t('m.a.forward')}</button>
											<button role="menuitem" onclick={() => ((menuFor = ''), store.forwardAsAttachment([m]))}><Icon name="clip" size={16} />{t('m.a.forwardAtt')}</button>
											{#if m.mailboxRole === 'sent' || isMe(m.from[0]?.email)}<button role="menuitem" onclick={() => ((menuFor = ''), store.editAsNew(m))} data-testid="edit-as-new"><Icon name="pencil" size={16} />{t('m.a.editAsNew')}</button>{/if}
											<hr />
											{#if it.msgs.slice(i).some((x) => x.mailboxRole !== 'sent')}<button role="menuitem" onclick={() => unreadFrom(i)} data-testid="unread-from"><Icon name="mail" size={16} />{it.msgs.length > 1 ? t('m.r.unreadFrom') : t('m.a.unread')}</button>{/if}
											{#if it.msgs.length > 1 && m.mailboxRole !== 'trash'}<button role="menuitem" onclick={() => ((menuFor = ''), store.trashMessage(m))} data-testid="trash-message"><Icon name="trash" size={16} />{t('m.r.trashMessage')}</button>{/if}
											{#if removable(m).length}<button role="menuitem" onclick={() => ((menuFor = ''), store.strip(m, removable(m)))} data-testid="strip-all"><Icon name="clip" size={16} />{t('m.st.menu')}</button>{/if}
											{#if store.reportable(m) && !isMe(m.from[0]?.email)}<button role="menuitem" onclick={() => ((menuFor = ''), store.report(m))} data-testid="report-message"><Icon name="alert" size={16} />{t('m.rp.report')}</button>{/if}
											<hr />
											<a role="menuitem" href="/mail/print?id={id}{imagesOn(m) ? '&images=1' : ''}" target="_blank" rel="noopener" onclick={() => (menuFor = '')}><Icon name="printer" size={16} />{t('m.r.print')}</a>
											<a role="menuitem" href="/original?id={id}" target="_blank" rel="noopener" onclick={() => (menuFor = '')}><Icon name="code" size={16} />{t('m.r.source')}</a>
											<a role="menuitem" href="/api/mail/raw?id={id}&download=1" download="message.eml" onclick={() => (menuFor = '')}><Icon name="download" size={16} />{t('m.r.download')}</a>
										</div>
									{/if}
									{#if it.msgs.length > 1 && i !== it.msgs.length - 1}
										<button class="tb mh-far" onclick={() => store.expanded.delete(m.id)} title={t('m.a.collapse')}><Icon name="up" /></button>
									{/if}
								</div>
							</header>
							{#if details.has(m.id)}
								<dl class="mh-details">
									{#each [['from', people(m.from)], ['replyTo', full && people(full.replyTo) !== people(m.from) ? people(full.replyTo) : ''], ['to', people(m.to)], ['cc', people(m.cc)], ['bcc', people(full?.bcc)], ['date', new Intl.DateTimeFormat(locale(), { dateStyle: 'full', timeStyle: 'medium' }).format(new Date(m.date))], ['subject', m.subject]] as const as [k, v] (k)}
										{#if v}<dt>{t(`m.r.d.${k}`)}</dt><dd>{v}</dd>{/if}
									{/each}
								</dl>
							{/if}
							{#if full}
								{const files = $derived(full.attachments.filter((a) => !inText(full.body.html, a) && !(full.invite && a.type.startsWith('text/calendar'))))}
								{#if full.spoofed}
									<div class="img-banner spoofed" role="alert" data-testid="spoofed">
										<Icon name="alert" size={16} />
										<span style="flex:1;min-width:180px"><strong>{t('m.r.spoofedTitle')}</strong> {t('m.r.spoofed', { email: s.email })}</span>
										{#if store.reportable(m)}<button class="btn" onclick={() => store.report(m)}>{t('m.rp.report')}</button>{:else if role !== 'junk'}<button class="btn" onclick={() => store.junk(items)}>{t('m.a.junk')}</button>{/if}
									</div>
								{/if}
								{#if full.caution?.kind === 'first'}
									{#if !it.msgs.slice(0, i).some((x) => x.from[0]?.email === s.email)}
									<div class="first-contact" data-testid="first-contact"><Icon name="user" size={14} />{t('m.r.cFirst', { email: s.email })}</div>
									{/if}
								{:else if full.caution}
									{const c = $derived(full.caution)}
									<div class="img-banner spoofed" role="alert" data-testid="caution">
										<Icon name="alert" size={16} />
										<span style="flex:1;min-width:180px"><strong>{t('m.r.cTitle')}</strong> {t(c.kind === 'impersonation' ? 'm.r.cImpersonation' : c.kind === 'nameEmail' ? 'm.r.cNameEmail' : 'm.r.cLookalike', { email: s.email, known: c.known ?? '', domain: s.email.split('@').pop() ?? '' })}</span>
										{#if store.reportable(m)}<button class="btn" onclick={() => store.report(m)}>{t('m.rp.report')}</button>{:else if role !== 'junk'}<button class="btn" onclick={() => store.junk(items)}>{t('m.a.junk')}</button>{/if}
									</div>
								{/if}
								{#if full.bounce}
									{const b = $derived(full.bounce)}
									<div class={['img-banner', 'returned', { failed: !b.delayed }]} data-testid="bounce">
										<Icon name={b.delayed ? 'clock' : 'alert'} size={18} />
										<div class="returned-body">
											<strong>{t(b.delayed ? 'm.bounce.delayed' : 'm.bounce.failed')}</strong>
											{#each b.to as x (x.email)}
												<div class="returned-to">
													<b>{x.email}</b>
													<span>{t(`m.bounce.${x.why ?? 'other'}`, { domain: x.email.split('@').pop() ?? '' })}</span>
													{#if x.detail}<details><summary>{t('m.bounce.detail')}</summary><code>{x.detail}</code></details>{/if}
												</div>
											{/each}
											{#if b.delayed}<span>{t('m.bounce.wait')}</span>{/if}
										</div>
										{#if !b.delayed}<button class="btn" onclick={() => store.sendAgain(full)}><Icon name="send" size={14} />{t(b.to.some((x) => x.why === 'unknown' || x.why === 'domain') ? 'm.bounce.fix' : 'm.bounce.again')}</button>{/if}
									</div>
								{/if}
								{#if full.poll}
									<div class="img-banner poll" data-testid="poll">
										<Icon name="list" size={16} />
										<div class="poll-rows">
											<strong>{t('m.vote.results')}</strong>
											{#each full.poll.choices as c (c.name)}
												<div class="poll-row"><b>{c.name}</b><span class="poll-n">{c.voters.length}</span><span class="poll-who">{c.voters.map((v) => display(v)).join(', ')}</span></div>
											{/each}
										</div>
									</div>
								{:else if full.vote?.length}
									{const mine = $derived(store.votes.get(full.id))}
									<div class="img-banner poll" data-testid="vote">
										<Icon name="list" size={16} />
										<span style="flex:1;min-width:160px">{mine ? t('m.vote.sent', { x: mine }) : t('m.vote.ask')}</span>
										{#each full.vote as c (c)}
											<button class={['btn', { primary: mine === c }]} onclick={() => store.vote(full, c)}>{c}</button>
										{/each}
									</div>
								{/if}
								{#if full.smime}<div class="pgp" data-testid="smime"><Icon name="lock" size={15} /><span class="pgp-text">{t('m.r.smime')}</span></div>{/if}
								{#if full.signed}
									{const s = $derived(full.signed)}
									{const how = $derived(s.status === 'other' && !s.email ? 'otherNone' : (s.status === 'untrusted' && !s.issuer) ? 'untrustedNone' : s.status)}
									<div class={['pgp', { bad: s.status === 'bad' || s.status === 'other', plain: s.status !== 'good' }]} data-testid="signed"><Icon name={s.status === 'good' ? 'seal' : s.status === 'bad' || s.status === 'other' ? 'alert' : 'shield'} size={15} /><span class="pgp-text">{t(`m.signed.${how}`, { email: s.email ?? '', issuer: s.issuer || (s.email ?? '') })}</span></div>
								{/if}
								{#if full.pgp}
									{const g = $derived(full.pgp)}
									<div class={['pgp', { bad: g.signature?.status === 'bad' || g.signature?.status === 'other' || g.error, plain: !g.encrypted && !!g.signature && (g.signature.status !== 'good' || g.signature.learned) }]} data-testid="pgp">
										{#if g.encrypted}<Icon name="lock" size={15} /><span>{g.decrypted ? t('m.pgp.decrypted') : g.locked ? t('m.pgp.locked') : g.error}</span>{/if}
										{#if g.signature}
											{const s = $derived(g.signature)}
											<Icon name={s.status === 'good' && !s.learned ? 'seal' : s.status === 'bad' || s.status === 'other' ? 'alert' : 'shield'} size={15} />
											<span class={{ 'pgp-text': !g.encrypted }}>{s.status === 'good' ? t(s.learned ? 'm.pgp.learnedSig' : 'm.pgp.goodSig', { email: s.email ?? '' }) : s.status === 'other' ? t('m.pgp.otherSig', { email: s.email ?? '' }) : t(s.status === 'unknown' ? 'm.pgp.unknownSig' : s.status === 'part' ? 'm.pgp.partSig' : s.status === 'expired' ? 'm.pgp.expiredSig' : 'm.pgp.badSig')}</span>
										{/if}
										{#if g.locked}
											<input type="password" bind:value={pass} placeholder={t('m.pgp.passphrase')} onkeydown={(e) => e.key === 'Enter' && unlock()} aria-label={t('m.pgp.passphrase')} />
											<button class="btn sm" onclick={unlock}>{t('m.pgp.unlock')}</button>
										{/if}
									</div>
								{/if}
								{#if full.body.trackers}<div class="first-contact trackers" title={t('m.r.trackersSub')} data-testid="trackers"><Icon name="shield" size={14} />{t('m.r.trackers', { n: full.body.trackers })}</div>{/if}
								{#if full.body.hasRemote && !imagesOn(m)}
									<div class="img-banner">
										<Icon name="shield" size={16} /><span style="flex:1;min-width:180px">{t('m.imgBlocked')}</span>
										<button class="btn" onclick={() => store.shownImages.add(m.id)}>{t('m.showImages')}</button>
										<button class="btn" onclick={() => store.setPref('images', [...store.prefs.images, s.email])}>{t('m.alwaysShow')}</button>
									</div>
								{/if}
								{const code = $derived(isMe(s.email) || Date.now() - +new Date(m.date) > 864e5 ? '' : codeIn(m.subject, linesOf(full.body.html)))}
								{#if code}
									<div class="img-banner code-line" data-testid="code">
										<Icon name="shield" size={16} /><span>{t('m.r.code')}</span><b>{code}</b>
										<button class="btn" onclick={() => void navigator.clipboard?.writeText(code).then(() => store.notify(t('m.r.codeCopied')))}><Icon name="copy" size={14} />{t('m.r.codeCopy')}</button>
									</div>
								{/if}
								{#if full.receipt}
									<div class="img-banner" data-testid="receipt">
										<Icon name="check" size={16} /><span style="flex:1;min-width:180px">{t('m.r.receiptAsk', { name: display(s) })}</span>
										<button class="btn" onclick={() => store.answerReceipt(m.id, true)}>{t('m.r.receiptSend')}</button>
										<button class="btn" onclick={() => store.answerReceipt(m.id, false)}>{t('m.r.receiptIgnore')}</button>
									</div>
								{/if}
								{#if full.invite}<InviteCard {store} id={m.id} inv={full.invite} />{/if}
								{const sum = $derived(summaries.get(m.id))}
								{#if sum}
									<div class="sum-card" data-testid="summary">
										<div class="sum-head"><Icon name="sparkles" size={16} /><b>{t('m.sum.title')}</b><button class="icon-btn sm" onclick={() => summaries.delete(m.id)} aria-label={t('m.sum.close')}><Icon name="x" size={14} /></button></div>
										{#if sum.error}<div class="sum-muted">{t('m.sum.failed', { x: sum.error })}</div>
										{:else if sum.text}<div class="sum-text">{sum.text}</div>
										{:else}<div class="sum-muted">{t('m.sum.working')}</div>{/if}
									</div>
								{/if}
								{const tr = $derived(translated.get(m.id))}
								{#if translatingId === m.id}
									<div class="tr-bar" data-testid="translating"><Icon name="globe" size={16} />{t('m.tr.working')}</div>
								{:else if tr}
									<div class="tr-bar" data-testid="translated"><Icon name="globe" size={16} /><span>{t('m.tr.from', { lang: langName(tr.from) })}</span><button class="link" onclick={() => translated.delete(m.id)}>{t('m.tr.original')}</button></div>
								{/if}
								{#if tr}
									<div class="msg-body tr-text">{tr.text}</div>
								{:else}
									<div class="msg-body"><MessageBody html={full.body.html} plain={full.body.plain} images={imagesOn(m)} messageId={m.id} size={readSize(store.prefs)} junk={m.mailboxRole === 'junk' || store.folder === 'junk'} dark={store.dark && !original.has(m.id)} words={find.query ? [] : words} find={find.query} deep={find.deep} onfound={(f) => find.report(m.id, f)} onquote={(html) => store.quote(m, html)} onpicture={(cids, i) => enlarge(full, cids, i)} /></div>
								{/if}
								{#if files.length}
									{const zip = $derived(files.length > 1 && !full.pgp?.encrypted)}
									{#if filePicker.url || zip}
										<div class="atts-save">
											<span class="atts-n">{files.length > 1 ? t('m.r.attachmentCount', { n: files.length }) : t('m.r.attachmentOne')}</span>
											{#if zip}
												<a class="btn sm" href="/api/mail/attachments?id={encodeURIComponent(m.id)}" download data-testid="download-zip"><Icon name="download" size={14} />{t('m.r.downloadAll')}</a>
											{/if}
											{#if filePicker.url}
												<button class="btn sm" onclick={() => saveToPicker(files)} disabled={savingAtts} data-testid="save-to-picker"><Icon name="folder" size={14} />{files.length > 1 ? t('m.r.saveAllTo', { x: filePicker.name }) : t('m.r.saveTo', { x: filePicker.name })}</button>
											{/if}
										</div>
									{/if}
									{const canStrip = $derived(removable(m).length > 0)}
									<div class="atts">
										{#each files as a (a.id)}
											{const ext = $derived(fileExt(a.name))}
											<span class="att-box"><a class="att" href={a.url + '&download=1'} download={a.name} title={shownAs(a) || a.type === 'message/rfc822' ? a.name : `${t('m.a.download')} ${a.name}`} onclick={(e) => show(a, files, e)} ondragstart={(e) => dragPart(e, m.id, a)} data-att={a.id}>
												<span class={['att-ic', { img: a.type.startsWith('image/'), doc: !a.type.startsWith('image/') && a.type !== 'application/pdf' }]}>{#if ext}{ext}{:else}<Icon name="file" size={16} />{/if}</span>
												<span style="min-width:0"><div class="att-name">{a.name}</div><div class="att-size">{fmtSize(a.size)}</div></span>
											</a>
											{#if canStrip}<button class="icon-btn att-x" onclick={() => store.strip(m, [a])} disabled={!!store.stripping} title={t('m.st.one', { name: a.name })} aria-label={t('m.st.one', { name: a.name })} data-testid="strip-one"><Icon name="trash" size={15} /></button>{/if}</span>
											{#if editable(a.name)}
												<button class="btn sm" onclick={() => editCopy(store, a)} title={t('m.r.editCopyHint')} data-testid="edit-in-picker"><Icon name="edit" size={14} />{t('m.r.editCopy', { x: filePicker.name })}</button>
											{/if}
											{#if filePicker.url && filePicker.invoices && INVOICE.test(a.name) && a.size <= INVOICE_MAX}
												<button class="btn sm" onclick={() => fileInvoice(store, a)} title={t('m.r.fileInvoiceHint', { x: filePicker.name })} data-testid="file-invoice"><Icon name="receipt" size={14} />{t('m.r.fileInvoice')}</button>
											{/if}
											{#if /^text\/(x-)?vcard/.test(a.type) || /\.vcf$/i.test(a.name)}
												<button class="btn sm" onclick={() => store.importContacts(m.id, a.id)} data-testid="add-contacts"><Icon name="userPlus" size={14} />{t('m.r.addContacts')}</button>
											{/if}
											{#if a.type === 'application/pgp-keys' || a.name.endsWith('.asc') && a.name.includes('key')}
												<button class="btn sm" onclick={() => store.importKey(m.id, a.id)}><Icon name="lock" size={14} />{t('m.pgp.importKey')}</button>
											{/if}
										{/each}
									</div>
								{/if}
							{:else if store.failed.get(m.id)}
								<div class="msg-error" role="alert"><Icon name="alert" size={16} /><span>{store.failed.get(m.id)}</span><button class="btn sm" onclick={() => store.reload(m.id)}>{t('m.net.retry')}</button></div>
							{:else}
								<div class="msg-loading"><span class="spinner"></span>{t('m.reader.loading')}</div>
							{/if}
						</article>
					{/if}
				{/each}
				{#each pending as p (p.at)}
					<div class="reaction-row" data-testid="reaction">
						<span class="reaction-emoji">{p.emoji}</span>
						<span>{t('m.react.you')}</span>
						<time>{fmtShort(new Date(p.at).toISOString())}</time>
					</div>
				{/each}

				{#if last}
					{const a = $derived(answer ?? last)}
					{#if smart.get(a.id)?.length}
						<div class="smart-replies" data-testid="smart-replies">
							{#each smart.get(a.id) ?? [] as s (s)}
								<button class="smart" onclick={() => store.reply(a, 'reply', `<div>${escapeHTML(s)}</div>`)}>{s}</button>
							{/each}
						</div>
					{/if}
					{#if inlined}{#key inlined.key}<Compose {store} c={inlined} inline />{/key}{:else}<div class="reply-bar">
						<!-- The one set to be usual comes first. -->
						{#each ways(a) as mode (mode)}
							<button class="btn" onclick={() => reply(a, mode)}><Icon name={mode} size={16} />{t(`m.a.${mode}`)}</button>
						{/each}
						<button class="btn" onclick={() => reply(a, 'forward')}><Icon name="forward" size={16} />{t('m.a.forward')}</button>
					</div>{/if}
				{/if}
			</div>
		</div>
		{#if arrived.length}
			<button class="arrived" onclick={() => stayAt(arrived[0].id)} data-testid="arrived">
				<Icon name="mail" size={15} />{arrived.length > 1 ? t('m.r.arrivedMany', { n: arrived.length }) : t('m.r.arrived', { name: display(arrived[0].from[0]) })}
			</button>
		{/if}
	{/if}
</section>


{#if attached}<AttachedMessage {...attached} {store} dark={store.dark} close={() => (attached = null)} />{/if}
{#if lightbox}<Lightbox files={lightbox.files} bind:index={lightbox.index} close={() => (lightbox = null)} {store} />{/if}

{#if speech.id}
	<div class="speak-bar" role="status" data-testid="speak-bar">
		<Icon name="speaker" size={16} /><span>{speech.state === 'paused' ? t('m.speak.paused') : t('m.speak.reading')}</span>
		<button class="tb" onclick={pauseSpeaking} title={speech.state === 'paused' ? t('m.speak.resume') : t('m.speak.pause')} data-testid="speak-pause"><Icon name={speech.state === 'paused' ? 'play' : 'pause'} size={16} /></button>
		<button class="tb" onclick={stopSpeaking} title={t('m.speak.stop')} data-testid="speak-stop"><Icon name="x" size={16} /></button>
	</div>
{/if}

<style>
	.arrived {
		position: absolute;
		inset-block-start: 68px;
		inset-inline: 0;
		z-index: 5;
		width: fit-content;
		max-width: calc(100% - 32px);
		margin-inline: auto;
		display: flex;
		align-items: center;
		gap: 8px;
		height: 36px;
		padding-inline: 14px 16px;
		border: 0;
		border-radius: 999px;
		background: var(--accent-fill);
		color: var(--accent-fg);
		font-size: 13px;
		font-weight: 600;
		white-space: nowrap;
		cursor: pointer;
		box-shadow: var(--shadow);
	}
	.msg.now {
		border-color: var(--accent);
	}
	.emoji-pop {
		display: flex;
		gap: 2px;
		padding: 6px;
		min-width: 0;
	}
	.emoji-pop button {
		font-size: 22px;
		line-height: 1;
		width: 38px;
		height: 38px;
		border-radius: 8px;
		display: grid;
		place-items: center;
		padding: 0;
		background: none;
		border: 0;
		cursor: pointer;
	}
	.emoji-pop button:hover {
		background: var(--hover, rgba(127, 127, 127, 0.14));
		transform: scale(1.12);
	}
	.reaction-row {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 8px 14px;
		margin: 6px 0;
		color: var(--muted, #6b7280);
		font-size: 13.5px;
	}
	.reaction-row .reaction-emoji {
		font-size: 22px;
		line-height: 1;
	}
	.receipt-tick {
		display: grid;
		place-items: center;
		width: 22px;
		color: var(--accent-ink);
	}
	.reaction-row time {
		margin-left: auto;
		font-size: 12px;
	}
	.pgp {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-wrap: wrap;
		margin: 0 18px 10px;
		padding: 8px 12px;
		border-radius: 10px;
		font-size: 13px;
		color: var(--text-2);
		background: color-mix(in oklab, var(--accent) 9%, transparent);
	}
	.pgp-text {
		flex: 1;
		min-width: 0;
	}
	.pgp.plain {
		background: var(--surface-2);
	}
	.pgp.bad {
		background: color-mix(in oklab, var(--danger) 12%, transparent);
		color: var(--text);
	}
	.pgp input {
		font: inherit;
		height: 28px;
		padding-inline: 8px;
		border-radius: 8px;
		border: 1px solid var(--border);
		background: var(--surface);
		color: var(--text);
	}
	.imp-chip {
		display: inline-flex;
		align-items: center;
		gap: 2px;
		margin-inline-start: 6px;
		padding: 1px 7px 1px 4px;
		border-radius: 999px;
		background: color-mix(in srgb, var(--danger, #d93025) 12%, transparent);
		color: var(--danger, #d93025);
		font-size: 11.5px;
		font-weight: 600;
		vertical-align: 1px;
	}
	.unsub {
		border: 0;
		background: none;
		padding: 0 0 0 6px;
		font: inherit;
		font-size: 12px;
		color: var(--text-3);
		text-decoration: underline;
		cursor: pointer;
	}
	.unsub.left {
		text-decoration: none;
		cursor: default;
	}
	button.unsub:hover {
		color: var(--text);
	}
	.pop-end {
		inset-inline-start: auto;
		inset-inline-end: 0;
	}
	.pop-end a[role='menuitem'] {
		color: inherit;
		text-decoration: none;
	}
	/* Its links and buttons alike. */
	.pop-end button[role='menuitem'] {
		color: inherit;
	}
</style>
