// Read aloud, as Outlook has it: the browser's own speech, the message's
// language where the browser can tell it.
import { canTranslate } from './translate';

export const speech = $state<{ id: string; state: '' | 'playing' | 'paused' }>({ id: '', state: '' });
export const canSpeak = () => typeof speechSynthesis !== 'undefined';

/** The text worth reading: no quoted history, no signature separator on. */
export function readableText(html: string): string {
	const doc = new DOMParser().parseFromString(html, 'text/html');
	doc.querySelectorAll('script,style,head,blockquote,.gmail_quote,.petrel-quote,[data-petrel-quote]').forEach((e) => e.remove());
	doc.querySelectorAll('br').forEach((e) => e.replaceWith('\n'));
	doc.querySelectorAll('p,div,li,tr,h1,h2,h3,h4,h5,h6').forEach((e) => e.append('\n'));
	let text = (doc.body.textContent ?? '').replace(/[ \t\u00a0]+/g, ' ').replace(/ *\n */g, '\n');
	const sig = text.search(/\n-- ?\n/);
	if (sig > 0) text = text.slice(0, sig);
	return text.replace(/\n{2,}/g, '\n\n').trim();
}

// Pieces of at most a few sentences: Chrome stops long utterances early.
function pieces(text: string): string[] {
	const out: string[] = [];
	for (const para of text.split(/\n+/)) {
		let cur = '';
		for (const s of para.match(/[^.!?…]+[.!?…]*\s*/g) ?? [para]) {
			if ((cur + s).length > 220 && cur) (out.push(cur.trim()), (cur = ''));
			cur += s;
		}
		if (cur.trim()) out.push(cur.trim());
	}
	return out;
}

async function language(text: string, fallback: string): Promise<string> {
	if (!canTranslate()) return fallback;
	try {
		const d = await (globalThis as unknown as { LanguageDetector: { create(o: object): Promise<{ detect(t: string): Promise<{ detectedLanguage: string }[]> }> } }).LanguageDetector.create({});
		const [best] = await d.detect(text.slice(0, 1500));
		return best?.detectedLanguage && best.detectedLanguage !== 'und' ? best.detectedLanguage : fallback;
	} catch {
		return fallback;
	}
}

export async function speak(id: string, text: string, fallbackLang: string) {
	stopSpeaking();
	speech.id = id;
	speech.state = 'playing';
	const lang = await language(text, fallbackLang);
	if (speech.id !== id) return;
	const list = pieces(text);
	list.forEach((p, i) => {
		const u = new SpeechSynthesisUtterance(p);
		u.lang = lang;
		if (i === list.length - 1) u.onend = () => speech.id === id && stopSpeaking();
		u.onerror = (e) => e.error !== 'interrupted' && e.error !== 'canceled' && speech.id === id && stopSpeaking();
		speechSynthesis.speak(u);
	});
	if (!list.length) stopSpeaking();
}

export function pauseSpeaking() {
	if (speech.state === 'playing') (speechSynthesis.pause(), (speech.state = 'paused'));
	else if (speech.state === 'paused') (speechSynthesis.resume(), (speech.state = 'playing'));
}

export function stopSpeaking() {
	speech.id = '';
	speech.state = '';
	if (canSpeak()) speechSynthesis.cancel();
}
