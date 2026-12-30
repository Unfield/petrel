<script lang="ts">
	// Signatures besides those of the addresses: made, changed and removed
	// here, picked while writing.
	import { t } from '@ternkit/tern';
	import { Alert, AlertDialog, Button } from '@ternkit/tern/ui';
	import SignatureEditor from './SignatureEditor.svelte';

	type Signature = { id: number; name: string; html: string };
	let list = $state.raw<Signature[] | null>(null);
	let editing = $state.raw<Signature | null>(null);
	let busy = $state(false);
	let error = $state('');
	let asking = $state(false);
	let dropping = $state.raw<Signature | null>(null);

	async function call<T>(body?: unknown): Promise<T> {
		const res = await fetch('/api/mail/signatures', body ? { method: 'POST', headers: { accept: 'application/json', 'content-type': 'application/json' }, body: JSON.stringify(body) } : { headers: { accept: 'application/json' } });
		const out = await res.json().catch(() => ({}));
		if (!res.ok) throw new Error(out.message || res.statusText);
		return out;
	}
	async function attempt(fn: () => Promise<void>) {
		busy = true;
		error = '';
		try {
			await fn();
		} catch (e) {
			error = (e as Error).message;
		}
		busy = false;
	}
	const load = async () => void (list = await call<Signature[]>());
	$effect(() => void attempt(load));

	function save(e: SubmitEvent) {
		e.preventDefault();
		const f = new FormData(e.currentTarget as HTMLFormElement);
		void attempt(async () => {
			await call({ id: editing?.id ?? 0, name: String(f.get('name')), html: String(f.get('html')) });
			editing = null;
			await load();
		});
	}
	const text = (html: string) => new DOMParser().parseFromString(html.replace(/<(br|\/p|\/div|\/tr)\b[^>]*>/gi, ' $&'), 'text/html').body.textContent?.replace(/\s+/g, ' ').trim() ?? '';
</script>

<p class="lead">{t('acc.sig.lead')}</p>
{#if list?.length}
	<ul>
		{#each list as s (s.id)}
			<li>
				<div class="what"><b>{s.name}</b><span>{text(s.html)}</span></div>
				<div class="tools">
					<Button type="button" size="sm" variant="ghost" onclick={() => ((error = ''), (editing = s))}>{t('acc.f.edit')}</Button>
					<Button type="button" size="sm" variant="ghost" onclick={() => ((dropping = s), (asking = true))}>{t('acc.box.remove')}</Button>
				</div>
			</li>
		{/each}
	</ul>
{/if}
{#if editing}
	{#key editing}
		<form onsubmit={save} data-testid="signature-form">
			<label>{t('acc.sig.name')}<input name="name" value={editing.name} required maxlength="200" autocomplete="off" placeholder={t('acc.sig.placeholder')} {@attach (el) => el.focus()} /></label>
			<SignatureEditor name="html" value={editing.html} label={t('acc.sig.text')} />
			{#if error}<Alert tone="danger" live>{error}</Alert>{/if}
			<div class="tools">
				<Button type="submit" size="sm" disabled={busy}>{t('acc.settings.save')}</Button>
				<Button type="button" size="sm" variant="ghost" onclick={() => ((editing = null), (error = ''))}>{t('acc.box.cancel')}</Button>
			</div>
		</form>
	{/key}
{:else}
	{#if error}<Alert tone="danger" live>{error}</Alert>{/if}
	<Button type="button" size="sm" variant="secondary" onclick={() => ((error = ''), (editing = { id: 0, name: '', html: '' }))}>{t('acc.sig.add')}</Button>
{/if}

<AlertDialog
	bind:open={asking}
	title={t('acc.sig.dropTitle', { x: dropping?.name ?? '' })}
	description={t('acc.sig.dropNote')}
	confirmLabel={t('acc.box.remove')}
	danger
	onconfirm={() => attempt(async () => {
		await call({ id: dropping?.id, delete: true });
		if (editing?.id === dropping?.id) editing = null;
		await load();
	})}
/>

<style>
	.lead { margin: 0 0 0.75rem; color: var(--tern-muted); }
	ul { list-style: none; margin: 0 0 0.75rem; padding: 0; }
	li { display: flex; align-items: center; gap: 0.75rem; padding: 0.6rem 0; border-bottom: 1px solid var(--tern-border); }
	.what { flex: 1; min-width: 0; display: grid; }
	.what b, .what span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.what span { color: var(--tern-muted); font-size: 0.85rem; }
	.tools { display: flex; gap: 0.25rem; flex: none; }
	form { display: grid; gap: 0.875rem; max-width: 36rem; }
	label { display: grid; gap: 0.375rem; font-weight: 550; font-size: 0.9rem; }
	input { box-sizing: border-box; width: 100%; min-height: 2.5rem; padding-inline: 0.75rem; font: inherit; font-weight: 400; border: 1px solid var(--tern-border-strong); border-radius: var(--tern-radius-sm, 8px); background: var(--tern-surface); color: var(--tern-fg); }
	input:focus { outline: 2px solid var(--tern-ring); outline-offset: 1px; }
</style>
