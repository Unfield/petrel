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

{#snippet copyButton()}<button class="pc-copy" onclick={copy} title={t('card.copy')} aria-label={t('card.copy')} data-testid="card-copy"><Icon name="copy" size={14} /></button>{/snippet}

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
				<b title={name}>{name}</b>
				{#if role}<div class="pc-role">{role}</div>{/if}
				{#if card?.found && card.company}<div class="pc-muted">{card.company}</div>{/if}
				{#if name !== email && !card?.found}<div class="pc-mail"><span title={email}>{email}</span>{@render copyButton()}</div>{/if}
			</div>
			{#if name === email && !card?.found}{@render copyButton()}{/if}
		</div>
		{#if card?.found}
			<dl class="pc-facts">
				<dt><Icon name="mail" size={14} /></dt>
				<dd class="pc-mail"><span title={email}>{email}</span>{@render copyButton()}</dd>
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
			<button class="btn primary" onclick={() => store.compose({ accountId, to: email })}><Icon name="pencil" size={16} />{t('card.mail')}</button>
			<button class="pc-act" onclick={() => store.mailFrom(email)} data-testid="card-from"><Icon name="search" size={16} />{t('card.from')}</button>
			{#if !store.isMe(email)}
				<button class="pc-act" aria-pressed={store.isVip(email)} onclick={() => store.toggleVip(email, name)} data-testid="card-vip"><Icon name="crown" size={16} />{store.isVip(email) ? t('m.vip.remove') : t('m.vip.add')}</button>
			{/if}
			{#if card?.saved}
				<button class="pc-act" onclick={() => store.showContacts(email.toLowerCase())} data-testid="card-contact"><Icon name="user" size={16} />{t('card.inContacts')}</button>
			{:else}
				<!-- There from the start, so the card doesn't grow under the pointer. -->
				<button class="pc-act" disabled={!card} data-testid="card-add" onclick={async () => {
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
		width: 18rem; /* what Tern's card has room for */
		max-width: 100%;
		display: grid;
		grid-template-columns: minmax(0, 1fr); /* long names shorten, not stretch */
		gap: 0.875rem;
	}
	.pc-head {
		display: flex;
		gap: 0.75rem;
		align-items: center;
	}
	.pc-who {
		min-width: 0;
		flex: 1;
	}
	.pc-mail {
		display: flex;
		align-items: center;
		gap: 2px;
		font-size: 0.8125rem;
		color: var(--text-2);
	}
	.pc-mail span {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.pc-copy {
		flex: none;
		display: grid;
		place-items: center;
		width: 26px;
		height: 26px;
		padding: 0;
		border: 0;
		border-radius: 7px;
		background: none;
		color: var(--text-3);
		cursor: pointer;
	}
	.pc-copy:hover {
		background: var(--surface-2);
		color: var(--text);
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
		display: grid;
		gap: 2px;
	}
	.pc-actions .btn {
		justify-content: center;
		margin-bottom: 6px;
	}
	.pc-act {
		display: flex;
		align-items: center;
		gap: 10px;
		min-height: 36px;
		padding: 6px 10px;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--text-2);
		font: inherit;
		font-size: 13.5px;
		text-align: start;
		cursor: pointer;
	}
	.pc-act:hover:not(:disabled) {
		background: var(--surface-2);
		color: var(--text);
	}
	:global(.tern-hovercard-sheet) .pc {
		width: 100%;
	}
</style>
