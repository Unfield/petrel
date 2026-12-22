// Theme and language shared with other apps on a parent domain, such as
// keel's keel_theme and keel_lang cookies on keel.run (PETREL_SHARED_*):
// set in one app, the others follow. Off unless the server names the
// cookies; then the shared values win over Petrel's own.
import { i18n, setLocale } from '@ternkit/tern';

export type SharedConfig = { theme?: string; lang?: string; domain?: string };
export type Theme = 'light' | 'dark' | 'system';

export const shared = $state<{ cfg: SharedConfig | null; theme: Theme | '' }>({ cfg: null, theme: '' });

const THEMES = ['light', 'dark', 'system'];

function read(name?: string): string {
	if (!name || typeof document === 'undefined') return '';
	for (const part of document.cookie.split(';')) {
		const [k, ...v] = part.trim().split('=');
		if (k === name) return decodeURIComponent(v.join('='));
	}
	return '';
}

function write(name: string | undefined, value: string) {
	if (!name || typeof document === 'undefined' || read(name) === value) return;
	const domain = shared.cfg?.domain ? `; Domain=${shared.cfg.domain}` : '';
	const secure = location.protocol === 'https:' ? '; Secure' : '';
	document.cookie = `${name}=${encodeURIComponent(value)}${domain}; Path=/; Max-Age=31536000; SameSite=Lax${secure}`;
}

/** The shared theme now, or '' when there is none or it says something else. */
export function sharedTheme(): Theme | '' {
	const v = read(shared.cfg?.theme);
	return THEMES.includes(v) ? (v as Theme) : '';
}

/** Takes up what another app changed meanwhile: on focus and when the tab shows. */
export function syncShared() {
	if (!shared.cfg) return;
	shared.theme = sharedTheme();
	const l = read(shared.cfg.lang);
	if (l && l !== i18n.locale && i18n.locales.includes(l)) setLocale(l);
}

/** The user chose a theme in Petrel: the other apps get it too. */
export function shareTheme(v: Theme) {
	if (!shared.cfg?.theme) return;
	write(shared.cfg.theme, v);
	shared.theme = v;
}

/** The user chose a language in Petrel: it and the other apps switch. */
export function chooseLocale(l: string) {
	setLocale(l);
	if (shared.cfg?.lang) write(shared.cfg.lang, l);
}
