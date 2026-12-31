<script lang="ts">
	import { LENGTHS, REMINDERS, reminderText } from './eventdefaults';
	import { i18n, t, type MessageKey } from '@ternkit/tern';
	import { untrack } from 'svelte';
	import { chooseLocale } from '$lib/shared.svelte';
	import { modal, radios } from './focus';
	import Icon from './Icon.svelte';
	import { DEFAULT_PREFS, keywordOf, ROLE_FOLDERS, type MailStore } from './store.svelte';
	import { WORKDAYS, weekdayName } from './repeat';
	import { COUNTRIES, STATES } from './holidays';
	import { folderTree, locale, weekStartsOn, writeStyle } from './util';
	import type { Highlight, Prefs, QuickStep, SettingsSection, SwipeAction, WriteFont, WriteSize } from './types';
	import { disablePush, enablePush } from '$lib/push';
	import { registerMailto } from './mailto';
	const canHandleMail = typeof navigator !== 'undefined' && typeof navigator.registerProtocolHandler === 'function';

	let { store, dark }: { store: MailStore; dark: boolean } = $props();

	// Import and export: a folder of one mailbox, as an mbox file.
	let ioPicked = $state(0);
	const ioAccount = $derived(store.accounts.some((a) => a.id === ioPicked) ? ioPicked : (store.accounts[0]?.id ?? 0));
	const ioBoxes = $derived(store.accounts.find((a) => a.id === ioAccount)?.mailboxes ?? []);
	let ioBox = $state('');
	$effect(() => {
		if (!ioBoxes.some((b) => b.id === ioBox)) ioBox = (ioBoxes.find((b) => b.role === 'archive') ?? ioBoxes.find((b) => b.role === 'inbox') ?? ioBoxes[0])?.id ?? '';
	});
	const boxName = (b: { name: string; role: string }) => (b.role && ROLE_FOLDERS.some((f) => f.id === b.role) ? t(`m.${b.role}` as MessageKey) : b.name);
	let importing = $state(false);
	let ioFile = $state<HTMLInputElement>();
	async function importFiles(files: FileList | null) {
		if (!files?.length || !ioBox) return;
		importing = true;
		try {
			await store.importMail([...files], ioBox, ioAccount, true);
		} finally {
			importing = false;
			if (ioFile) ioFile.value = '';
		}
	}
	let sweepsError = $state('');
	void untrack(() => (store.loadBlocked(), store.loadSweeps().catch((e) => (sweepsError = (e as Error).message))));

	// The settings by category, each with the texts a search looks in.
	const ROWS: Record<SettingsSection, Record<string, MessageKey[]>> = {
		look: { mode: ['m.s.mode', 'm.s.light', 'm.s.dark', 'm.s.system'], theme: ['m.s.theme', 'm.s.contrast'], accent: ['m.s.accent'], pane: ['m.s.pane', 'm.s.layout'], density: ['m.s.density', 'm.s.compact', 'm.s.spacious'], preview: ['m.s.preview', 'm.s.previewSub'], language: ['m.s.language'], clock: ['m.s.clock', 'm.s.clockSub'], rtl: ['m.s.rtl', 'm.s.rtlSub'] },
		read: { readSize: ['m.s.readSize', 'm.s.readSizeSub'], threads: ['m.s.threads', 'm.s.threadsSub'], tabs: ['m.s.tabs', 'm.s.tabsSub'], markRead: ['m.s.markRead', 'm.s.markReadSub'], advance: ['m.s.advance', 'm.s.advanceSub'], nudges: ['m.s.nudges', 'm.s.nudgesSub'], keys: ['m.s.keys', 'm.s.keysSub'], swipes: ['m.s.swipeRight', 'm.s.swipeLeft', 'm.s.swipeSub'] },
		write: { replyAll: ['m.s.replyAll', 'm.s.replyAllSub', 'm.a.replyAll'], textStyle: ['m.s.textStyle', 'm.s.textStyleSub', 'm.c.font', 'm.c.size'], copyMe: ['m.s.copyMe', 'm.s.copyMeSub', 'm.c.cc', 'm.c.bcc'], undoSend: ['m.s.undoSend', 'm.s.undoSendSub'], mailto: ['m.s.mailto', 'm.s.mailtoSub'] },
		notify: { notify: ['m.s.notify', 'm.s.notifySub'], push: ['m.s.push', 'm.s.pushSub'], vipOnly: ['m.vip.only', 'm.vip.onlySub'] },
		calendar: { weekStart: ['m.s.weekStart', 'm.s.weekStartSub'], holidays: ['cal.hol.title', 'cal.hol.sub'], workDays: ['m.s.workDays', 'm.s.workDaysSub'], monthWorkDays: ['m.s.monthWork', 'm.s.monthWorkSub'], workHours: ['m.s.workHours', 'm.s.workHoursSub'], newEvents: ['m.s.newEvents', 'm.s.evLength', 'm.s.evReminder'], evEarly: ['m.s.evEarly', 'm.s.evEarlySub'], zone2: ['m.s.zone2', 'm.s.zone2Sub'] },
		labels: { labels: ['m.s.labels', 'm.s.labelsSub'], highlights: ['m.hl.title', 'm.hl.sub'] },
		steps: { steps: ['m.qs.title', 'm.qs.sub'] },
		boxes: { boxes: ['m.a.mailboxes', 'm.s.boxesSub'], blocked: ['m.s.blocked', 'm.s.blockedNone'], sweeps: ['m.sw.list', 'm.sw.listNone'], io: ['m.io.title', 'm.io.sub'] },
	};
	const ICON: Record<SettingsSection, string> = { look: 'palette', read: 'mailOpen', write: 'pencil', notify: 'bell', calendar: 'calendar', labels: 'tag', steps: 'bolt', boxes: 'inbox' };
	const SECTIONS = Object.keys(ROWS) as SettingsSection[];
	const title = (s: SettingsSection) => t(`m.s.at.${s}`);

	let at = $state<SettingsSection>(untrack(() => store.ui.settingsAt || 'look'));
	/** On a phone: a category is open, not the list of them. */
	let inside = $state(untrack(() => !!store.ui.settingsAt));
	let q = $state('');
	const words = $derived(q.toLowerCase().split(/\s+/).filter(Boolean));
	const rows = $derived.by(() => {
		if (!words.length) return new Set(Object.keys(ROWS[at]));
		const out = new Set<string>();
		for (const s of SECTIONS)
			for (const [id, texts] of Object.entries(ROWS[s])) {
				if (id === 'mailto' && !canHandleMail) continue;
				const hay = [title(s), ...texts.map((k) => t(k))].join(' ').toLowerCase();
				if (words.every((w) => hay.includes(w))) out.add(id);
			}
		return out;
	});
	const secs = $derived(new Set(SECTIONS.filter((s) => Object.keys(ROWS[s]).some((id) => rows.has(id)))));

	let main = $state<HTMLElement>();
	function show(s: SettingsSection) {
		at = s;
		inside = true;
		q = '';
		main?.scrollTo(0, 0);
	}
	const close = () => ((store.ui.settings = false), (store.ui.settingsAt = ''));

	// Reset puts back how Petrel looks and works. What the user made stays:
	// labels, highlights, quick steps, favorites and saved searches.
	function reset() {
		const before = store.prefs;
		const { mode, preset, accent, density, layout, threads, rtl } = DEFAULT_PREFS;
		const back = (p: Prefs) => {
			store.prefs = p;
			store.setPref('mode', p.mode);
		};
		back({ ...before, mode, preset, accent, density, layout, threads, rtl, tabs: undefined, undoSend: undefined, readSize: undefined, markRead: undefined, nudges: undefined, vipOnly: undefined, advance: undefined, swipeRight: undefined, swipeLeft: undefined, workStart: undefined, workEnd: undefined, workDays: undefined, monthWorkDays: undefined, zone2: undefined, previewLines: undefined, copyMe: undefined, holidays: undefined, clock: undefined, weekStart: undefined, keysOff: undefined, eventMinutes: undefined, eventEarly: undefined, eventReminder: undefined });
		store.notify(t('m.s.resetDone'), () => back(before));
	}

	const PRESETS: Record<Prefs['preset'], { name: string; light: string[]; dark: string[] }> = {
		slate: { name: 'Slate', light: ['#eef1f5', '#ffffff', '#e2e6ed', '#7d8798'], dark: ['#0d1015', '#151920', '#252b36', '#747e8d'] },
		paper: { name: 'Paper', light: ['#f3efe7', '#fffdf8', '#e5ddcd', '#8f8574'], dark: ['#15120e', '#1d1a15', '#2f2a22', '#877d6b'] },
		fjord: { name: 'Fjord', light: ['#e9eff2', '#fbfdfe', '#d8e2e7', '#7c8f99'], dark: ['#0a101c', '#101828', '#1d2a44', '#6c7a92'] },
		contrast: { name: 'Contrast', light: ['#ffffff', '#ffffff', '#111111', '#333333'], dark: ['#000000', '#000000', '#f2f2f2', '#cfcfcf'] }
	};
	const ACCENTS = [['dodgerblue', '#3b6cf6'], ['mediumpurple', '#7c5cff'], ['lightseagreen', '#0f9d8f'], ['seagreen', '#2f9e44'], ['darkorange', '#e8590c'], ['deeppink', '#e64980'], ['slategray', '#4b5563']] as const; // named as the calendar's colors
	const LANGS: Record<string, string> = { en: 'English', de: 'Deutsch' };
	const custom = $derived(!ACCENTS.some(([, c]) => c === store.prefs.accent.toLowerCase()));
	// Time zones the browser knows, for the calendar's second one.
	const zones: string[] = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];
	const set = <K extends keyof Prefs>(k: K, v: Prefs[K]) => store.setPref(k, v);
	const hourText = (h: number) => new Intl.DateTimeFormat(locale(), { hour: 'numeric', minute: '2-digit' }).format(new Date(2000, 0, 1, h));
	const workDays = $derived(store.prefs.workDays?.length ? store.prefs.workDays : WORKDAYS);
	const week = $derived(Array.from({ length: 7 }, (_, i) => (i + weekStartsOn(i18n.locale) + 6) % 7));
	function toggleDay(d: number) {
		const next = workDays.includes(d) ? workDays.filter((x) => x !== d) : [...workDays, d].sort();
		// One stays, or there would be no work week to show.
		if (next.length) set('workDays', next);
	}
	const steps = $derived(store.prefs.quickSteps ?? []);
	/** Steps to start with, as Outlook has them; those already there are left out. */
	const readySteps = $derived(
		(
			[
				[t('m.qs.doneName'), t('m.qs.ready.done'), { read: true, move: 'archive' }],
				[t('m.qs.ready.laterName'), t('m.qs.ready.later'), { read: true, star: true, move: 'archive' }],
				[t('m.qs.ready.goneName'), t('m.qs.ready.gone'), { read: true, move: 'trash' }],
				...store.prefs.labels.slice(0, 2).map((l) => [l.name, t('m.qs.ready.label', { x: l.name }), { read: true, label: keywordOf(l.name), move: 'archive' }])
			] as [string, string, Omit<QuickStep, 'name'>][]
		).filter(([, , a]) => !steps.some((s) => !!s.read === !!a.read && !!s.star === !!a.star && (s.label ?? '') === (a.label ?? '') && s.move === a.move))
	);
	const setStep = (i: number, p: Partial<QuickStep>) => set('quickSteps', steps.map((x, j) => (j === i ? { ...x, ...p } : x)));
	// The mailboxes' own folders a step can move to, named with their mailbox when there are several.
	const moveFolders = $derived(
		store.accounts.flatMap((a) => folderTree(a.mailboxes).map((x) => ({ id: x.box.id, name: store.accounts.length > 1 ? `${x.path} (${a.email})` : x.path })))
	);

	// The browser asks once per site; Petrel only notifies while it's in
	// the background.
	async function toggleNotify() {
		if (store.prefs.notify) return set('notify', false);
		if (typeof Notification === 'undefined') return store.notify(t('m.s.notifyNone'), undefined, true);
		const ok = Notification.permission === 'granted' || (await Notification.requestPermission()) === 'granted';
		if (ok) set('notify', true);
		else store.notify(t('m.s.notifyBlocked'), undefined, true);
	}

	// Push reaches this device while Petrel is closed: the server watches
	// the mail and the service worker shows it.
	let pushBusy = $state(false);
	async function togglePush() {
		if (pushBusy) return;
		pushBusy = true;
		try {
			store.push = store.push === 'on' ? await disablePush() : await enablePush();
			if (store.push === 'blocked') store.notify(t('m.s.notifyBlocked'), undefined, true);
		} catch (e) {
			store.notify(t('m.s.pushFailed', { x: (e as Error).message }), undefined, true);
		} finally {
			pushBusy = false;
		}
	}
	const pushHint = $derived(
		store.push === 'install' ? t('m.s.pushInstall') : store.push === 'unsupported' ? t('m.s.pushNone') : store.push === 'blocked' ? t('m.s.notifyBlocked') : t('m.s.pushSub')
	);
</script>

{#snippet seg(k: 'mode' | 'density', opts: [string, string, string?][])}
	<div {@attach radios} class="seg" role="radiogroup">
		{#each opts as [v, label, icon] (v)}
			<button class={{ on: store.prefs[k] === v }} role="radio" aria-checked={store.prefs[k] === v} onclick={() => set(k, v as never)}>{#if icon}<Icon name={icon} size={16} />{/if}{label}</button>
		{/each}
	</div>
{/snippet}

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap st-wrap" onclick={(e) => e.target === e.currentTarget && close()}>
	<div class={['settings', { inside, found: words.length }]} role="dialog" aria-modal="true" aria-label={t('m.s.title')} tabindex="-1" {@attach modal}>
		<div class="st-side">
			<div class="st-head">
				<h2>{t('m.s.title')}</h2>
				<button class="icon-btn st-phone" onclick={close} aria-label={t('m.s.close')}><Icon name="x" /></button>
			</div>
			<label class="st-search"><Icon name="search" size={16} /><input type="search" bind:value={q} placeholder={t('m.h.search')} aria-label={t('m.s.search')} /></label>
			<nav>
				{#each SECTIONS as s (s)}
					<button class={{ on: !words.length && at === s, none: words.length && !secs.has(s) }} aria-current={!words.length && at === s ? 'page' : undefined} onclick={() => show(s)}
						><Icon name={ICON[s]} size={18} /><span>{title(s)}</span><i class="st-phone"><Icon name="right" size={16} /></i></button
					>
				{/each}
			</nav>
			<div class="st-foot"><span>{t('m.s.saved')}</span><button class="btn" onclick={reset}>{t('m.s.reset')}</button></div>
		</div>
		<div class="st-main">
			<div class="st-head">
				<button class="icon-btn st-phone" onclick={() => (inside = false)} aria-label={t('m.s.back')}><Icon name="left" /></button>
				<h2>{words.length ? t('m.s.found') : title(at)}</h2>
				<button class="icon-btn" onclick={close} aria-label={t('m.s.close')} data-testid="settings-close"><Icon name="x" /></button>
			</div>
			<div class="s-body" bind:this={main}>
				{#if !secs.size}<p class="st-none">{t('m.s.notFound', { x: q.trim() })}</p>{/if}
				{#if secs.has('look')}
					<section aria-label={title('look')}>
						{#if words.length}<h3 class="st-sec">{title('look')}</h3>{/if}
						{#if rows.has('mode')}
							<div class="s-row"><div class="s-label">{t('m.s.mode')}</div>{@render seg('mode', [['light', t('m.s.light'), 'sun'], ['dark', t('m.s.dark'), 'moon'], ['system', t('m.s.system'), 'monitor']])}</div>
						{/if}
						{#if rows.has('theme')}
							<div class="s-row">
								<div class="s-label">{t('m.s.theme')}</div>
								<div class="cards">
									{#each Object.entries(PRESETS) as [id, p] (id)}
										{const [bg, s, b, tx] = $derived(dark ? p.dark : p.light)}
										<button class={['card', { on: store.prefs.preset === id }]} onclick={() => set('preset', id as Prefs['preset'])}>
											<div class="tp" style:background={bg}>
												<i style:background={s} style:border="1px solid {b}"></i>
												<i class="pnl" style:background={s} style:border="1px solid {b}"
													><b style:background={store.prefs.accent} style:width="45%"></b><b style:background={tx} style:opacity=".5" style:width="85%"></b><b
														style:background={tx}
														style:opacity=".3"
														style:width="65%"
													></b></i
												>
											</div>
											<div class="cap">{id === 'contrast' ? t('m.s.contrast') : p.name}</div>
										</button>
									{/each}
								</div>
							</div>
						{/if}
						{#if rows.has('accent')}
							<div class="s-row">
								<div class="s-label">{t('m.s.accent')}</div>
								<div class="swatches">
									{#each ACCENTS as [n, c] (c)}
										<button class={['sw', { on: store.prefs.accent.toLowerCase() === c }]} style:--c={c} title={t(`cal.colors.${n}`)} aria-label={t(`cal.colors.${n}`)} aria-pressed={store.prefs.accent.toLowerCase() === c} onclick={() => set('accent', c)}>{#if store.prefs.accent.toLowerCase() === c}<Icon name="check" size={15} />{/if}</button>
									{/each}
									<label class={['sw custom', { on: custom }]} style:--c={custom ? store.prefs.accent : '#888'} title={t('m.s.custom')}>
										<input type="color" aria-label={t('m.s.custom')} value={store.prefs.accent} oninput={(e) => (store.prefs = { ...store.prefs, accent: e.currentTarget.value })} onchange={() => store.savePrefs()} />
									</label>
								</div>
							</div>
						{/if}
						{#if rows.has('pane')}
							<div class="s-row">
								<div class="s-label">{t('m.s.pane')}</div>
								<div class="cards three">
									{#each ['right', 'below', 'off'] as const as v (v)}
										<button class={['card', { on: store.prefs.layout === v }]} onclick={() => set('layout', v)}>
											<div class="lp {v}"><i></i><i></i>{#if v !== 'off'}<i class="r"></i>{/if}</div>
											<div class="cap">{t(`m.s.${v}`)}</div>
										</button>
									{/each}
								</div>
							</div>
						{/if}
						{#if rows.has('density')}
							<div class="s-row"><div class="s-label">{t('m.s.density')}</div>{@render seg('density', [['compact', t('m.s.compact')], ['comfortable', t('m.s.comfortable')], ['spacious', t('m.s.spacious')]])}</div>
						{/if}
						{#if rows.has('preview')}
							<div class="s-row">
								<div class="s-label">{t('m.s.preview')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.preview')} data-testid="preview-lines">
									{#each [undefined, 0, 1, 2, 3] as const as v (v)}
										<button class={{ on: store.prefs.previewLines === v }} role="radio" aria-checked={store.prefs.previewLines === v} onclick={() => set('previewLines', v)}>{v === undefined ? t('m.s.asDensity') : v === 0 ? t('m.s.previewNone') : v}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.previewSub')}</div>
							</div>
						{/if}
						{#if rows.has('language')}
							<div class="s-row">
								<div class="s-label">{t('m.s.language')}</div>
								<div {@attach radios} class="seg" role="radiogroup">
									{#each i18n.locales as l (l)}
										<button class={{ on: i18n.locale === l }} role="radio" aria-checked={i18n.locale === l} onclick={() => chooseLocale(l)}>{LANGS[l] ?? l}</button>
									{/each}
								</div>
							</div>
						{/if}
						{#if rows.has('clock')}
							<div class="s-row">
								<div class="s-label">{t('m.s.clock')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.clock')} data-testid="clock">
									{#each [undefined, '12', '24'] as const as v (v)}
										<button class={{ on: store.prefs.clock === v }} role="radio" aria-checked={store.prefs.clock === v} onclick={() => set('clock', v)}>{v ? t(`m.s.clock${v}`) : t('m.s.asLanguage')}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.clockSub')}</div>
							</div>
						{/if}
						{#if rows.has('rtl')}
							<div class="s-row">
								<button class="switch-row" onclick={() => set('rtl', !store.prefs.rtl)} role="switch" aria-checked={store.prefs.rtl}>
									<div><div class="s-label" style="margin:0">{t('m.s.rtl')}</div><div class="s-hint">{t('m.s.rtlSub')}</div></div>
									<span class={['switch', { on: store.prefs.rtl }]}></span>
								</button>
							</div>
						{/if}
					</section>
				{/if}
				{#if secs.has('read')}
					<section aria-label={title('read')}>
						{#if words.length}<h3 class="st-sec">{title('read')}</h3>{/if}
						{#if rows.has('readSize')}
							<div class="s-row">
								<div class="s-label">{t('m.s.readSize')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.readSize')} data-testid="read-size">
									{#each [['small', 'small'], [undefined, 'normal'], ['large', 'large'], ['huge', 'huge']] as const as [v, k] (k)}
										<button class={{ on: store.prefs.readSize === v }} role="radio" aria-checked={store.prefs.readSize === v} onclick={() => set('readSize', v)}>{k === 'huge' ? t('m.s.readSize_huge') : t(`m.c.sizes.${k}`)}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.readSizeSub')}</div>
							</div>
						{/if}
						{#if rows.has('threads')}
							<div class="s-row">
								<button class="switch-row" onclick={() => set('threads', !store.prefs.threads)} role="switch" aria-checked={store.prefs.threads}>
									<div><div class="s-label" style="margin:0">{t('m.s.threads')}</div><div class="s-hint">{t('m.s.threadsSub')}</div></div>
									<span class={['switch', { on: store.prefs.threads }]}></span>
								</button>
							</div>
						{/if}
						{#if rows.has('tabs')}
							<div class="s-row">
								<button class="switch-row" onclick={() => set('tabs', store.prefs.tabs === false)} role="switch" aria-checked={store.prefs.tabs !== false} data-testid="tabs-switch">
									<div><div class="s-label" style="margin:0">{t('m.s.tabs')}</div><div class="s-hint">{t('m.s.tabsSub')}</div></div>
									<span class={['switch', { on: store.prefs.tabs !== false }]}></span>
								</button>
								{#if store.prefs.tabs !== false && store.prefs.senderTabs}
									<details class="sorted" data-testid="sorted-senders">
										<summary>{t('m.cat.yours', { n: Object.keys(store.prefs.senderTabs).length })}</summary>
										<ul>
											{#each Object.entries(store.prefs.senderTabs).sort() as [email, tab] (email)}
												<li>
													<span title={email}>{email}</span>
													<select class="zone2" aria-label={email} value={tab} onchange={(e) => store.sortSenders([email], e.currentTarget.value as typeof tab | '')}>
														{#each ['primary', 'newsletters', 'notifications'] as const as c (c)}<option value={c}>{t(`m.cat.${c}`)}</option>{/each}
														<option value="">{t('m.cat.auto')}</option>
													</select>
												</li>
											{/each}
										</ul>
									</details>
								{/if}
							</div>
						{/if}
						{#if rows.has('markRead')}
							<div class="s-row">
								<div class="s-label">{t('m.s.markRead')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.markRead')} data-testid="mark-read">
									{#each [0, 5, -1] as v (v)}
										<button class={{ on: (store.prefs.markRead ?? 0) === v }} role="radio" aria-checked={(store.prefs.markRead ?? 0) === v} onclick={() => set('markRead', v)}>{v === 0 ? t('m.s.markRead_now') : v < 0 ? t('m.s.markRead_never') : t('m.s.markRead_after', { n: v })}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.markReadSub')}</div>
							</div>
						{/if}
						{#if rows.has('advance')}
							<div class="s-row">
								<div class="s-label">{t('m.s.advance')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.advance')} data-testid="advance">
									{#each ['older', 'newer', 'list'] as const as v (v)}
										<button class={{ on: (store.prefs.advance ?? 'older') === v }} role="radio" aria-checked={(store.prefs.advance ?? 'older') === v} onclick={() => set('advance', v)}>{t(`m.s.advance_${v}`)}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.advanceSub')}</div>
							</div>
						{/if}
						{#if rows.has('nudges')}
							<div class="s-row">
								<button class="switch-row" onclick={() => set('nudges', store.prefs.nudges === false)} role="switch" aria-checked={store.prefs.nudges !== false} data-testid="nudges">
									<div><div class="s-label" style="margin:0">{t('m.s.nudges')}</div><div class="s-hint">{t('m.s.nudgesSub')}</div></div>
									<span class={['switch', { on: store.prefs.nudges !== false }]}></span>
								</button>
							</div>
						{/if}
						{#if rows.has('keys')}
							<div class="s-row">
								<button class="switch-row" onclick={() => set('keysOff', !store.prefs.keysOff)} role="switch" aria-checked={!store.prefs.keysOff} data-testid="keys">
									<div><div class="s-label" style="margin:0">{t('m.s.keys')}</div><div class="s-hint">{t('m.s.keysSub')}</div></div>
									<span class={['switch', { on: !store.prefs.keysOff }]}></span>
								</button>
							</div>
						{/if}
						{#if rows.has('swipes')}
							<div class="s-row" data-testid="swipes">
								{#each [['swipeRight', 'archive'], ['swipeLeft', 'trash']] as const as [k, def] (k)}
									<label class="swipe-pick"
										><span class="s-label">{t(`m.s.${k}`)}</span>
										<select value={store.prefs[k] ?? def} onchange={(e) => set(k, e.currentTarget.value as SwipeAction)}>
											{#each ['archive', 'trash', 'read', 'star', 'none'] as const as a (a)}<option value={a}>{t(`m.s.swipe_${a}`)}</option>{/each}
										</select></label
									>
								{/each}
								<div class="s-hint">{t('m.s.swipeSub')}</div>
							</div>
						{/if}
					</section>
				{/if}
				{#if secs.has('write')}
					<section aria-label={title('write')}>
						{#if words.length}<h3 class="st-sec">{title('write')}</h3>{/if}
						{#if rows.has('replyAll')}
							<div class="s-row">
								<div class="s-label">{t('m.s.replyAll')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.replyAll')} data-testid="reply-all">
									{#each [false, true] as v (v)}
										<button class={{ on: !!store.prefs.replyAll === v }} role="radio" aria-checked={!!store.prefs.replyAll === v} onclick={() => set('replyAll', v)}>{t(v ? 'm.s.replyAll_all' : 'm.s.replyAll_one')}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.replyAllSub')}</div>
							</div>
						{/if}
						{#if rows.has('copyMe')}
							<div class="s-row">
								<div class="s-label">{t('m.s.copyMe')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.copyMe')} data-testid="copy-me">
									{#each [undefined, 'cc', 'bcc'] as const as v (v)}
										<button class={{ on: store.prefs.copyMe === v }} role="radio" aria-checked={store.prefs.copyMe === v} onclick={() => set('copyMe', v)}>{v ? t(`m.c.${v}`) : t('m.s.copyMeNone')}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.copyMeSub')}</div>
							</div>
						{/if}
						{#if rows.has('textStyle')}
							<div class="s-row" data-testid="text-style">
								<label class="swipe-pick"
									><span class="s-label">{t('m.s.textStyle')}</span>
									<select value={store.prefs.writeFont ?? ''} onchange={(e) => set('writeFont', (e.currentTarget.value || undefined) as WriteFont | undefined)}>
										<option value="">{t('m.s.textStyle_own')}</option>
										{#each ['sans', 'serif', 'mono'] as const as f (f)}<option value={f}>{t(`m.c.fonts.${f}`)}</option>{/each}
									</select></label
								>
								<label class="swipe-pick"
									><span class="s-label">{t('m.c.size')}</span>
									<select value={store.prefs.writeSize ?? ''} onchange={(e) => set('writeSize', (e.currentTarget.value || undefined) as WriteSize | undefined)}>
										{#each [['', 'normal'], ['small', 'small'], ['large', 'large']] as const as [v, k] (k)}<option value={v}>{t(`m.c.sizes.${k}`)}</option>{/each}
									</select></label
								>
								<div class="sample" style={writeStyle(store.prefs)}>{t('m.s.textStyle_sample')}</div>
								<div class="s-hint">{t('m.s.textStyleSub')}</div>
							</div>
						{/if}
						{#if rows.has('undoSend')}
							<div class="s-row">
								<div class="s-label">{t('m.s.undoSend')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.undoSend')} data-testid="undo-send">
									{#each [5, 10, 20, 30] as v (v)}
										<button class={{ on: (store.prefs.undoSend ?? 5) === v }} role="radio" aria-checked={(store.prefs.undoSend ?? 5) === v} onclick={() => set('undoSend', v)}>{t('m.s.seconds', { n: v })}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.undoSendSub')}</div>
							</div>
						{/if}
						{#if rows.has('mailto') && canHandleMail}
							<div class="s-row">
								<div class="s-label">{t('m.s.mailto')}</div>
								<div class="s-hint" style="margin:0 0 8px">{t('m.s.mailtoSub')}</div>
								<button class="btn" data-testid="mailto" onclick={() => store.notify(registerMailto() ? t('m.s.mailtoAsked') : t('m.s.mailtoNone'))}><Icon name="mail" size={16} />{t('m.s.mailtoSet')}</button>
							</div>
						{/if}
					</section>
				{/if}
				{#if secs.has('notify')}
					<section aria-label={title('notify')}>
						{#if words.length}<h3 class="st-sec">{title('notify')}</h3>{/if}
						{#if rows.has('notify')}
							<div class="s-row">
								<button class="switch-row" onclick={toggleNotify} role="switch" aria-checked={store.prefs.notify}>
									<div><div class="s-label" style="margin:0">{t('m.s.notify')}</div><div class="s-hint">{t('m.s.notifySub')}</div></div>
									<span class={['switch', { on: store.prefs.notify }]}></span>
								</button>
							</div>
						{/if}
						{#if rows.has('push')}
							<div class="s-row">
								<button
									class="switch-row"
									onclick={togglePush}
									role="switch"
									aria-checked={store.push === 'on'}
									disabled={pushBusy || (store.push !== 'on' && store.push !== 'off')}
								>
									<div><div class="s-label" style="margin:0">{t('m.s.push')}</div><div class="s-hint">{pushHint}</div></div>
									<span class={['switch', { on: store.push === 'on' }]}></span>
								</button>
							</div>
						{/if}
						{#if rows.has('vipOnly')}
							<div class="s-row">
								<button class="switch-row" onclick={() => set('vipOnly', !store.prefs.vipOnly)} role="switch" aria-checked={!!store.prefs.vipOnly} disabled={!store.prefs.vips?.length && !store.prefs.vipOnly} data-testid="vip-only">
									<div><div class="s-label" style="margin:0">{t('m.vip.only')}</div><div class="s-hint">{store.prefs.vips?.length ? t('m.vip.onlySub') : t('m.vip.onlyNone')}</div></div>
									<span class={['switch', { on: store.prefs.vipOnly }]}></span>
								</button>
							</div>
						{/if}
					</section>
				{/if}
				{#if secs.has('calendar')}
					<section aria-label={title('calendar')}>
						{#if words.length}<h3 class="st-sec">{title('calendar')}</h3>{/if}
						{#if rows.has('weekStart')}
							<div class="s-row">
								<div class="s-label">{t('m.s.weekStart')}</div>
								<div {@attach radios} class="seg" role="radiogroup" aria-label={t('m.s.weekStart')} data-testid="week-start">
									{#each [undefined, 1, 0, 6] as const as v (v)}
										<button class={{ on: store.prefs.weekStart === v }} role="radio" aria-checked={store.prefs.weekStart === v} onclick={() => set('weekStart', v)}>{v === undefined ? t('m.s.asLanguage') : weekdayName((v + 6) % 7, 'long')}</button>
									{/each}
								</div>
								<div class="s-hint">{t('m.s.weekStartSub')}</div>
							</div>
						{/if}
						{#if rows.has('holidays')}
							<div class="s-row">
								<div class="s-label">{t('cal.hol.title')}</div>
								<select class="zone2" value={store.prefs.holidays ?? ''} onchange={(e) => set('holidays', (e.currentTarget.value || undefined) as Prefs['holidays'])} aria-label={t('cal.hol.title')} data-testid="holidays">
									<option value="">{t('cal.hol.off')}</option>
									<optgroup label={t('cal.hol.in.de')}>
										<option value="de">{t('cal.hol.all')}</option>
										{#each STATES as l (l)}<option value="de-{l}">{t(`cal.hol.in.${l}`)}</option>{/each}
									</optgroup>
									{#each COUNTRIES as l (l)}<option value={l}>{t(`cal.hol.in.${l}`)}</option>{/each}
								</select>
								<div class="s-hint">{t('cal.hol.sub')}</div>
							</div>
						{/if}
						{#if rows.has('workDays')}
							<div class="s-row">
								<div class="s-label">{t('m.s.workDays')}</div>
								<div class="work-days" role="group" aria-label={t('m.s.workDays')} data-testid="work-days">
									{#each week as d (d)}<button class={{ on: workDays.includes(d) }} aria-pressed={workDays.includes(d)} aria-label={weekdayName(d, 'long')} title={weekdayName(d, 'long')} onclick={() => toggleDay(d)}>{weekdayName(d, 'short').slice(0, 2)}</button>{/each}
								</div>
								<div class="s-hint">{t('m.s.workDaysSub')}</div>
							</div>
						{/if}
						{#if rows.has('monthWorkDays')}
							<div class="s-row">
								<button class="switch-row" onclick={() => set('monthWorkDays', !store.prefs.monthWorkDays)} role="switch" aria-checked={!!store.prefs.monthWorkDays} data-testid="month-work">
									<div><div class="s-label" style="margin:0">{t('m.s.monthWork')}</div><div class="s-hint">{t('m.s.monthWorkSub')}</div></div>
									<span class={['switch', { on: store.prefs.monthWorkDays }]}></span>
								</button>
							</div>
						{/if}
						{#if rows.has('workHours')}
							<div class="s-row">
								<div class="s-label">{t('m.s.workHours')}</div>
								<div class="work-hours" data-testid="work-hours">
									<select aria-label={t('m.s.workFrom')} value={store.prefs.workStart ?? 9} onchange={(e) => set('workStart', Math.min(Number(e.currentTarget.value), (store.prefs.workEnd ?? 17) - 1))}>
										{#each Array.from({ length: 23 }, (_, i) => i) as h (h)}<option value={h}>{hourText(h)}</option>{/each}
									</select>
									<span>–</span>
									<select aria-label={t('m.s.workTo')} value={store.prefs.workEnd ?? 17} onchange={(e) => set('workEnd', Math.max(Number(e.currentTarget.value), (store.prefs.workStart ?? 9) + 1))}>
										{#each Array.from({ length: 23 }, (_, i) => i + 1) as h (h)}<option value={h}>{hourText(h)}</option>{/each}
									</select>
								</div>
								<div class="s-hint">{t('m.s.workHoursSub')}</div>
							</div>
						{/if}
						{#if rows.has('newEvents')}
							<div class="s-row">
								<div class="s-label">{t('m.s.newEvents')}</div>
								<div class="new-events" data-testid="new-events">
									<label>{t('m.s.evLength')}<select value={store.prefs.eventMinutes ?? 60} onchange={(e) => set('eventMinutes', Number(e.currentTarget.value))}>
										{#each LENGTHS as n (n)}<option value={n}>{t('m.s.evMinutes', { n })}</option>{/each}
									</select></label>
									<label>{t('m.s.evReminder')}<select value={store.prefs.eventReminder ?? 15} onchange={(e) => set('eventReminder', Number(e.currentTarget.value))}>
										<option value={-1}>{t('cal.noReminder')}</option>
										{#each REMINDERS as m (m)}<option value={m}>{reminderText(m)}</option>{/each}
									</select></label>
								</div>
							</div>
						{/if}
						{#if rows.has('evEarly')}
							<div class="s-row">
								<button class="switch-row" onclick={() => set('eventEarly', !store.prefs.eventEarly)} role="switch" aria-checked={!!store.prefs.eventEarly} data-testid="event-early">
									<div><div class="s-label" style="margin:0">{t('m.s.evEarly')}</div><div class="s-hint">{t('m.s.evEarlySub')}</div></div>
									<span class={['switch', { on: store.prefs.eventEarly }]}></span>
								</button>
							</div>
						{/if}
						{#if rows.has('zone2')}
							<div class="s-row">
								<div class="s-label">{t('m.s.zone2')}</div>
								<select class="zone2" value={store.prefs.zone2 ?? ''} onchange={(e) => set('zone2', e.currentTarget.value)} aria-label={t('m.s.zone2')} data-testid="zone2">
									<option value="">{t('m.s.zone2None')}</option>
									{#each zones as z (z)}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}
								</select>
								<div class="s-hint">{t('m.s.zone2Sub')}</div>
							</div>
						{/if}
					</section>
				{/if}
				{#if secs.has('labels')}
					<section aria-label={title('labels')}>
						{#if words.length}<h3 class="st-sec">{title('labels')}</h3>{/if}
						{#if rows.has('labels')}
							<div class="s-row">
								<div class="s-label">{t('m.s.labels')}</div>
								<div class="s-hint" style="margin:0 0 10px">{t('m.s.labelsSub')}</div>
								{#each store.prefs.labels as l, i (i)}
									<div class="label-row">
										<input type="color" value={l.color} onchange={(e) => set('labels', store.prefs.labels.map((x, j) => (j === i ? { ...x, color: e.currentTarget.value } : x)))} aria-label={t('m.s.labelColor', { x: l.name })} />
										<input type="text" aria-label={t('m.s.labelName')} value={l.name} onchange={(e) => store.renameLabel(i, e.currentTarget.value)} />
										<button class="icon-btn sm" onclick={() => set('labels', store.prefs.labels.filter((_, j) => j !== i))} aria-label={t('m.s.remove')}><Icon name="trash" size={16} /></button>
									</div>
								{/each}
								<button class="btn" onclick={() => set('labels', [...store.prefs.labels, { name: `Label ${store.prefs.labels.length + 1}`, color: '#7c5cff' }])}><Icon name="plus" size={16} />{t('m.s.addLabel')}</button>
							</div>
						{/if}
						{#if rows.has('highlights')}
							<div class="s-row" data-testid="hl-settings">
								<div class="s-label">{t('m.hl.title')}</div>
								<div class="s-hint" style="margin:0 0 10px">{t('m.hl.sub')}</div>
								{#each store.prefs.highlights ?? [] as r, i (i)}
									{const put = $derived((patch: Partial<Highlight>) => set('highlights', (store.prefs.highlights ?? []).map((x, j) => (j === i ? { ...x, ...patch } : x))))}
									<div class="hl-rule">
										<input type="color" value={r.color} onchange={(e) => put({ color: e.currentTarget.value })} aria-label={t('m.hl.color')} />
										<input type="text" value={r.from ?? ''} placeholder={t('m.hl.from')} aria-label={t('m.hl.from')} onchange={(e) => put({ from: e.currentTarget.value.trim() || undefined })} />
										<input type="text" value={r.subject ?? ''} placeholder={t('m.hl.subject')} aria-label={t('m.hl.subject')} onchange={(e) => put({ subject: e.currentTarget.value.trim() || undefined })} />
										<label><input type="checkbox" checked={!!r.toMe} onchange={(e) => put({ toMe: e.currentTarget.checked || undefined })} />{t('m.hl.toMe')}</label>
										<button class="icon-btn sm" onclick={() => set('highlights', (store.prefs.highlights ?? []).filter((_, j) => j !== i))} aria-label={t('m.s.remove')}><Icon name="trash" size={16} /></button>
									</div>
								{/each}
								<button class="btn" data-testid="hl-add" onclick={() => set('highlights', [...(store.prefs.highlights ?? []), { color: ['#e5484d', '#3b82f6', '#16a34a', '#d97706', '#9333ea'][(store.prefs.highlights?.length ?? 0) % 5] }])}><Icon name="plus" size={16} />{t('m.hl.add')}</button>
							</div>
						{/if}
					</section>
				{/if}
				{#if secs.has('steps')}
					<section aria-label={title('steps')}>
						{#if words.length}<h3 class="st-sec">{title('steps')}</h3>{/if}
						{#if rows.has('steps')}
							<div class="s-row" data-testid="qs-settings">
								<div class="s-hint" style="margin:0 0 10px">{t('m.qs.sub')}</div>
								{#each steps as s, i (i)}
									<div class="qs-step">
										<div class="label-row">
											<span class="qs-key">{i < 9 ? `⌃⇧${i + 1}` : ''}</span>
											<input type="text" value={s.name} onchange={(e) => setStep(i, { name: e.currentTarget.value.trim() || s.name })} aria-label={t('m.qs.name')} />
											<button class="icon-btn sm" onclick={() => set('quickSteps', steps.filter((_, j) => j !== i))} aria-label={t('m.s.remove')}><Icon name="trash" size={16} /></button>
										</div>
										<div class="qs-acts">
											<label><input type="checkbox" checked={!!s.read} onchange={(e) => setStep(i, { read: e.currentTarget.checked })} />{t('m.qs.read')}</label>
											<label><input type="checkbox" checked={!!s.star} onchange={(e) => setStep(i, { star: e.currentTarget.checked })} />{t('m.qs.star')}</label>
											<select value={s.label ?? ''} onchange={(e) => setStep(i, { label: e.currentTarget.value || undefined })} aria-label={t('m.qs.label')}>
												<option value="">{t('m.qs.noLabel')}</option>
												{#each store.prefs.labels as l (l.name)}<option value={keywordOf(l.name)}>{t('m.qs.labelX', { x: l.name })}</option>{/each}
											</select>
											<select value={s.move ?? ''} onchange={(e) => setStep(i, { move: e.currentTarget.value || undefined })} aria-label={t('m.qs.move')}>
												<option value="">{t('m.qs.noMove')}</option>
												<option value="archive">{t('m.qs.moveX', { x: t('m.archive') })}</option>
												<option value="trash">{t('m.qs.moveX', { x: t('m.trash') })}</option>
												<option value="inbox">{t('m.qs.moveX', { x: t('m.inbox') })}</option>
												{#each moveFolders as f (f.id)}<option value={f.id}>{t('m.qs.moveX', { x: f.name })}</option>{/each}
											</select>
										</div>
									</div>
								{/each}
								<button class="btn" onclick={() => set('quickSteps', [...steps, { name: steps.length ? t('m.qs.newName', { n: steps.length + 1 }) : t('m.qs.doneName'), read: true, move: 'archive' }])} data-testid="qs-add"><Icon name="plus" size={16} />{t('m.qs.add')}</button>
								{#if readySteps.length && steps.length < 9}
									<h4 class="qs-ready-h">{t('m.qs.ready.title')}</h4>
									<div class="qs-ready" data-testid="qs-ready">
										{#each readySteps as [name, does, acts] (does)}
											<button onclick={() => set('quickSteps', [...steps, { name, ...acts }])}><Icon name="plus" size={16} /><span><b>{name}</b><span>{does}</span></span></button>
										{/each}
									</div>
								{/if}
							</div>
						{/if}
					</section>
				{/if}
				{#if secs.has('boxes')}
					<section aria-label={title('boxes')}>
						{#if words.length}<h3 class="st-sec">{title('boxes')}</h3>{/if}
						{#if rows.has('boxes')}
							<div class="s-row" data-testid="set-boxes">
								{#each store.accounts as a (a.id)}
									<div class="st-box">
										<Icon name="inbox" size={18} />
										<span><b>{a.email}</b>
											<small>{#if a.shared}<a href="/settings/mailboxes/{a.id}">{t('m.s.box.shared')}</a>{:else}{#each ['signature', 'vacation', 'filters', 'sharing'] as const as x (x)}<a href="/settings/mailboxes/{a.id}#{x}">{t(`m.s.box.${x}`)}</a>{/each}{/if}</small>
										</span>
									</div>
								{/each}
								<div class="s-links">
									<a class="btn" href="/settings/mailboxes"><Icon name="plus" size={16} />{t('m.a.mailboxes')}</a>
									<a class="btn" href="/settings"><Icon name="user" size={16} />{t('m.a.account')}</a>
								</div>
							</div>
						{/if}
						{#if rows.has('blocked')}
							<div class="s-row" data-testid="blocked">
								<div class="s-label">{t('m.s.blocked')}</div>
								{#if store.blocked === null}
									<div class="s-hint">…</div>
								{:else if !store.blocked.length}
									<div class="s-hint">{t('m.s.blockedNone')}</div>
								{:else}
									{#each store.blocked as b (b.accountId + b.email)}
										<div class="blocked-row">
											<div class="blocked-who"><span>{b.email}</span>{#if store.accounts.length > 1}<small>{b.account}</small>{/if}</div>
											<button class="btn" onclick={() => store.unblock(b)}>{t('m.s.unblock')}</button>
										</div>
									{/each}
								{/if}
							</div>
						{/if}
						{#if rows.has('sweeps')}
							<div class="s-row" data-testid="sweeps">
								<div class="s-label">{t('m.sw.list')}</div>
								{#if store.sweeps === null}
									<div class="s-hint">{sweepsError || '…'}</div>
								{:else if !store.sweeps.length}
									<div class="s-hint">{t('m.sw.listNone')}</div>
								{:else}
									{#each store.sweeps as s (s.accountId + s.email)}
										<div class="blocked-row">
											<div class="blocked-who"><span>{s.email}</span><small>{store.sweepSays(s)}{#if store.accounts.length > 1}{' · '}{s.account}{/if}</small></div>
											<button class="btn" onclick={() => store.stopSweep(s)} aria-label="{t('m.sw.stop')}: {s.email}">{t('m.sw.stop')}</button>
										</div>
									{/each}
								{/if}
							</div>
						{/if}
						{#if rows.has('io')}
							<div class="s-row" data-testid="import-export">
								<div class="s-label">{t('m.io.title')}</div>
								<div class="s-hint" style="margin:0 0 8px">{t('m.io.sub')}</div>
								<div class="io-pick">
									{#if store.accounts.length > 1}
										<select value={ioAccount} onchange={(e) => (ioPicked = Number(e.currentTarget.value))} aria-label={t('m.a.mailboxes')}>
											{#each store.accounts as a (a.id)}<option value={a.id}>{a.email}</option>{/each}
										</select>
									{/if}
									<select bind:value={ioBox} aria-label={t('m.io.folder')} data-testid="io-folder">
										{#each ioBoxes as b (b.id)}<option value={b.id}>{boxName(b)}</option>{/each}
									</select>
								</div>
								<div class="io-acts">
									<a class="btn" href={`/api/mail/export?account=${ioAccount}&mailbox=${encodeURIComponent(ioBox)}`} download data-testid="io-export"><Icon name="download" size={16} />{t('m.io.export')}</a>
									<button class="btn" disabled={importing} onclick={() => ioFile?.click()} data-testid="io-import"><Icon name="upload" size={16} />{importing ? t('m.io.importing') : t('m.io.import')}</button>
									<input bind:this={ioFile} type="file" accept=".mbox,.eml,.mbx,application/mbox,message/rfc822" multiple hidden onchange={(e) => importFiles(e.currentTarget.files)} data-testid="io-file" />
								</div>
							</div>
						{/if}
					</section>
				{/if}
			</div>
		</div>
	</div>
</div>

<style>
	.sample { margin: 4px 0 8px; padding: 12px 14px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); font-size: 15px; }
	.st-wrap { align-items: center; padding: 24px; z-index: 55; animation: fade .14s; }
	@keyframes fade { from { opacity: 0; } }
	.settings { display: grid; grid-template-columns: 236px minmax(0, 1fr); width: min(900px, 100%); height: min(680px, 100%); background: var(--surface); border: 1px solid var(--border); border-radius: 18px; box-shadow: 0 30px 80px rgb(0 0 0/.35); overflow: hidden; outline: none; }
	.st-side { display: flex; flex-direction: column; min-height: 0; background: var(--surface-2); border-inline-end: 1px solid var(--border); }
	.st-main { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
	.st-head { display: flex; align-items: center; gap: 8px; height: 60px; flex: none; padding-inline: 22px 12px; }
	.st-head h2 { margin: 0; flex: 1; min-width: 0; font-size: 18px; font-weight: 680; }
	.st-search { display: flex; align-items: center; gap: 8px; height: 38px; margin: 0 12px 10px; padding-inline: 11px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); color: var(--text-3); flex: none; }
	.st-search:focus-within { border-color: var(--accent); }
	.st-search input { flex: 1; min-width: 0; border: 0; background: none; outline: none; font: inherit; font-size: 13.5px; color: var(--text); }
	nav { flex: 1; min-height: 0; overflow-y: auto; padding: 0 12px; display: flex; flex-direction: column; gap: 2px; }
	nav button { display: flex; align-items: center; gap: 12px; min-height: 38px; padding-inline: 11px; border: 0; border-radius: 10px; background: none; color: var(--text-2); font: inherit; font-size: 14px; text-align: start; cursor: pointer; flex: none; }
	nav button span { flex: 1; }
	nav button:hover { background: var(--surface-3); }
	nav button.on { background: var(--accent-soft); color: var(--accent-ink); font-weight: 600; }
	nav button.none { opacity: .45; }
	.st-foot { display: flex; flex-direction: column; align-items: flex-start; gap: 10px; padding: 14px 20px 18px; font-size: 12px; color: var(--text-3); }
	.settings .s-body { padding: 4px 22px 28px; }
	.s-row { margin-bottom: 24px; max-width: 560px; }
	.sorted { margin-top: 8px; font-size: 13px; }
	.sorted summary { width: fit-content; cursor: pointer; color: var(--accent-ink); }
	.sorted ul { max-height: 260px; margin: 8px 0 0; padding: 0; overflow-y: auto; list-style: none; }
	.sorted li { display: flex; align-items: center; gap: 10px; padding: 4px 0; }
	.sorted li span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.sorted select { flex: none; width: auto; }
	.st-sec { margin: 8px 0 14px; padding-bottom: 6px; border-bottom: 1px solid var(--border); }
	.settings .btn { font-weight: 500; }
	.seg + .s-hint, .work-hours + .s-hint, .work-days + .s-hint, .zone2 + .s-hint { margin-top: 7px; }
	.st-none { padding: 40px 0; text-align: center; color: var(--text-3); }
	.st-box { display: flex; align-items: center; gap: 12px; padding: 11px 14px; margin-bottom: 8px; border: 1px solid var(--border); border-radius: 12px; color: var(--text-2); }
	.st-box span { flex: 1; min-width: 0; display: grid; gap: 2px; }
	.st-box b { font-weight: 600; font-size: 14px; color: var(--text); overflow: hidden; text-overflow: ellipsis; }
	.st-box small { display: flex; flex-wrap: wrap; gap: 4px 14px; font-size: 13px; }
	@media (pointer: coarse) { .st-box small a { padding-block: 8px; } }
	.st-box a { color: var(--accent-ink); font-weight: 550; text-decoration: none; padding-block: 3px; }
	.st-box a:hover { text-decoration: underline; }
	.st-phone { display: none; }
	@media (max-width: 720px) {
		.st-wrap { padding: 0; }
		.settings { display: flex; flex-direction: column; width: 100%; height: 100%; border: 0; border-radius: 0; padding-bottom: env(safe-area-inset-bottom); }
		.st-phone { display: grid; place-items: center; }
		.st-side { flex: 1; background: none; border: 0; }
		.st-main { flex: 1; }
		.st-main .st-head { padding-inline-start: 8px; }
		.settings:not(.inside):not(.found) .st-main, .settings.inside:not(.found) .st-side { display: none; }
		.found .st-side { flex: none; }
		.found nav, .found .st-foot, .found .st-main .st-head { display: none; }
		.st-search { height: 42px; margin-inline: 16px; }
		nav button { min-height: 48px; font-size: 15px; }
		nav button.on { background: none; color: var(--text-2); font-weight: 400; }
	}
	.work-days { display: flex; gap: 6px; flex-wrap: wrap; }
	.work-days button { width: 36px; height: 36px; padding: 0; border: 1px solid var(--border); border-radius: 50%; background: var(--surface); color: var(--text-2); font: inherit; font-size: 13px; cursor: pointer; }
	.work-days button:hover { background: var(--surface-2); }
	.work-days button.on { background: var(--accent-fill); border-color: var(--accent-fill); color: var(--accent-fg); font-weight: 600; }
	.work-hours { display: flex; align-items: center; gap: 8px; }
	.new-events { display: flex; flex-wrap: wrap; gap: 10px 16px; }
	.new-events label { display: grid; gap: 5px; font-size: 13px; color: var(--text-2); }
	.work-hours select, .new-events select, .zone2 { height: 36px; padding: 0 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-size: 13.5px; font-variant-numeric: tabular-nums; }
	.qs-step { margin-bottom: 12px; }
	.qs-ready-h { margin: 20px 0 8px; font-size: 13px; font-weight: 650; }
	.qs-ready { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 8px; }
	.qs-ready button { display: flex; align-items: flex-start; gap: 8px; padding: 10px 12px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); color: var(--text); font: inherit; font-size: 13.5px; text-align: start; cursor: pointer; }
	.qs-ready button:hover { background: var(--surface-2); }
	.qs-ready button > span { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
	.qs-ready button > span > span { color: var(--text-3); font-size: 12.5px; }
	.io-pick, .io-acts { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 8px; }
	.io-pick select, .swipe-pick select { height: 36px; padding: 0 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-size: 13.5px; max-width: 100%; }
	.qs-key { width: 34px; flex: none; font-size: 12px; color: var(--text-3); font-variant-numeric: tabular-nums; }
	.qs-acts { display: flex; flex-wrap: wrap; gap: 6px 14px; align-items: center; padding-inline-start: 42px; font-size: 13px; color: var(--text-2); }
	.qs-acts label { display: inline-flex; align-items: center; gap: 6px; }
	.qs-acts select { font: inherit; padding: 4px 6px; border: 1px solid var(--border); border-radius: 6px; background: var(--surface); color: var(--text); }
	.swipe-pick {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		margin-bottom: 8px;
	}
	.swipe-pick select {
		width: 200px;
		flex: none;
	}
	.swipe-pick .s-label {
		margin: 0;
	}
</style>
