<script module lang="ts">
	/** Files on their way, to try again those that didn't arrive: also when
	 * the message has moved to another window meanwhile. */
	const sources = new Map<number, File>();
</script>

<script lang="ts">
	import { t } from '@ternkit/tern';
	import { onDestroy, onMount, tick, untrack } from 'svelte';
	import { filePicker, openPicker } from './filepicker.svelte';
	import Availability from './Availability.svelte';
	import HelpWrite from './HelpWrite.svelte';
	import { anchored } from './anchored';
	import EmojiPicker from './EmojiPicker.svelte';
	import { findEmoji, usedEmoji } from './emoji';
	import { plainText } from './translate';
	import { emailsOn, formatAddress, withCopy, withoutCopy, isEmail, outsiders, parseAddress, splitAddresses, strangers } from './addresses';
	import { countHeld, hold as holdBack, release, showHeld } from './held';
	import { aboveBar } from './caret';
	import { guardQuote } from './quoteguard';
	import Icon from './Icon.svelte';
	import { dayAt, localInput, sendTimes } from './later';
	import LinkEditor from './LinkEditor.svelte';
	import { cleanPaste, hasText, ownPaste } from './paste';
	import PictureMenu from './PictureMenu.svelte';
	import { cellAt, putCursor, step, tableHTML } from './table';
	import TableMenu from './TableMenu.svelte';
	import Recipients from './Recipients.svelte';
	import WhenField from './WhenField.svelte';
	import Lightbox from './Lightbox.svelte';
	import { shownAs, viewable } from './viewer';
	import type { MailStore } from './store.svelte';
	import { serverSaid } from './store.svelte';
	import { asPlainText } from './plain';
	import { afterDelete, nestLists } from './tidy';
	import type { Attachment, Compose, OutFile, DraggedPart } from './types';
	import { PART_TYPE } from './types';
	import { DRAG_TYPE } from './drag';
	import { FONTS as FONT_CSS, writeStyle, escapeHTML, fmtSize, isMac, isPicture, locale, pictureURL, smallerPicture, signatureBlock, signatureOf, fileExt, inText } from './util';

	let { store, c, inline = false }: { store: MailStore; c: Compose; inline?: boolean } = $props();
	// Under a conversation c goes with it, or is another's: what still runs
	// then, such as an upload, finds its message by this.
	const me = untrack(() => c.key);
	let gone = false;
	onDestroy(() => (gone = true));
	// A begun answer whose conversation isn't open waits as a minimized window.
	const min = $derived(!inline && (c.min || (!!c.at && store.inline)));
	let root = $state<HTMLDivElement>();
	// The quoted message is folded away until asked for, as in Gmail.
	// svelte-ignore state_referenced_locally
	let folded = $state(!!c.replyTo && /<blockquote/i.test(c.html));

	let body = $state<HTMLDivElement>();
	let toLine = $state<Recipients>();
	let subjectInput = $state<HTMLInputElement>();
	let fileInput = $state<HTMLInputElement>();
	let pictureInput = $state<HTMLInputElement>();
	let shake = $state(false);
	let dragging = $state(false);
	let savedAt = $state<Date | null>(null);
	let dirty = false;
	let saving = false;
	let editTimer: ReturnType<typeof setTimeout>;
	let saveTimer: ReturnType<typeof setTimeout>;
	let seq = 0;

	const update = (patch: Partial<Compose>) => store.updateCompose(me, patch);
	const html = () => nestLists(release(body?.innerHTML ?? ''));
	/** Someone else's HTML, its pictures held until they may load. */
	const guard = (h: string) => (c.images ? h : holdBack(h, store.identities.map((i) => i.signature + (i.replySignature ?? '')).join('') + store.signatures.map((s) => s.html).join('')));
	let held = $state(0);
	/** What's written, to see whether anything is. */
	const text = () => body?.innerText.trim() ?? '';
	/** The message for programs that show text only. */
	const plain = () => (body ? asPlainText(body) : '');

	onMount(() => {
		void store.loadSignatures();
		const el = body!;
		el.innerHTML = guard(store.editors.get(me)?.() ?? c.html);
		held = countHeld(el);
		const mine = () => release(el.innerHTML);
		store.editors.set(me, mine);
		if (store.unsaved.delete(me)) changed();
		const focus = (e: Event) => (e as CustomEvent<number>).detail === me && (writeOn(), root?.scrollIntoView({ block: 'nearest' }));
		addEventListener('petrel:focuscompose', focus);
		const back = (e: Event) => (e as CustomEvent<number>).detail === me && void close();
		addEventListener('petrel:closecompose', back);
		const elsewhere = (e: Event) => (e as CustomEvent<number>).detail === me && changed();
		addEventListener('petrel:draftchanged', elsewhere);
		const quote = (e: Event) => {
			const d = (e as CustomEvent<{ key: number; html: string }>).detail;
			if (d.key !== me) return;
			writeOn();
			document.execCommand('insertHTML', false, guard(d.html));
			writeOn();
			changed();
			getSelection()?.anchorNode?.parentElement?.scrollIntoView({ block: 'nearest' });
		};
		addEventListener('petrel:quote', quote);
		// The window closes: what was typed a moment ago is kept.
		const hide = () => (dirty || saving) && void hold();
		addEventListener('pagehide', hide);
		if (inline) requestAnimationFrame(() => root?.scrollIntoView({ block: 'nearest' }));
		if (!min) start();
		return () => {
			removeEventListener('pagehide', hide);
			removeEventListener('petrel:closecompose', back);
			removeEventListener('petrel:focuscompose', focus);
			removeEventListener('petrel:draftchanged', elsewhere);
			removeEventListener('petrel:quote', quote);
			// Its text stays for the next place it's shown in, unless it was
			// closed or sent, or that place has it already.
			if (store.editors.get(me) !== mine) return;
			const last = mine();
			store.editors.set(me, () => last);
		};
	});
	function start() {
		if (!c.to) toLine?.focus();
		else writeOn();
	}
	/** Puts the cursor after what I wrote so far, above signature and quote. */
	function writeOn() {
		if (!body) return;
		body.focus();
		const stop = body.querySelector(':scope [data-signature], :scope > blockquote');
		const walk = document.createTreeWalker(body, NodeFilter.SHOW_TEXT);
		let at: Node | null = null;
		for (let n = walk.nextNode(); n; n = walk.nextNode()) {
			if (stop && (stop.contains(n) || stop.compareDocumentPosition(n) & Node.DOCUMENT_POSITION_FOLLOWING)) break;
			if (n.textContent?.trim()) at = n;
		}
		const r = document.createRange();
		// After a quoted part, not in it.
		let box = at?.parentElement?.closest('blockquote') as Node | null;
		while (box && box.parentNode !== body) box = box.parentNode;
		if (box?.nextSibling && box.nextSibling !== stop) r.setStart(box.nextSibling, 0);
		else if (at) r.setStart(at, at.textContent!.length);
		else r.setStart(body, 0);
		r.collapse(true);
		getSelection()?.removeAllRanges();
		getSelection()?.addRange(r);
	}
	onDestroy(() => {
		clearTimeout(editTimer);
		clearTimeout(saveTimer);
	});

	// Every change is kept in the store at once, and saved to the server's
	// Drafts a few seconds after typing stops.
	function changed() {
		store.unsaved.add(me);
		// The window it is in now has the text, and saves it.
		if (gone) return void dispatchEvent(new CustomEvent('petrel:draftchanged', { detail: me }));
		dirty = true;
		hasSig = !!body?.querySelector('[data-signature]');
		clearTimeout(editTimer);
		editTimer = setTimeout(() => {
			update({ html: html() });
			if (dirty || saving) hold();
		}, 400);
		clearTimeout(saveTimer);
		// Every draft sends its files to the mailbox again: large ones less often.
		saveTimer = setTimeout(save, total > 5_000_000 && draftFiles === filesKey() ? 30_000 : 4000);
	}
	// The files the saved draft has.
	let draftFiles = '';
	const filesKey = () => c.attachments.map((a) => a.key).join();

	/** Keeps the text in this browser until the server has it. */
	const hold = () => ((c.to + c.subject).trim() || text()) && store.keepDraft(store.composes.find((x) => x.key === me) ?? c, html(), plain());

	/** The last save didn't reach the server: it's tried again. */
	let unsaved = $state(false);
	async function save() {
		if (!dirty || (!(c.to + c.subject).trim() && !text() && !c.attachments.length)) return;
		if (saving) return void (saveTimer = setTimeout(save, 1000));
		if (c.attachments.some((a) => a.progress !== undefined)) return void (saveTimer = setTimeout(save, 2000));
		saving = true;
		dirty = false;
		store.unsaved.delete(me);
		const latest = store.composes.find((x) => x.key === me);
		const saved = filesKey();
		const how = latest ? await store.saveDraft(latest, html(), plain()) : 'saved';
		saving = false;
		if (gone || !store.composes.some((x) => x.key === me)) return; // closed or sent meanwhile
		unsaved = how === 'later';
		if (how === 'saved') {
			savedAt = new Date();
			draftFiles = saved;
			if (!dirty) store.release(me);
		} else if (how === 'later') {
			dirty = true;
			store.unsaved.add(me);
			hold();
			clearTimeout(saveTimer);
			saveTimer = setTimeout(save, 30_000);
		} else hold();
	}
	// The server is back: what it missed is saved at once.
	$effect(() => {
		if (store.back) untrack(() => unsaved && void save());
	});

	// ─── OpenPGP ──────────────────────────────────────────
	let missing = $state<string[]>([]);
	let checking = $state(false);
	let needPass = $state(false);
	let pass = $state('');
	let keyTimer: ReturnType<typeof setTimeout>;
	const everyone = $derived([c.to, c.cc, c.bcc].flatMap(emailsOn).filter((x) => x.includes('@')));
	// Colleagues and people outside on one message: said, before something
	// internal gets out. In an answer only of those added to it.
	const mine = $derived([...store.accounts.map((a) => a.email), ...store.identities.map((i) => i.email)]);
	const outside = $derived(outsiders(everyone, mine));
	const were = untrack(() => new Set(c.mode && c.mode !== 'forward' ? everyone : []));
	let fine = $state<string[]>([]);
	const news = $derived(outside.filter((x) => !were.has(x) && !fine.includes(x)));
	function keepInside() {
		const drop = new Set(news);
		const inside = (line: string) => {
			const list = splitAddresses(line).filter((x) => !drop.has(parseAddress(x).email.toLowerCase()));
			return list.length ? list.join(', ') + ', ' : '';
		};
		update({ to: inside(c.to), cc: inside(c.cc), bcc: inside(c.bcc) });
		changed();
	}
	// Many people at once: an answer to all of them is often meant for one,
	// and new mail to many shows each of them everybody's address.
	const MANY = 20, SHOWN = 10;
	let crowdFine = $state(false);
	let hiddenFine = $state(false);
	const crowd = $derived.by(() => {
		if (crowdFine || c.separately) return;
		if (c.mode === 'replyAll') {
			const n = new Set(everyone).size;
			return n >= MANY ? { kind: 'answer' as const, n } : undefined;
		}
		if (c.mode === 'reply') return;
		const n = strangers([c.to, c.cc].flatMap(emailsOn), mine).length;
		return n >= SHOWN ? { kind: 'shown' as const, n } : undefined;
	});
	const sender = $derived(c.mode === 'replyAll' ? splitAddresses(c.to) : []);
	// An address line folds up when it's left: the button pressed would move
	// away before the click.
	const stay = (e: MouseEvent) => e.preventDefault();
	function onlySender() {
		update({ mode: 'reply', to: sender[0] + ', ', cc: '', bcc: '', showCc: false, ...(c.copy && store.prefs.copyMe && everyone.includes(c.copy) ? withCopy({}, store.prefs.copyMe, c.copy) : {}) });
		changed();
	}
	function hideAll() {
		update({ to: '', cc: '', bcc: [c.to, c.cc, c.bcc].flatMap(splitAddresses).join(', ') + ', ', showCc: true });
		changed();
	}
	// With encryption on, check (and look up) every recipient's key as the
	// list changes.
	$effect(() => {
		const list = everyone;
		if (!c.encrypt) return void (missing = []);
		clearTimeout(keyTimer);
		keyTimer = setTimeout(async () => {
			checking = true;
			try {
				const has = list.length ? await store.recipientKeys(list) : {};
				missing = list.filter((e) => !has[e]);
			} finally {
				checking = false;
			}
		}, 500);
	});
	async function unlock() {
		if (pass && (await store.unlock(pass))) {
			pass = '';
			needPass = false;
		}
	}

	// The text says there's a file, but none is attached: ask first, as
	// Gmail does. retry is what to do once the user says send anyway.
	let forgot = $state<(() => void) | null>(null);
	let sendBare = false;
	const FILE_WORDS = /(^|[^\p{L}])(anbei|anhang|angehängt|beigefügt|beiliegend|attached|attachments?|enclosed|pièce jointe|adjunto)(?!\p{L})/iu;
	function mentionsFile(): boolean {
		if (!body) return false;
		const copy = body.cloneNode(true) as HTMLElement;
		copy.querySelectorAll('[data-signature], blockquote').forEach((n) => n.remove());
		return FILE_WORDS.test(`${c.subject}\n${copy.textContent ?? ''}`);
	}
	$effect(() => {
		if (c.attachments.length) forgot = null;
	});
	// No subject: asks once too, with the field ready to type in.
	let untitled = $state<(() => void) | null>(null);
	let sendUntitled = false;
	$effect(() => {
		if (c.subject.trim()) untitled = null;
	});
	$effect(() => {
		if (untitled) subjectInput?.focus();
	});
	function sendWithoutSubject() {
		const go = untitled;
		untitled = null;
		sendUntitled = true;
		go?.();
	}
	function attachInstead() {
		forgot = null;
		fileInput?.click();
	}
	function sendAnyway() {
		const go = forgot;
		forgot = null;
		sendBare = true;
		go?.();
	}

	/** Whether the message can go: recipients, keys, uploads, files. */
	function ready(retry?: () => void): boolean {
		if (c.encrypt && (missing.length || checking)) {
			store.notify(checking ? t('m.pgp.checking') : t('m.pgp.missing', { emails: missing.join(', ') }), undefined, true);
			return false;
		}
		if (c.sign && !store.pgp.unlocked) {
			needPass = true;
			return false;
		}
		// A copy to myself alone isn't a message to anyone.
		if (!(c.to + c.cc + c.bcc).trim() || (c.copy && !c.to.trim() && everyone.every((x) => x === c.copy))) {
			shake = false;
			requestAnimationFrame(() => (shake = true));
			toLine?.focus();
			store.notify(t('m.t.needTo'), undefined, true);
			return false;
		}
		const wrong = [c.to, c.cc, c.bcc].flatMap(splitAddresses).map((x) => parseAddress(x).email).find((x) => !isEmail(x));
		if (wrong) {
			shake = false;
			requestAnimationFrame(() => (shake = true));
			store.notify(t('m.c.badAddress', { x: wrong }), undefined, true);
			return false;
		}
		if (c.attachments.some((a) => a.progress !== undefined)) {
			store.notify(t('m.c.uploading'));
			return false;
		}
		// Without it the message would say it's there when it isn't.
		const lost = c.attachments.find((a) => a.error);
		if (lost) {
			store.notify(t('m.c.notUploaded', { x: lost.name }), undefined, true);
			return false;
		}
		if (tooMuch) {
			store.notify(t('m.c.tooMuch', { x: fmtSize(total) }), undefined, true);
			return false;
		}
		if (retry && !sendBare && !c.attachments.length && mentionsFile()) {
			forgot = retry;
			return false;
		}
		if (retry && !sendUntitled && !c.subject.trim()) {
			untitled = retry;
			return false;
		}
		return true;
	}

	function send() {
		if (!ready(send)) return;
		clearTimeout(saveTimer);
		store.send({ ...c, attachments: c.attachments.filter((a) => !a.error) }, html(), plain());
	}
	/** A reply that's also the end of the conversation: off the inbox once sent. */
	function sendArchive() {
		if (!ready(sendArchive)) return;
		laterOpen = false;
		clearTimeout(saveTimer);
		store.send({ ...c, attachments: c.attachments.filter((a) => !a.error) }, html(), plain(), true);
	}

	// ─── Templates ────────────────────────────────────────
	let tplOpen = $state(false);
	let tplBtn = $state<HTMLButtonElement>();
	let tplPop = $state<HTMLDivElement>();
	let tplName = $state('');
	let tplRange: Range | null = null; // where the cursor was in the text
	function openTemplates() {
		if (tplOpen) return void (tplOpen = false);
		const sel = getSelection();
		tplRange = sel?.rangeCount && body?.contains(sel.anchorNode) ? sel.getRangeAt(0).cloneRange() : null;
		if (store.templates === null) void store.loadTemplates();
		tplName = c.subject;
		laterOpen = fmtOpen = false;
		tplOpen = true;
	}
	/** The text without the signature and quoted message, to keep. */
	function ownText(): string {
		if (!body) return '';
		const copy = body.cloneNode(true) as HTMLElement;
		copy.querySelectorAll('[data-signature], blockquote').forEach((n) => n.remove());
		return copy.innerHTML.replace(/(<br\s*\/?>|\s)+$/i, '');
	}
	function insertTemplate(tpl: { subject: string; html: string }) {
		tplOpen = false;
		if (!body) return;
		body.focus();
		const sel = getSelection();
		if (tplRange && body.contains(tplRange.startContainer)) {
			sel?.removeAllRanges();
			sel?.addRange(tplRange);
		} else if (sel) {
			// No place chosen: at the top, above signature and quote.
			const r = document.createRange();
			r.setStart(body, 0);
			r.collapse(true);
			sel.removeAllRanges();
			sel.addRange(r);
		}
		document.execCommand('insertHTML', false, tpl.html);
		if (!c.subject.trim() && tpl.subject) update({ subject: tpl.subject });
		changed();
	}
	/** Free times from the calendar: where the cursor was, else at the top. */
	let avRange: Range | null = null;
	function rememberCursor() {
		const sel = getSelection();
		avRange = sel?.rangeCount && body?.contains(sel.anchorNode) ? sel.getRangeAt(0).cloneRange() : null;
	}
	function writeContext() {
		const q = body?.querySelector('blockquote');
		return { quoted: q ? plainText(q.innerHTML) : '', draft: plainText(ownText()) };
	}
	function insertWritten(text: string) {
		const html = text.split(/\n{2,}/).map((p) => `<div>${escapeHTML(p).replace(/\n/g, '<br>')}</div><div><br></div>`).join('');
		// What was written so far was the starting point: the email replaces it.
		if (body) {
			const sig = body.querySelector('[data-signature]');
			const q = body.querySelector('blockquote');
			const stop = sig ?? q;
			while (body.firstChild && body.firstChild !== stop && !(stop && body.firstChild.contains(stop))) body.firstChild.remove();
		}
		tplRange = null;
		insertTemplate({ subject: '', html });
	}
	function insertEmoji(e: string) {
		tplRange = avRange;
		insertTemplate({ subject: '', html: escapeHTML(e) });
		rememberCursor(); // the next one goes after this one
	}
	// Mail merge fields, filled in for each recipient when sent separately.
	const FIELDS = ['firstname', 'lastname', 'fullname', 'email'] as const;
	function insertField(f: (typeof FIELDS)[number]) {
		tplRange = avRange;
		insertTemplate({ subject: '', html: '@' + f });
		rememberCursor();
	}
	function insertAvailability(html: string) {
		tplRange = avRange;
		insertTemplate({ subject: '', html });
	}
	async function saveTemplate(e: SubmitEvent) {
		e.preventDefault();
		const name = tplName.trim();
		if (!name || !ownText()) return;
		if (await store.saveTemplate(name, c.subject, ownText())) tplOpen = false;
	}
	$effect(() => {
		const btn = tplBtn ?? moreBtn; // in the menu on a phone
		if (!tplOpen || !tplPop || !btn) return;
		const pop = tplPop;
		pop.showPopover?.();
		const place = () => {
			const b = btn.getBoundingClientRect();
			pop.style.maxHeight = `${Math.max(200, b.top - 16)}px`;
			const w = pop.offsetWidth, h = pop.offsetHeight;
			pop.style.left = `${Math.round(Math.max(8, Math.min(b.left, innerWidth - w - 8)))}px`;
			pop.style.top = `${Math.round(Math.max(8, b.top - h - 8))}px`;
		};
		place();
		const ro = new ResizeObserver(place);
		ro.observe(pop);
		const away = (e: MouseEvent) => !pop.contains(e.target as Node) && !btn.contains(e.target as Node) && (tplOpen = false);
		addEventListener('resize', place);
		addEventListener('mousedown', away, true);
		return () => {
			ro.disconnect();
			removeEventListener('resize', place);
			removeEventListener('mousedown', away, true);
			if (pop.isConnected) pop.hidePopover?.();
		};
	});

	// ─── Send later ───────────────────────────────────────
	let laterOpen = $state(false);
	let laterBtn = $state<HTMLButtonElement>();
	let laterPop = $state<HTMLDivElement>();
	let pickAt = $state('');
	let times = $state.raw(sendTimes());
	function openLater() {
		if (laterOpen) return void (laterOpen = false);
		times = sendTimes();
		pickAt = localInput(dayAt(1, 8));
		laterOpen = true;
	}
	function later(when: Date) {
		if (!(when > new Date())) return;
		laterOpen = false; // it would lie over what is asked
		if (!ready(() => later(when))) return;
		clearTimeout(saveTimer);
		store.schedule({ ...c, attachments: c.attachments.filter((a) => !a.error) }, html(), plain(), when);
	}
	$effect(() => {
		if (!laterOpen || !laterPop || !laterBtn) return;
		const pop = laterPop, btn = laterBtn;
		pop.showPopover?.();
		const place = () => {
			const b = btn.getBoundingClientRect();
			const w = pop.offsetWidth, h = pop.offsetHeight;
			pop.style.left = `${Math.round(Math.max(8, Math.min(b.left, innerWidth - w - 8)))}px`;
			pop.style.top = `${Math.round(Math.max(8, b.top - h - 8))}px`;
		};
		place();
		const away = (e: MouseEvent) => !pop.contains(e.target as Node) && !btn.contains(e.target as Node) && (laterOpen = false);
		// It stands above its button, also as it grows.
		const grown = new ResizeObserver(place);
		grown.observe(pop);
		addEventListener('resize', place);
		addEventListener('mousedown', away, true);
		return () => {
			grown.disconnect();
			removeEventListener('resize', place);
			removeEventListener('mousedown', away, true);
			if (pop.isConnected) pop.hidePopover?.();
		};
	})

	// ─── Less used options, in a menu with their names ────

	// A phone's bar is one row, as in Gmail: what's used less has its name in
	// the menu instead.
	const phone = typeof matchMedia === 'undefined' ? null : matchMedia('(max-width: 720px)');
	let narrow = $state(phone?.matches ?? false);
	$effect(() => {
		const look = () => (narrow = !!phone?.matches);
		phone?.addEventListener('change', look);
		return () => phone?.removeEventListener('change', look);
	});
	let availability = $state<{ toggle: () => void }>();
	const rest = $derived.by(() => {
		const out: [string, string, string, () => void, boolean?][] = [
			['link', 'link', t('m.c.link'), () => editLink()],
			['templates', 'file', t('m.tpl.title'), openTemplates],
			['availability', 'calendar', t('m.av.title'), () => availability?.toggle()]
		];
		if (filePicker.url) out.push(['picker', 'folder', t('m.c.attachFrom', { x: filePicker.name }), () => void fromPicker()]);
		if (store.signatures.length) out.push(['signature', 'signature', t('m.c.sigPick'), () => (sigOpen = true)]);
		else if (mySig) out.push(['signature', 'signature', hasSig ? t('m.c.sigRemove') : t('m.c.sigAdd'), () => toggleSignature()]);
		if (store.pgp.keys.length) {
			out.push(['encrypt', 'lock', t('m.pgp.encrypt'), () => update({ encrypt: !c.encrypt }), !!c.encrypt]);
			out.push(['sign', 'seal', t('m.pgp.sign'), () => update({ sign: !c.sign }), !!c.sign]);
		}
		return out;
	});
	let moreOpen = $state(false);
	let moreBtn = $state<HTMLButtonElement>();
	const MORE = [
		['important', 'important', 'm.c.important', () => !!c.important, () => update({ important: !c.important })],
		['receipt', 'checkCheck', 'm.c.receipt', () => !!c.receipt, () => update({ receipt: !c.receipt })],
		['separately', 'user', 'm.c.separately', () => !!c.separately, () => update({ separately: !c.separately, ...(c.separately ? {} : withoutCopy(c)) })],
		['vote', 'list', 'm.vote.add', () => c.vote !== undefined, () => update({ vote: c.vote === undefined ? t('m.vote.yesNo') : undefined })],
		['table', 'table', 'm.c.table.title', () => false, () => (tableOpen = true)]
	] as const;
	// ─── Tables ────────────────────────────────────────────

	let tableOpen = $state(false);
	let cell = $state.raw<HTMLTableCellElement | null>(null); // where the cursor is
	let tableBtn = $state<HTMLButtonElement>();
	$effect(() => {
		const look = () => {
			const n = getSelection()?.anchorNode;
			if (n && body?.contains(n)) (cell = cellAt(body)), lookAt();
		};
		document.addEventListener('selectionchange', look);
		return () => document.removeEventListener('selectionchange', look);
	});
	function insertTable(rows: number, cols: number) {
		tableOpen = false;
		if (!body) return;
		body.focus();
		const sel = getSelection();
		if (avRange && body.contains(avRange.startContainer)) (sel?.removeAllRanges(), sel?.addRange(avRange));
		const had = new Set(body.querySelectorAll('table'));
		document.execCommand('insertHTML', false, tableHTML(rows, cols));
		const made = [...body.querySelectorAll('table')].find((x) => !had.has(x));
		if (made) putCursor(made.rows[0].cells[0]);
		changed();
	}

	// Switching the sender switches the signature too, and a different
	// mailbox means a new draft there.
	function from(identityId: number) {
		const next = store.identities.find((i) => i.id === identityId);
		if (!next) return;
		const old = body?.querySelector('[data-signature]');
		// One picked by name stays.
		const sig = old && picked ? old.innerHTML : signatureOf(next, answer);
		if (old && sig) old.innerHTML = sig;
		else if (old) old.remove();
		else if (sig && body) {
			// Above the quoted message of a reply, else at the end.
			const tmp = document.createElement('div');
			tmp.innerHTML = signatureBlock(sig);
			const before = body.querySelector(':scope > blockquote');
			body.insertBefore(document.createElement('br'), before);
			body.insertBefore(tmp.firstChild!, before);
		}
		// So does the copy to me, unless it was taken off.
		const copy = c.copy && store.prefs.copyMe && everyone.includes(c.copy) ? withCopy({ ...c, ...withoutCopy(c) }, store.prefs.copyMe, next.email.toLowerCase()) : {};
		update({ identityId, ...copy, accountId: next.accountId, ...(next.accountId !== c.accountId ? { draftId: undefined } : {}), html: html() });
		changed();
	}

	// Opened before the mailboxes were there with their senders: who it is from,
	// the signature and the copy to me come then, around what is written by now.
	let early = untrack(() => c.identityId === undefined && !store.identities.length);
	const reopened = untrack(() => !!c.draftId); // it has all that already
	$effect(() => {
		if (!early || !store.identities.length) return;
		early = false;
		untrack(() => {
			const accountId = store.accounts.some((a) => a.id === c.accountId) ? c.accountId : store.defaultAccount();
			const id = store.identity(accountId, c.identityId);
			const sig = reopened || body?.querySelector('[data-signature]') ? '' : signatureOf(id, answer);
			if (sig && body) {
				const tmp = document.createElement('div');
				tmp.innerHTML = signatureBlock(sig);
				const before = body.querySelector(':scope > blockquote');
				body.insertBefore(document.createElement('br'), before);
				body.insertBefore(tmp.firstChild!, before);
			}
			const mine = !reopened && store.prefs.copyMe ? id?.email.toLowerCase() : undefined;
			update({ accountId, identityId: id?.id, ...(mine && !everyone.includes(mine) ? withCopy(c, store.prefs.copyMe!, mine) : {}), html: html() });
			checkSig();
		});
	});

	// ─── Formatting ────────────────────────────────────────

	let fmtOpen = $state(false);
	let fmtBtn = $state<HTMLButtonElement>();
	let fmtPop = $state<HTMLDivElement>();
	// The menu sits in the top layer, so the compose window doesn't clip it,
	// above its button and inside the viewport.
	$effect(() => {
		if (!fmtOpen || !fmtPop || !fmtBtn) return;
		const pop = fmtPop, btn = fmtBtn;
		pop.showPopover?.();
		const place = () => {
			const b = btn.getBoundingClientRect();
			pop.style.maxHeight = `${Math.max(160, b.top - 16)}px`;
			const w = pop.offsetWidth, h = pop.offsetHeight;
			pop.style.left = `${Math.round(Math.max(8, Math.min(b.left, innerWidth - w - 8)))}px`;
			pop.style.top = `${Math.round(Math.max(8, b.top - h - 8))}px`;
		};
		place();
		addEventListener('resize', place);
		return () => {
			removeEventListener('resize', place);
			if (pop.isConnected) pop.hidePopover?.();
		};
	});
	$effect(() => {
		const close = () => (fmtOpen = false);
		window.addEventListener('petrel:closemenus', close);
		return () => window.removeEventListener('petrel:closemenus', close);
	});
	const FONTS = [
		{ key: 'sans', css: FONT_CSS.sans },
		{ key: 'serif', css: FONT_CSS.serif },
		{ key: 'mono', css: FONT_CSS.mono }
	] as const;
	// execCommand's sizes: 2 is small, 3 medium, 5 x-large.
	const SIZES = [
		{ key: 'small', v: '2' },
		{ key: 'normal', v: '3' },
		{ key: 'large', v: '5' }
	] as const;
	const COLORS = ['#d92d20', '#e8590c', '#f08c00', '#2f9e44', '#1971c2', '#7048e8', '#c2255c', '#868e96'];
	const MARKS = ['#ffec99', '#b2f2bb', '#a5d8ff', '#fcc2d7'];

	// What is on where the cursor stands: its buttons show it.
	const STATES = ['bold', 'italic', 'underline', 'strikeThrough', 'insertUnorderedList', 'insertOrderedList', 'justifyCenter', 'justifyRight'] as const;
	type Format = (typeof STATES)[number] | 'justifyLeft' | 'indent' | 'outdent' | 'removeFormat';
	let on = $state.raw<ReadonlySet<string>>(new Set());
	function lookAt() {
		const now = STATES.filter((x) => document.queryCommandState(x));
		if (now.length !== on.size || now.some((x) => !on.has(x))) on = new Set(now);
	}

	/** Formats the selection with inline styles, which mail clients keep. */
	function style(cmd: string, value: string) {
		body?.focus();
		document.execCommand('styleWithCSS', false, 'true');
		document.execCommand(cmd, false, value);
		document.execCommand('styleWithCSS', false, 'false');
		changed();
	}

	// ─── Signature ─────────────────────────────────────────

	const identity = $derived(store.identities.find((i) => i.id === c.identityId));
	const answer = $derived(!!(c.mode || c.replyTo));
	// The button also adds the full one to a reply that begins without.
	const mySig = $derived(signatureOf(identity, answer) || identity?.signature || '');
	let hasSig = $state(false);
	const checkSig = () => (hasSig = !!body?.querySelector('[data-signature]'));
	$effect(() => {
		void c.identityId;
		checkSig();
	});

	/** The signature picked by name, if one was; 0: the sender's own. */
	let picked = $state(0);
	let sigOpen = $state(false);
	let sigBtn = $state<HTMLButtonElement>();
	/** With others to pick from, a menu; else the sender's comes or goes. */
	function openSignatures() {
		if (store.signatures.length) sigOpen = !sigOpen;
		else toggleSignature();
	}
	/** Puts this signature where the one there is, else where it belongs. */
	function setSignature(sig: string, id: number) {
		sigOpen = false;
		const old = body?.querySelector('[data-signature]');
		if (!sig ? old : !old) toggleSignature(sig);
		else if (old) old.innerHTML = sig;
		picked = id;
		checkSig();
		changed();
	}

	/** Adds the sender's signature, above a quoted message, or takes it out. */
	function toggleSignature(mine = mySig) {
		if (!body) return;
		picked = 0;
		const old = body.querySelector('[data-signature]');
		if (old) {
			if (old.previousSibling?.nodeName === 'BR') old.previousSibling.remove();
			old.remove();
		} else if (mine) {
			const tmp = document.createElement('div');
			tmp.innerHTML = signatureBlock(mine);
			const before = body.querySelector(':scope > blockquote');
			body.insertBefore(document.createElement('br'), before);
			body.insertBefore(tmp.firstChild!, before);
		}
		checkSig();
		changed();
	}

	function fmt(cmd: Format) {
		body?.focus();
		document.execCommand(cmd);
		lookAt();
		changed();
	}

	// ─── Links ────────────────────────────────────────────

	let link = $state<{ at: { x: number; top: number; bottom: number }; text: string; url: string; range: Range; el: HTMLAnchorElement | null } | null>(null);
	/** Opens the link editor for the selection, or for the link the cursor is in. */
	function editLink(el: HTMLAnchorElement | null = null) {
		if (!body) return;
		const sel = getSelection();
		if (!sel?.rangeCount || !body.contains(sel.anchorNode)) {
			body.focus();
			if (!getSelection()?.rangeCount) return;
		}
		const range = getSelection()!.getRangeAt(0).cloneRange();
		const from = range.startContainer;
		el ??= (from instanceof Element ? from : from.parentElement)?.closest<HTMLAnchorElement>('a[href]') ?? null;
		if (el && !body.contains(el)) el = null;
		let box = (el ?? range).getBoundingClientRect();
		if (!box.width && !box.height) box = (from instanceof Element ? from : from.parentElement!).getBoundingClientRect();
		link = { at: { x: box.left, top: box.top, bottom: Math.min(box.bottom, box.top + 40) }, text: el?.textContent ?? range.toString(), url: el?.getAttribute('href') ?? '', range, el };
	}
	function select(r: Range) {
		body?.focus();
		const sel = getSelection();
		sel?.removeAllRanges();
		sel?.addRange(r);
	}
	function applyLink(text: string, url: string) {
		const l = link;
		link = null;
		if (!l) return;
		if (l.el) l.range.selectNode(l.el);
		select(l.range);
		// The same words keep their formatting; new ones replace the selection.
		if (!l.el && text && text === l.range.toString().trim()) document.execCommand('createLink', false, url);
		else document.execCommand('insertHTML', false, `<a href="${escapeHTML(url)}">${escapeHTML(text || url.replace(/^mailto:/i, ''))}</a>`);
		getSelection()?.collapseToEnd();
		changed();
	}
	function removeLink() {
		const l = link;
		link = null;
		if (!l?.el) return;
		l.range.selectNodeContents(l.el);
		select(l.range);
		document.execCommand('unlink');
		getSelection()?.collapseToEnd();
		changed();
	}
	let picture = $state.raw<HTMLImageElement | null>(null);
	function bodyClick(e: MouseEvent) {
		if (e.target instanceof HTMLImageElement && !e.target.closest('blockquote, [data-signature]')) return void (picture = e.target);
		const a = (e.target as Element).closest?.<HTMLAnchorElement>('a[href]');
		if (!a || a.closest('.mention, blockquote, [data-signature]')) return;
		e.preventDefault();
		editLink(a);
	}

	/** An address typed out becomes a link once a space or a new line ends
	 * it, as in Gmail and Outlook. Undo takes only the link away. */
	let linked = '';
	function autoLink(e: InputEvent) {
		// Undoing it leaves the address marked, and the next letter would
		// replace it: back to where one wrote.
		if (e.inputType === 'historyUndo') {
			const sel = getSelection();
			if (linked && sel?.toString() === linked) (sel.collapseToEnd(), sel.modify('move', 'forward', 'character'));
			return;
		}
		const line = e.inputType === 'insertParagraph' || e.inputType === 'insertLineBreak';
		if (!body || (!line && !(e.inputType === 'insertText' && e.data === ' '))) return;
		const sel = getSelection();
		if (!sel?.isCollapsed || !sel.anchorNode || !body.contains(sel.anchorNode)) return;
		let node: Node | null = sel.anchorNode, end = sel.anchorOffset - 1;
		if (line) {
			const w = document.createTreeWalker(body, NodeFilter.SHOW_TEXT);
			w.currentNode = node.childNodes[sel.anchorOffset] ?? node;
			node = w.previousNode();
			end = node?.textContent?.length ?? 0;
		}
		if (node?.nodeType !== Node.TEXT_NODE || end < 1 || node.parentElement?.closest('a, blockquote, [data-signature], .mention')) return;
		const word = /[^\s<>"“”„]+$/.exec((node.textContent ?? '').slice(0, end))?.[0] ?? '';
		// What ends the sentence isn't part of it, nor a bracket around it.
		const open = /^[('\[]*/.exec(word)![0].length;
		let address = word.slice(open).replace(/[.,;:!?'\]]+$/, '');
		if (address.endsWith(')') && !address.includes('(')) address = address.replace(/\)[.,;:!?)]*$/, '');
		const url = /^https?:\/\/[^/.\s]+\S*$/i.test(address) ? address : /^www\.[^/.\s]+\.\S+$/i.test(address) ? 'https://' + address : isEmail(address) ? 'mailto:' + address : '';
		if (!url) return;
		const from = end - word.length + open;
		const back = sel.getRangeAt(0).cloneRange();
		const r = document.createRange();
		r.setStart(node, from);
		r.setEnd(node, from + address.length);
		select(r);
		document.execCommand('createLink', false, url);
		linked = address;
		if (line) return select(back);
		// Behind the space again: the text after the link starts with it.
		const a = getSelection()?.anchorNode;
		const link = (a instanceof Element ? a : a?.parentElement)?.closest('a') ?? (a instanceof Element ? a.querySelector('a') : null);
		const rest = link?.nextSibling;
		const to = document.createRange();
		if (rest?.nodeType === Node.TEXT_NODE) to.setStart(rest, word.length - open - address.length + 1);
		else if (link) to.setStartAfter(link);
		else return select(back);
		to.collapse(true);
		select(to);
	}

	/** "- " or "1. " at the start of a line begins a list, as in Outlook. */
	function autoList(e: KeyboardEvent): boolean {
		const sel = getSelection();
		const node = sel?.anchorNode;
		if (!sel?.isCollapsed || node?.nodeType !== Node.TEXT_NODE || node.parentElement?.closest('li, blockquote, a')) return false;
		const mark = (node.textContent ?? '').slice(0, sel.anchorOffset);
		if (!/^([-*]|1[.)])$/.test(mark)) return false;
		const before = node.previousSibling;
		if (before && before.nodeName !== 'BR' && !/^(DIV|P|UL|OL)$/.test(before.nodeName)) return false;
		e.preventDefault();
		for (let i = 0; i < mark.length; i++) document.execCommand('delete');
		fmt(mark[0] === '1' ? 'insertOrderedList' : 'insertUnorderedList');
		return true;
	}

	function discard() {
		clearTimeout(saveTimer);
		store.throwAway({ ...c, html: html() });
	}

	async function close() {
		clearTimeout(saveTimer);
		update({ html: html() });
		const hasContent = (c.to + c.subject).trim() || text() || c.attachments.length;
		if (hasContent) return store.putAway({ ...c, html: html() }, html(), plain());
		store.closeCompose(me);
	}

	// ─── Attachments ──────────────────────────────────────

	function patchFile(key: number, patch: Partial<OutFile>) {
		const cur = store.composes.find((x) => x.key === me);
		if (cur) update({ attachments: cur.attachments.map((a) => (a.key === key ? { ...a, ...patch } : a)) });
	}

	// Files from the provider's picker (keel Office): as attachments, or as
	// links at the cursor.
	async function fromPicker() {
		const range = cursor();
		let r;
		try {
			r = await openPicker('open');
		} catch {
			return store.notify(t('m.c.popupBlocked'), undefined, true);
		}
		if (r?.type === 'filepicker.files') attach(r.files.map((f) => new File([f.data], f.name, { type: f.type })));
		else if (r?.type === 'filepicker.links') insertLinks(r.links, range);
	}
	function cursor() {
		const sel = window.getSelection();
		return sel && sel.rangeCount && body?.contains(sel.anchorNode) ? sel.getRangeAt(0).cloneRange() : null;
	}
	function insertLinks(links: { name: string; url: string }[], range: Range | null) {
		if (!links.length || !body) return;
		const frag = document.createDocumentFragment();
		for (const l of links) {
			if (!/^https:\/\//.test(l.url)) continue;
			const a = document.createElement('a');
			a.href = l.url;
			a.textContent = l.name;
			const p = document.createElement('div');
			p.append(a);
			frag.append(p);
		}
		if (range) {
			range.collapse(false);
			range.insertNode(frag);
		} else body.prepend(frag); // above the signature and what's quoted
		big = [];
		bigKept = '';
		changed();
	}

	// ─── Files too large for an email ─────────────────────
	// As Gmail does with Drive: they go as a link, from the provider's
	// storage. Photos can be made smaller.
	let big = $state.raw<File[]>([]);
	let bigKept = $state(''); // where the picker put them, when it gave no links
	let bigBusy = $state(false);
	const bigPhotos = $derived(big.length > 0 && big.every((f) => /^image\/(png|jpe?g|webp)$/i.test(f.type)));
	async function bigAsLinks() {
		const range = cursor();
		let r;
		try {
			r = await openPicker('link', big.map((f) => ({ name: f.name, type: f.type, data: f })));
		} catch {
			return store.notify(t('m.c.popupBlocked'), undefined, true);
		}
		if (r?.type === 'filepicker.links') insertLinks(r.links, range);
		else if (r?.type === 'filepicker.saved') bigKept = r.location || filePicker.name;
	}
	async function shrinkBig() {
		bigBusy = true;
		const left: File[] = [];
		for (const f of big) {
			const small = await smallerPicture(f);
			if (small && small.size <= MOST) attach([small]);
			else left.push(f);
		}
		bigBusy = false;
		big = left;
		if (left.length) store.notify(t('m.c.shrinkFailed', { x: left[0].name }), undefined, true);
	}

	function attach(files: FileList | File[] | null) {
		for (const f of files ?? []) {
			if (f.size > MOST) {
				big = [...(bigKept ? [] : big), f];
				bigKept = '';
				continue;
			}
			const key = Date.now() * 100 + seq++;
			update({ attachments: [...(store.composes.find((x) => x.key === me)?.attachments ?? []), { key, name: f.name, size: f.size, type: f.type, progress: 0 }] });
			sources.set(key, f);
			upload(key, f);
		}
	}
	function upload(key: number, f: File) {
		const form = new FormData();
		form.append('file', f);
		const xhr = new XMLHttpRequest();
		xhr.open('POST', '/api/mail/upload');
		xhr.setRequestHeader('accept', 'application/json');
		xhr.upload.onprogress = (e) => e.lengthComputable && patchFile(key, { progress: e.loaded / e.total });
		xhr.onload = () => {
			if (xhr.status === 200) {
				const u = JSON.parse(xhr.responseText);
				patchFile(key, { upload: u.id, type: u.type, progress: undefined });
				changed();
			} else {
				let msg = xhr.statusText;
				try {
					msg = JSON.parse(xhr.responseText).message || msg;
				} catch {
					/* not JSON */
				}
				msg = serverSaid(xhr.status, msg);
				patchFile(key, { progress: undefined, error: msg });
				store.notify(t('m.t.uploadFailed', { x: f.name, y: msg }), undefined, true);
			}
		};
		xhr.onerror = () => patchFile(key, { progress: undefined, error: t('m.net.offline') });
		xhr.send(form);
	}
	function uploadAgain(key: number) {
		const f = sources.get(key);
		if (!f) return;
		patchFile(key, { progress: 0, error: undefined });
		upload(key, f);
	}

	// ─── The files of the message being answered ──────────
	// A reply leaves them out. Someone new on it hasn't got them, so they are
	// offered then; the menu has them any time.

	const answered = $derived(c.replyTo && c.mode !== 'forward' ? store.full.get(c.replyTo) : undefined);
	const originals = $derived((answered?.attachments ?? []).filter((a) => !inText(answered?.body.html ?? '', a) && !c.attachments.some((x) => x.message === c.replyTo && x.part === a.id)));
	const newcomer = $derived.by(() => {
		if (!answered) return '';
		const had = new Set([...answered.from, ...answered.to, ...answered.cc, ...answered.replyTo].map((a) => a.email.toLowerCase()));
		const x = [c.to, c.cc, c.bcc].flatMap(splitAddresses).map(parseAddress).find((a) => isEmail(a.email) && !had.has(a.email.toLowerCase()) && !store.isMe(a.email));
		return x ? x.name || x.email : '';
	});
	let leaveFiles = $state(false);
	function addOriginals() {
		const add = originals.map((a, i) => ({ key: Date.now() + i, name: a.name, size: a.size, type: a.type, message: c.replyTo, part: a.id }));
		update({ attachments: [...c.attachments, ...add] });
		changed();
	}
	// ─── Looking at the files, and their size ─────────────
	// What most mail servers take, all files together.
	const MOST = 25 * 1024 * 1024;
	const total = $derived(c.attachments.reduce((n, a) => n + (a.error ? 0 : a.size), 0));
	const tooMuch = $derived(total > MOST);
	const fileURL = (a: OutFile) =>
		a.upload ? `/api/mail/upload?id=${encodeURIComponent(a.upload)}` : a.message && a.part && a.type !== 'message/rfc822' ? `/api/mail/attachment?id=${encodeURIComponent(a.message)}&part=${encodeURIComponent(a.part)}` : '';
	let lightbox = $state<{ files: Attachment[]; index: number; from: HTMLElement } | null>(null);
	function look(e: MouseEvent, a: OutFile) {
		if (e.metaKey || e.ctrlKey || e.shiftKey || !viewable(a)) return;
		e.preventDefault();
		const list = c.attachments.filter((x) => fileURL(x) && viewable(x));
		lightbox = { files: list.map((x) => ({ id: String(x.key), name: x.name, type: x.type, size: x.size, url: fileURL(x) }) as Attachment), index: list.indexOf(a), from: e.currentTarget as HTMLElement };
	}

	// Photos straight from a camera are far bigger than a screen shows.
	const isPhoto = (a: OutFile) => /^image\/(png|jpe?g|webp)$/i.test(a.type) && a.size > 1_000_000 && a.progress === undefined && !a.error && !!fileURL(a);
	const photos = $derived(c.attachments.filter((a) => isPhoto(a) && !tried.includes(a.key)));
	const photoSize = $derived(photos.reduce((n, a) => n + a.size, 0));
	let tried = $state<number[]>([]); // made smaller, or not worth it
	let whole = $state.raw<OutFile[]>([]); // as they were
	let shrinking = $state(false);
	let keepBig = $state(false);
	const now = $derived(whole.map((w) => c.attachments.find((a) => a.key === w.key)).filter((a) => !!a));
	const saved = $derived(now.reduce((n, a) => n + whole.find((w) => w.key === a.key)!.size - a.size, 0));
	async function shrink() {
		shrinking = true;
		let failed = '';
		for (const a of photos) {
			try {
				let f = sources.get(a.key);
				if (!f) {
					const r = await fetch(fileURL(a));
					if (!r.ok) throw new Error();
					f = new File([await r.blob()], a.name, { type: a.type });
				}
				const small = await smallerPicture(f);
				tried = [...tried, a.key];
				// Taken away meanwhile, it stays away.
				if (!small || !store.composes.find((x) => x.key === me)?.attachments.some((x) => x.key === a.key)) continue;
				whole = [...whole.filter((w) => w.key !== a.key), a];
				sources.set(a.key, small);
				patchFile(a.key, { name: small.name, size: small.size, type: small.type, progress: 0, upload: undefined, message: undefined, part: undefined });
				upload(a.key, small);
			} catch {
				tried = [...tried, a.key];
				failed = a.name;
			}
		}
		shrinking = false;
		if (failed) store.notify(t('m.c.shrinkFailed', { x: failed }), undefined, true);
		else if (!whole.length) store.notify(t('m.c.shrinkNone'));
	}
	function unshrink() {
		for (const w of whole) {
			sources.delete(w.key);
			patchFile(w.key, { name: w.name, size: w.size, type: w.type, upload: w.upload, message: w.message, part: w.part, progress: undefined, error: undefined });
		}
		tried = tried.filter((k) => !whole.some((w) => w.key === k));
		whole = [];
		keepBig = true;
		changed();
	}

	/** The attachment whose name is being changed. */
	let naming = $state(0);
	function rename(a: OutFile, to: string) {
		if (naming !== a.key) return;
		naming = 0;
		let name = to.replace(/[/\\]/g, '_').trim();
		// Its kind stays: without its ending nobody could open it.
		const end = /\.[a-z0-9]{1,6}$/i.exec(a.name)?.[0] ?? '';
		if (end && !/\.[a-z0-9]{1,6}$/i.test(name)) name = name.replace(/\.+$/, '') && name.replace(/\.+$/, '') + end;
		if (!name || name === a.name) return;
		patchFile(a.key, { name, renamed: true });
		changed();
	}
	/** Marks the name without its ending, as file managers do. */
	const nameField = (el: HTMLInputElement) => untrack(() => {
		el.focus();
		const dot = el.value.lastIndexOf('.');
		el.setSelectionRange(0, dot > 0 ? dot : el.value.length);
	});

	function removeFile(key: number) {
		sources.delete(key);
		update({ attachments: c.attachments.filter((a) => a.key !== key) });
		changed();
	}

	// Text copied while writing keeps its look when pasted here again.
	let copied = '';
	const squeeze = (s: string) => s.replace(/\s+/g, '');
	function paste(e: ClipboardEvent) {
		const files = [...(e.clipboardData?.files ?? [])];
		const rich = e.clipboardData?.getData('text/html') ?? '';
		// Excel and Word add a picture of the text they copy: the text it is.
		if (files.length && !hasText(rich)) {
			e.preventDefault();
			// Pictures go in the text, as in Gmail and Outlook; other files attach.
			void insertPictures(files.filter(isPicture));
			attach(files.filter((f) => !isPicture(f)));
			return;
		}
		// An address pasted over words links them; on its own it becomes a link.
		const url = e.clipboardData?.getData('text/plain').trim() ?? '';
		const sel = getSelection();
		if (!/^https?:\/\/\S+$/i.test(url)) {
			const clean = !rich ? '' : body && copied && squeeze(url) === copied ? ownPaste(rich, getComputedStyle(body)) : cleanPaste(rich);
			if (!clean) return;
			e.preventDefault();
			// What's typed next looks as it did before, not like the end of this.
			const looks = ['bold', 'italic', 'underline', 'strikeThrough', 'superscript', 'subscript'];
			const before = looks.map((x) => document.queryCommandState(x));
			document.execCommand('insertHTML', false, clean);
			looks.forEach((x, i) => document.queryCommandState(x) && !before[i] && document.execCommand(x));
			return changed();
		}
		if (!sel?.rangeCount || (sel.anchorNode instanceof Element ? sel.anchorNode : sel.anchorNode?.parentElement)?.closest('a')) return;
		e.preventDefault();
		if (sel.isCollapsed) document.execCommand('insertHTML', false, `<a href="${escapeHTML(url)}">${escapeHTML(url)}</a>`);
		else {
			document.execCommand('createLink', false, url);
			getSelection()?.collapseToEnd();
		}
		changed();
	}

	/** Puts pictures in the text at the cursor, or at its end. */
	async function insertPictures(files: File[], at?: { x: number; y: number }) {
		if (!files.length || !body) return;
		const urls: string[] = [];
		for (const f of files) {
			if (f.size > MOST) {
				attach([f]);
				continue;
			}
			try {
				urls.push(`<img src="${await pictureURL(f)}" alt="${escapeHTML(f.name)}" style="max-width:100%;height:auto">`);
			} catch {
				store.notify(t('m.t.uploadFailed', { x: f.name, y: t('m.c.notPicture') }), undefined, true);
			}
		}
		if (!urls.length) return;
		const sel = window.getSelection();
		const caret = at ? document.caretRangeFromPoint?.(at.x, at.y) : null;
		if (caret && body.contains(caret.startContainer)) {
			sel?.removeAllRanges();
			sel?.addRange(caret);
		} else if (!sel?.rangeCount || !body.contains(sel.anchorNode)) {
			const r = document.createRange();
			r.selectNodeContents(body);
			r.collapse(false);
			sel?.removeAllRanges();
			sel?.addRange(r);
		}
		body.focus();
		document.execCommand('insertHTML', false, urls.join(''));
		changed();
	}

	/** Files dropped on the window: pictures on the text go in it. */
	const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.some((x) => x === 'Files' || x === PART_TYPE || x === DRAG_TYPE);
	function dropped(e: DragEvent) {
		dragging = false;
		if (!hasFiles(e)) return; // text moved within the message
		e.preventDefault();
		const part = e.dataTransfer?.getData(PART_TYPE);
		if (part) {
			store.attachPart(me, JSON.parse(part) as DraggedPart);
			return changed();
		}
		const mail = e.dataTransfer?.getData(DRAG_TYPE);
		if (mail) return void (store.attachItems(me, JSON.parse(mail) as string[]) && changed());
		const files = [...(e.dataTransfer?.files ?? [])];
		const onText = !!body && e.target instanceof Node && body.contains(e.target);
		if (!onText) return attach(files);
		void insertPictures(files.filter(isPicture), { x: e.clientX, y: e.clientY });
		attach(files.filter((f) => !isPicture(f)));
	}

	// ─── Recipients ───────────────────────────────────────

	type Field = 'to' | 'cc' | 'bcc';
	type Option = { name?: string; email: string; members?: { name?: string; email: string }[] };
	/** A recipient dragged to another line leaves this one. */
	function take(from: string, addresses: string[]) {
		const f = (['to', 'cc', 'bcc'] as const).find((x) => from === x + me);
		const cur = store.composes.find((x) => x.key === me);
		if (!f || !cur) return;
		const left = splitAddresses(cur[f]).filter((x) => !addresses.includes(x));
		update({ [f]: left.length ? left.join(', ') + ', ' : '' });
	}

	// ─── @mentions, as in Outlook ─────────────────────────
	// "@Le" in the text suggests people; choosing one puts a link to them
	// there and adds them to To.

	let mention = $state<{ node: Text; start: number; end: number; x: number; y: number; h: number } | null>(null);
	let mOptions = $state<Option[]>([]);
	let mActive = $state(0);
	let mentionTimer: ReturnType<typeof setTimeout>;

	function mentionCheck() {
		const sel = window.getSelection();
		const node = sel?.anchorNode;
		if (!sel?.isCollapsed || !node || node.nodeType !== Node.TEXT_NODE || !body?.contains(node) || node.parentElement?.closest('a, blockquote')) return void (mention = null, (mOptions = []));
		const before = (node.textContent ?? '').slice(0, sel.anchorOffset);
		const m = /(?:^|[\s(])@([\p{L}\p{N}._-]{1,40})$/u.exec(before);
		if (!m) return void (mention = null, (mOptions = []));
		const r = document.createRange();
		r.setStart(node, sel.anchorOffset);
		const rect = r.getBoundingClientRect();
		mention = { node: node as Text, start: sel.anchorOffset - m[1].length - 1, end: sel.anchorOffset, x: rect.left, y: rect.bottom, h: rect.height };
		clearTimeout(mentionTimer);
		const term = m[1];
		mentionTimer = setTimeout(async () => {
			mOptions = (await store.suggest(term)).filter((o) => !o.members).slice(0, 6);
			mActive = 0;
		}, 100);
	}

	function chooseMention(o: Option) {
		const at = mention;
		if (!at || !body) return;
		const r = document.createRange();
		r.setStart(at.node, Math.max(0, at.start));
		r.setEnd(at.node, Math.min(at.end, at.node.length));
		r.deleteContents();
		const a = document.createElement('a');
		a.href = 'mailto:' + o.email;
		a.className = 'mention';
		a.textContent = '@' + (o.name || o.email);
		const space = document.createTextNode('\u00a0');
		r.insertNode(space);
		r.insertNode(a);
		const sel = window.getSelection();
		sel?.removeAllRanges();
		const after = document.createRange();
		after.setStartAfter(space);
		sel?.addRange(after);
		// Mentioned people get the message: added to To unless they're on it.
		if (!everyone.includes(o.email.toLowerCase())) {
			const to = c.to.trim().replace(/[,;]\s*$/, '');
			update({ to: (to ? to + ', ' : '') + formatAddress(o) + ', ' });
		}
		mention = null;
		mOptions = [];
		changed();
	}

	/** A list beside the cursor: below it, or above where there's no room. */
	const beside = (at: { x: number; y: number; h: number }, _n: number) => (el: HTMLElement) => {
		if (!el.matches(':popover-open')) el.showPopover?.();
		const { offsetWidth: w, offsetHeight: h } = el;
		el.style.left = `${Math.max(8, Math.min(at.x, innerWidth - w - 8))}px`;
		el.style.top = `${at.y + 6 + h > innerHeight - 8 ? Math.max(8, at.y - at.h - h - 6) : at.y + 6}px`;
	};

	// ─── Emoji by name, as in Gmail ───────────────────────
	// ":smi" offers the emoji called so; ":smile:" is one at once.

	let colon = $state<{ node: Text; start: number; end: number; x: number; y: number; h: number } | null>(null);
	let eOptions = $state<{ e: string; name: string }[]>([]);
	let eActive = $state(0);
	const noColon = () => ((colon = null), (eOptions = []));

	function emojiCheck(e: InputEvent) {
		const sel = getSelection();
		const node = sel?.anchorNode;
		if (!e.inputType.startsWith('insertText') && !e.inputType.startsWith('insertComposition') && !(colon && e.inputType.startsWith('delete'))) return noColon();
		if (!sel?.isCollapsed || node?.nodeType !== Node.TEXT_NODE || !body?.contains(node) || node.parentElement?.closest('a, blockquote, code, pre')) return noColon();
		const m = /(?:^|[\s(])(:([\p{L}+-][\p{L}\p{N}_]{1,20})(:?))$/u.exec((node.textContent ?? '').slice(0, sel.anchorOffset));
		if (!m) return noColon();
		const r = document.createRange();
		r.setStart(node, sel.anchorOffset - 1);
		r.setEnd(node, sel.anchorOffset);
		const rect = r.getBoundingClientRect();
		colon = { node: node as Text, start: sel.anchorOffset - m[1].length, end: sel.anchorOffset, x: rect.left, y: rect.bottom, h: rect.height };
		eOptions = findEmoji(m[2], 6);
		eActive = 0;
		if (m[3]) {
			if (eOptions.length) chooseEmoji(eOptions[0].e);
			else noColon();
		}
	}
	function chooseEmoji(e: string) {
		const at = colon;
		noColon();
		if (!at?.node.isConnected) return;
		const r = document.createRange();
		r.setStart(at.node, Math.min(at.start, at.node.length));
		r.setEnd(at.node, Math.min(at.end, at.node.length));
		body?.focus();
		select(r);
		document.execCommand('insertText', false, e); // undo gives the word back
		usedEmoji(e);
		changed();
	}

	/** The cursor went into the folded quote: show it. */
	function unfoldAt() {
		const n = getSelection()?.anchorNode;
		if (folded && (n instanceof Element ? n : n?.parentElement)?.closest('.c-body > blockquote')) folded = false;
	}
	function tidyUp(e: InputEvent) {
		if (body && /^(delete|historyRedo)/.test(e.inputType ?? '')) afterDelete(body);
	}
	/** Everything written, without the quoted message folded away below it:
	 * typing over the selection would take that along unseen. */
	function selectOwn(): boolean {
		const quote = folded ? body?.querySelector(':scope > blockquote') : null;
		const last = quote?.previousSibling;
		if (!body || !last) return false;
		const range = document.createRange();
		range.setStart(body, 0);
		if (last instanceof HTMLBRElement) range.setEndBefore(last);
		else range.setEnd(last, last instanceof Element ? last.childNodes.length : (last.textContent?.length ?? 0));
		const sel = getSelection();
		sel?.removeAllRanges();
		sel?.addRange(range);
		return true;
	}
	function bodyKeys(e: KeyboardEvent) {
		if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'a' && selectOwn()) return e.preventDefault();
		if (e.key === ' ' && !e.metaKey && !e.ctrlKey && !e.altKey && autoList(e)) return;
		if (colon && eOptions.length && !e.isComposing) {
			const n = eOptions.length;
			if (e.key === 'ArrowDown') return void (e.preventDefault(), (eActive = (eActive + 1) % n));
			if (e.key === 'ArrowUp') return void (e.preventDefault(), (eActive = (eActive - 1 + n) % n));
			if ((e.key === 'Enter' && !e.metaKey && !e.ctrlKey) || e.key === 'Tab') return void (e.preventDefault(), chooseEmoji(eOptions[eActive].e));
			if (e.key === 'Escape') return void (e.stopPropagation(), noColon());
			if (/^(Arrow|Home|End|Page)/.test(e.key)) noColon();
		}
		if (!mention || !mOptions.length) {
			if (e.key !== 'Tab' || e.metaKey || e.ctrlKey || e.altKey) return;
			// Tab goes through a table's cells, and moves a list's line in or out.
			const at = cellAt(body);
			const sel = getSelection()?.anchorNode;
			const li = (sel instanceof Element ? sel : sel?.parentElement)?.closest('li');
			if (li && body?.contains(li) && (!at || at.contains(li))) (e.preventDefault(), fmt(e.shiftKey ? 'outdent' : 'indent'));
			else if (at) (e.preventDefault(), step(at, e.shiftKey), changed());
			return;
		}
		if (e.key === 'ArrowDown') (e.preventDefault(), (mActive = (mActive + 1) % mOptions.length));
		else if (e.key === 'ArrowUp') (e.preventDefault(), (mActive = (mActive - 1 + mOptions.length) % mOptions.length));
		else if (e.key === 'Enter' || e.key === 'Tab') (e.preventDefault(), chooseMention(mOptions[mActive]));
		else if (e.key === 'Escape') (e.stopPropagation(), (mention = null), (mOptions = []));
	}

	/** Opens Cc and Bcc, to write in one of them. */
	async function copies(f: 'cc' | 'bcc') {
		update({ showCc: true });
		await tick();
		root?.querySelector<HTMLElement>(`#${f}${c.key}`)?.focus();
	}
	function keydown(e: KeyboardEvent) {
		if (e.key === 'Escape' && (fmtOpen || laterOpen || tplOpen || moreOpen || sigOpen)) {
			e.stopPropagation();
			fmtOpen = laterOpen = tplOpen = moreOpen = sigOpen = false;
			return;
		}
		// As in Gmail: Esc keeps the draft and closes the window. An answer
		// under its conversation stays, and the shortcuts work again. A
		// large window gets small first.
		if (e.key === 'Escape' && !e.isComposing && (inline || !c.max)) {
			e.stopPropagation();
			if (inline) (document.activeElement as HTMLElement | null)?.blur();
			else if (!min) void close();
			return;
		}
		if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
			e.preventDefault();
			if (e.shiftKey && c.replyTo) sendArchive();
			else send();
		}
		// Tab goes from To straight to the subject, so Cc and Bcc have keys.
		if ((e.metaKey || e.ctrlKey) && e.shiftKey && !e.altKey && /^[cb]$/i.test(e.key)) {
			e.preventDefault();
			e.stopPropagation();
			return void copies(e.key.toLowerCase() === 'c' ? 'cc' : 'bcc');
		}
		if (!(e.metaKey || e.ctrlKey) || e.altKey || !body?.contains(e.target as Node)) return;
		// The browser's own, like bold, tell nobody when nothing is marked.
		setTimeout(lookAt, 30);
		// Gmail's shortcuts for the text.
		const run = !e.shiftKey && e.key.toLowerCase() === 'k' ? () => editLink()
			: e.shiftKey && e.code === 'Digit7' ? () => fmt('insertOrderedList')
			: e.shiftKey && e.code === 'Digit8' ? () => fmt('insertUnorderedList')
			: e.shiftKey && e.key.toLowerCase() === 'x' ? () => fmt('strikeThrough')
			: !e.shiftKey && e.key === '\\' ? () => fmt('removeFormat') : null;
		if (!run) return;
		e.preventDefault();
		e.stopPropagation();
		run();
	}

	const mod = isMac() ? '⌘' : 'Ctrl';
</script>

{#snippet address(f: Field, label: string)}
	<div class="c-field c-rcpts">
		<label for="{f}{c.key}">{label}</label>
		{#if f === 'to'}
			<Recipients bind:this={toLine} {store} id="to{c.key}" {label} {outside} value={c.to} onchange={(v) => (update({ to: v }), changed())} ontake={take} />
		{:else}
			<Recipients {store} id="{f}{c.key}" {label} {outside} value={c[f]} onchange={(v) => (update({ [f]: v }), changed())} ontake={take} />
		{/if}
		{#if f === 'to' && !c.showCc}<button class="cc-toggle" tabindex="-1" aria-keyshortcuts="Control+Shift+C Meta+Shift+C" title="{mod} Shift C" onclick={() => copies('cc')}>{t('m.c.ccBcc')}</button>{/if}
	</div>
{/snippet}

<div
	role="dialog"
	tabindex="-1"
	bind:this={root}
	class={['compose', { min, max: c.max && !inline, shake, inline }]}
	data-testid={inline ? 'inline-reply' : undefined}
	onkeydown={keydown}
	ondragover={(e) => hasFiles(e) && (e.preventDefault(), e.dataTransfer!.dropEffect = 'copy', (dragging = true))}
	ondragleave={(e) => e.currentTarget === e.target && (dragging = false)}
	ondrop={dropped}
	aria-label={c.subject || t('m.c.new')}
>
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<header class="c-head" onclick={() => min && update({ min: false, at: undefined })}>
		<span class="c-title">{#if inline}<Icon name={c.mode ?? 'reply'} size={15} />{t(`m.a.${c.mode ?? 'reply'}`)}{:else}{c.subject || t('m.c.new')}{/if}</span>{#if unsaved}<span class="c-saved">{t('m.c.savedHere')}</span>{:else if savedAt}<span class="c-saved">{t('m.c.saved')}</span>{/if}
		{#if inline}
			<button class="tb" onclick={(e) => (e.shiftKey ? store.popOut(me) : update({ at: undefined, min: false }))} title={t('m.c.popOut')} data-testid="pop-out"><Icon name="external" size={16} /></button>
		{:else if store.apart}
			{#if store.hasDesk()}<button class="tb" onclick={() => (clearTimeout(saveTimer), store.giveBack('back', c, html(), plain()))} title={t('m.c.dock')} aria-label={t('m.c.dock')} data-testid="dock"><Icon name="dock" size={17} /></button>{/if}
		{:else}
			<button class="tb" onclick={(e) => (e.stopPropagation(), update({ min: !min, max: false, at: undefined }))} title={t('m.c.min')}><Icon name="minus" /></button>
			<button class="tb hide-m" onclick={(e) => (e.stopPropagation(), update({ max: !c.max, min: false, at: undefined }))} title={t('m.c.max')}><Icon name="expand" size={16} /></button>
			<button class="tb hide-m" onclick={(e) => (e.stopPropagation(), store.popOut(me))} title={t('m.c.apart')} aria-label={t('m.c.apart')} data-testid="write-apart"><Icon name="external" size={16} /></button>
		{/if}
		<button class="tb" onclick={(e) => (e.stopPropagation(), close())} title={t('m.c.close')}><Icon name="x" /></button>
	</header>
	{#if !inline || store.identities.length > 1}
	<div class="c-field">
		<label for="from{c.key}">{t('m.c.from')}</label>
		<select id="from{c.key}" class="from" value={c.identityId ?? 0} onchange={(e) => from(+e.currentTarget.value)}>
			{#each store.accounts as a (a.id)}
				{#if a.identities?.length}
					{#each a.identities as i (i.id)}<option value={i.id}>{i.name ? `${i.name} <${i.email}>` : i.email}</option>{/each}
				{/if}
			{/each}
		</select>
	</div>
	{/if}
	{@render address('to', t('m.c.to'))}
	{#if c.showCc}
		{@render address('cc', t('m.c.cc'))}
		{@render address('bcc', t('m.c.bcc'))}
	{/if}
	{#if news.length}
		<div class="pgp-line outside-line" role="status" data-testid="outside">
			<Icon name="alert" size={15} />
			<span>{news.length === 1 ? t('m.c.outsideOne', { x: news[0] }) : t('m.c.outside', { n: news.length })}</span>
			<button class="btn sm" onmousedown={stay} onclick={keepInside} title={news.join(', ')}>{t('m.s.remove')}</button>
			<button class="tb" onmousedown={stay} onclick={() => (fine = [...fine, ...news])} title={t('m.c.outsideFine')} aria-label={t('m.c.outsideFine')}><Icon name="x" size={14} /></button>
		</div>
	{/if}
	{#if c.hidden && c.mode === 'replyAll' && !hiddenFine}
		<div class="pgp-line outside-line" role="status" data-testid="hidden-copy">
			<Icon name="alert" size={15} />
			<span>{t('m.c.hidden')}</span>
			{#if sender.length === 1}
				{const x = $derived(parseAddress(sender[0]))}
				<button class="btn sm" onmousedown={stay} onclick={onlySender}>{t('m.c.onlyTo', { x: x.name || x.email })}</button>
			{/if}
			<button class="tb" onmousedown={stay} onclick={() => (hiddenFine = true)} title={t('m.c.outsideFine')} aria-label={t('m.c.outsideFine')}><Icon name="x" size={14} /></button>
		</div>
	{:else if crowd}
		<div class="pgp-line outside-line" role="status" data-testid="crowd">
			<Icon name="users" size={15} />
			<span>{t(crowd.kind === 'answer' ? 'm.c.crowdAnswer' : 'm.c.crowdShown', { n: crowd.n })}</span>
			{#if crowd.kind === 'shown'}
				<button class="btn sm" onmousedown={stay} onclick={hideAll}>{t('m.c.toBcc')}</button>
			{:else if sender.length === 1}
				{const x = $derived(parseAddress(sender[0]))}
				<button class="btn sm" onmousedown={stay} onclick={onlySender}>{t('m.c.onlyTo', { x: x.name || x.email })}</button>
			{/if}
			<button class="tb" onmousedown={stay} onclick={() => (crowdFine = true)} title={t('m.c.outsideFine')} aria-label={t('m.c.outsideFine')}><Icon name="x" size={14} /></button>
		</div>
	{/if}
	{#if c.vote !== undefined}
		<div class="pgp-line vote-line" data-testid="vote-line">
			<Icon name="list" size={15} />
			<input value={c.vote} oninput={(e) => update({ vote: e.currentTarget.value })} placeholder={t('m.vote.choices')} aria-label={t('m.vote.choices')} title={t('m.vote.hint')} data-testid="vote-choices" />
			{#each ['yesNo', 'yesNoMaybe', 'approve'] as const as k (k)}
				<button class="chip" onclick={() => update({ vote: t(`m.vote.${k}`) })}>{t(`m.vote.${k}`)}</button>
			{/each}
			<button class="tb" onclick={() => update({ vote: undefined })} title={t('m.vote.remove')} aria-label={t('m.vote.remove')}><Icon name="x" size={14} /></button>
		</div>
	{/if}
	{#if c.separately}
		<div class={['pgp-line sep-line', { warn: !!(c.cc + c.bcc).trim() || c.encrypt || c.sign }]} data-testid="separately-line">
			<Icon name="user" size={15} />
			<span>{(c.cc + c.bcc).trim() ? t('m.c.sepCc') : c.encrypt || c.sign ? t('m.c.sepPgp') : t('m.c.sepOn')}</span>
			<span class="sep-fields" onmousedown={rememberCursor} role="presentation">
				{#each FIELDS as f (f)}
					<button class="chip" onmousedown={(e) => e.preventDefault()} onclick={() => insertField(f)} title={t('m.c.sepField')}>@{f}</button>
				{/each}
			</span>
		</div>
	{/if}
	<!-- An answer keeps the conversation's subject; its own window can change it. -->
	{#if !inline || !c.subject.trim()}<div class="c-field">
		<input
			bind:this={subjectInput}
			placeholder={t('m.c.subject')}
			aria-label={t('m.c.subject')}
			value={c.subject}
			oninput={(e) => (update({ subject: e.currentTarget.value }), changed())}
			onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), body?.focus())}
		/>
	</div>{/if}
	<div class={['c-body', { folded }]} style={writeStyle(store.prefs)} contenteditable="true" bind:this={body} {@attach guardQuote(() => folded)} {@attach inline && aboveBar(() => root?.querySelector<HTMLElement>('.c-foot'), () => root?.closest<HTMLElement>('.reader-scroll'))} data-placeholder={t('m.c.body')} oninput={(e) => (tidyUp(e as unknown as InputEvent), autoLink(e as unknown as InputEvent), changed(), mentionCheck(), emojiCheck(e as unknown as InputEvent), lookAt())} onkeydown={bodyKeys} onkeyup={unfoldAt} onclick={bodyClick} onblur={() => setTimeout(() => ((mention = null), (mOptions = [])), 150)} onpaste={paste} oncopy={() => (copied = squeeze(getSelection()?.toString() ?? ''))} oncut={() => (copied = squeeze(getSelection()?.toString() ?? ''))} role="textbox" aria-multiline="true" tabindex="0"></div>
	{#if held && !folded}
		<div class="pgp-line held-line" role="status" data-testid="held">
			<Icon name="shield" size={15} />
			<span style="flex:1">{t('m.c.held')}</span>
			<button class="btn sm" onclick={() => (body && showHeld(body), (held = 0), update({ images: true }))}>{t('m.c.heldShow')}</button>
		</div>
	{/if}
	{#if folded}
		<button class="c-unfold" onclick={() => ((folded = false), body?.focus())} title={t('m.c.showQuoted')} aria-label={t('m.c.showQuoted')} data-testid="unfold"><Icon name="more" size={16} /></button>
	{/if}
	{#if mention && mOptions.length}
		<div class="ac-list mention-list" popover="manual" {@attach beside(mention, mOptions.length)} role="listbox" data-testid="mentions">
			{#each mOptions as o, i (o.email)}
				<button class={{ on: i === mActive }} role="option" aria-selected={i === mActive} onpointermove={() => (mActive = i)} onmousedown={(e) => (e.preventDefault(), chooseMention(o))}>
					<b>{o.name || o.email}</b>{#if o.name}<span>{o.email}</span>{/if}
				</button>
			{/each}
		</div>
	{/if}
	{#if colon && eOptions.length}
		<div class="ac-list mention-list emoji-list" popover="manual" {@attach beside(colon, eOptions.length)} role="listbox" aria-label={t('m.emoji.title')} data-testid="emoji-list">
			{#each eOptions as o, i (o.e)}
				<button class={{ on: i === eActive }} role="option" aria-selected={i === eActive} onpointermove={() => (eActive = i)} onmousedown={(e) => (e.preventDefault(), chooseEmoji(o.e))}><i>{o.e}</i>{o.name}</button>
			{/each}
		</div>
	{/if}
	{#if c.attachments.length}
		<div class="c-files">
			{#each c.attachments as a (a.key)}
				<div class={['c-file', { error: !!a.error }]} title={a.error ?? a.name}>
					{const url = $derived(fileURL(a))}
					{#snippet inside()}
						{#if url && shownAs(a) === 'picture' && a.size < 6 << 20}<img class="c-thumb" src={url} alt="" />{:else}<span class={['att-ic', { img: a.type.startsWith('image/'), doc: !a.type.startsWith('image/') && a.type !== 'application/pdf' }]}>{#if fileExt(a.name)}{fileExt(a.name)}{:else}<Icon name="file" size={16} />{/if}</span>{/if}
						<span class="c-file-meta"><b>{a.name}</b><span>{a.error ?? (a.progress !== undefined ? `${Math.round(a.progress * 100)} %` : (a.type === 'message/rfc822' && !a.size ? t('m.fwdAtt.kind') : fmtSize(a.size)))}</span></span>
					{/snippet}
					{#if naming === a.key}<input class="c-file-name" value={a.name} maxlength="200" spellcheck="false" autocomplete="off" aria-label={t('m.c.fileName')} {@attach nameField} onblur={(e) => rename(a, e.currentTarget.value)} onkeydown={(e) => {
						if (e.isComposing) return;
						if (e.key === 'Enter') (e.preventDefault(), e.stopPropagation(), rename(a, e.currentTarget.value));
						else if (e.key === 'Escape') (e.stopPropagation(), (naming = 0));
					}} />
					{:else if url}<a class="c-file-open" href={url + '&download=1'} download={a.name} draggable="false" title={viewable(a) ? a.name : `${t('m.a.download')} ${a.name}`} onclick={(e) => look(e, a)}>{@render inside()}</a>{:else}{@render inside()}{/if}
					{#if a.progress !== undefined}<i class="c-progress" style:width="{a.progress * 100}%"></i>{/if}
					{#if a.error && sources.has(a.key)}<button class="tb" onclick={() => uploadAgain(a.key)} title={t('m.net.retry')} aria-label={t('m.net.retry')} data-testid="upload-again"><Icon name="refresh" size={14} /></button>{/if}
					{#if naming !== a.key && !a.error && a.progress === undefined}<button class="tb c-file-edit" onclick={() => (naming = a.key)} title={t('m.c.renameFile')} aria-label={t('m.c.renameFile')}><Icon name="pencil" size={14} /></button>{/if}
					<button class="tb" onclick={() => removeFile(a.key)} aria-label={t('m.s.remove')}><Icon name="x" size={14} /></button>
				</div>
			{/each}
		</div>
	{/if}
	{#if big.length}
		<div class={['pgp-line', bigKept ? 'orig-line' : 'warn']} role="alert" data-testid="too-big">
			<Icon name={bigKept ? 'check' : 'alert'} size={15} />
			<span title={big.map((f) => f.name).join(', ')}>
				{bigKept ? t('m.c.bigKept', { x: bigKept }) : big.length === 1 ? t('m.c.bigOne', { x: big[0].name, s: fmtSize(big[0].size) }) : t('m.c.bigMany', { n: big.length })}
			</span>
			{#if bigKept}
				<button class="btn sm" onclick={fromPicker}>{t('m.c.bigPick')}</button>
			{:else}
				{#if bigPhotos}<button class="btn sm" onclick={shrinkBig} disabled={bigBusy}>{bigBusy ? t('m.c.shrinking') : t('m.c.shrink', { n: big.length })}</button>{/if}
				{#if filePicker.url}<button class="btn sm" onclick={bigAsLinks} title={t('m.c.bigLinkHint', { x: filePicker.name })}>{t('m.c.bigLink')}</button>{/if}
			{/if}
			<button class="tb" onclick={() => ((big = []), (bigKept = ''))} title={t('m.lb.close')} aria-label={t('m.lb.close')}><Icon name="x" size={14} /></button>
		</div>
	{/if}
	{#if tooMuch}
		<div class="pgp-line warn" role="alert" data-testid="too-much">
			<Icon name="alert" size={15} /><span>{t('m.c.tooMuch', { x: fmtSize(total) })}</span>
			{#if photos.length}<button class="btn sm" onclick={shrink} disabled={shrinking}>{shrinking ? t('m.c.shrinking') : t('m.c.shrink', { n: photos.length })}</button>{/if}
		</div>
	{:else if whole.length && now.length}
		<div class="pgp-line orig-line" role="status" data-testid="shrunk">
			<Icon name="check" size={15} /><span>{t('m.c.shrunk', { n: now.length, x: fmtSize(Math.max(saved, 0)) })}</span>
			<button class="btn sm" onclick={unshrink} disabled={shrinking || now.some((a) => a.progress !== undefined)}>{t('m.c.shrinkUndo')}</button>
		</div>
	{:else if photoSize > 3_000_000 && !keepBig}
		<div class="pgp-line orig-line" data-testid="big-photos">
			<Icon name="image" size={15} /><span>{t('m.c.photos', { n: photos.length, x: fmtSize(photoSize) })}</span>
			<button class="btn sm" onclick={shrink} disabled={shrinking}>{shrinking ? t('m.c.shrinking') : t('m.c.shrink', { n: photos.length })}</button>
			<button class="tb" onclick={() => (keepBig = true)} aria-label={t('m.lb.close')}><Icon name="x" size={14} /></button>
		</div>
	{/if}
	{#if dragging}<div class="c-drop"><Icon name="clip" size={22} />{t('m.c.attachDrop')}</div>{/if}
	{#if originals.length && newcomer && !leaveFiles}
		<div class="pgp-line orig-line" data-testid="original-files" {@attach (el: HTMLElement) => el.scrollIntoView({ block: 'nearest' })}>
			<Icon name="clip" size={15} /><span>{t('m.c.origHint', { name: newcomer })}</span>
			<button class="btn sm" onclick={addOriginals}>{t('m.c.origAdd', { n: originals.length })}</button>
			<button class="tb" onclick={() => (leaveFiles = true)} aria-label={t('m.s.remove')}><Icon name="x" size={14} /></button>
		</div>
	{/if}
	{#if forgot}
		<div class="pgp-line warn" role="alert">
			<Icon name="clip" size={15} /><span>{t('m.c.forgot')}</span>
			<button class="btn sm" onclick={attachInstead}>{t('m.c.forgotAttach')}</button>
			<button class="btn sm" onclick={sendAnyway}>{t('m.c.forgotSend')}</button>
		</div>
	{/if}
	{#if untitled}
		<div class="pgp-line warn" role="alert">
			<Icon name="alert" size={15} /><span>{t('m.c.noSubject')}</span>
			<button class="btn sm" onclick={sendWithoutSubject}>{t('m.c.noSubjectSend')}</button>
		</div>
	{/if}
	{#if picture}
		{#key picture}<PictureMenu img={picture} {changed} close={() => (picture = null)} />{/key}
	{/if}
	{#if link}
		{#key link}<LinkEditor at={link.at} text={link.text} url={link.url} existing={!!link.el} apply={applyLink} remove={removeLink} close={() => (link = null)} />{/key}
	{/if}
	{#if c.encrypt || needPass}
		<div class={['pgp-line', { warn: c.encrypt && missing.length }]}>
			{#if needPass}
				<Icon name="seal" size={15} /><span>{t('m.pgp.unlockToSign')}</span>
				<input type="password" bind:value={pass} placeholder={t('m.pgp.passphrase')} onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), unlock())} aria-label={t('m.pgp.passphrase')} />
				<button class="btn sm" onclick={unlock}>{t('m.pgp.unlock')}</button>
			{:else if missing.length}
				<Icon name="alert" size={15} /><span>{t('m.pgp.missing', { emails: missing.join(', ') })}</span>
			{:else}
				<Icon name="lock" size={15} /><span>{checking ? t('m.pgp.checking') : t('m.pgp.willEncrypt')}</span>
			{/if}
		</div>
	{/if}
	<footer class="c-foot">
		<div class="send-split">
			<button class="btn primary" onclick={send} title="{mod}+Enter">{t('m.c.send')}</button>
			<button class="btn primary later" bind:this={laterBtn} onclick={openLater} title={t('m.sl.menu')} aria-label={t('m.sl.menu')} aria-expanded={laterOpen}><Icon name="down" size={16} /></button>
		</div>
		{#if laterOpen}
			<div class="pop later-pop" bind:this={laterPop} popover="manual" role="menu" tabindex="-1">
				{#if c.replyTo}
					<button role="menuitem" onclick={sendArchive} data-testid="send-archive"><Icon name="archive" size={16} /><span class="grow">{t('m.c.sendArchive')}</span><span class="when">{mod}+Shift+Enter</span></button>
				{/if}
				<div class="pop-title">{t('m.sl.menu')}</div>
				<WhenField onpick={later} />
				{#each times as p (p.label)}
					<button role="menuitem" onclick={() => later(p.at)}><Icon name="clock" size={16} /><span class="grow">{t(p.label)}</span><span class="when">{p.at.toLocaleString(locale(), { weekday: 'short', hour: '2-digit', minute: '2-digit' })}</span></button>
				{/each}
				<div class="pop-title">{t('m.sl.pick')}</div>
				<form class="later-pick" onsubmit={(e) => (e.preventDefault(), later(new Date(pickAt)))}>
					<input type="datetime-local" bind:value={pickAt} min={localInput(new Date())} aria-label={t('m.sl.pick')} />
					<button class="btn primary" type="submit" disabled={!pickAt || !(new Date(pickAt) > new Date())}>{t('m.sl.schedule')}</button>
				</form>
				<div class="pop-title">{t('m.fu.remind')}</div>
				<div class="fu-days" role="radiogroup" aria-label={t('m.fu.remind')}>
					{#each [0, 1, 3, 7] as d (d)}
						<button role="radio" aria-checked={(c.followUp ?? 0) === d} class={{ on: (c.followUp ?? 0) === d }} onclick={() => update({ followUp: d })}>{d ? t('m.fu.days', { n: d }) : t('m.fu.off')}</button>
					{/each}
				</div>
			</div>
		{/if}
		{#if c.followUp}
			<button class="fu-chip" onclick={openLater} title={t('m.fu.chip', { n: c.followUp })} aria-label={t('m.fu.chip', { n: c.followUp })}><Icon name="bell" size={14} />{c.followUp}</button>
		{/if}
		{#if !narrow}
			<button class={['tb', { on: on.has('bold') }]} aria-pressed={on.has('bold')} onmousedown={(e) => e.preventDefault()} onclick={() => fmt('bold')} title="{t('m.c.bold')} ({mod}+B)"><Icon name="bold" size={17} /></button>
			<button class={['tb', { on: on.has('italic') }]} aria-pressed={on.has('italic')} onmousedown={(e) => e.preventDefault()} onclick={() => fmt('italic')} title="{t('m.c.italic')} ({mod}+I)"><Icon name="italic" size={17} /></button>
			<button class="tb" onmousedown={(e) => e.preventDefault()} onclick={() => editLink()} title="{t('m.c.link')} ({mod}+K)"><Icon name="link" size={17} /></button>
		{/if}
		<div class="pop-wrap">
			<button class={['tb', { on: fmtOpen }]} bind:this={fmtBtn} onmousedown={(e) => e.preventDefault()} onclick={() => (fmtOpen = !fmtOpen)} title={t('m.c.format')} aria-expanded={fmtOpen}><Icon name="textFormat" size={17} /></button>
			{#if fmtOpen}
				<div class="pop fmt" bind:this={fmtPop} popover="manual" role="menu" tabindex="-1" onmousedown={(e) => e.preventDefault()}>
					<div class="pop-title">{t('m.c.font')}</div>
					{#each FONTS as f (f.key)}
						<button role="menuitem" class="fmt-font" style:font-family={f.css} onclick={() => style('fontName', f.css)}>{t(`m.c.fonts.${f.key}`)}</button>
					{/each}
					<div class="pop-title">{t('m.c.size')}</div>
					<div class="fmt-row">
						{#each SIZES as z (z.key)}
							<button role="menuitem" onclick={() => style('fontSize', z.v)}>{t(`m.c.sizes.${z.key}`)}</button>
						{/each}
					</div>
					<div class="pop-title">{t('m.c.color')}</div>
					<div class="fmt-colors">
						{#each COLORS as col (col)}
							<button role="menuitem" class="fmt-color" style:--c={col} onclick={() => style('foreColor', col)} title={col} aria-label="{t('m.c.color')} {col}"></button>
						{/each}
					</div>
					<div class="pop-title">{t('m.c.highlight')}</div>
					<div class="fmt-colors">
						{#each MARKS as col (col)}
							<button role="menuitem" class="fmt-color hl" style:--c={col} onclick={() => style('hiliteColor', col)} title={col} aria-label="{t('m.c.highlight')} {col}"></button>
						{/each}
					</div>
					<div class="fmt-row icons">
						{#each [...(narrow ? ([['bold', 'm.c.bold', 'bold'], ['italic', 'm.c.italic', 'italic']] as const) : []), ['underline', 'm.c.underline', 'underline'], ['strikeThrough', 'm.c.strike', 'strike'], ['insertUnorderedList', 'm.c.list', 'list'], ['insertOrderedList', 'm.c.numbered', 'listNumbers'], ['justifyLeft', 'm.c.alignLeft', 'alignLeft'], ['justifyCenter', 'm.c.alignCenter', 'alignCenter'], ['justifyRight', 'm.c.alignRight', 'alignRight']] as const as [cmd, label, icon] (cmd)}
							{const lit = $derived(cmd === 'justifyLeft' ? !on.has('justifyCenter') && !on.has('justifyRight') : on.has(cmd))}
							<button role="menuitemcheckbox" class={{ lit }} aria-checked={lit} onclick={() => fmt(cmd)} title={t(label)} aria-label={t(label)}><Icon name={icon} size={17} /></button>
						{/each}
					</div>
					<button role="menuitem" class="fmt-clear" onclick={() => fmt('removeFormat')}>{t('m.c.clearFormat')}</button>
				</div>
			{/if}
		</div>
		{#if (mySig || store.signatures.length) && !narrow}
			{const many = $derived(store.signatures.length > 0)}
			<button class={['tb', { on: many ? sigOpen : hasSig }]} bind:this={sigBtn} aria-pressed={many ? undefined : hasSig} aria-expanded={many ? sigOpen : undefined} onmousedown={(e) => e.preventDefault()} onclick={openSignatures} title={many ? t('m.c.sigPick') : hasSig ? t('m.c.sigRemove') : t('m.c.sigAdd')}><Icon name="signature" size={17} /></button>
		{/if}
		{#if sigOpen}
			<div class="pop tpl-pop" popover="manual" role="menu" tabindex="-1" data-testid="signature-menu" {@attach anchored(() => sigBtn ?? moreBtn, () => (sigOpen = false), true)}>
				<div class="pop-title">{t('m.c.sigPick')}</div>
				{#each [...(mySig ? [{ id: 0, name: t('m.c.sigOwn', { x: identity?.email ?? '' }), html: mySig }] : []), ...store.signatures, { id: -1, name: t('m.c.sigNone'), html: '' }] as s (s.id)}
					{const on = $derived(s.id < 0 ? !hasSig : hasSig && picked === s.id)}
					<button role="menuitemradio" class="lbl" aria-checked={on} onmousedown={(e) => e.preventDefault()} onclick={() => setSignature(s.html, Math.max(0, s.id))}><Icon name={on ? 'check' : 'signature'} size={16} /><span class="grow">{s.name}</span></button>
				{/each}
				<hr />
				<a role="menuitem" href="/settings/mailboxes/{c.accountId}#signatures" target="_blank" rel="noopener" onclick={() => (sigOpen = false)}><Icon name="gear" size={16} /><span class="grow">{t('m.c.sigManage')}</span></a>
			</div>
		{/if}
		{#if !narrow}<button class={['tb', { on: tplOpen }]} bind:this={tplBtn} onmousedown={(e) => e.preventDefault()} onclick={openTemplates} title={t('m.tpl.title')} aria-label={t('m.tpl.title')} aria-expanded={tplOpen}><Icon name="file" size={17} /></button>{/if}
		{#if tplOpen}
			<div class="pop tpl-pop" bind:this={tplPop} popover="manual" role="menu" tabindex="-1">
				<div class="pop-title">{t('m.tpl.insert')}</div>
				{#if store.templates === null}
					<div class="tpl-empty">…</div>
				{:else if !store.templates.length}
					<div class="tpl-empty">{t('m.tpl.none')}</div>
				{:else}
					{#each store.templates as tpl (tpl.id)}
						<div class="tpl-row">
							<button role="menuitem" onmousedown={(e) => e.preventDefault()} onclick={() => insertTemplate(tpl)} title={tpl.subject || tpl.name}><Icon name="file" size={16} /><span class="grow">{tpl.name}</span></button>
							<button class="tpl-del" onclick={() => store.deleteTemplate(tpl.id)} title={t('m.tpl.delete', { name: tpl.name })} aria-label={t('m.tpl.delete', { name: tpl.name })}><Icon name="trash" size={15} /></button>
						</div>
					{/each}
				{/if}
				<div class="pop-title">{t('m.tpl.save')}</div>
				<form class="later-pick" onsubmit={saveTemplate}>
					<input bind:value={tplName} placeholder={t('m.tpl.name')} aria-label={t('m.tpl.name')} maxlength="200" />
					<button class="btn primary" type="submit" disabled={!tplName.trim()}>{t('m.tpl.store')}</button>
				</form>
				{#if store.templates?.some((x) => x.name.toLowerCase() === tplName.trim().toLowerCase())}<div class="tpl-hint">{t('m.tpl.replace')}</div>{/if}
			</div>
		{/if}
		<HelpWrite context={writeContext} insert={insertWritten} />
		<span class="av-wrap" style="display:contents" onmousedown={() => body?.contains(getSelection()?.anchorNode ?? null) && rememberCursor()} role="presentation"><EmojiPicker insert={insertEmoji} /></span>
		<span class="av-wrap" style="display:contents" onmousedown={rememberCursor} role="presentation"><Availability bind:this={availability} {store} insert={insertAvailability} button={narrow ? () => moreBtn : undefined} /></span>
		<button class="tb" onclick={() => fileInput?.click()} title={t('m.c.attach')}><Icon name="clip" size={17} /></button>
		<button class="tb" onmousedown={(e) => e.preventDefault()} onclick={() => pictureInput?.click()} title={t('m.c.picture')} data-testid="insert-picture"><Icon name="image" size={17} /></button>
		{#if cell}<button class={['tb', { on: tableOpen }]} bind:this={tableBtn} onmousedown={(e) => e.preventDefault()} onclick={() => (tableOpen = !tableOpen)} title={t('m.c.table.title')} aria-expanded={tableOpen} data-testid="table-edit"><Icon name="table" size={17} /></button>{/if}
		{#if tableOpen}<TableMenu button={() => tableBtn ?? moreBtn} {cell} insert={insertTable} {changed} close={() => (tableOpen = false)} />{/if}
		{#if c.important}<button class="tb imp" aria-pressed="true" onclick={() => update({ important: false })} title={t('m.c.importantOn')}><Icon name="important" size={17} /></button>{/if}
		{#if c.receipt}<button class="tb on" aria-pressed="true" onclick={() => update({ receipt: false })} title={t('m.c.receiptOn')}><Icon name="checkCheck" size={17} /></button>{/if}
		{#if filePicker.url && !narrow}
			<button class="tb" onclick={fromPicker} title={t('m.c.attachFrom', { x: filePicker.name })} data-testid="attach-from-picker"><Icon name="folder" size={17} /></button>
		{/if}
		{#if store.pgp.keys.length}
			{#if !narrow}<span class="tb-sep"></span>{/if}
			{#if !narrow || c.encrypt}<button class={['tb', { on: c.encrypt }]} aria-pressed={!!c.encrypt} onclick={() => update({ encrypt: !c.encrypt })} title={c.encrypt ? t('m.pgp.encryptOn') : t('m.pgp.encrypt')}><Icon name="lock" size={17} /></button>{/if}
			{#if !narrow || c.sign}<button class={['tb', { on: c.sign }]} aria-pressed={!!c.sign} onclick={() => update({ sign: !c.sign })} title={c.sign ? t('m.pgp.signOn') : t('m.pgp.sign')}><Icon name="seal" size={17} /></button>{/if}
		{/if}
		<button class={['tb', { on: moreOpen }]} bind:this={moreBtn} onmousedown={(e) => (e.preventDefault(), rememberCursor())} onclick={() => (moreOpen = !moreOpen)} title={t('m.c.more')} aria-label={t('m.c.more')} aria-expanded={moreOpen} data-testid="compose-more"><Icon name="more" size={17} /></button>
		{#if moreOpen}
			<div class="pop later-pop" popover="manual" role="menu" tabindex="-1" {@attach anchored(() => moreBtn, () => (moreOpen = false), true)}>
				{#if originals.length}<button role="menuitem" onclick={() => ((moreOpen = false), addOriginals())} data-testid="add-originals"><Icon name="clip" size={16} />{t('m.c.origMenu', { n: originals.length })}</button>{/if}
				{#if narrow}
					{#each rest as [key, icon, label, run, lit] (key)}
						<button role="menuitem" class="lbl" onmousedown={(e) => e.preventDefault()} onclick={() => ((moreOpen = false), run())} data-testid="more-{key}"><Icon name={icon} size={16} /><span class="grow">{label}</span>{#if lit}<Icon name="check" size={15} />{/if}</button>
					{/each}
					<div class="more-sep" role="separator"></div>
				{/if}
				{#each MORE as [key, icon, label, on, set] (key)}
					<button role="menuitemcheckbox" class="lbl" aria-checked={on()} onclick={() => ((moreOpen = false), set())} data-testid={key}><Icon name={icon} size={16} /><span class="grow">{t(label)}</span>{#if on()}<Icon name="check" size={15} />{/if}</button>
				{/each}
			</div>
		{/if}
		<input type="file" multiple hidden bind:this={fileInput} onchange={(e) => (attach(e.currentTarget.files), (e.currentTarget.value = ''))} />
		<input type="file" multiple hidden accept="image/png,image/jpeg,image/gif,image/webp" bind:this={pictureInput} onchange={(e) => (insertPictures([...(e.currentTarget.files ?? [])]), (e.currentTarget.value = ''))} />
		<span class="spacer"></span>
		<button class="tb" onclick={discard} title={t('m.c.discard')}><Icon name="trash" size={17} /></button>
	</footer>
</div>

{#if lightbox}<Lightbox files={lightbox.files} bind:index={lightbox.index} close={() => { const from = lightbox?.from; lightbox = null; from?.focus(); }} />{/if}

<style>
	.pgp-line {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
		padding: 6px 14px;
		font-size: 12.5px;
		color: var(--text-2);
		background: color-mix(in oklab, var(--accent) 10%, transparent);
		border-top: 1px solid var(--border);
	}
	.vote-line input {
		flex: 1;
		min-width: 140px;
		height: 30px;
		padding: 0 10px;
		border-radius: 8px;
		border: 1px solid var(--border);
		background: var(--surface);
		color: var(--text);
		font: inherit;
	}
	.vote-line .chip {
		font-size: 12px;
		padding: 2px 8px;
	}
	.sep-fields {
		display: flex;
		gap: 4px;
		flex-wrap: wrap;
		margin-inline-start: auto;
	}
	.sep-fields .chip {
		font-size: 12px;
		padding: 2px 8px;
		font-family: var(--mono, ui-monospace, monospace);
	}
	/* Clear of the buttons, which stay at the lower edge. */
	.orig-line {
		scroll-margin-bottom: 72px;
	}
	.pgp-line.warn {
		background: color-mix(in oklab, var(--danger) 12%, transparent);
		color: var(--text);
	}
	.pgp-line span {
		flex: 1 1 12em;
		min-width: 0;
	}
	.pgp-line input {
		font: inherit;
		height: 28px;
		padding-inline: 8px;
		border-radius: 8px;
		border: 1px solid var(--border-strong, var(--border));
		background: var(--surface);
		color: var(--text);
		width: 12rem;
	}
	.more-sep {
		height: 1px;
		margin: 6px 4px;
		background: var(--border);
	}
	.tb.on {
		color: var(--accent-ink);
		background: var(--accent-soft);
	}
	.fu-days {
		display: flex;
		gap: 4px;
		padding: 2px 6px 6px;
	}
	.fu-days button {
		flex: 1;
		border: 1px solid var(--border);
		background: none;
		color: var(--text-2);
		border-radius: 8px;
		padding: 6px 4px;
		font: inherit;
		font-size: 12.5px;
		cursor: pointer;
		white-space: nowrap;
	}
	.fu-days button.on {
		background: var(--accent-soft);
		border-color: transparent;
		color: var(--text);
		font-weight: 600;
	}
	.tb.imp {
		color: var(--danger, #d93025);
		background: color-mix(in srgb, var(--danger, #d93025) 12%, transparent);
	}
	.fu-chip {
		display: inline-flex;
		align-items: center;
		gap: 3px;
		height: 26px;
		padding: 0 8px;
		border: 0;
		border-radius: 999px;
		background: var(--accent-soft);
		color: var(--accent-ink);
		font: inherit;
		font-size: 12px;
		font-weight: 600;
		cursor: pointer;
	}
</style>
