<script lang="ts">
	import { brand as brandName } from '$lib/brand.svelte';
	import { signOut } from '$lib/push';
	import { i18n, t } from '@ternkit/tern';
	import { AppBar, Sidebar, type AppBarApp, type AppBarTheme } from '@ternkit/tern/ui';
	import { untrack } from 'svelte';
	import Logo from '$lib/Logo.svelte';
	import { icon } from '$lib/mail/iconSnippet';
	import { chooseLocale, shareTheme } from '$lib/shared.svelte';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
	const LANGS: Record<string, string> = { en: 'English', de: 'Deutsch' };
	let nav = $state(false);
	let mode = $state<AppBarTheme>(untrack(() => (data.mode as AppBarTheme) || 'system'));
	// The app switcher (PETREL_APPS), Petrel in its place.
	const switcher = $derived<AppBarApp[]>((data.apps ?? []).map((a) => ({ id: a.self ? 'petrel' : a.url, label: a.name || brandName.name, href: a.self ? '/mail' : a.url, icon: icon(a.icon || (a.self ? 'mail' : 'external')) })));

	/** Light, dark or system, kept as the mail app keeps it: in the prefs
	 * cookie, on the server and for the other apps. */
	async function chooseTheme(v: AppBarTheme) {
		mode = v;
		shareTheme(v);
		let look: Record<string, unknown> = {};
		const c = document.cookie.split('; ').find((x) => x.startsWith('petrel_prefs='));
		try {
			if (c) look = JSON.parse(decodeURIComponent(c.slice('petrel_prefs='.length)));
		} catch {
			look = {};
		}
		document.cookie = `petrel_prefs=${encodeURIComponent(JSON.stringify({ ...look, mode: v }))}; path=/; max-age=31536000; samesite=lax`;
		try {
			const saved = await (await fetch('/api/mail/prefs')).json();
			await fetch('/api/mail/prefs', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ ...saved, mode: v }) });
		} catch {
			// The cookie keeps it in this browser.
		}
	}
	const groups = $derived([
		{ items: [{ label: t('nav.mail'), href: '/mail', icon: mailIcon }] },
		{
			items: [
				{ label: t('nav.contacts'), href: '/mail?view=contacts', icon: contactsIcon },
				{ label: t('nav.mailboxes'), href: '/settings/mailboxes', icon: mailboxesIcon },
				{ label: t('nav.settings'), href: '/settings', icon: settingsIcon },
				{ label: t('nav.security'), href: '/settings/security', icon: securityIcon },
				{ label: t('nav.encryption'), href: '/settings/encryption', icon: keyIcon },
				...(data.showTeams ? [{ label: t('nav.team'), href: '/settings/team', icon: settingsIcon }] : [])
			]
		}
	]);
</script>

{#snippet mailIcon()}
	<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M3 13l2.5-8h13L21 13v6H3z" /><path d="M3 13h5l1.5 2.5h5L16 13h5" /></svg>
{/snippet}
{#snippet mailboxesIcon()}
	<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3l9 5-9 5-9-5z"/><path d="M3 13l9 5 9-5"/></svg>
{/snippet}
{#snippet contactsIcon()}
	<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="4" y="3" width="16" height="18" rx="2" /><circle cx="12" cy="10" r="3" /><path d="M7.5 17c1-2 2.6-3 4.5-3s3.5 1 4.5 3" /></svg>
{/snippet}
{#snippet keyIcon()}
	<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="8" cy="15" r="4" /><path d="M11 12l9-9M16 7l3 3M14 9l2 2" /></svg>
{/snippet}
{#snippet settingsIcon()}
	<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="8" r="4" /><path d="M4 21c0-4 4-6 8-6s8 2 8 6" /></svg>
{/snippet}
{#snippet securityIcon()}
	<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z" /></svg>
{/snippet}

{#if mode === 'light' || mode === 'dark'}<span hidden data-shared-theme={mode}></span>{/if}

<AppBar
	apps={switcher}
	current="petrel"
	home="/mail"
	menu
	bind:menuOpen={nav}
	user={{ name: data.user.name, email: data.user.email }}
	account={[
		{ label: t('m.a.account'), href: '/settings', icon: icon('user') },
		{ label: t('m.a.mailboxes'), href: '/settings/mailboxes', icon: icon('inbox') }
	]}
	{signOut}
	theme={{ value: mode, onchange: chooseTheme }}
	locale={{ value: i18n.locale, options: i18n.locales.map((l) => ({ value: l, label: LANGS[l] ?? l })), onchange: chooseLocale }}
>
	{#snippet brand()}<span class="brand"><Logo size={28} icon />{brandName.name}</span>{/snippet}
</AppBar>
<Sidebar {groups} label="App" belowAppBar bind:open={nav}>
	<main id="main" class="content">
		{@render children()}
	</main>
</Sidebar>

<style>
	.brand {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		font-size: 1.0625rem;
		letter-spacing: -0.02em;
		font-weight: 700;
		color: var(--tern-fg);
	}
	.content {
		max-width: 56rem;
		padding: 2rem 1.5rem 4rem;
	}
	.content :global(h1) {
		margin: 0 0 0.25rem;
		font-size: 1.5rem;
		letter-spacing: -0.02em;
	}
	.content :global(.lead) {
		margin: 0 0 2rem;
		color: var(--tern-muted);
	}
</style>
