<script lang="ts">
	import { t, type MessageKey } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import type { MailStore } from './store.svelte';
	import { isMac } from './util';

	let { store }: { store: MailStore } = $props();
	const mod = isMac() ? '⌘' : 'Ctrl';
	const nav: [string, string[]][] = [['next', ['J']], ['prev', ['K']], ['open', ['Enter']], ['messages', ['N', 'P']], ['page', [t('m.h.space')]], ['back', ['U']], ['search', ['/']], ['find', [mod, 'F']], ['palette', [mod, 'K']], ['help', ['?']], ['close', ['Esc']], ['goInbox', ['G', 'I']], ['goStarred', ['G', 'S']], ['goSent', ['G', 'T']], ['goDrafts', ['G', 'D']], ['goArchive', ['G', 'A']], ['goTasks', ['G', 'K']], ['goContacts', ['G', 'C']]];
	const acts: [string, string[]][] = [['compose', ['C']], ['composeApart', ['Shift', 'C']], ['reply', ['R']], ['replyAll', ['A']], ['forward', ['F']], ['archive', ['E']], ['delete', ['#']], ['star', ['S']], ['move', ['V']], ['label', ['L']], ['snooze', ['B']], ['mute', ['M']], ['task', ['Shift', 'T']], ['select', ['X']], ['selectRange', ['Shift', '↑ ↓']], ['selectAll', [mod, 'A']], ['selectNone', ['*', 'N']], ['spam', ['!']], ['undo', ['Z']], ['read', ['Shift', 'I']], ['unread', ['Shift', 'U']], ['expandAll', [';']], ['collapseAll', [':']]];
	const write: [string, string[]][] = [['send', [mod, 'Enter']], ['sendArchive', [mod, 'Shift', 'Enter']], ['ccBcc', [mod, 'Shift', 'C B']], ['bold', [mod, 'B']], ['italic', [mod, 'I']], ['underline', [mod, 'U']], ['strike', [mod, 'Shift', 'X']], ['lists', [mod, 'Shift', '7 8']], ['link', [mod, 'K']], ['clear', [mod, '\\']], ['saveClose', ['Esc']]];
	const cal: [string, string[]][] = [['calToday', ['T']], ['calMove', ['J', 'K']], ['calViews', ['D', 'W', 'M', 'Y', 'A']], ['calWork', ['X']], ['calNew', ['C']], ['calClip', [mod, 'C X V']], ['calPick', [mod, t('m.h.click')]], ['calSearch', ['/']]];
	const ops: [string, string][] = [['sFrom', 'from:anna'], ['sTo', 'to:bob@firma.de'], ['sSubject', 'subject:"Q3 Plan"'], ['sAttach', 'has:attachment'], ['sType', 'has:pdf'], ['sFile', 'filename:invoice'], ['sUnread', 'is:unread'], ['sStarred', 'is:starred'], ['sIn', 'in:sent'], ['sOr', 'from:(anna OR ben)'], ['sNot', '-newsletter'], ['sLabel', 'label:work'], ['sNewer', 'newer_than:7d'], ['sBefore', 'before:2026-12-01'], ['sLarger', 'larger:10M'], ['sPhrase', '"genau diese Worte"']];
	const close = () => (store.ui.help = false);
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()}>
	<div class="help" role="dialog" aria-modal="true" {@attach modal} aria-label={t('m.h.title')}>
		<div class="help-head"><h2>{t('m.h.title')}</h2><button class="icon-btn" onclick={close} aria-label="Close"><Icon name="x" /></button></div>
		{#if store.prefs.keysOff}<p class="keys-off">{t('m.h.off')} <button onclick={() => store.setPref('keysOff', undefined)}>{t('m.h.turnOn')}</button></p>{/if}
		<div class="help-grid">
			{#each [[['nav', nav], ['cal', cal]], [['actions', acts], ['writing', write]]] as [string, [string, string[]][]][][] as column, i (i)}
				<div>
					{#each column as [title, rows] (title)}
					<h3>{t(`m.h.${title}` as MessageKey)}</h3>
					{#each rows as [k, keys] (k)}
						<div class="hk"><span>{t(`m.h.${k}` as MessageKey)}</span><span>{#each keys as key (key)}<span class="kbd">{key}</span>{/each}</span></div>
					{/each}
					{/each}
				</div>
			{/each}
		</div>
		<div class="help-search">
			<h3>{t('m.h.searchOps')}</h3>
			<div class="help-ops">
				{#each ops as [k, ex] (k)}
					<div class="hk"><span>{t(`m.h.${k}` as MessageKey)}</span><code>{ex}</code></div>
				{/each}
			</div>
		</div>
	</div>
</div>

<style>
	.keys-off { margin: 14px 24px 0; padding: 10px 14px; border-radius: 10px; background: var(--surface-2); color: var(--text); font-size: 14px; }
	.keys-off button { border: 0; padding: 0 4px; background: none; color: var(--accent-ink); font: inherit; font-weight: 600; cursor: pointer; }
	.keys-off button:hover { text-decoration: underline; }
	.help-grid h3:not(:first-child) { margin-top: 22px; }
	.help-search {
		padding: 0 22px 20px;
	}
	.help-ops {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
		column-gap: 28px;
	}
	.help-ops code {
		font-size: 12px;
		padding: 2px 6px;
		border-radius: 6px;
		background: var(--surface-2, var(--hover));
		color: var(--text-2);
		white-space: nowrap;
	}
</style>
