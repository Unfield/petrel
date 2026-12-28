<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { enhance, t } from '@ternkit/tern';
	import { Alert, Button, SignIn } from '@ternkit/tern/ui';
	import type { PageProps } from './$types';
	import { forms } from './$forms';

	let { data, form }: PageProps = $props();
	const f = $derived(form as { message?: string; errors?: Record<string, string> } | null);
	let busy = $state(false);
</script>

<svelte:head><title>{t('acc.login.title')} · {brand.name}</title></svelte:head>

{#if data.keel}
	<!-- keel is the only way in: one sign-in for all of the account's mailboxes. -->
	<div class="direct">
		<h1>{t('acc.login.keelTitle')}</h1>
		<p>{t('acc.login.keelBody')}</p>
		{#if data.error}<Alert tone="danger" live>{t('acc.login.keelFailed')}</Alert>{/if}
		<!-- A full page load: the sign-in leaves for keel and comes back. -->
		<div data-tern-reload>
			<Button href="/auth/keel/login?next={encodeURIComponent(data.next)}">{t('acc.login.keelButton')}</Button>
		</div>
	</div>
{:else if data.direct}
	<!-- Direct mode: the mailbox's own address and password. -->
	<form
		class="direct"
		method="POST"
		action="?/mailbox"
		{@attach enhance(() => {
			busy = true;
			return async ({ update }) => {
				await update({ reset: false });
				busy = false;
			};
		})}
	>
		<h1>{t('acc.login.directTitle')}</h1>
		<p>{t('acc.login.directBody')}</p>
		{#if f?.message}<Alert tone="danger" live>{f.message}</Alert>{/if}
		<input type="hidden" name="next" value={data.next} />
		<label>{t('acc.login.email')}<input name="email" type="email" autocomplete="email" required spellcheck="false" /></label>
		{#if f?.errors?.email}<span class="err">{f.errors.email}</span>{/if}
		<label>{t('acc.login.password')}<input name="password" type="password" autocomplete="current-password" required /></label>
		<Button type="submit" disabled={busy}>{busy ? t('acc.login.busy') : t('acc.login.submit')}</Button>
	</form>
{:else}
	<SignIn
		rules={forms.default}
		{form}
		next={data.next}
		providers={data.providers}
		error={data.error || null}
		passkey
		remember
		forgotHref="/forgot-password"
		signUpHref={data.next === '/mail' ? '/signup' : `/signup?next=${encodeURIComponent(data.next)}`}
	/>
{/if}

<style>
	.direct { display: grid; gap: 0.875rem; width: min(24rem, 100%); }
	.direct h1 { margin: 0; font-size: 1.5rem; letter-spacing: -0.02em; }
	.direct p { margin: -0.5rem 0 0.25rem; color: var(--tern-muted); }
	label { display: grid; gap: 0.375rem; font-weight: 550; font-size: 0.9rem; }
	input { font: inherit; font-weight: 400; height: 2.5rem; padding-inline: 0.75rem; border-radius: 8px; border: 1px solid var(--tern-border-strong); background: var(--tern-surface); color: var(--tern-fg); }
	.err { color: var(--tern-danger); font-size: 0.85rem; margin-top: -0.5rem; }
</style>
