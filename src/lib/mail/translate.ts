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
type Model = { prompt(text: string, o?: { responseConstraint?: object }): Promise<string>; destroy?(): void };
const g = globalThis as unknown as { Translator?: Api<Translator>; LanguageDetector?: Api<Detector>; Summarizer?: Api<Summarizer>; Writer?: Api<Writer>; LanguageModel?: Api<Model> };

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

export const canSuggest = () => typeof g.LanguageModel !== 'undefined';

/** Three short answers to a message, as Gmail's Smart Reply, from the
 * browser's on-device model (Chrome's Prompt API). Only when the model is
 * on the device already: it isn't downloaded for this. */
export async function suggestReplies(from: string, subject: string, text: string, to: string): Promise<string[]> {
	const lang = to.split('-')[0];
	const opts = (out: string) => ({ expectedInputs: [{ type: 'text', languages: [...new Set(['en', lang])] }], expectedOutputs: [{ type: 'text', languages: [out] }] });
	let out = lang;
	let state = await g.LanguageModel!.availability(opts(out)).catch(() => 'unavailable' as const);
	if (state !== 'available' && out !== 'en') {
		out = 'en';
		state = await g.LanguageModel!.availability(opts(out)).catch(() => 'unavailable' as const);
	}
	if (state !== 'available') return [];
	const m = await g.LanguageModel!.create(opts(out));
	try {
		const name = new Intl.DisplayNames(['en'], { type: 'language' }).of(out) ?? out;
		const prompt =
			`Suggest three short replies the user could send to this email, in ${name}, at most six words each. ` +
			'Make them differ in meaning (for example agree, decline, ask something). No greeting, no name, no signature.\n\n' +
			`From: ${from}\nSubject: ${subject}\n\n${text.slice(0, 4000)}`;
		const schema = { type: 'object', properties: { replies: { type: 'array', items: { type: 'string' }, minItems: 3, maxItems: 3 } }, required: ['replies'] };
		const res = JSON.parse(await m.prompt(prompt, { responseConstraint: schema })) as { replies?: unknown };
		let replies = (Array.isArray(res.replies) ? res.replies : []).filter((r): r is string => typeof r === 'string').map((r) => r.trim()).filter((r) => r && r.length <= 80).slice(0, 3);
		if (out !== lang && replies.length && canTranslate()) {
			const t = { sourceLanguage: out, targetLanguage: lang };
			if ((await g.Translator!.availability(t)) !== 'available') return [];
			const tr = await g.Translator!.create(t);
			replies = await Promise.all(replies.map((r) => tr.translate(r)));
		} else if (out !== lang) return [];
		return [...new Set(replies)];
	} finally {
		m.destroy?.();
	}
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
