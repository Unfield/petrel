// Translation with the browser's own on-device model (Chrome's Translator
// and LanguageDetector APIs). Nothing leaves the device; browsers without
// them don't offer Translate.

type Detector = { detect(text: string): Promise<{ detectedLanguage: string; confidence: number }[]> };
type Translator = { translate(text: string): Promise<string> };
type Api<T> = {
	availability(o: object): Promise<'unavailable' | 'downloadable' | 'downloading' | 'available'>;
	create(o: object): Promise<T>;
};
type Summarizer = { summarize(text: string, o?: { context?: string }): Promise<string> };
type Writer = { write(task: string, o?: { context?: string }): Promise<string> };
const g = globalThis as unknown as { Translator?: Api<Translator>; LanguageDetector?: Api<Detector>; Summarizer?: Api<Summarizer>; Writer?: Api<Writer> };

export const canSummarize = () => typeof g.Summarizer !== 'undefined';

/** Key points of a message in the reader's language, written by the
 * browser's on-device model. Where it can't write that language, it
 * writes English and the Translator carries it over. */
export async function summarizeHtml(subject: string, html: string, to: string): Promise<string> {
	const target = to.split('-')[0];
	const text = plainText(html).slice(0, 12000);
	const base = { type: 'key-points', format: 'plain-text', length: 'short' };
	let out = target;
	if ((await g.Summarizer!.availability({ ...base, outputLanguage: target })) === 'unavailable') out = 'en';
	const s = await g.Summarizer!.create({ ...base, outputLanguage: out, sharedContext: 'An email. Subject: ' + subject });
	let sum = (await s.summarize(text)).trim();
	if (out !== target && canTranslate()) {
		const opts = { sourceLanguage: out, targetLanguage: target };
		if ((await g.Translator!.availability(opts)) !== 'unavailable') sum = await (await g.Translator!.create(opts)).translate(sum);
	}
	return sum;
}

export const canWrite = () => typeof g.Writer !== 'undefined';

/** Gmail's "Help me write": an email from what the user asks for, by the
 * browser's on-device model, as an answer to the quoted message if any. */
export async function writeMail(task: string, quoted: string, draft: string, to: string): Promise<string> {
	const lang = to.split('-')[0];
	const base = { tone: 'neutral', format: 'plain-text', length: 'medium', sharedContext: 'An email the user is writing. No signature, no placeholders in brackets.' };
	let out = lang;
	if ((await g.Writer!.availability({ ...base, outputLanguage: lang })) === 'unavailable') out = 'en';
	const w = await g.Writer!.create({ ...base, outputLanguage: out });
	let context = '';
	if (quoted) context += 'It answers this email:\n' + quoted.slice(0, 6000);
	if (draft) context += (context ? '\n\n' : '') + 'What the user has written so far:\n' + draft.slice(0, 3000);
	let text = (await w.write(task, context ? { context } : undefined)).trim();
	if (out !== lang && canTranslate()) {
		const opts = { sourceLanguage: out, targetLanguage: lang };
		if ((await g.Translator!.availability(opts)) !== 'unavailable') text = await (await g.Translator!.create(opts)).translate(text);
	}
	return text;
}

export const canTranslate = () => typeof g.Translator !== 'undefined' && typeof g.LanguageDetector !== 'undefined';

/** The message's text, without markup, quoted history kept. */
export function plainText(html: string): string {
	const doc = new DOMParser().parseFromString(html, 'text/html');
	doc.querySelectorAll('script,style,head').forEach((e) => e.remove());
	doc.querySelectorAll('br').forEach((e) => e.replaceWith('\n'));
	doc.querySelectorAll('p,div,li,tr,h1,h2,h3,h4,h5,h6,blockquote').forEach((e) => e.append('\n'));
	return (doc.body.textContent ?? '').replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim();
}

/** Translates subject and body into the reader's language; 'same' when
 * the message is in it already. The model may download first. */
export async function translateHtml(subject: string, html: string, to: string): Promise<'same' | { text: string; from: string }> {
	const target = to.split('-')[0];
	const text = plainText(html).slice(0, 20000);
	const detector = await g.LanguageDetector!.create({});
	const [best] = await detector.detect(subject + '\n' + text.slice(0, 2000));
	const from = best?.detectedLanguage && best.detectedLanguage !== 'und' ? best.detectedLanguage.split('-')[0] : 'en';
	if (from === target) return 'same';
	const opts = { sourceLanguage: from, targetLanguage: target };
	if ((await g.Translator!.availability(opts)) === 'unavailable') throw new Error(from + ' → ' + target);
	const tr = await g.Translator!.create(opts);
	// Paragraph by paragraph: the model works best on short pieces.
	const parts = await Promise.all(text.split(/\n{2,}/).map((p) => (p.trim() ? tr.translate(p) : Promise.resolve(p))));
	return { text: parts.join('\n\n'), from };
}
