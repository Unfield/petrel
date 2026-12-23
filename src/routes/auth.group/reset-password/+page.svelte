<script lang="ts">
	import { brand } from '$lib/brand.svelte';
	import { t } from '@ternkit/tern';
	import { ResetPassword } from '@ternkit/tern/ui';
	import type { PageProps } from './$types';
	import { forms } from './$forms';

	let { data, form }: PageProps = $props();
</script>

<svelte:head><title>{t('acc.reset.title')} · {brand.name}</title></svelte:head>

<ResetPassword token={data.token} rules={forms.default} {form} forgotHref="/forgot-password" />
