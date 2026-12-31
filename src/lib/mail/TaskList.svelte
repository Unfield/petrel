<script lang="ts">
	// Tasks beside the mail or the calendar, as in Gmail and Outlook: to-dos
	// in the user's calendars (VTODO), made from messages or typed in. keel's
	// calendar keeps them, so its apps and any CalDAV client show the same
	// list.
	import { goto, t } from '@ternkit/tern';
	import { tick } from 'svelte';
	import { DRAG_TYPE } from './drag';
	import Icon from './Icon.svelte';
	import PointerMenu from './PointerMenu.svelte';
	import type { MailStore } from './store.svelte';
	import type { Task } from './types';
	import { carryTask } from './taskdrag';
	import { locale, ymd } from './util';
	import { takeWhen } from './when';

	let { store, docked }: { store: MailStore; docked: boolean } = $props();
	let title = $state('');
	/** The date typed with the title, unless it was taken off again. */
	let plain = $state(false);
	const found = $derived(plain ? null : takeWhen(title));
	let over = $state(false);
	let doneOpen = $state(false);
	const close = () => ((store.ui.tasks = false), (store.taskOpen = ''));
	$effect(() => {
		void store.loadTasks();
	});

	const REPEATS = ['daily', 'weekdays', 'weekly', 'monthly', 'yearly'] as const;
	const day = (n: number) => {
		const d = new Date();
		return ymd(new Date(d.getFullYear(), d.getMonth(), d.getDate() + n));
	};
	const list = $derived(store.tasks.filter((x) => !store.isRemoved(x) && !store.stepOf(x)));
	const done = $derived(list.filter((x) => x.done));
	const groups = $derived.by(() => {
		const today = day(0), tomorrow = day(1), week = day(7);
		const of = (x: Task) => {
			const d = x.due?.slice(0, 10);
			if (!d) return 'none';
			return d < today ? 'overdue' : d === today ? 'today' : d === tomorrow ? 'tomorrow' : d < week ? 'week' : 'later';
		};
		const open = list.filter((x) => !x.done);
		return (['overdue', 'today', 'tomorrow', 'week', 'later', 'none'] as const).map((id) => ({ id, tasks: open.filter((x) => of(x) === id) })).filter((g) => g.tasks.length);
	});
	const LABELS = { overdue: 'm.tk.overdue', today: 'm.tk.today', tomorrow: 'm.tk.tomorrow', week: 'm.tk.week', later: 'm.tk.later', none: 'm.tk.noDate' } as const;
	const dueText = (due: string) => {
		const d = due.slice(0, 10);
		if (d === day(0)) return t('m.tk.today');
		if (d === day(1)) return t('m.tk.tomorrow');
		const at = new Date(d + 'T00:00:00Z');
		return new Intl.DateTimeFormat(locale(), { weekday: 'short', day: 'numeric', month: 'short', timeZone: 'UTC', ...(d.slice(0, 4) !== day(0).slice(0, 4) ? { year: 'numeric' } : {}) }).format(at);
	};
	const utc = (d: string) => (d ? d + 'T00:00:00Z' : undefined);
	/** The first day worked next week. */
	const nextWeek = () => day((((8 - new Date().getDay()) % 7) || 7) + (store.prefs.workDays?.[0] ?? 0));

	/** Dropped on a day or a group: due then, or on no day. */
	function dueOn(x: Task, due: string) {
		if ((x.due?.slice(0, 10) ?? '') === due) return;
		void store.saveTask(x, { due: utc(due) });
		store.notify(due ? t('m.tk.dueOn', { x: dueText(due) }) : t('m.tk.dueOff'), () => void store.saveTask(store.tasks.find((y) => y.id === x.id) ?? x, { due: x.due, repeat: x.repeat }));
	}
	/** The day a group stands for, where it is one. */
	const DUE_OF: Record<string, () => string> = { today: () => day(0), tomorrow: () => day(1), none: () => '' };

	async function show(x: Task) {
		if (!x.message) return;
		if (!docked) close();
		await goto(`/mail?open=${encodeURIComponent(x.message)}`);
		store.fromURL(new URL(location.href));
	}
	async function add(e: SubmitEvent) {
		e.preventDefault();
		const v = title.trim(), due = found ? utc(ymd(found.date)) : undefined, name = found?.rest ?? v;
		if (!v) return;
		title = '';
		plain = false;
		if (!(await store.newTask(name, due)) && !title) title = v;
	}
	let step = $state('');
	/** Enter adds a step and waits for the next one. */
	async function addStep(x: Task) {
		const v = step.trim();
		if (!v) return;
		step = '';
		if (!(await store.addStep(x, v)) && !step) step = v;
	}
	/** Opens a task to its note and dates; what had the focus is saved. */
	function toggle(x: Task, byKey = false) {
		const shut = store.taskOpen === x.id;
		store.taskOpen = shut ? '' : x.id;
		// The keyboard goes along.
		if (byKey) void tick().then(() => panel?.querySelector<HTMLElement>(`[data-task="${CSS.escape(x.id)}"] ${shut ? '.tk-open' : 'textarea.tk-title'}`)?.focus());
	}
	let panel = $state<HTMLElement>();
	/** The tasks to go through, as they stand. */
	const stops = () => [...(panel?.querySelectorAll<HTMLElement>('.tk-open') ?? [])];
	/** Does something to a task that takes it off the list; the next one is on then. */
	async function gone(x: Task, act: (x: Task) => unknown) {
		const all = stops(), at = all.findIndex((el) => el.closest<HTMLElement>('[data-task]')?.dataset.task === x.id);
		const next = (all[at + 1] ?? all[at - 1])?.closest<HTMLElement>('[data-task]')?.dataset.task;
		void act(x);
		await tick();
		if (next) panel?.querySelector<HTMLElement>(`[data-task="${CSS.escape(next)}"] .tk-open`)?.focus();
		else field?.focus();
	}
	let field = $state<HTMLInputElement>();
	function keys(e: KeyboardEvent) {
		const el = e.target as HTMLElement;
		if (e.key === 'Escape') {
			e.stopPropagation();
			const x = store.tasks.find((y) => y.id === store.taskOpen);
			if (x) toggle(x, true);
			else close();
			return;
		}
		if (e.metaKey || e.ctrlKey || e.altKey) return;
		const by = { ArrowDown: 1, ArrowUp: -1, j: 1, k: -1 }[e.key];
		if (el === field ? e.key === 'ArrowDown' : by && el.matches('.tk-open')) {
			e.preventDefault();
			e.stopPropagation();
			const all = stops();
			const to = all.indexOf(el) + by!;
			(to < 0 ? field : all[Math.min(to, all.length - 1)])?.focus();
			return;
		}
		if (!el.matches('.tk-open') || e.repeat) return;
		const x = store.tasks.find((y) => y.id === el.closest<HTMLElement>('[data-task]')?.dataset.task);
		if (!x || !['x', 'Delete', 'Backspace', '#'].includes(e.key)) return;
		e.preventDefault();
		e.stopPropagation();
		void gone(x, e.key === 'x' ? (y) => store.checkTask(y) : (y) => store.deleteTask(y));
	}

	let menuFor = $state.raw<{ x: Task; at: [number, number] } | null>(null);
	function context(e: MouseEvent, x: Task) {
		// The browser's own, and the one for text.
		if (e.shiftKey || (e.target as HTMLElement).closest('input, textarea, select')) return;
		e.preventDefault();
		window.dispatchEvent(new CustomEvent('petrel:closemenus'));
		const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
		menuFor = { x, at: [e.clientX || r.left + 12, e.clientY || r.bottom] };
	}

	/** Lines pasted become a task each, as in Microsoft To Do. */
	async function pasted(e: ClipboardEvent) {
		const lines = (e.clipboardData?.getData('text/plain') ?? '').split(/\r?\n/).map((l) => l.replace(/^\s*(?:[-*•‣◦–]|\d{1,3}[.)]|\[[ x]?\])\s+(?:\[[ x]?\]\s+)?/i, '').trim().slice(0, 500)).filter(Boolean).slice(0, 50);
		if (lines.length < 2 || title.trim()) return;
		e.preventDefault();
		const had = new Set(store.tasks.map((x) => x.id));
		await store.newTasks(lines.map((l) => {
			const w = takeWhen(l);
			return { title: w?.rest || l, due: w ? utc(ymd(w.date)) : undefined };
		}));
		const made = store.tasks.filter((x) => !had.has(x.id));
		if (made.length) store.notify(t('m.tk.pasted', { n: made.length }), () => store.removeEvent(made[0], '', t('m.tk.unpasted', { n: made.length }), made.slice(1).map((x) => x.id)));
	}
	const grow = (el: HTMLTextAreaElement) => {
		const fit = () => ((el.style.height = 'auto'), (el.style.height = el.scrollHeight + 'px'));
		fit();
		el.addEventListener('input', fit);
		return () => el.removeEventListener('input', fit);
	};
	const reveal = (el: HTMLElement) => el.scrollIntoView({ block: 'nearest' });

	// Conversations dropped here become tasks.
	const ours = (e: DragEvent) => !!e.dataTransfer?.types.includes(DRAG_TYPE);
	function drop(e: DragEvent) {
		over = false;
		if (!ours(e)) return;
		e.preventDefault();
		const ids = JSON.parse(e.dataTransfer!.getData(DRAG_TYPE) || '[]') as string[];
		void store.addTasks(ids);
	}
</script>

{#snippet row(x: Task)}
	{const active = $derived(store.taskOpen === x.id)}
	{const making = $derived(x.id.startsWith('new:'))}
	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<li class={{ done: x.done, active }} inert={making} data-task={x.id} oncontextmenu={(e) => context(e, x)} onpointerdown={(e) => !active && !x.done && carryTask(e, x.title, (at) => ymd(new Date(at)), (due) => dueOn(x, due))}>
		<button class="tk-check" role="checkbox" aria-checked={x.done} aria-label={t('m.tk.done')} onclick={() => store.checkTask(x)}>
			<Icon name={x.done ? 'checkSquare' : 'square'} size={19} />
		</button>
		<div class="tk-main">
			{#if active}
				<textarea class="tk-title" rows="1" value={x.title} aria-label={t('m.tk.name')} maxlength="500" enterkeyhint="done" onchange={(e) => { const v = e.currentTarget.value.replace(/\s+/g, ' ').trim(); if (v) store.saveTask(x, { title: v }); }} onkeydown={(e) => e.key === 'Enter' && !e.isComposing && (e.preventDefault(), e.currentTarget.blur(), toggle(x, true))} {@attach reveal}></textarea>
				<textarea class="tk-note" rows="1" maxlength="10000" placeholder={t('m.tk.note')} aria-label={t('m.tk.note')} value={x.note ?? ''} onchange={(e) => store.saveTask(x, { note: e.currentTarget.value.trim() })} {@attach grow}></textarea>
				<ul class="steps" aria-label={t('m.tk.steps')}>
					{#each store.steps(x) as s (s.id)}
						{const fresh = $derived(s.id.startsWith('new:'))}
						<li class={['step', { done: s.done }]}>
							<button class="tk-check" role="checkbox" aria-checked={s.done} aria-label={t('m.tk.done')} disabled={fresh} onclick={() => store.saveTask(s, { done: !s.done })}><Icon name={s.done ? 'checkSquare' : 'square'} size={16} /></button>
							<input class="tk-title" value={s.title} readonly={fresh} aria-label={t('m.tk.step')} maxlength="500" onchange={(e) => (e.currentTarget.value.trim() ? store.saveTask(s, { title: e.currentTarget.value.trim() }) : (e.currentTarget.value = s.title))} onkeydown={(e) => e.key === 'Enter' && e.currentTarget.blur()} />
							{#if !fresh}<button class="tk-x" onclick={() => store.removeEvent(s, '', t('m.tk.stepDeleted'))} title={t('m.tk.stepDelete')} aria-label={t('m.tk.stepDelete')}><Icon name="x" size={14} /></button>{/if}
						</li>
					{/each}
					<li class="step add">
						<Icon name="plus" size={16} />
						<input class="tk-title" bind:value={step} placeholder={t('m.tk.stepAdd')} aria-label={t('m.tk.stepAdd')} maxlength="500" enterkeyhint="next" onkeydown={(e) => e.key === 'Enter' && !e.isComposing && (e.preventDefault(), addStep(x))} onblur={() => addStep(x)} />
					</li>
				</ul>
				<div class="tk-days">
					{#each [[day(0), 'm.tk.today'], [day(1), 'm.tk.tomorrow'], [nextWeek(), 'm.tk.nextWeek']] as const as [d, label] (label)}
						<button class={['chip', { on: x.due?.slice(0, 10) === d }]} onclick={() => store.saveTask(x, { due: utc(d) })}>{t(label)}</button>
					{/each}
					<input type="date" value={x.due?.slice(0, 10) ?? ''} onchange={(e) => store.saveTask(x, { due: utc(e.currentTarget.value) })} aria-label={t('m.tk.due')} />
					<select value={x.repeat ?? ''} onchange={(e) => store.saveTask(x, { repeat: e.currentTarget.value })} aria-label={t('m.tk.rep.repeat')} data-testid="task-repeat">
						<option value="">{t('m.tk.rep.once')}</option>
						{#each REPEATS as r (r)}<option value={r}>{t(`m.tk.rep.${r}`)}</option>{/each}
						{#if x.repeat === 'custom'}<option value="custom">{t('m.tk.rep.custom')}</option>{/if}
					</select>
					<button class="tb tk-del" onclick={() => store.deleteTask(x)} title={t('m.tk.delete')} aria-label={t('m.tk.delete')}><Icon name="trash" size={16} /></button>
				</div>
				{#if x.message}<div class="tk-foot"><button class="tk-link" onclick={() => show(x)}><Icon name="mail" size={14} />{t('m.tk.open')}</button></div>{/if}
			{:else}
				<button class="tk-open" onclick={(e) => toggle(x, e.detail === 0)}>
					<span class="tk-title">{x.title}</span>
					{#if x.note}<span class="tk-sum">{x.note}</span>{/if}
				</button>
				{const steps = $derived(store.steps(x))}
				{#if x.due || x.message || steps.length}
					<div class="tk-meta">
						{#if x.due}<span class={['tk-due', { late: !x.done && x.due.slice(0, 10) < day(0) }]}><Icon name="calendar" size={13} />{dueText(x.due)}</span>{/if}
						{#if x.repeat}<span class="tk-due" title={t('m.tk.rep.repeat')}><Icon name="repeat" size={13} />{t(`m.tk.rep.${x.repeat as (typeof REPEATS)[number]}`)}</span>{/if}
						{#if steps.length}<span class="tk-due" title={t('m.tk.steps')}><Icon name="checkSquare" size={13} />{t('m.tk.stepsDone', { n: steps.filter((s) => s.done).length, all: steps.length })}</span>{/if}
						{#if x.message}<button class="tk-link" onclick={() => show(x)} title={t('m.tk.open')}><Icon name="mail" size={13} />{t('m.tk.mail')}</button>{/if}
					</div>
				{/if}
			{/if}
		</div>
	</li>
{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<aside
	class={['tasks', { docked, over }]}
	aria-label={t('m.tk.title')}
	data-testid="tasks"
	bind:this={panel}
	onkeydown={keys}
	ondragover={(e) => ours(e) && (e.preventDefault(), (over = true))}
	ondragleave={(e) => !e.currentTarget.contains(e.relatedTarget as Node) && (over = false)}
	ondrop={drop}
>
	<div class="tk-head"><h2>{t('m.tk.title')}</h2><button class="icon-btn" onclick={close} aria-label={t('cal.share.close')}><Icon name="x" /></button></div>
	<form class="tk-new" onsubmit={add}>
		<Icon name="plus" size={18} />
		<input bind:this={field} bind:value={title} onpaste={pasted} oninput={() => !title && (plain = false)} placeholder={t('m.tk.new')} aria-label={t('m.tk.new')} maxlength="500" enterkeyhint="done" />
		{#if found}
			<button type="button" class="tk-when" onclick={() => (plain = true)} title={t('m.tk.noDue')} aria-label={t('m.tk.noDue')}>{dueText(ymd(found.date))}<Icon name="x" size={12} /></button>
		{/if}
	</form>
	<div class="tk-scroll">
		{#each groups as g (g.id)}
			<div class="tk-group" data-due={DUE_OF[g.id]?.()}>
				<h3 class={{ late: g.id === 'overdue' }}>{t(LABELS[g.id])}</h3>
				<ul>{#each g.tasks as x (x.id)}{@render row(x)}{/each}</ul>
			</div>
		{/each}
		{#if !groups.length}
			<div class="tk-none"><Icon name="checkSquare" size={26} /><b>{done.length ? t('m.tk.allDone') : t('m.tk.none')}</b><span class="by-mouse">{t('m.tk.hint')}</span><span class="by-touch">{t('m.tk.hintTouch')}</span></div>
		{/if}
		{#if done.length}
			<button class="tk-more" aria-expanded={doneOpen} onclick={() => (doneOpen = !doneOpen)}>{doneOpen ? '▾' : '▸'} {t('m.tk.doneTitle')} · {done.length}</button>
			{#if doneOpen}<ul>{#each done.slice(0, 100) as x (x.id)}{@render row(x)}{/each}</ul>{/if}
		{/if}
		<p class="tk-lead">{t('m.tk.lead')}</p>
	</div>
</aside>
{#if menuFor}
	{const m = $derived(menuFor)}
	{const due = $derived(m.x.due?.slice(0, 10) ?? '')}
	<PointerMenu
		x={m.at[0]}
		y={m.at[1]}
		testid="task-menu"
		onclose={() => (menuFor = null)}
		items={[
			{ icon: m.x.done ? 'square' : 'checkSquare', label: m.x.done ? t('m.tk.reopen') : t('m.tk.finish'), run: () => store.checkTask(m.x) },
			!!m.x.message && { icon: 'mail', label: t('m.tk.open'), run: () => show(m.x) },
			!m.x.done && 'line',
			!m.x.done && due !== day(0) && { icon: 'calendar', label: t('m.tk.today'), run: () => dueOn(m.x, day(0)) },
			!m.x.done && due !== day(1) && { icon: 'calendar', label: t('m.tk.tomorrow'), run: () => dueOn(m.x, day(1)) },
			!m.x.done && due !== nextWeek() && { icon: 'calendar', label: t('m.tk.nextWeek'), run: () => dueOn(m.x, nextWeek()) },
			!m.x.done && !!due && { icon: 'x', label: t('m.tk.noDue'), run: () => dueOn(m.x, '') },
			'line',
			{ icon: 'trash', label: t('m.tk.delete'), danger: true, run: () => store.deleteTask(m.x) }
		]}
	/>
{/if}

<style>
	.tasks { position: fixed; inset-block: 0; inset-inline-end: 0; z-index: 55; width: min(360px, 100vw); box-sizing: border-box; display: flex; flex-direction: column; min-height: 0; background: var(--surface); color: var(--text); border-inline-start: 1px solid var(--border); box-shadow: 0 0 50px rgb(0 0 0 / .18); padding-bottom: env(safe-area-inset-bottom); }
	@media (max-width: 480px) {
		.tasks { width: 100vw; }
	}
	.tasks.docked { position: static; width: auto; margin: 0 10px 10px 0; border: 1px solid var(--border); border-radius: 16px; box-shadow: none; }
	.tasks.over { outline: 2px dashed var(--accent); outline-offset: -4px; }
	.tk-head { display: flex; align-items: center; padding: 8px 8px 4px 18px; }
	.tk-head h2 { flex: 1; margin: 0; font-size: 17px; font-weight: 650; }
	.tk-new { display: flex; align-items: center; gap: 8px; margin: 4px 14px 8px; padding: 0 8px 0 12px; min-height: 40px; border: 1px solid var(--border); border-radius: 11px; color: var(--text-3); }
	.tk-new:focus-within { border-color: var(--accent); }
	.tk-new input { flex: 1; min-width: 0; border: 0; background: none; outline: none; font: inherit; color: var(--text); }
	.tk-when { display: inline-flex; align-items: center; gap: 4px; flex: none; border: 0; border-radius: 999px; padding: 4px 9px; font: inherit; font-size: 12px; font-weight: 600; background: var(--accent-soft); color: var(--accent-ink); cursor: pointer; }
	.tk-scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 0 8px 16px; }
	.tk-group { padding-top: 12px; border-radius: 11px; }
	h3 { margin: 0 10px 2px; font-size: 12px; font-weight: 650; color: var(--text-3); }
	h3.late { color: var(--danger); }
	ul { list-style: none; margin: 0; padding: 0; }
	li { display: flex; align-items: flex-start; gap: 8px; padding: 8px 10px; border-radius: 11px; }
	li:hover { background: var(--surface-2); }
	li.active { background: var(--surface-2); }
	.tk-check { border: 0; background: none; padding: 0; margin-top: 1px; color: var(--text-3); cursor: pointer; flex: none; display: grid; }
	.tk-check:hover, .done .tk-check { color: var(--accent-ink); }
	.tk-main { flex: 1; min-width: 0; display: grid; gap: 4px; }
	.tk-open { border: 0; background: none; padding: 0; font: inherit; color: var(--text); text-align: start; cursor: pointer; display: grid; gap: 1px; min-width: 0; }
	.tk-title { font: inherit; font-size: 14px; font-weight: 550; line-height: 1.4; overflow-wrap: anywhere; }
	textarea.tk-title { field-sizing: content; resize: none; display: block; max-height: 40vh; }
	input.tk-title, textarea.tk-title { border: 0; background: none; outline: none; padding: 0; color: var(--text); min-width: 0; width: 100%; }
	.done > .tk-main > .tk-title, .done > .tk-main > .tk-open .tk-title, .step.done .tk-title { text-decoration: line-through; color: var(--text-3); font-weight: 450; }
	.tk-sum { font-size: 12.5px; color: var(--text-3); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.tk-note { font: inherit; font-size: 13px; line-height: 1.45; color: var(--text-2); border: 0; background: none; outline: none; resize: none; padding: 0; width: 100%; max-height: 240px; }
	.steps { margin: 2px 0; }
	.step { align-items: center; gap: 8px; padding: 4px 0; border-radius: 0; }
	.step:hover { background: none; }
	.step .tk-title { font-size: 13.5px; font-weight: 450; }
	.step.add { color: var(--text-3); }
	.step .tk-check { margin: 0; }
	.tk-x { flex: none; display: grid; place-items: center; width: 24px; height: 24px; border: 0; border-radius: 6px; background: none; color: var(--text-3); cursor: pointer; opacity: 0; }
	.step:hover .tk-x, .step:focus-within .tk-x { opacity: 1; }
	.tk-x:hover { background: var(--surface-3); color: var(--text); }
	@media (hover: none) { .tk-x { opacity: 1; } }
	.tk-days { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 4px; }
	.chip, .tk-days input, .tk-days select { height: 28px; padding: 0 10px; border: 1px solid var(--border); border-radius: 999px; background: var(--surface); color: var(--text-2); font: inherit; font-size: 12.5px; cursor: pointer; box-sizing: border-box; }
	.tk-days select { field-sizing: content; }
	.tk-del { width: 28px; height: 28px; margin-inline-start: auto; }
	.chip.on { background: var(--accent-soft); color: var(--accent-ink); border-color: transparent; font-weight: 600; }
	.tk-foot { display: flex; align-items: center; justify-content: flex-end; }
	.tk-foot .tk-link { margin-inline-end: auto; font-size: 13px; }
	.tk-meta { display: flex; flex-wrap: wrap; gap: 4px 12px; font-size: 12.5px; color: var(--text-3); }
	.tk-due, .tk-link { display: inline-flex; align-items: center; gap: 4px; }
	.tk-due.late { color: var(--danger); font-weight: 600; }
	.tk-link { border: 0; background: none; padding: 0; font: inherit; color: var(--accent-ink); cursor: pointer; }
	.tk-more { border: 0; background: none; font: inherit; font-size: 13px; font-weight: 600; color: var(--text-2); padding: 14px 10px 6px; cursor: pointer; }
	.tk-none { display: grid; justify-items: center; gap: 4px; padding: 44px 24px 24px; text-align: center; color: var(--text-3); font-size: 13px; }
	.tk-none b { color: var(--text); font-size: 14.5px; }
	.tk-lead { margin: 16px 10px 0; color: var(--text-3); font-size: 12px; line-height: 1.45; }
</style>
