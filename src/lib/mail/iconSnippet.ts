// Petrel's icons as snippets, for Tern's Menu, AppBar and contextMenu,
// whose items take an icon snippet.
import { createRawSnippet, type Snippet } from 'svelte';
import { ICONS } from './icons';

const made = new Map<string, Snippet>();

export function icon(name: string): Snippet {
	let s = made.get(name);
	if (!s) {
		const path = ICONS[name] ?? '';
		s = createRawSnippet(() => ({
			render: () => `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${path}</svg>`
		}));
		made.set(name, s);
	}
	return s;
}
