<script lang="ts">
	import MailApp from '$lib/mail/MailApp.svelte';
	import type { Prefs } from '$lib/mail/types';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<MailApp user={data.user} accounts={data.accounts} prefs={data.prefs as Prefs} otherPrefs={data.otherPrefs ?? {}} apps={data.apps ?? []} files={data.files ?? null} solo={data.solo} />
