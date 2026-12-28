<script lang="ts">
	import { i18n, t, type MessageKey } from '@ternkit/tern';
	import { chooseLocale } from '$lib/shared.svelte';
	import Icon from './Icon.svelte';
	import { DEFAULT_PREFS, keywordOf, ROLE_FOLDERS, type MailStore } from './store.svelte';
	import type { Highlight, Prefs, QuickStep, SwipeAction } from './types';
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
		const form = new FormData();
		for (const f of files) form.append('file', f);
		importing = true;
		try {
			const res = await fetch(`/api/mail/import?account=${ioAccount}&mailbox=${encodeURIComponent(ioBox)}`, { method: 'POST', body: form });
			const out = await res.json();
			if (!res.ok) throw new Error(out.message ?? res.statusText);
			store.notify(t('m.io.done', { n: out.imported, failed: out.failed }), undefined, out.failed > 0);
			void store.loadAccounts();
		} catch (e) {
			store.notify(t('m.io.failed', { x: (e as Error).message }), undefined, true);
		} finally {
			importing = false;
			if (ioFile) ioFile.value = '';
		}
	}
	// Fresh each time the drawer opens: a block from a message adds one.
	$effect(() => {
		if (store.ui.settings) void store.loadBlocked();
	});

	const PRESETS: Record<Prefs['preset'], { name: string; light: string[]; dark: string[] }> = {
		slate: { name: 'Slate', light: ['#eef1f5', '#ffffff', '#e2e6ed', '#7d8798'], dark: ['#0d1015', '#151920', '#252b36', '#747e8d'] },
		paper: { name: 'Paper', light: ['#f3efe7', '#fffdf8', '#e5ddcd', '#8f8574'], dark: ['#15120e', '#1d1a15', '#2f2a22', '#877d6b'] },
		fjord: { name: 'Fjord', light: ['#e9eff2', '#fbfdfe', '#d8e2e7', '#7c8f99'], dark: ['#0a101c', '#101828', '#1d2a44', '#6c7a92'] },
		contrast: { name: 'Contrast', light: ['#ffffff', '#ffffff', '#111111', '#333333'], dark: ['#000000', '#000000', '#f2f2f2', '#cfcfcf'] }
	};
	const ACCENTS = [['Blue', '#3b6cf6'], ['Violet', '#7c5cff'], ['Teal', '#0f9d8f'], ['Green', '#2f9e44'], ['Orange', '#e8590c'], ['Rose', '#e64980'], ['Graphite', '#4b5563']];
	const LANGS: Record<string, string> = { en: 'English', de: 'Deutsch' };
	const custom = $derived(!ACCENTS.some(([, c]) => c === store.prefs.accent.toLowerCase()));
	// Time zones the browser knows, for the calendar's second one.
	const zones: string[] = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];
	const set = <K extends keyof Prefs>(k: K, v: Prefs[K]) => store.setPref(k, v);
	const steps = $derived(store.prefs.quickSteps ?? []);
	const setStep = (i: number, p: Partial<QuickStep>) => set('quickSteps', steps.map((x, j) => (j === i ? { ...x, ...p } : x)));
	// The mailboxes' own folders a step can move to, named with their mailbox when there are several.
	const moveFolders = $derived(
		store.accounts.flatMap((a) => a.mailboxes.filter((b) => !b.role).map((b) => ({ id: b.id, name: store.accounts.length > 1 ? `${b.name} (${a.email})` : b.name })))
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
	<div class="seg" role="radiogroup">
		{#each opts as [v, label, icon] (v)}
			<button class={{ on: store.prefs[k] === v }} role="radio" aria-checked={store.prefs[k] === v} onclick={() => set(k, v as never)}>{#if icon}<Icon name={icon} size={16} />{/if}{label}</button>
		{/each}
	</div>
{/snippet}

<aside class={['drawer', { open: store.ui.settings }]} aria-label={t('m.s.title')} aria-hidden={!store.ui.settings}>
	<div class="s-head"><h2>{t('m.s.title')}</h2><button class="icon-btn" onclick={() => (store.ui.settings = false)} aria-label="Close"><Icon name="x" /></button></div>
	<div class="s-body">
		<h3>{t('m.s.appearance')}</h3>
		<div class="s-row"><div class="s-label">{t('m.s.mode')}</div>{@render seg('mode', [['light', t('m.s.light'), 'sun'], ['dark', t('m.s.dark'), 'moon'], ['system', t('m.s.system'), 'monitor']])}</div>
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
		<div class="s-row">
			<div class="s-label">{t('m.s.accent')}</div>
			<div class="swatches">
				{#each ACCENTS as [n, c] (c)}
					<button class={['sw', { on: store.prefs.accent.toLowerCase() === c }]} style:--c={c} title={n} onclick={() => set('accent', c)}>{#if store.prefs.accent.toLowerCase() === c}<Icon name="check" size={15} />{/if}</button>
				{/each}
				<label class={['sw custom', { on: custom }]} style:--c={custom ? store.prefs.accent : '#888'} title={t('m.s.custom')}>
					<input type="color" value={store.prefs.accent} oninput={(e) => (store.prefs = { ...store.prefs, accent: e.currentTarget.value })} onchange={() => store.savePrefs()} />
				</label>
			</div>
		</div>

		<h3>{t('m.s.layout')}</h3>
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
		<div class="s-row"><div class="s-label">{t('m.s.density')}</div>{@render seg('density', [['compact', t('m.s.compact')], ['comfortable', t('m.s.comfortable')], ['spacious', t('m.s.spacious')]])}</div>
		<div class="s-row">
			<button class="switch-row" onclick={() => set('threads', !store.prefs.threads)} role="switch" aria-checked={store.prefs.threads}>
				<div><div class="s-label" style="margin:0">{t('m.s.threads')}</div><div class="s-hint">{t('m.s.threadsSub')}</div></div>
				<span class={['switch', { on: store.prefs.threads }]}></span>
			</button>
		</div>
		<div class="s-row">
			<button class="switch-row" onclick={() => set('tabs', store.prefs.tabs === false)} role="switch" aria-checked={store.prefs.tabs !== false} data-testid="tabs-switch">
				<div><div class="s-label" style="margin:0">{t('m.s.tabs')}</div><div class="s-hint">{t('m.s.tabsSub')}</div></div>
				<span class={['switch', { on: store.prefs.tabs !== false }]}></span>
			</button>
		</div>

		<div class="s-row">
			<div class="s-label">{t('m.s.undoSend')}</div>
			<div class="seg" role="radiogroup" aria-label={t('m.s.undoSend')} data-testid="undo-send">
				{#each [5, 10, 20, 30] as v (v)}
					<button class={{ on: (store.prefs.undoSend ?? 5) === v }} role="radio" aria-checked={(store.prefs.undoSend ?? 5) === v} onclick={() => set('undoSend', v)}>{t('m.s.seconds', { n: v })}</button>
				{/each}
			</div>
			<div class="s-hint">{t('m.s.undoSendSub')}</div>
		</div>

		<div class="s-row">
			<div class="s-label">{t('m.s.markRead')}</div>
			<div class="seg" role="radiogroup" aria-label={t('m.s.markRead')} data-testid="mark-read">
				{#each [0, 5, -1] as v (v)}
					<button class={{ on: (store.prefs.markRead ?? 0) === v }} role="radio" aria-checked={(store.prefs.markRead ?? 0) === v} onclick={() => set('markRead', v)}>{v === 0 ? t('m.s.markRead_now') : v < 0 ? t('m.s.markRead_never') : t('m.s.markRead_after', { n: v })}</button>
				{/each}
			</div>
			<div class="s-hint">{t('m.s.markReadSub')}</div>
		</div>

		<div class="s-row">
			<div class="s-label">{t('m.s.nudges')}</div>
			<div class="seg" role="radiogroup" aria-label={t('m.s.nudges')} data-testid="nudges">
				{#each [true, false] as v (v)}
					<button class={{ on: (store.prefs.nudges ?? true) === v }} role="radio" aria-checked={(store.prefs.nudges ?? true) === v} onclick={() => set('nudges', v)}>{v ? t('m.s.on') : t('m.s.off')}</button>
				{/each}
			</div>
			<div class="s-hint">{t('m.s.nudgesSub')}</div>
		</div>

		<div class="s-row">
			<div class="s-label">{t('m.s.advance')}</div>
			<div class="seg" role="radiogroup" aria-label={t('m.s.advance')} data-testid="advance">
				{#each ['older', 'newer', 'list'] as const as v (v)}
					<button class={{ on: (store.prefs.advance ?? 'older') === v }} role="radio" aria-checked={(store.prefs.advance ?? 'older') === v} onclick={() => set('advance', v)}>{t(`m.s.advance_${v}`)}</button>
				{/each}
			</div>
			<div class="s-hint">{t('m.s.advanceSub')}</div>
		</div>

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

		<div class="s-row">
			<button class="switch-row" onclick={toggleNotify} role="switch" aria-checked={store.prefs.notify}>
				<div><div class="s-label" style="margin:0">{t('m.s.notify')}</div><div class="s-hint">{t('m.s.notifySub')}</div></div>
				<span class={['switch', { on: store.prefs.notify }]}></span>
			</button>
		</div>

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

		<div class="s-row">
			<div class="s-label">{t('m.s.workHours')}</div>
			<div class="work-hours" data-testid="work-hours">
				<select aria-label={t('m.s.workFrom')} value={store.prefs.workStart ?? 9} onchange={(e) => set('workStart', Math.min(Number(e.currentTarget.value), (store.prefs.workEnd ?? 17) - 1))}>
					{#each Array.from({ length: 23 }, (_, i) => i) as h (h)}<option value={h}>{String(h).padStart(2, '0')}:00</option>{/each}
				</select>
				<span>–</span>
				<select aria-label={t('m.s.workTo')} value={store.prefs.workEnd ?? 17} onchange={(e) => set('workEnd', Math.max(Number(e.currentTarget.value), (store.prefs.workStart ?? 9) + 1))}>
					{#each Array.from({ length: 23 }, (_, i) => i + 1) as h (h)}<option value={h}>{String(h).padStart(2, '0')}:00</option>{/each}
				</select>
			</div>
			<div class="s-hint">{t('m.s.workHoursSub')}</div>
		</div>

		<div class="s-row">
			<div class="s-label">{t('m.s.zone2')}</div>
			<select class="zone2" value={store.prefs.zone2 ?? ''} onchange={(e) => set('zone2', e.currentTarget.value)} aria-label={t('m.s.zone2')} data-testid="zone2">
				<option value="">{t('m.s.zone2None')}</option>
				{#each zones as z (z)}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}
			</select>
			<div class="s-hint">{t('m.s.zone2Sub')}</div>
		</div>

		<h3>{t('m.s.labels')}</h3>
		<div class="s-row">
			<div class="s-hint" style="margin:0 0 10px">{t('m.s.labelsSub')}</div>
			{#each store.prefs.labels as l, i (i)}
				<div class="label-row">
					<input type="color" value={l.color} onchange={(e) => set('labels', store.prefs.labels.map((x, j) => (j === i ? { ...x, color: e.currentTarget.value } : x)))} aria-label="Color" />
					<input type="text" value={l.name} onchange={(e) => store.renameLabel(i, e.currentTarget.value)} />
					<button class="icon-btn sm" onclick={() => set('labels', store.prefs.labels.filter((_, j) => j !== i))} aria-label={t('m.s.remove')}><Icon name="trash" size={16} /></button>
				</div>
			{/each}
			<button class="btn" onclick={() => set('labels', [...store.prefs.labels, { name: `Label ${store.prefs.labels.length + 1}`, color: '#7c5cff' }])}><Icon name="plus" size={16} />{t('m.s.addLabel')}</button>
		</div>

		<h3>{t('m.hl.title')}</h3>
		<div class="s-row" data-testid="hl-settings">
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

		<h3>{t('m.qs.title')}</h3>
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
		</div>

		<h3>{t('m.s.language')}</h3>
		<div class="s-row">
			<div class="seg" role="radiogroup">
				{#each i18n.locales as l (l)}
					<button class={{ on: i18n.locale === l }} role="radio" aria-checked={i18n.locale === l} onclick={() => chooseLocale(l)}>{LANGS[l] ?? l}</button>
				{/each}
			</div>
		</div>
		<div class="s-row">
			<button class="switch-row" onclick={() => set('rtl', !store.prefs.rtl)} role="switch" aria-checked={store.prefs.rtl}>
				<div><div class="s-label" style="margin:0">{t('m.s.rtl')}</div><div class="s-hint">{t('m.s.rtlSub')}</div></div>
				<span class={['switch', { on: store.prefs.rtl }]}></span>
			</button>
		</div>
		{#if canHandleMail}
			<div class="s-row">
				<div class="s-label">{t('m.s.mailto')}</div>
				<div class="s-hint" style="margin:0 0 8px">{t('m.s.mailtoSub')}</div>
				<button class="btn" data-testid="mailto" onclick={() => store.notify(registerMailto() ? t('m.s.mailtoAsked') : t('m.s.mailtoNone'))}><Icon name="mail" size={16} />{t('m.s.mailtoSet')}</button>
			</div>
		{/if}
		<h3>{t('m.s.blocked')}</h3>
		<div class="s-row" data-testid="blocked">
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
		<h3>{t('m.io.title')}</h3>
		<div class="s-row" data-testid="import-export">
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
		<h3>{t('m.a.account')}</h3>
		<div class="s-links">
			<a class="btn" href="/settings/mailboxes"><Icon name="inbox" size={16} />{t('m.a.mailboxes')}</a>
			<button class="btn" onclick={() => ((store.ui.settings = false), store.showContacts())}><Icon name="contacts" size={16} />{t('nav.contacts')}</button>
			<a class="btn" href="/settings"><Icon name="user" size={16} />{t('m.a.account')}</a>
		</div>
	</div>
	<div class="s-foot">
		<span style="flex:1">{t('m.s.saved')}</span>
		<button class="btn" onclick={() => ((store.prefs = { ...DEFAULT_PREFS, images: store.prefs.images }), store.savePrefs())}>{t('m.s.reset')}</button>
	</div>
</aside>

<style>
	.work-hours { display: flex; align-items: center; gap: 8px; }
	.work-hours select { height: 36px; padding: 0 10px; border-radius: 9px; border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-size: 13.5px; font-variant-numeric: tabular-nums; }
	.qs-step { margin-bottom: 12px; }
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
	.swipe-pick .s-label {
		margin: 0;
	}
</style>
