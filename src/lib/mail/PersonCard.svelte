<script lang="ts">
	// The profile card of a person (keel design-office.md §23.6): hover or
	// focus a name to see what keel's company directory knows. Everyone else
	// gets name and address only.
	import { t } from '@ternkit/tern';
	import { HoverCard } from '@ternkit/tern/ui';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { Address, ProfileCard } from './types';
	import { display, hue, initials } from './util';

	let { store, accountId, person, children }: { store: MailStore; accountId: number; person: Address; children: import('svelte').Snippet } = $props();

	let card = $state<ProfileCard | null>(null);
	function load() {
		if (card) return;
		void store.card(accountId, person.email).then((c) => (card = c));
	}
	const name = $derived(card?.found && card.name ? card.name : display(person));
	const email = $derived(card?.found && card.email ? card.email : person.email);
	const role = $derived(card?.found ? [card.job_title, card.department].filter(Boolean).join(' · ') : '');
	function copy() {
		void navigator.clipboard?.writeText(email).then(() => store.notify(t('card.copied')));
	}
</script>

<HoverCard side="bottom" align="start">
	{#snippet trigger(p)}
		<span
			class="pc-trigger"
			tabindex="0"
			role="button"
			aria-describedby={p['aria-describedby']}
			onpointerenter={(e) => (load(), p.onpointerenter(e))}
			onpointerleave={p.onpointerleave}
			onfocus={(e) => (load(), p.onfocus(e))}
			onblur={p.onblur}
			onkeydown={p.onkeydown}>{@render children()}</span
		>
	{/snippet}
	<div class="pc" data-testid="person-card">
		<div class="pc-head">
			<span class="av lg" style:--h={hue(email)}>{initials(name)}</span>
			<div class="pc-who">
				<b>{name}</b>
				{#if role}<div class="pc-role">{role}</div>{/if}
				{#if card?.found && card.company}<div class="pc-muted">{card.company}</div>{/if}
				{#if card && !card.found}<div class="pc-muted">{email}</div>{/if}
			</div>
		</div>
		{#if card?.found}
			<dl class="pc-facts">
				<dt><Icon name="mail" size={14} /></dt>
				<dd>{email}</dd>
				{#if card.phone}<dt><Icon name="phone" size={14} /></dt><dd><a href={'tel:' + card.phone.replace(/[^+\d]/g, '')}>{card.phone}</a></dd>{/if}
				{#if card.mobile}<dt><Icon name="phone" size={14} /></dt><dd><a href={'tel:' + card.mobile.replace(/[^+\d]/g, '')}>{card.mobile}</a> <span class="pc-muted">{t('card.mobile')}</span></dd>{/if}
				{#if card.office}<dt><Icon name="pin" size={14} /></dt><dd>{card.office}</dd>{/if}
			</dl>
			{#if card.manager}
				<div class="pc-section">
					<div class="pc-label">{t('card.manager')}</div>
					<div class="pc-row"><span class="av" style:--avatar="24px" style:--h={hue(card.manager.email)}>{initials(card.manager.name)}</span>{card.manager.name}</div>
				</div>
			{/if}
			{#if card.direct_reports}<div class="pc-muted pc-section">{t('card.reports', { n: card.direct_reports })}</div>{/if}
		{/if}
		<div class="pc-actions">
			<button class="btn" onclick={() => store.compose({ accountId, to: email })}><Icon name="pencil" size={16} />{t('card.mail')}</button>
			<button class="btn" onclick={() => store.mailFrom(email)} data-testid="card-from"><Icon name="search" size={16} />{t('card.from')}</button>
			<button class="btn" onclick={copy}><Icon name="copy" size={16} />{t('card.copy')}</button>
			{#if card?.saved}
				<button class="btn" onclick={() => store.showContacts(email.toLowerCase())} data-testid="card-contact"><Icon name="user" size={16} />{t('card.inContacts')}</button>
			{:else if card}
				<button class="btn" data-testid="card-add" onclick={async () => {
					const c = card;
					if (c && (await store.addContact({ email, name: name === email ? '' : name, company: c.found ? c.company : undefined, phone: c.found ? c.phone || c.mobile : undefined }))) card = { ...c, saved: true };
				}}><Icon name="userPlus" size={16} />{t('card.addContact')}</button>
			{/if}
		</div>
	</div>
</HoverCard>

<style>
	.pc-trigger {
		cursor: default;
		border-radius: 4px;
	}
	.pc-trigger:focus-visible {
		outline: 2px solid var(--tern-ring, var(--accent));
		outline-offset: 2px;
	}
	.pc {
		width: min(20rem, 80vw);
		display: grid;
		gap: 0.75rem;
	}
	.pc-head {
		display: flex;
		gap: 0.75rem;
		align-items: center;
	}
	.pc-who {
		min-width: 0;
	}
	.pc-who b {
		display: block;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.pc-role {
		font-size: 0.875rem;
	}
	.pc-muted,
	.pc-label {
		font-size: 0.8125rem;
		color: var(--tern-muted);
	}
	.pc-facts {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		gap: 0.35rem 0.6rem;
		margin: 0;
		font-size: 0.875rem;
	}
	.pc-facts dt {
		color: var(--tern-muted);
		display: flex;
		align-items: center;
	}
	.pc-facts dd {
		margin: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.pc-section {
		border-top: 1px solid var(--tern-border);
		padding-top: 0.6rem;
	}
	.pc-row {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		margin-top: 0.35rem;
		font-size: 0.875rem;
	}
	.pc-actions {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
	}
</style>
