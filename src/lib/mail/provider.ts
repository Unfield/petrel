// Files given to the provider's file picker (keel Office), from wherever
// they are shown: kept there, or opened there as a copy to edit.
import { t } from '@ternkit/tern';
import { filePicker, openPicker, type PickedFile, type PickerResult } from './filepicker.svelte';

type File = { name: string; type: string; url: string };
type Notify = { notify: (msg: string, undo?: undefined, error?: boolean) => void };

/** What the provider can open to edit. */
export const editable = (name: string) => !!filePicker.url && /\.(docx?|xlsx?|pptx?|odt|ods|odp|rtf|csv)$/i.test(name);

async function load(files: File[] | Promise<File[]>): Promise<PickedFile[]> {
	const out: PickedFile[] = [];
	for (const a of await files) {
		const res = await fetch(a.url + '&download=1');
		if (!res.ok) throw new Error(res.statusText);
		out.push({ name: a.name, type: a.type, data: await res.blob() });
	}
	return out;
}

/** Hands files over. The popup opens on the click, or the browser would
 * block it; the files follow once they are loaded. */
export async function handOver(store: Notify, mode: 'save' | 'edit' | 'invoice', files: PickedFile[] | Promise<PickedFile[]>): Promise<(PickerResult & { type: 'filepicker.saved' }) | null> {
	const sent = Promise.resolve(files);
	sent.catch((e) => store.notify(t('m.r.saveFailed', { x: e instanceof Error ? e.message : '' }), undefined, true));
	try {
		const r = await openPicker(mode, sent);
		return r?.type === 'filepicker.saved' ? r : null;
	} catch {
		store.notify(t('m.c.popupBlocked'), undefined, true);
		return null;
	}
}

const kept = (store: Notify, r: { count: number; location?: string }) => store.notify(t('m.r.savedTo', { n: r.count, x: r.location || filePicker.name }));

export async function keepFiles(store: Notify, files: File[] | Promise<File[]>) {
	const r = await handOver(store, 'save', load(files));
	if (r) kept(store, r);
}

export async function editCopy(store: Notify, file: File | Promise<File>) {
	const r = await handOver(store, 'edit', load(Promise.resolve(file).then((f) => [f])));
	if (r?.edited) store.notify(t('m.r.editOpened', { x: filePicker.name }));
	else if (r) kept(store, r);
}

export async function fileInvoice(store: Notify, file: File) {
	const r = await handOver(store, 'invoice', load([file]));
	if (r) store.notify(t('m.r.invoiceFiled', { x: r.location || filePicker.name }));
}
