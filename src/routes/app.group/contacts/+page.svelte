<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { enhance, goto, t } from '@ternkit/tern';
	import { Alert, Avatar, Button, Card, Empty } from '@ternkit/tern/ui';
	import type { PageProps } from './$types';

	type Contact = { email: string; name: string; phone: string; company: string; notes: string; groups: string[]; saved: boolean; uses: number };
	type Member = { name: string; email: string };

	let { data, form }: PageProps = $props();
	const f = $derived(form as { done?: string; n?: number; message?: string; errors?: Record<string, string> } | null);
	let editing = $state<Contact | null>(null);
	let tab = $state<'saved' | 'learned'>('saved');
	let q = $state('');
	let timer: ReturnType<typeof setTimeout>;
	let importForm = $state<HTMLFormElement>();
	$effect.pre(() => {
		q = data.q;
	});
	const list = $derived(tab === 'saved' ? data.saved : data.learned);
	const blank = (): Contact => ({ email: '', name: '', phone: '', company: '', notes: '', groups: [], saved: true, uses: 0 });
	const groups = $derived((data.groups ?? []) as { name: string; members: Member[] }[]);
	const addr = (m: Member) => (m.name ? `${m.name.replace(/[",<>]/g, '')} <${m.email}>` : m.email);
	const writeTo = (members: Member[]) => '/mail?to=' + encodeURIComponent(members.map(addr).join(', '));

	function search(v: string) {
		q = v;
		clearTimeout(timer);
		timer = setTimeout(() => goto(v ? `?q=${encodeURIComponent(v)}` : '?', { replaceState: true, keepFocus: true, noScroll: true }), 250);
	}
</script>

<svelte:head><title>{t('acc.c.title')} · {brand.name}</title></svelte:head>

<div class="top">
	<div>
		<h1>{t('acc.c.title')}</h1>
		<p class="lead">{t('acc.c.lead')}</p>
	</div>
	<div class="tools">
		<Button variant="secondary" href="/api/contacts/export" download="contacts.vcf">{t('acc.c.export')}</Button>
		<form bind:this={importForm} method="POST" action="?/import" enctype="multipart/form-data" {@attach enhance}>
			<label class="file">
				{t('acc.c.import')}
				<input type="file" name="file" accept=".vcf,text/vcard,text/x-vcard" onchange={() => importForm?.requestSubmit()} />
			</label>
		</form>
		<Button onclick={() => (editing = blank())}>{t('acc.c.add')}</Button>
	</div>
</div>

{#if f?.done === 'imported'}<Alert tone="success" live>{t('acc.c.imported', { n: f.n ?? 0 })}</Alert>{/if}
{#if f?.message && !editing}<Alert tone="danger" live>{f.message}</Alert>{/if}

{#if editing}
	<Card title={editing.email ? t('acc.c.edit') : t('acc.c.add')} level={2}>
		<form
			class="grid"
			method="POST"
			action="?/save"
			{@attach enhance(() =>
				async ({ update, result }) => {
					await update({ reset: false });
					if (result.type === 'success') editing = null;
				})}
		>
			<input type="hidden" name="was" value={editing.saved ? editing.email : ''} />
			<div class="two">
				<label>{t('acc.box.name')}<input name="name" value={editing.name} autocomplete="off" /></label>
				<label>{t('acc.box.email')}<input name="email" type="email" value={editing.email} required spellcheck="false" /></label>
			</div>
			{#if f?.errors?.email}<span class="err">{f.errors.email}</span>{/if}
			<div class="two">
				<label>{t('acc.c.phone')}<input name="phone" type="tel" value={editing.phone} /></label>
				<label>{t('acc.c.company')}<input name="company" value={editing.company} /></label>
			</div>
			<label>{t('acc.c.groups')}<input name="groups" value={(editing.groups ?? []).join(', ')} list="contact-groups" autocomplete="off" placeholder={t('acc.c.groupsHint')} /></label>
			<datalist id="contact-groups">{#each groups as g (g.name)}<option value={g.name}></option>{/each}</datalist>
			<label>{t('acc.c.notes')}<textarea name="notes" rows="3">{editing.notes}</textarea></label>
			<div class="row">
				<Button type="submit" size="sm">{t('acc.settings.save')}</Button>
				<Button size="sm" variant="ghost" onclick={() => (editing = null)}>{t('acc.box.cancel')}</Button>
			</div>
		</form>
	</Card>
{/if}

<div class="bar">
	<div class="tabs" role="tablist">
		<button role="tab" aria-selected={tab === 'saved'} class={{ on: tab === 'saved' }} onclick={() => (tab = 'saved')}>{t('acc.c.saved')} <span>{data.saved.length}</span></button>
		<button role="tab" aria-selected={tab === 'learned'} class={{ on: tab === 'learned' }} onclick={() => (tab = 'learned')}>{t('acc.c.learned')} <span>{data.learned.length}</span></button>
	</div>
	<input class="search" type="search" value={q} oninput={(e) => search(e.currentTarget.value)} placeholder={t('acc.c.search')} aria-label={t('acc.c.search')} />
</div>
{#if tab === 'learned'}<p class="hint">{t('acc.c.learnedHint')}</p>{/if}
{#if tab === 'saved' && groups.length}
	<div class="groups" aria-label={t('acc.c.groups')}>
		{#each groups as g (g.name)}
			<span class={['group', { on: q.toLowerCase() === g.name.toLowerCase() }]}>
				<button onclick={() => search(q.toLowerCase() === g.name.toLowerCase() ? '' : g.name)}>{g.name} <span>{g.members.length}</span></button>
				<a href={writeTo(g.members)} title={t('acc.c.writeGroup', { x: g.name })} aria-label={t('acc.c.writeGroup', { x: g.name })}><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2" /><path d="m3 7 9 6 9-6" /></svg></a>
			</span>
		{/each}
	</div>
{/if}

{#if list.length}
	<ul class="people">
		{#each list as c (c.email)}
			<li>
				<Avatar name={c.name || c.email} size="2.25rem" />
				<div class="who">
					<b>{c.name || c.email}</b>
					<span>{c.name ? c.email : ''}{c.company ? (c.name ? ' · ' : '') + c.company : ''}{c.phone ? ' · ' + c.phone : ''}</span>
					{#if c.groups?.length}<span class="tags">{#each c.groups as g (g)}<i>{g}</i>{/each}</span>{/if}
				</div>
				<div class="acts">
					<Button size="sm" variant="ghost" href="/mail?to={encodeURIComponent(c.name ? `${c.name} <${c.email}>` : c.email)}">{t('acc.c.write')}</Button>
					<Button size="sm" variant="ghost" onclick={() => (editing = { ...c })}>{c.saved ? t('acc.f.edit') : t('acc.c.keep')}</Button>
					<form method="POST" action="?/remove" {@attach enhance}>
						<input type="hidden" name="email" value={c.email} />
						<Button type="submit" size="sm" variant="ghost">{t('acc.box.remove')}</Button>
					</form>
				</div>
			</li>
		{/each}
	</ul>
{:else if !data.directory?.length}
	<div class="none"><Empty title={q ? t('acc.c.noMatch') : t('acc.c.noneTitle')} description={q ? '' : tab === 'saved' ? t('acc.c.none') : t('acc.c.noneLearned')} level={2} /></div>
{/if}

{#if data.directory?.length}
	<h3 class="dir">{t('acc.c.directory')}</h3>
	<ul class="people">
		{#each data.directory as c (c.email)}
			<li>
				<Avatar name={c.name || c.email} size="2.25rem" />
				<div class="who">
					<b>{c.name || c.email}</b>
					<span>{c.name ? c.email : ''}</span>
				</div>
				<div class="acts">
					<Button size="sm" variant="ghost" href="/mail?to={encodeURIComponent(c.name ? `${c.name} <${c.email}>` : c.email)}">{t('acc.c.write')}</Button>
					<Button size="sm" variant="ghost" onclick={() => (editing = { email: c.email, name: c.name ?? '', phone: '', company: '', notes: '', groups: [], saved: false, uses: 0 })}>{t('acc.c.keep')}</Button>
				</div>
			</li>
		{/each}
	</ul>
{/if}

<style>
	.dir { margin: 1.5rem 0 0.25rem; font-size: 0.8125rem; font-weight: 600; color: var(--tern-muted); text-transform: none; }
	.top { display: flex; justify-content: space-between; align-items: flex-start; gap: 1rem; flex-wrap: wrap; }
	.tools { display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap; }
	.file { position: relative; box-sizing: border-box; display: inline-flex; align-items: center; height: var(--tern-control-height); padding-inline: 1rem; border-radius: var(--tern-radius-sm, 8px); border: 1px solid var(--tern-border-strong); background: var(--tern-surface); box-shadow: var(--tern-shadow); font-size: var(--tern-control-font, 0.875rem); font-weight: 550; line-height: 1; cursor: pointer; }
	.file:hover { background: var(--tern-surface-2); }
	.file:focus-within { outline: 2px solid var(--tern-ring); outline-offset: 2px; }
	.file input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
	.bar { display: flex; justify-content: space-between; align-items: center; gap: 1rem; margin: 1.25rem 0 0.5rem; flex-wrap: wrap; }
	.tabs { display: flex; gap: 0.25rem; }
	.tabs button { border: 0; background: none; color: var(--tern-muted); font: inherit; font-weight: 600; padding: 0.4rem 0.75rem; border-radius: 999px; cursor: pointer; }
	.tabs button.on { background: var(--tern-accent-soft, rgb(59 108 246 / 0.15)); color: var(--tern-fg); }
	.tabs span { font-weight: 400; opacity: 0.7; margin-inline-start: 0.25rem; }
	.search { width: min(20rem, 100%); }
	.people { list-style: none; margin: 0; padding: 0; }
	.people li { display: flex; align-items: center; gap: 0.75rem; padding: 0.6rem 0; border-bottom: 1px solid var(--tern-border); }
	.who { flex: 1; min-width: 0; display: grid; }
	.who span { color: var(--tern-muted); font-size: 0.875rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.acts { display: flex; gap: 2px; align-items: center; }
	.groups { display: flex; flex-wrap: wrap; gap: 0.375rem; margin: 0 0 0.5rem; }
	.group { display: inline-flex; align-items: stretch; border: 1px solid var(--tern-border-strong); border-radius: 999px; overflow: hidden; font-size: 0.8125rem; }
	.group.on { background: var(--tern-accent-soft, rgb(59 108 246 / 0.15)); border-color: transparent; }
	.group button, .group a { border: 0; background: none; color: var(--tern-fg); font: inherit; padding: 0.3rem 0.65rem; cursor: pointer; text-decoration: none; display: inline-flex; align-items: center; gap: 0.3rem; }
	.group a { border-inline-start: 1px solid var(--tern-border); padding-inline: 0.55rem; color: var(--tern-muted); }
	.group button:hover, .group a:hover { background: var(--tern-surface-2); }
	.group button span { color: var(--tern-muted); }
	.who .tags { display: flex; gap: 0.25rem; flex-wrap: wrap; white-space: normal; }
	.tags i { font-style: normal; font-size: 0.75rem; padding: 0.05rem 0.45rem; border-radius: 999px; background: var(--tern-surface-2); color: var(--tern-muted); }
	.none { margin-top: 1rem; }
	.hint { color: var(--tern-muted); }
	.hint { font-size: 0.875rem; margin: 0 0 0.5rem; }
	.grid { display: grid; gap: 0.875rem; max-width: 40rem; }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 0.75rem; }
	label { display: grid; gap: 0.375rem; font-weight: 550; font-size: 0.9rem; }
	.err { color: var(--tern-danger); font-size: 0.85rem; margin-top: -0.5rem; }
	input:not([type='file']), textarea {
		font: inherit; font-weight: 400; height: 2.5rem; padding-inline: 0.75rem; border-radius: var(--tern-radius-sm, 8px);
		border: 1px solid var(--tern-border-strong); background: var(--tern-surface); color: var(--tern-fg);
	}
	textarea { height: auto; padding-block: 0.6rem; resize: vertical; }
	.row { display: flex; gap: 0.5rem; }
	@media (max-width: 640px) { .two { grid-template-columns: 1fr; } .acts { flex-wrap: wrap; justify-content: flex-end; } }
</style>
