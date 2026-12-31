<script lang="ts">
	import { t, type MessageKey } from '@ternkit/tern';
	import { modal } from './focus';
	import Icon from './Icon.svelte';
	import { boundTo, isKeyFor, keyOf, shown, usable, usual, withKey, type KeyFor } from './keymap';
	import type { MailStore } from './store.svelte';
	import { isMac } from './util';

	let { store }: { store: MailStore } = $props();
	const mod = isMac() ? '⌘' : 'Ctrl';
	const nav: [string, string[]][] = [['next', ['J']], ['prev', ['K']], ['open', ['Enter']], ['messages', ['N', 'P']], ['page', [t('m.h.space')]], ['back', ['U']], ['search', ['/']], ['find', [mod, 'F']], ['palette', [mod, 'K']], ['help', ['?']], ['close', ['Esc']], ['goInbox', ['G', 'I']], ['goStarred', ['G', 'S']], ['goSent', ['G', 'T']], ['goDrafts', ['G', 'D']], ['goArchive', ['G', 'A']], ['goTasks', ['G', 'K']], ['goContacts', ['G', 'C']]];
	const acts: [string, string[]][] = [['compose', ['C']], ['composeApart', ['Shift', 'C']], ['reply', ['R']], ['replyAll', ['A']], ['forward', ['F']], ['archive', ['E']], ['delete', ['#']], ['star', ['S']], ['move', ['V']], ['label', ['L']], ['snooze', ['B']], ['mute', ['M']], ['task', ['Shift', 'T']], ['select', ['X']], ['selectRange', ['Shift', '↑ ↓']], ['selectAll', [mod, 'A']], ['selectNone', ['*', 'N']], ['spam', ['!']], ['undo', ['Z']], ['read', ['Shift', 'I']], ['unread', ['Shift', 'U']], ['expandAll', [';']], ['collapseAll', [':']]];
	const write: [string, string[]][] = [['send', [mod, 'Enter']], ['sendArchive', [mod, 'Shift', 'Enter']], ['ccBcc', [mod, 'Shift', 'C B']], ['bold', [mod, 'B']], ['italic', [mod, 'I']], ['underline', [mod, 'U']], ['strike', [mod, 'Shift', 'X']], ['lists', [mod, 'Shift', '7 8']], ['link', [mod, 'K']], ['clear', [mod, '\\']], ['saveClose', ['Esc']]];
	const cal: [string, string[]][] = [['calToday', ['T']], ['calNext', ['J']], ['calPrev', ['K']], ['calDay', ['D']], ['calWork', ['X']], ['calWeek', ['W']], ['calMonth', ['M']], ['calYear', ['Y']], ['calAgenda', ['A']], ['calNew', ['C']], ['calEdit', ['E']], ['calUndo', ['Z']], ['calClip', [mod, 'C X V']], ['calPick', [mod, t('m.h.click')]], ['calSearch', ['/']]];
	const ops: [string, string][] = [['sFrom', 'from:anna'], ['sTo', 'to:bob@firma.de'], ['sSubject', 'subject:"Q3 Plan"'], ['sAttach', 'has:attachment'], ['sType', 'has:pdf'], ['sFile', 'filename:invoice'], ['sUnread', 'is:unread'], ['sStarred', 'is:starred'], ['sIn', 'in:sent'], ['sOr', 'from:(anna OR ben)'], ['sNot', '-newsletter'], ['sLabel', 'label:work'], ['sNewer', 'newer_than:7d'], ['sBefore', 'before:2026-12-01'], ['sLarger', 'larger:10M'], ['sPhrase', '"genau diese Worte"']];
	const close = () => (store.ui.help = false);

	// A key of one's own: click the one shown, press another.
	let changing = $state<KeyFor | ''>('');
	let said = $state('');
	const name = (id: string) => t(`m.h.${id}` as MessageKey);
	const give = (id: KeyFor, key: string) => {
		const before = boundTo(store.prefs.keys, key, id);
		store.setPref('keys', withKey(store.prefs.keys, id, key));
		said = before && before !== id ? t('m.h.swapped', { name: name(before), key: shown(keyOf(store.prefs.keys, before)).join(' ') }) : '';
		changing = '';
	};
	function press(e: KeyboardEvent, id: KeyFor) {
		if (changing !== id || e.key === 'Tab') return;
		if (['Shift', 'Control', 'Alt', 'Meta', 'AltGraph', 'CapsLock', 'Dead'].includes(e.key)) return;
		e.preventDefault();
		e.stopPropagation();
		if (e.key === 'Escape') return void ((changing = ''), (said = ''));
		if (e.key === 'Backspace') return give(id, usual(id));
		if (e.ctrlKey || e.metaKey || e.altKey || !usable(e.key)) return void (said = t('m.h.notThis'));
		give(id, e.key);
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="modal-wrap" onclick={(e) => e.target === e.currentTarget && close()}>
	<div class="help keys" role="dialog" aria-modal="true" {@attach modal} aria-label={t('m.h.title')}>
		<div class="help-head"><h2>{t('m.h.title')}</h2><button class="icon-btn" onclick={close} aria-label="Close"><Icon name="x" /></button></div>
		{#if store.prefs.keysOff}<p class="keys-off">{t('m.h.off')} <button onclick={() => store.setPref('keysOff', undefined)}>{t('m.h.turnOn')}</button></p>{/if}
		<div class="own-hint">
			<span role="status">{changing ? t('m.h.pressHint') : ''}{said ? ' ' + said : ''}{!changing && !said ? t('m.h.hint') : ''}</span>
			{#if store.prefs.keys}<button class="btn sm" onclick={() => (store.setPref('keys', undefined), (said = ''))} data-testid="keys-reset">{t('m.h.reset')}</button>{/if}
		</div>
		<div class="keys-body">
		<div class="help-grid">
			{#each [[['nav', nav], ['cal', cal]], [['actions', acts], ['writing', write]]] as [string, [string, string[]][]][][] as column, i (i)}
				<div>
					{#each column as [title, rows] (title)}
					<h3>{t(`m.h.${title}` as MessageKey)}</h3>
					{#each rows as [k, keys] (k)}
						<div class="hk">
							<span>{name(k)}</span>
							{#if isKeyFor(k)}
								{const now = $derived(shown(keyOf(store.prefs.keys, k)))}
								<button class={['own', { wait: changing === k, mine: !!store.prefs.keys?.[k] }]} onclick={() => ((changing = changing === k ? '' : k), (said = ''))} onkeydown={(e) => press(e, k)} onblur={() => changing === k && (changing = '')} title={t('m.h.change')} aria-label={changing === k ? t('m.h.press') : `${name(k)}: ${now.join(' ')}. ${t('m.h.change')}`} data-key={k}>
									{#if changing === k}{t('m.h.press')}{:else}{#each now as key (key)}<span class="kbd">{key}</span>{/each}{/if}
								</button>
							{:else}<span>{#each keys as key (key)}<span class="kbd">{key}</span>{/each}</span>{/if}
						</div>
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
</div>

<style>
	/* The list is longer than most windows: it scrolls below the title and
	 * what is said about a key. */
	.modal-wrap { padding-top: min(7vh, 60px); }
	.keys { display: flex; flex-direction: column; max-height: 100%; }
	.keys > :global(*) { flex: none; }
	.keys > .keys-body { flex: 0 1 auto; min-height: 0; margin-top: 8px; overflow-y: auto; overscroll-behavior: contain; }
	.own-hint { display: flex; align-items: center; gap: 12px; min-height: 32px; margin: 12px 22px 0; font-size: 13px; color: var(--text-3); }
	.own-hint > span { flex: 1; }
	.own { display: flex; align-items: center; gap: 4px; min-height: 26px; margin-inline-end: -4px; padding: 0 4px; border: 1px solid transparent; border-radius: 8px; background: none; color: var(--accent-ink); font: inherit; font-size: 12.5px; cursor: pointer; }
	.own:hover, .own.wait { border-color: var(--accent); }
	.own.mine .kbd { color: var(--accent-ink); border-color: var(--accent); }
	@media (hover: none) { .own-hint { display: none; } .own { pointer-events: none; } }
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
