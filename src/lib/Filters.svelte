<script lang="ts">
	import { enhance, t, type MessageKey } from '@ternkit/tern';
	import { Alert, Button } from '@ternkit/tern/ui';
	import { keywordOf } from './mail/util';

	type Condition = { field: string; op: string; value: string };
	type Action = { type: string; value: string };
	type Rule = { id: string; name: string; enabled: boolean; any: boolean; if: Condition[]; then: Action[] };
	type Folder = { path: string; name: string; role: string };

	// startFrom opens a new filter for that sender, as "Filter messages like
	// these" in the reading pane asks.
	let { rules, folders, labels, account, message, saved, startFrom }: { rules: Rule[]; folders: Folder[]; labels: string[]; account: number; message?: string; saved: boolean; startFrom?: string } = $props();

	const FIELDS = ['from', 'to', 'subject', 'body', 'list', 'size', 'header'];
	const TEXT_OPS = ['contains', 'notContains', 'is', 'matches'];
	const ACTIONS = ['move', 'copy', 'label', 'read', 'star', 'forward', 'delete', 'stop'];
	const needsValue = (a: string) => ['move', 'copy', 'label', 'forward'].includes(a);

	let list = $state<Rule[]>([]);
	let editing = $state<Rule | null>(null);
	let editIndex = $state(-1);
	let form = $state<HTMLFormElement>();
	let json = $state('');
	let busy = $state(false);
	$effect.pre(() => {
		list = structuredClone($state.snapshot(rules) as Rule[]);
	});

	// What an action begins with: a folder or label of one's own.
	const folderFirst = () => folders.find((f) => !f.role)?.path ?? folders.find((f) => f.role === 'archive')?.path ?? folders[0]?.path ?? '';
	const labelFirst = () => (labels[0] ? keywordOf(labels[0]) : '');
	const labelName = (k: string) => labels.find((l) => keywordOf(l) === keywordOf(k)) ?? k;
	function setType(a: Action, type: string) {
		const folder = (x: string) => x === 'move' || x === 'copy';
		if (!(folder(type) && folder(a.type))) a.value = folder(type) ? folderFirst() : type === 'label' ? labelFirst() : '';
		a.type = type;
	}

	const blank = (): Rule => ({ id: '', name: '', enabled: true, any: false, if: [{ field: 'from', op: 'contains', value: '' }], then: [{ type: 'move', value: folderFirst() }] });

	function save(next: Rule[]) {
		busy = true;
		json = JSON.stringify(next);
		requestAnimationFrame(() => form?.requestSubmit());
	}

	function fieldOf(c: Condition) {
		return c.field.startsWith('header:') ? 'header' : c.field;
	}
	function setField(c: Condition, f: string) {
		c.field = f === 'header' ? 'header:' : f;
		if (f === 'size') ((c.op = 'over'), (c.value = '1000'));
		else if (!TEXT_OPS.includes(c.op)) c.op = 'contains';
	}

	function summary(r: Rule): string {
		const cond = r.if
			.map((c) => {
				const field = fieldOf(c) === 'header' ? c.field.slice(7) : t(`acc.f.field.${fieldOf(c)}` as MessageKey);
				return `${field} ${t(`acc.f.op.${c.op}` as MessageKey)} ${c.field === 'size' ? c.value + ' KB' : '“' + c.value + '”'}`;
			})
			.join(r.any ? ` ${t('acc.f.or')} ` : ` ${t('acc.f.and')} `);
		const act = r.then
			.map((a) => {
				const f = folders.find((f) => f.path === a.value);
				const name = f ? (f.role ? t(`m.${f.role}` as MessageKey) : f.path) : a.value;
				return t(`acc.f.do.${a.type}` as MessageKey) + (needsValue(a.type) ? ` ${a.type === 'move' || a.type === 'copy' ? name : a.type === 'label' ? labelName(a.value) : a.value}` : '');
			})
			.join(', ');
		return `${cond} → ${act}`;
	}

	let editor = $state<HTMLElement>();
	let started = false;
	$effect(() => {
		if (!startFrom || started) return;
		started = true;
		editIndex = -1;
		editing = { ...blank(), name: startFrom, if: [{ field: 'from', op: 'contains', value: startFrom }] };
		requestAnimationFrame(() => editor?.scrollIntoView({ block: 'center' }));
	});

	function edit(i: number) {
		editIndex = i;
		alsoRun = false;
		ran = null;
		editing = i < 0 ? blank() : structuredClone($state.snapshot(list[i]) as Rule);
	}

	function done() {
		if (!editing) return;
		const r = { ...editing, name: editing.name.trim() || t('acc.f.untitled') };
		const next = editIndex < 0 ? [...list, r] : list.map((x, i) => (i === editIndex ? r : x));
		runNext = alsoRun && canRun(r) ? (editIndex < 0 ? list.length : editIndex) : -1;
		editing = null;
		save(next);
	}

	// Outlook's "Run rules now": a filter on what's in the inbox already.
	// The server can test only sender, recipients and subject there.
	const canRun = (r: Rule) => r.if.every((c) => ['from', 'to', 'subject'].includes(c.field));
	/** Also on what is in the inbox, as Gmail asks: once it's saved. */
	let alsoRun = $state(false);
	let runNext = -1;
	let running = $state(-1);
	let ran = $state<{ ok: boolean; text: string } | null>(null);
	async function runNow(i: number) {
		running = i;
		ran = null;
		const r = list[i];
		try {
			const res = await fetch('/api/mail/rules', {
				method: 'POST',
				headers: { accept: 'application/json', 'content-type': 'application/json' },
				body: JSON.stringify({ account, rule: $state.snapshot(r), applyOnly: true })
			});
			const body = await res.json().catch(() => ({}));
			ran = res.ok ? { ok: true, text: body.applied ? t('acc.f.ran', { name: r.name, n: body.applied }) : t('acc.f.ranNone', { name: r.name }) } : { ok: false, text: body.message || res.statusText };
		} catch (e) {
			ran = { ok: false, text: (e as Error).message };
		} finally {
			running = -1;
		}
	}

	// The last one removed, to put it back where it was.
	let removed = $state<{ rule: Rule; index: number } | null>(null);
	function remove(i: number) {
		removed = { rule: $state.snapshot(list[i]) as Rule, index: i };
		save(list.filter((_, j) => j !== i));
	}
	function restore() {
		if (!removed) return;
		save(list.toSpliced(removed.index, 0, removed.rule));
		removed = null;
	}

	function move(i: number, d: number) {
		const next = [...list];
		[next[i], next[i + d]] = [next[i + d], next[i]];
		save(next);
	}
</script>

<form
	bind:this={form}
	method="POST"
	action="?/filters"
	{@attach enhance(() => {
		busy = true;
		return async ({ update }) => {
			await update({ reset: false });
			busy = false;
			if (runNext >= 0 && !message) void runNow(runNext);
			runNext = -1;
		};
	})}
>
	<input type="hidden" name="rules" value={json} />
</form>

{#if message}<Alert tone="danger" live>{message}</Alert>{/if}
{#if removed && !busy && !message}
	<p class="gone" role="status">{t('acc.f.removed', { name: removed.rule.name })} <button type="button" class="add" onclick={restore}>{t('m.undo')}</button></p>
{:else if saved}<Alert tone="success" live>{t('acc.f.saved')}</Alert>{/if}
{#if ran}<Alert tone={ran.ok ? 'success' : 'danger'} live>{ran.text}</Alert>{/if}

{#if list.length}
	<ol class="rules">
		{#each list as r, i (r.id || i)}
			<li class={{ off: !r.enabled }}>
				<button
					type="button"
					class={['switch', { on: r.enabled }]}
					role="switch"
					aria-checked={r.enabled}
					aria-label={t('acc.f.enabled', { name: r.name })}
					disabled={busy}
					onclick={() => save(list.map((x, j) => (j === i ? { ...x, enabled: !x.enabled } : x)))}
				></button>
				<div class="what">
					<b>{r.name}</b>
					<span>{summary(r)}</span>
				</div>
				<div class="tools">
					<button type="button" class="icon" disabled={i === 0 || busy} onclick={() => move(i, -1)} aria-label={t('acc.f.up')}>↑</button>
					<button type="button" class="icon" disabled={i === list.length - 1 || busy} onclick={() => move(i, 1)} aria-label={t('acc.f.down')}>↓</button>
					{#if canRun(r)}
						<Button size="sm" variant="ghost" disabled={busy || running >= 0} onclick={() => runNow(i)} title={t('acc.f.runHint')} data-testid="run-rule">{running === i ? t('acc.f.running') : t('acc.f.run')}</Button>
					{/if}
					<Button size="sm" variant="ghost" onclick={() => edit(i)}>{t('acc.f.edit')}</Button>
					<Button size="sm" variant="ghost" disabled={busy} onclick={() => remove(i)}>{t('acc.box.remove')}</Button>
				</div>
			</li>
		{/each}
	</ol>
{:else if !editing}
	<p class="muted">{t('acc.f.none')}</p>
{/if}

{#if editing}
	<div class="editor" bind:this={editor}>
		<label class="name">{t('acc.f.name')}<input bind:value={editing.name} placeholder={t('acc.f.namePlaceholder')} /></label>

		<div class="when">
			<span>{t('acc.f.when')}</span>
			<select bind:value={editing.any} aria-label={t('acc.f.match')}>
				<option value={false}>{t('acc.f.all')}</option>
				<option value={true}>{t('acc.f.any')}</option>
			</select>
		</div>
		{#each editing.if as c, i (i)}
			<div class="line">
				<select value={fieldOf(c)} onchange={(e) => setField(c, e.currentTarget.value)} aria-label={t('acc.f.fieldLabel')}>
					{#each FIELDS as f (f)}<option value={f}>{t(`acc.f.field.${f}` as MessageKey)}</option>{/each}
				</select>
				{#if fieldOf(c) === 'header'}
					<input class="hdr" value={c.field.slice(7)} oninput={(e) => (c.field = 'header:' + e.currentTarget.value)} placeholder="X-Spam-Flag" aria-label={t('acc.f.header')} />
				{/if}
				<select bind:value={c.op} aria-label={t('acc.f.opLabel')}>
					{#each c.field === 'size' ? ['over', 'under'] : TEXT_OPS as o (o)}<option value={o}>{t(`acc.f.op.${o}` as MessageKey)}</option>{/each}
				</select>
				<input bind:value={c.value} type={c.field === 'size' ? 'number' : 'text'} min="1" aria-label={t('acc.f.value')} />
				{#if c.field === 'size'}<span class="unit">KB</span>{/if}
				<button type="button" class="icon" disabled={editing.if.length === 1} onclick={() => editing && (editing.if = editing.if.filter((_, j) => j !== i))} aria-label={t('acc.box.remove')}>×</button>
			</div>
		{/each}
		<button type="button" class="add" onclick={() => editing?.if.push({ field: 'subject', op: 'contains', value: '' })}>+ {t('acc.f.addCondition')}</button>

		<div class="when"><span>{t('acc.f.then')}</span></div>
		{#each editing.then as a, i (i)}
			<div class="line">
				<select value={a.type} onchange={(e) => setType(a, e.currentTarget.value)} aria-label={t('acc.f.actionLabel')}>
					{#each ACTIONS as x (x)}<option value={x}>{t(`acc.f.do.${x}` as MessageKey)}</option>{/each}
				</select>
				{#if a.type === 'move' || a.type === 'copy'}
					<select bind:value={a.value} aria-label={t('acc.f.folder')}>
						{#each folders as f (f.path)}<option value={f.path}>{f.role ? t(`m.${f.role}` as MessageKey) : f.path}</option>{/each}
					</select>
				{:else if a.type === 'label' && labels.length}
					<select value={keywordOf(a.value)} onchange={(e) => (a.value = e.currentTarget.value)} aria-label={t('acc.f.do.label')}>
						{#if !labels.some((l) => keywordOf(l) === keywordOf(a.value))}<option value={keywordOf(a.value)}>{a.value}</option>{/if}
						{#each labels as l (l)}<option value={keywordOf(l)}>{l}</option>{/each}
					</select>
				{:else if a.type === 'label'}
					<input bind:value={a.value} placeholder={t('acc.f.labelPlaceholder')} aria-label={t('acc.f.do.label')} />
				{:else if a.type === 'forward'}
					<input bind:value={a.value} type="email" placeholder="name@example.com" aria-label={t('acc.f.do.forward')} />
				{/if}
				<button type="button" class="icon" disabled={editing.then.length === 1} onclick={() => editing && (editing.then = editing.then.filter((_, j) => j !== i))} aria-label={t('acc.box.remove')}>×</button>
			</div>
		{/each}
		<button type="button" class="add" onclick={() => editing?.then.push({ type: 'label', value: labelFirst() })}>+ {t('acc.f.addAction')}</button>

		{#if canRun(editing) && editing.enabled}<label class="also"><input type="checkbox" bind:checked={alsoRun} />{t('acc.f.also')}</label>{/if}
		<div class="fields">
			<Button size="sm" disabled={busy} onclick={done}>{t('acc.settings.save')}</Button>
			<Button size="sm" variant="ghost" onclick={() => (editing = null)}>{t('acc.box.cancel')}</Button>
		</div>
	</div>
{:else}
	<div><Button variant="secondary" size="sm" onclick={() => edit(-1)}>{t('acc.f.new')}</Button></div>
{/if}

<style>
	.rules {
		list-style: none;
		margin: 0 0 0.75rem;
		padding: 0;
		display: grid;
	}
	.rules li {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.6rem 0;
		border-bottom: 1px solid var(--tern-border);
		flex-wrap: wrap;
	}
	.rules li.off .what {
		opacity: 0.55;
	}
	.what {
		flex: 1 1 14rem;
		min-width: 0;
		display: grid;
	}
	.what span {
		color: var(--tern-muted);
		font-size: 0.85rem;
		overflow-wrap: anywhere;
	}
	.tools {
		display: flex;
		align-items: center;
		gap: 2px;
	}
	.icon {
		border: 0;
		background: none;
		color: inherit;
		width: 28px;
		height: 28px;
		border-radius: 6px;
		cursor: pointer;
	}
	.icon:disabled {
		opacity: 0.3;
		cursor: default;
	}
	.switch {
		width: 34px;
		height: 20px;
		border-radius: 999px;
		border: 0;
		background: var(--tern-border-strong);
		position: relative;
		cursor: pointer;
		flex: none;
	}
	.switch::after {
		content: '';
		position: absolute;
		top: 3px;
		inset-inline-start: 3px;
		width: 14px;
		height: 14px;
		border-radius: 50%;
		background: white;
		transition: transform 0.15s;
	}
	.switch.on {
		background: var(--tern-accent);
	}
	.switch.on::after {
		transform: translateX(14px);
	}
	:global([dir='rtl']) .switch.on::after {
		transform: translateX(-14px);
	}
	.editor {
		display: grid;
		gap: 0.6rem;
		padding: 1rem;
		border: 1px solid var(--tern-border);
		border-radius: var(--tern-radius, 8px);
		max-width: 44rem;
	}
	.name {
		display: grid;
		gap: 0.375rem;
		font-weight: 550;
		font-size: 0.9rem;
	}
	.when {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 600;
		font-size: 0.9rem;
		margin-top: 0.4rem;
	}
	.line {
		display: flex;
		gap: 0.4rem;
		align-items: center;
		flex-wrap: wrap;
	}
	.line input:not(.hdr) {
		flex: 1;
		min-width: 8rem;
	}
	.hdr {
		width: 9rem;
	}
	input,
	select {
		font: inherit;
		font-weight: 400;
		height: 2.25rem;
		padding-inline: 0.6rem;
		border-radius: var(--tern-radius-sm, 8px);
		border: 1px solid var(--tern-border-strong);
		background: var(--tern-surface);
		color: var(--tern-fg);
	}
	.also {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-size: 0.9rem;
		margin-top: 0.4rem;
	}
	.also input {
		width: 1rem;
		height: 1rem;
		accent-color: var(--tern-accent);
	}
	.unit {
		color: var(--tern-muted);
		font-size: 0.85rem;
	}
	.add {
		justify-self: start;
		border: 0;
		background: none;
		color: var(--tern-accent);
		font: inherit;
		font-size: 0.875rem;
		font-weight: 600;
		cursor: pointer;
		padding: 0;
	}
	.fields {
		display: flex;
		gap: 0.5rem;
		margin-top: 0.4rem;
	}
	.gone {
		display: flex;
		gap: 0.75rem;
		margin: 0 0 0.75rem;
		padding: 0.6rem 0.9rem;
		border-radius: var(--tern-radius-sm, 8px);
		background: var(--tern-muted-bg, rgb(128 128 128 / 0.12));
		font-size: 0.9rem;
	}
	.muted {
		color: var(--tern-muted);
		margin: 0 0 0.75rem;
	}
</style>
