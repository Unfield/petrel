<script lang="ts">
	// Who comes to an event of mine, and a mail to those who haven't said.
	import { t, type MessageKey } from '@ternkit/tern';
	import { formatAddresses } from './addresses';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import type { Person } from './types';

	let {
		store,
		people,
		most = 8,
		event,
		mine = false,
		onwrite
	}: {
		store: MailStore;
		people: Person[];
		/** How many are named. */
		most?: number;
		/** It is mine: I may ask those who haven't answered. */
		mine?: boolean;
		/** The event it is. */
		event: { title: string; /** In words. */ when: string; end: string; organizer?: Person; account?: number };
		onwrite?: () => void;
	} = $props();

	const STATES = ['ACCEPTED', 'TENTATIVE', 'DECLINED', 'NEEDS-ACTION'] as const;
	const of = (p: Person) => STATES.find((s) => s === p.status) ?? 'NEEDS-ACTION';
	const counts = $derived(STATES.map((s) => [s, people.filter((p) => of(p) === s).length] as const).filter((c) => c[1]));
	const open = $derived(people.filter((p) => !p.kind && of(p) === 'NEEDS-ACTION' && !store.isMe(p.email) && p.email.toLowerCase() !== event.organizer?.email.toLowerCase()));
	const asks = $derived(mine && open.length > 0 && store.accounts.length > 0 && +new Date(event.end) > Date.now());

	function ask() {
		const e = event;
		const title = e.title || t('cal.untitled');
		const esc = (s: string) => s.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);
		const text = t('cal.remind.text', { title, when: e.when });
		// Before the event's card closes, and takes all this with it.
		const c = { ...(e.account ? { accountId: e.account } : {}), to: formatAddresses(open.map((p) => ({ email: p.email, name: p.name ?? '' }))) + ', ', subject: t('cal.remind.subject', { title }) };
		onwrite?.();
		store.compose(c, text.split('\n').map((l) => `<div>${esc(l) || '<br>'}</div>`).join(''));
	}
</script>

<div class="who" data-testid="guest-answers">
	<p class="dim">{counts.map(([s, n]) => (s === 'NEEDS-ACTION' ? t('cal.unanswered', { n }) : `${n} ${t(`cal.ps.${s}` as MessageKey)}`)).join(', ')}</p>
	{#each people.slice(0, most) as p (p.email)}<p title={p.email}><span class={['st', of(p).toLowerCase()]}></span>{p.name || p.email}{#if event.organizer?.email === p.email}<span class="dim">{' · '}{t('cal.organizer')}</span>{/if}</p>{/each}
	{#if people.length > most}<p class="dim">{t('cal.more', { n: people.length - most })}</p>{/if}
	{#if asks}<button class="btn sm" onclick={ask} data-testid="remind-guests"><Icon name="bell" size={14} />{t('cal.remind.ask', { n: open.length })}</button>{/if}
</div>

<style>
	p { margin: 0; overflow-wrap: anywhere; }
	.btn { margin-top: 6px; }
	.dim { color: var(--text-3); }
	.st { display: inline-block; width: 8px; height: 8px; border-radius: 50%; margin-inline-end: 8px; border: 1.5px solid var(--text-3); box-sizing: border-box; }
	.st.accepted { background: #2f9e44; border-color: #2f9e44; }
	.st.declined { background: var(--danger); border-color: var(--danger); }
	.st.tentative { background: #f5b400; border-color: #f5b400; }
</style>
