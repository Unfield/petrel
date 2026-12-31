<script lang="ts">
	import { t } from '@ternkit/tern';
	import { onMount } from 'svelte';
	import Ask from '$lib/mail/Ask.svelte';
	import MessageBody from '$lib/mail/MessageBody.svelte';
	import { locale } from '$lib/mail/util';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const first = $derived(data.messages[0]);
	// Paper keeps: the full date with the year, never "an hour ago".
	const onPaper = (iso: string) => new Date(iso).toLocaleString(locale(), { dateStyle: 'full', timeStyle: 'short' });
	const list = (l: { name?: string; email: string }[]) => l.map((a) => (a.name ? `${a.name} <${a.email}>` : a.email)).join(', ');

	// Print once the body has had a moment to lay out its images.
	onMount(() => {
		const timer = setTimeout(() => print(), 700);
		return () => clearTimeout(timer);
	});
</script>

<svelte:head><title>{first?.subject || t('m.noSubject')}</title></svelte:head>

<article class="print">
	<h1>{first?.subject || t('m.noSubject')}</h1>
	{#if data.messages.length > 1}<p class="count">{t('m.r.printCount', { n: data.messages.length })}</p>{/if}
	{#each data.messages as m (m.id)}
	<section class="one">
	<dl>
		<dt>{t('m.c.from')}</dt><dd>{list(m.from)}</dd>
		<dt>{t('m.c.to')}</dt><dd>{list(m.to)}</dd>
		{#if m.cc.length}<dt>{t('m.c.cc')}</dt><dd>{list(m.cc)}</dd>{/if}
		<dt>{t('m.r.date')}</dt><dd>{onPaper(m.date)}</dd>
		{#if m.attachments.length}<dt>{t('m.r.attachments')}</dt><dd>{m.attachments.map((a) => a.name).join(', ')}</dd>{/if}
	</dl>
	<MessageBody html={m.body.html} plain={m.body.plain} images={data.images} messageId={m.id} junk={m.mailboxRole === 'junk'} />
	</section>
	{/each}
	<button class="again" onclick={() => print()}>{t('m.r.print')}</button>
</article>
<div class="asks"><Ask /></div>

<style>
	:global(html), :global(body) {
		background: #fff !important;
		color: #111 !important;
	}
	.print {
		max-width: 46rem;
		margin: 0 auto;
		padding: 2rem 1.25rem;
		font: 14px/1.5 ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif;
	}
	h1 {
		font-size: 1.4rem;
		margin: 0 0 0.75rem;
	}
	dl {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 0.15rem 0.75rem;
		margin: 0 0 1rem;
		padding-bottom: 0.75rem;
		border-bottom: 1px solid #ccc;
	}
	.count {
		margin: -0.5rem 0 1rem;
		color: #666;
	}
	.one + .one {
		margin-top: 1.5rem;
		padding-top: 1rem;
		border-top: 2px solid #999;
		break-inside: avoid-page;
	}
	dt {
		color: #666;
	}
	dd {
		margin: 0;
		overflow-wrap: anywhere;
	}
	.print :global(iframe) {
		width: 100%;
		border: 0;
	}
	.again {
		margin-top: 1rem;
		font: inherit;
		padding: 0.4rem 0.9rem;
		border: 1px solid #ccc;
		border-radius: 6px;
		background: #f6f6f6;
		cursor: pointer;
	}
	/* The question before a link opens: this page is without the mailbox's styles. */
	.asks {
		--surface: #fff;
		--surface-2: #f3f4f6;
		--border: #d5d8dd;
		--text: #111;
		--text-2: #444;
		color-scheme: light;
		font: 14px/1.5 ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif;
	}
	.asks :global(.btn) {
		display: inline-flex;
		align-items: center;
		height: 36px;
		padding: 0 16px;
		font: inherit;
		font-weight: 600;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--surface);
		color: var(--text);
		cursor: pointer;
	}
	@media print {
		.asks {
			display: none;
		}
		.again {
			display: none;
		}
		.print {
			padding: 0;
			max-width: none;
		}
	}
</style>
