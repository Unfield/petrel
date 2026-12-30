<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { enhance, page, t } from '@ternkit/tern';
	import { Alert, Badge, Button, Card } from '@ternkit/tern/ui';
	import SignatureEditor from '$lib/SignatureEditor.svelte';
	import Filters from '$lib/Filters.svelte';
	import Signatures from '$lib/Signatures.svelte';
	import type { PageProps } from './$types';

	let { data, form }: PageProps = $props();
	const f = $derived(form as { done?: string; id?: number; message?: string; errors?: Record<string, string> } | null);
	// Which identity's form the last answer is about.
	let editing = $state<number>(-1);
	let adding = $state(false);
	// What each address puts under replies, while its form is changed.
	let replyUse = $state<Record<number, string>>({});
	let vacationOn = $state(false);
	$effect.pre(() => {
		vacationOn = data.filters.vacation.enabled;
	});
	// A refused save of the filters echoes the rules back.
	const filtersError = $derived(f && !f.done && (form as { values?: { rules?: string } } | null)?.values?.rules !== undefined ? f.message : undefined);
	const today = new Date().toISOString().slice(0, 10);
	// ?filter=<sender> comes from "Filter messages like these" in the mail.
	const filterFrom = $derived(page.url.searchParams.get('filter') ?? undefined);
	const shared = $derived(data.account.shared);
	const sendLabel = (s: string) => (s === 'as' ? t('acc.sh.as') : s === 'behalf' ? t('acc.sh.behalf') : t('acc.sh.none'));
</script>

<svelte:head><title>{data.account.email} · {brand.name}</title></svelte:head>

<p class="back"><a href="/settings/mailboxes">← {t('acc.mb.title')}</a></p>
<h1><span class="dot" style:background={data.account.color}></span>{data.account.displayName || data.account.email}</h1>
<p class="lead">{t('acc.box.lead', { email: data.account.email })}</p>

{#snippet sendSelect(value: string)}
	<select name="send" aria-label={t('acc.sh.may')}>
		{#each ['none', 'as', 'behalf'] as s (s)}<option value={s} selected={value === s}>{sendLabel(s)}</option>{/each}
	</select>
{/snippet}

{#snippet identityForm(i: { id: number; name: string; email: string; replyTo: string; signature: string; replyUse: string; replySignature: string; default: boolean })}
	<form
		class="grid"
		method="POST"
		action="?/identity"
		{@attach enhance(() => {
			editing = i.id;
			return async ({ update, result }) => {
				await update({ reset: false });
				if (result.type === 'success' && i.id === 0) adding = false;
			};
		})}
	>
		<input type="hidden" name="id" value={i.id} />
		<label>{t('acc.box.name')}<input name="name" value={i.name} autocomplete="off" placeholder={t('acc.box.namePlaceholder')} /></label>
		<label
			>{t('acc.box.email')}<input name="email" type="email" value={i.email} readonly={i.default} required spellcheck="false" />
			{#if i.default}<span class="hint">{t('acc.box.defaultEmail')}</span>{:else if i.id === 0}<span class="hint">{t('acc.box.aliasHint')}</span>{/if}
		</label>
		{#if editing === i.id && f?.errors?.email}<span class="err">{f.errors.email}</span>{/if}
		<label><span>{t('acc.box.replyTo')} <span class="opt">{t('acc.box.optional')}</span></span><input name="replyTo" value={i.replyTo} spellcheck="false" /></label>
		{#if editing === i.id && f?.errors?.replyTo}<span class="err">{f.errors.replyTo}</span>{/if}
		<div class="field">
			<span class="flabel">{t('acc.box.signature')}</span>
			<SignatureEditor name="signature" value={i.signature} label={t('acc.box.signature')} />
		</div>
		{#if editing === i.id && f?.errors?.signature}<span class="err">{f.errors.signature}</span>{/if}
		{const use = $derived(replyUse[i.id] ?? i.replyUse)}
		<label
			>{t('acc.box.replySig')}
			<select name="replyUse" value={use} onchange={(e) => (replyUse[i.id] = e.currentTarget.value)}>
				<option value="same">{t('acc.box.replySame')}</option>
				<option value="none">{t('acc.box.replyNone')}</option>
				<option value="own">{t('acc.box.replyOwn')}</option>
			</select>
		</label>
		{#if use === 'own'}
			<SignatureEditor name="replySignature" value={i.replySignature} label={t('acc.box.replyOwnLabel')} />
			{#if editing === i.id && f?.errors?.replySignature}<span class="err">{f.errors.replySignature}</span>{/if}
		{:else}
			<input type="hidden" name="replySignature" value={i.replySignature} />
		{/if}
		{#if editing === i.id && f?.message && !f.done}<Alert tone="danger" live>{f.message}</Alert>{/if}
		{#if editing === i.id && f?.done === 'saved'}<Alert tone="success" live>{t('acc.settings.saved')}</Alert>{/if}
		<div class="fields">
			<Button type="submit" size="sm">{t('acc.settings.save')}</Button>
			{#if i.id === 0}<Button type="button" size="sm" variant="ghost" onclick={() => (adding = false)}>{t('acc.box.cancel')}</Button>{/if}
		</div>
	</form>
{/snippet}

{#if !shared}
	<nav class="places" aria-label={t('acc.box.parts')}>
		<a href="#signature">{t('acc.box.signature')}</a>
		<a href="#sharing">{t('acc.sh.title')}</a>
		<a href="#vacation">{t('acc.v.title')}</a>
		<a href="#filters">{t('acc.f.title')}</a>
	</nav>
{/if}

<div class="sections">
	{#if shared}
		<Card title={t('acc.sh.sharedTitle')} level={2}>
			<p class="muted intro">{t('acc.sh.sharedLead', { owner: shared.owner })}</p>
			<p class="may"><Badge>{sendLabel(shared.send)}</Badge> <span class="hint">{shared.send === 'as' ? t('acc.sh.asHint') : shared.send === 'behalf' ? t('acc.sh.behalfHint') : t('acc.sh.noneHint')}</span></p>
			<form method="POST" action="?/unshare" {@attach enhance}>
				<Button type="submit" size="sm" variant="secondary">{t('acc.sh.leave')}</Button>
			</form>
		</Card>
	{/if}
	{#each data.identities as i, n (i.id)}
		<div class="place" id={n ? undefined : 'signature'}>
		<Card level={2}>
			<div class="head">
				<h2>{i.name || i.email}</h2>
				{#if i.default}<Badge>{t('acc.box.default')}</Badge>{:else}
					<form method="POST" action="?/remove" {@attach enhance(() => (editing = i.id, undefined))}>
						<input type="hidden" name="id" value={i.id} />
						<Button type="submit" size="sm" variant="ghost">{t('acc.box.remove')}</Button>
					</form>
				{/if}
			</div>
			{@render identityForm(i)}
		</Card>
		</div>
	{/each}

	{#if !shared}
	<div id="signatures" class="place">
	<Card title={t('acc.sig.title')} level={2}><Signatures /></Card>
	</div>

	<div id="sharing" class="place">
	<Card title={t('acc.sh.title')} level={2}>
		<p class="muted intro">{t('acc.sh.lead')}</p>
		{#if data.shares?.length}
			<ul class="shares">
				{#each data.shares as sh (sh.email)}
					<li>
						<div class="who"><b>{sh.name || sh.email}</b>{#if sh.name}<span>{sh.email}</span>{:else}<span>{t('acc.sh.pending')}</span>{/if}</div>
						<form method="POST" action="?/share" {@attach enhance(() => async ({ update }) => update({ reset: false }))}>
							<input type="hidden" name="email" value={sh.email} />
							{@render sendSelect(sh.send)}
							<Button type="submit" size="sm" variant="secondary">{t('acc.settings.save')}</Button>
						</form>
						<form method="POST" action="?/unshare" {@attach enhance}>
							<input type="hidden" name="email" value={sh.email} />
							<Button type="submit" size="sm" variant="ghost">{t('acc.sh.remove')}</Button>
						</form>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="muted intro">{t('acc.sh.nobody')}</p>
		{/if}
		<form
			class="addshare"
			method="POST"
			action="?/share"
			{@attach enhance(() => {
				editing = -3;
				return async ({ update }) => update();
			})}
		>
			<label>{t('acc.sh.email')}<input name="email" type="email" required spellcheck="false" placeholder={t('acc.sh.emailPlaceholder')} /></label>
			<label>{t('acc.sh.may')}{@render sendSelect('none')}</label>
			<Button type="submit">{t('acc.sh.add')}</Button>
		</form>
		{#if editing === -3 && f?.errors?.email}<span class="err">{f.errors.email}</span>{/if}
		{#if editing === -3 && f?.message && !f.done}<Alert tone="danger" live>{f.message}</Alert>{/if}
		{#if f?.done === 'shared'}<Alert tone="success" live>{t('acc.sh.shared')}</Alert>{/if}
		{#if f?.done === 'unshared'}<Alert tone="success" live>{t('acc.sh.unshared')}</Alert>{/if}
		<p class="hint note">{t('acc.sh.behalfNote')}</p>
	</Card>
	</div>

	<div id="vacation" class="place">
	<Card title={t('acc.v.title')} level={2}>
		{#if !data.filters.vacationSupported}
			<p class="muted">{t('acc.v.unsupported')}</p>
		{:else}
			<form
				class="grid"
				method="POST"
				action="?/vacation"
				{@attach enhance(() => {
					editing = -2;
					return async ({ update }) => update({ reset: false });
				})}
			>
				<label class="check"><input type="checkbox" name="enabled" value="true" bind:checked={vacationOn} />{t('acc.v.on')}</label>
				<div class="dates">
					<label>{t('acc.v.from')}<input type="date" name="from" value={data.filters.vacation.from} min={today} disabled={!vacationOn} /></label>
					<label>{t('acc.v.until')}<input type="date" name="until" value={data.filters.vacation.until} min={today} disabled={!vacationOn} /></label>
				</div>
				{#if editing === -2 && f?.errors?.until}<span class="err">{f.errors.until}</span>{/if}
				<label>{t('acc.v.subject')}<input name="subject" value={data.filters.vacation.subject} placeholder={t('acc.v.subjectPlaceholder')} disabled={!vacationOn} /></label>
				<label>{t('acc.v.text')}<textarea name="text" rows="5" disabled={!vacationOn}>{data.filters.vacation.text}</textarea></label>
				{#if editing === -2 && f?.errors?.text}<span class="err">{f.errors.text}</span>{/if}
				<p class="hint">{t('acc.v.hint')}</p>
				{#if editing === -2 && f?.message && !f.done}<Alert tone="danger" live>{f.message}</Alert>{/if}
				{#if f?.done === 'vacation'}<Alert tone="success" live>{vacationOn ? t('acc.v.savedOn') : t('acc.v.savedOff')}</Alert>{/if}
				<div class="fields"><Button type="submit" size="sm">{t('acc.settings.save')}</Button></div>
			</form>
		{/if}
	</Card>
	</div>

	<div id="filters" class="place">
	<Card title={t('acc.f.title')} level={2}>
		{#if !data.filters.supported}
			<p class="muted">{t('acc.f.unsupported')}</p>
		{:else}
			<p class="muted intro">{t('acc.f.lead')}</p>
			{#if data.filters.otherScript}<Alert tone="warning">{t('acc.f.other', { name: data.filters.otherScript })}</Alert>{/if}
			<Filters
				rules={data.filters.rules}
				folders={data.folders}
				labels={data.labels}
				account={data.account.id}
				saved={f?.done === 'filters'}
				message={filtersError}
				startFrom={filterFrom}
			/>
		{/if}
	</Card>
	</div>
	{/if}

	{#if shared}{:else if adding}
		<Card title={t('acc.box.add')} level={2}>
			{@render identityForm({ id: 0, name: data.identities[0]?.name ?? '', email: '', replyTo: '', signature: data.identities[0]?.signature ?? '', replyUse: data.identities[0]?.replyUse ?? 'same', replySignature: data.identities[0]?.replySignature ?? '', default: false })}
		</Card>
	{:else}
		<div><Button variant="secondary" onclick={() => ((adding = true), (editing = 0))}>{t('acc.box.add')}</Button></div>
	{/if}
</div>

<style>
	.back { margin: 0 0 0.5rem; }
	.back a { color: var(--tern-muted); text-decoration: none; font-size: 0.9rem; }
	h1 { display: flex; align-items: center; gap: 0.6rem; }
	.dot { width: 12px; height: 12px; border-radius: 50%; flex: none; }
	.sections { display: grid; gap: 1rem; }
	.places { display: flex; flex-wrap: wrap; gap: 0.5rem; margin: 0 0 1.25rem; }
	.places a { padding: 0.4rem 0.9rem; border: 1px solid var(--tern-border); border-radius: 999px; background: var(--tern-surface); color: var(--tern-fg); font-size: 0.9rem; font-weight: 550; text-decoration: none; }
	.places a:hover { border-color: var(--tern-accent); }
	.place { scroll-margin-top: 5rem; }
	input, select, textarea { box-sizing: border-box; min-height: 2.5rem; }
	.check input { min-height: 0; }
	.head { display: flex; align-items: center; justify-content: space-between; gap: 1rem; margin-bottom: 0.75rem; }
	.head h2 { margin: 0; font-size: 1.05rem; }
	.grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.875rem; max-width: 36rem; }
	label, .field { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.375rem; font-weight: 550; font-size: 0.9rem; }
	.flabel { font-weight: 550; }
	.opt, .hint { font-weight: 400; color: var(--tern-muted); font-size: 0.85rem; }
	.err { color: var(--tern-danger); font-size: 0.85rem; margin-top: -0.5rem; }
	input {
		font: inherit; font-weight: 400; height: var(--tern-control-height, 2.5rem); padding-inline: 0.75rem; border-radius: var(--tern-radius-sm, 8px);
		border: 1px solid var(--tern-border-strong); background: var(--tern-surface); color: var(--tern-fg);
	}
	input[readonly] { color: var(--tern-muted); }
	input:focus { outline: 2px solid var(--tern-ring); outline-offset: 1px; }
	.fields { display: flex; gap: 0.5rem; }
	.muted { color: var(--tern-muted); margin: 0; }
	.intro { margin-bottom: 0.75rem; }
	.check { display: flex; align-items: center; gap: 0.5rem; font-weight: 600; }
	.check input { height: auto; width: 1.05rem; height: 1.05rem; }
	.dates { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 9rem), 1fr)); gap: 0.75rem; }
	textarea {
		font: inherit; font-weight: 400; padding: 0.6rem 0.75rem; border-radius: var(--tern-radius-sm, 8px); resize: vertical;
		border: 1px solid var(--tern-border-strong); background: var(--tern-surface); color: var(--tern-fg);
	}
	input:disabled, textarea:disabled { opacity: 0.55; }
	select {
		font: inherit; font-weight: 400; height: var(--tern-control-height, 2.5rem); padding-inline: 0.6rem; border-radius: var(--tern-radius-sm, 8px);
		border: 1px solid var(--tern-border-strong); background: var(--tern-surface); color: var(--tern-fg);
	}
	.shares { list-style: none; margin: 0 0 1rem; padding: 0; display: grid; gap: 0.5rem; }
	.shares li { display: flex; align-items: center; gap: 0.75rem; flex-wrap: wrap; padding: 0.5rem 0; border-bottom: 1px solid var(--tern-border); }
	.shares form { display: flex; gap: 0.5rem; align-items: center; }
	.who { display: grid; flex: 1; min-width: 12rem; }
	.who span { color: var(--tern-muted); font-size: 0.85rem; }
	.addshare { display: flex; gap: 0.75rem; align-items: end; flex-wrap: wrap; }
	.addshare label { flex: 1; min-width: 12rem; }
	.note { margin: 0.75rem 0 0; }
	.may { display: flex; gap: 0.5rem; align-items: center; margin: 0 0 0.75rem; }
</style>
