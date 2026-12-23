<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { t } from '@ternkit/tern';
	import { Button, Card } from '@ternkit/tern/ui';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	let copied = $state(false);
	const labels: Record<string, Parameters<typeof t>[0]> = { 'Message-ID': 'm.o.id', Date: 'm.o.date', From: 'm.o.from', To: 'm.o.to', Cc: 'm.o.cc', Subject: 'm.o.subject' };
	const tone = (r: string) => (r === 'pass' ? 'ok' : r === 'none' || r === 'neutral' ? 'none' : 'bad');
	async function copy() {
		await navigator.clipboard.writeText(data.source);
		copied = true;
		setTimeout(() => (copied = false), 1500);
	}
</script>

<svelte:head><title>{t('m.o.title')} · {brand.name}</title></svelte:head>

<div class="top">
	<h1>{t('m.o.title')}</h1>
	<div class="tools">
		<Button variant="secondary" size="sm" onclick={copy} data-testid="copy-source">{copied ? t('m.o.copied') : t('m.o.copy')}</Button>
		<Button variant="secondary" size="sm" href="/api/mail/raw?id={encodeURIComponent(data.id)}&download=1" download="message.eml">{t('m.r.download')}</Button>
	</div>
</div>

<Card>
	<dl class="facts" data-testid="original-facts">
		{#each data.fields as f (f.key)}
			<dt>{labels[f.key] ? t(labels[f.key]) : f.key}</dt>
			<dd>{f.value}</dd>
		{/each}
		{#each data.checks as c (c.name)}
			<dt>{c.name}</dt>
			<dd><span class="check {tone(c.result)}" data-testid="check-{c.name.toLowerCase()}">{c.result.toUpperCase()}</span>{#if c.detail}<span class="detail">{t('m.o.with', { domain: c.detail })}</span>{/if}</dd>
		{/each}
	</dl>
	{#if !data.checks.length}<p class="muted">{t('m.o.noChecks')}</p>{/if}
</Card>

<h2>{t('m.o.source')}</h2>
<pre class="src" data-testid="original-source">{data.source}</pre>
{#if data.cut}<p class="muted">{t('m.o.cut')}</p>{/if}

<style>
	.top { display: flex; justify-content: space-between; align-items: center; gap: 1rem; flex-wrap: wrap; margin-bottom: 1rem; }
	.tools { display: flex; gap: 0.5rem; }
	.facts { display: grid; grid-template-columns: max-content 1fr; gap: 0.5rem 1.25rem; margin: 0; }
	.facts dt { color: var(--tern-muted); font-size: 0.875rem; }
	.facts dd { margin: 0; overflow-wrap: anywhere; display: flex; gap: 0.5rem; align-items: baseline; flex-wrap: wrap; }
	.check { font-weight: 650; font-size: 0.8125rem; padding: 0.05rem 0.5rem; border-radius: 999px; }
	.check.ok { color: #16a34a; background: rgb(22 163 74 / 0.14); }
	.check.bad { color: #ea580c; background: rgb(234 88 12 / 0.14); }
	.check.none { color: var(--tern-muted); background: var(--tern-surface-2); }
	.detail, .muted { color: var(--tern-muted); font-size: 0.875rem; }
	h2 { font-size: 1rem; margin: 1.5rem 0 0.5rem; }
	.src { margin: 0; padding: 1rem; border: 1px solid var(--tern-border); border-radius: var(--tern-radius, 10px); background: var(--tern-surface-2); font-size: 0.8125rem; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 70vh; overflow: auto; }
</style>
