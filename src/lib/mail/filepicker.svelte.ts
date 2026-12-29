// The provider's file picker (PETREL_FILES), e.g. keel Office: a popup on
// another origin that talks to Petrel over postMessage. Protocol (README,
// "File picker"): Petrel opens <url>?mode=open|save&origin=<Petrel's
// origin>; the picker answers filepicker.ready, then
//   open: filepicker.files {files: [{name, type, data: Blob}]}
//         or filepicker.links {links: [{name, url}]}
//   save: Petrel sends filepicker.save {files: [{name, type, data: Blob}]},
//         the picker answers filepicker.saved {count, location}
//   edit: as save, with one file; the picker keeps a copy, answers
//         filepicker.saved {count, location, items: [{id, name, url}]} and
//         goes to the copy's editor itself. A picker that doesn't know
//         edit reports another mode in filepicker.ready: Petrel then
//         turns the popup into a save.
//   link: as save; the picker keeps the files and answers
//         filepicker.links with a link to each. One that doesn't know
//         link is turned into a save too.
// and filepicker.cancel when the user closes it. Messages count only from
// the picker's origin and window.

export const filePicker = $state<{ name: string; url: string; invoices: boolean }>({ name: '', url: '', invoices: false });

export interface PickedFile {
	name: string;
	type: string;
	data: Blob;
}
export type PickerResult =
	| { type: 'filepicker.files'; files: PickedFile[] }
	| { type: 'filepicker.links'; links: { name: string; url: string }[] }
	| { type: 'filepicker.saved'; count: number; location?: string; items?: { id: string; name: string; url: string }[]; edited?: boolean }
	| { type: 'filepicker.cancel' };

const done = new Set(['filepicker.files', 'filepicker.links', 'filepicker.saved', 'filepicker.cancel']);

function pickerURL(mode: string): URL {
	const u = new URL(filePicker.url);
	u.searchParams.set('mode', mode);
	u.searchParams.set('origin', location.origin);
	return u;
}

/**
 * Opens the picker, right away so the browser allows the popup; the files
 * to save may still be loading. Resolves with its answer, or null when it
 * was closed; a save that was asked as edit says edited: false. Throws
 * when the browser blocked the popup.
 */
export function openPicker(mode: 'open' | 'save' | 'edit' | 'link' | 'invoice', send?: PickedFile[] | Promise<PickedFile[]>): Promise<PickerResult | null> {
	const u = pickerURL(mode);
	const w = window.open(u.toString(), 'petrel-filepicker', mode === 'edit' ? '' : 'popup,width=720,height=680');
	if (!w) return Promise.reject(new Error('popup blocked'));
	const origin = u.origin;
	let fellBack = false;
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
				if ((mode === 'edit' || mode === 'link') && !fellBack && (m as { mode?: string }).mode !== mode) {
					// An older picker: just keep the file.
					fellBack = true;
					w.location.href = pickerURL('save').toString();
					return;
				}
				if (mode !== 'open' && send) {
					Promise.resolve(send).then(
						(files) => w.postMessage({ type: 'filepicker.save', files }, origin),
						() => (w.close(), finish(null))
					);
				}
				return;
			}
			if (m?.type === 'filepicker.saved') return finish({ ...(m as PickerResult & { type: 'filepicker.saved' }), edited: mode === 'edit' && !fellBack });
			if (m?.type && done.has(m.type)) finish(m as PickerResult);
		};
		// The user may close the popup without an answer.
		const timer = setInterval(() => w.closed && finish(null), 500);
		addEventListener('message', onmsg);
	});
}
