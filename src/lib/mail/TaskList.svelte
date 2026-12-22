<script lang="ts">
	// Tasks: to-dos in the user's calendars (VTODO), made from messages or
	// typed in, open ones first. keel's calendar keeps them, so its apps
	// and any CalDAV client show the same list.
	import { goto, t } from '@ternkit/tern';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { Task } from './types';

	let { store }: { store: MailStore } = $props();
	let title = $state('');
	const close = () => (store.ui.tasks = false);
	$effect(() => {
		void store.loadTasks();
	});
	const open = $derived(store.tasks.filter((x) => !x.done));
	const done = $derived(store.tasks.filter((x) => x.done));
	const today = () => new Date().toISOString().slice(0, 10);
	const dueText = (d: string) => {
		const day = d.slice(0, 10);
		if (day === today()) return t('m.tk.today');
		return new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(new Date(d));
	};
	const overdue = (x: Task) => !!x.due && !x.done && x.due.slice(0, 10) < today();
	async function show(x: Task) {
		if (!x.message) return;
		close();
		await goto(`/mail?open=${encodeURIComponent(x.message)}`);
		store.fromURL(new URL(location.href));
	}
	async function add(e: SubmitEvent) {
		e.preventDefault();
		const v = title;
		title = '';
		await store.newTask(v);
	}
</script>

{#snippet row(x: Task)}
	<li class:done={x.done}>
		<button class="tk-check" role="checkbox" aria-checked={x.done} aria-label={t('m.tk.done')} onclick={() => store.saveTask(x, { done: !x.done })}>
			<Icon name={x.done ? 'checkSquare' : 'square'} size={20} />
		</button>
		<div class="tk-main">
			<input class="tk-title" value={x.title} aria-label={t('m.tk.title')} onchange={(e) => e.currentTarget.value.trim() && store.saveTask(x, { title: e.currentTarget.value.trim() })} />
			<div class="tk-meta">
				<label class="tk-due" class:late={overdue(x)}>
					<Icon name="calendar" size={13} />
					<span>{x.due ? (overdue(x) ? t('m.tk.overdue') + ' · ' : '') + dueText(x.due) : t('m.tk.due')}</span>
					<input type="date" value={x.due?.slice(0, 10) ?? ''} onchange={(e) => store.saveTask(x, { due: e.currentTarget.value ? e.currentTarget.value + 'T00:00:00Z' : undefined })} aria-label={t('m.tk.due')} />
				</label>
				{#if x.message}<button class="tk-link" onclick={() => show(x)}><Icon name="mail" size={13} />{t('m.tk.open')}</button>{/if}
			</div>
		</div>
		<button class="icon-btn tk-del" onclick={() => store.deleteTask(x)} title={t('m.tk.delete')} aria-label={t('m.tk.delete')}><Icon name="trash" size={16} /></button>
	</li>
{/snippet}

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()} onkeydown={(e) => e.key === 'Escape' && close()}>
	<div class="help tasks" role="dialog" aria-modal="true" aria-label={t('m.tk.title')} data-testid="tasks">
		<div class="help-head"><h2>{t('m.tk.title')}</h2><button class="icon-btn" onclick={close} aria-label={t('cal.share.close')}><Icon name="x" /></button></div>
		<p class="tk-lead">{t('m.tk.lead')}</p>
		<form class="tk-new" onsubmit={add}>
			<Icon name="plus" size={18} />
			<input bind:value={title} placeholder={t('m.tk.new')} aria-label={t('m.tk.new')} maxlength="500" />
		</form>
		<ul class="tk-list">
			{#each open as x (x.id)}{@render row(x)}{/each}
		</ul>
		{#if done.length}
			<h3 class="tk-sub">{t('m.tk.doneTitle')} · {done.length}</h3>
			<ul class="tk-list">
				{#each done as x (x.id)}{@render row(x)}{/each}
			</ul>
		{/if}
		{#if !store.tasks.length}<p class="tk-lead">{t('m.tk.none')}</p>{/if}
	</div>
</div>

<style>
	.tasks {
		width: min(560px, 100%);
		max-height: min(86vh, 720px);
		display: flex;
		flex-direction: column;
	}
	.tk-lead {
		margin: 0;
		padding: 12px 22px 4px;
		color: var(--text-3);
		font-size: 13px;
	}
	.tk-new {
		display: flex;
		align-items: center;
		gap: 8px;
		margin: 10px 22px 4px;
		padding: 8px 12px;
		border: 1px solid var(--border);
		border-radius: 10px;
		color: var(--text-3);
	}
	.tk-new input {
		flex: 1;
		border: 0;
		background: none;
		outline: none;
		font: inherit;
		color: var(--text);
	}
	.tk-list {
		list-style: none;
		margin: 0;
		padding: 4px 22px 8px;
		overflow-y: auto;
	}
	.tk-list li {
		display: flex;
		align-items: flex-start;
		gap: 10px;
		padding: 10px 0;
		border-top: 1px solid var(--border);
	}
	.tk-list li:first-child {
		border-top: 0;
	}
	.tk-check {
		border: 0;
		background: none;
		padding: 2px 0 0;
		color: var(--accent);
		cursor: pointer;
	}
	.tk-main {
		flex: 1;
		min-width: 0;
		display: grid;
		gap: 3px;
	}
	.tk-title {
		border: 0;
		background: none;
		font: inherit;
		font-weight: 600;
		color: var(--text);
		padding: 2px 0;
		outline: none;
		min-width: 0;
	}
	.done .tk-title {
		text-decoration: line-through;
		color: var(--text-3);
		font-weight: 500;
	}
	.tk-meta {
		display: flex;
		flex-wrap: wrap;
		gap: 12px;
		font-size: 12.5px;
		color: var(--text-3);
	}
	.tk-due {
		position: relative;
		display: inline-flex;
		align-items: center;
		gap: 4px;
		cursor: pointer;
	}
	.tk-due input {
		position: absolute;
		inset: 0;
		opacity: 0;
		cursor: pointer;
	}
	.tk-due.late {
		color: var(--danger);
		font-weight: 600;
	}
	.tk-link {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		border: 0;
		background: none;
		padding: 0;
		font: inherit;
		color: var(--accent);
		cursor: pointer;
	}
	.tk-del {
		opacity: 0.6;
	}
	.tk-sub {
		margin: 6px 22px 0;
		font-size: 12px;
		font-weight: 600;
		color: var(--text-3);
		text-transform: uppercase;
		letter-spacing: 0.04em;
	}
</style>
