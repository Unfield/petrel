// Translation with the browser's own on-device model (Chrome's Translator
// and LanguageDetector APIs). Nothing leaves the device; browsers without
// them don't offer Translate.

type Detector = { detect(text: string): Promise<{ detectedLanguage: string; confidence: number }[]> };
type Translator = { translate(text: string): Promise<string> };
type Api<T> = {
	availability(o: object): Promise<'unavailable' | 'downloadable' | 'downloading' | 'available'>;
	create(o: object): Promise<T>;
};
const g = globalThis as unknown as { Translator?: Api<Translator>; LanguageDetector?: Api<Detector> };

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
