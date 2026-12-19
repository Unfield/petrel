// The provider's file picker (PETREL_FILES), e.g. keel Office: a popup on
// another origin that talks to Petrel over postMessage. Protocol (README,
// "File picker"): Petrel opens <url>?mode=open|save&origin=<Petrel's
// origin>; the picker answers filepicker.ready, then
//   open: filepicker.files {files: [{name, type, data: Blob}]}
//         or filepicker.links {links: [{name, url}]}
//   save: Petrel sends filepicker.save {files: [{name, type, data: Blob}]},
//         the picker answers filepicker.saved {count, location}
// and filepicker.cancel when the user closes it. Messages count only from
// the picker's origin and window.

export const filePicker = $state<{ name: string; url: string }>({ name: '', url: '' });

export interface PickedFile {
	name: string;
	type: string;
	data: Blob;
}
export type PickerResult =
	| { type: 'filepicker.files'; files: PickedFile[] }
	| { type: 'filepicker.links'; links: { name: string; url: string }[] }
	| { type: 'filepicker.saved'; count: number; location?: string }
	| { type: 'filepicker.cancel' };

const done = new Set(['filepicker.files', 'filepicker.links', 'filepicker.saved', 'filepicker.cancel']);

/** Opens the picker; resolves with its answer, or null when it was closed. Throws when the browser blocked the popup. */
export function openPicker(mode: 'open' | 'save', send?: PickedFile[]): Promise<PickerResult | null> {
	const u = new URL(filePicker.url);
	u.searchParams.set('mode', mode);
	u.searchParams.set('origin', location.origin);
	const w = window.open(u.toString(), 'petrel-filepicker', 'popup,width=720,height=680');
	if (!w) return Promise.reject(new Error('popup blocked'));
	const origin = u.origin;
	return new Promise((resolve) => {
		const finish = (r: PickerResult | null) => {
			clearInterval(timer);
			removeEventListener('message', onmsg);
			resolve(r);
		};
		const onmsg = (e: MessageEvent) => {
			if (e.origin !== origin || e.source !== w) return;
			const m = e.data as { type?: string };
			if (m?.type === 'filepicker.ready') {
				if (mode === 'save' && send) w.postMessage({ type: 'filepicker.save', files: send }, origin);
				return;
			}
			if (m?.type && done.has(m.type)) finish(m as PickerResult);
		};
		// The user may close the popup without an answer.
		const timer = setInterval(() => w.closed && finish(null), 500);
		addEventListener('message', onmsg);
	});
}
