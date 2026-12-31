// Finding text in the open conversation: across its messages, folded ones
// too, which the browser's own search doesn't see.

const BLOCK = /^(ADDRESS|ARTICLE|ASIDE|BLOCKQUOTE|BODY|CENTER|DD|DIV|DL|DT|FIGURE|FOOTER|FORM|H[1-6]|HEADER|HR|LI|MAIN|OL|P|PRE|SECTION|TABLE|TBODY|TD|TH|TR|UL)$/;

/** Without accents, as browsers search; every sign stays one sign. */
const plainer = (s: string) => s.replace(/[\u00c0-\u024f\u1e00-\u1eff]/g, (c) => c.normalize('NFD')[0]);

/** Where a text is in a document, also across bold words and broken lines,
 * and how often it is in what is hidden: a folded quote. */
export function findIn(d: Document, query: string): { ranges: Range[]; quoted: number } {
	const ranges: Range[] = [];
	let quoted = 0;
	const words = plainer(query).trim().split(/\s+/).filter(Boolean);
	if (!words.length || !d.body) return { ranges, quoted };
	const re = new RegExp(words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('\\s+'), 'gi');
	let text = '';
	const nodes: { node: Text; at: number }[] = [];
	const walk = d.createTreeWalker(d.body, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT, (n) => (/^(STYLE|SCRIPT|TITLE|BUTTON)$/.test(n.nodeName) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT));
	let within: Element | null = null;
	for (let n = walk.nextNode(); n; n = walk.nextNode()) {
		if (n.nodeName === 'BR') text += '\n';
		if (n.nodeType !== 3) continue;
		// Nothing is found from one paragraph into the next.
		let block = n.parentElement;
		while (block && !BLOCK.test(block.nodeName)) block = block.parentElement;
		if (block !== within) text += '\0';
		within = block;
		nodes.push({ node: n as Text, at: text.length });
		text += plainer((n as Text).data);
	}
	let i = 0;
	const place = (at: number, end: boolean) => {
		while (i + 1 < nodes.length && (end ? nodes[i + 1].at < at : nodes[i + 1].at <= at)) i++;
		return [nodes[i].node, Math.min(at - nodes[i].at, nodes[i].node.data.length)] as const;
	};
	for (const m of text.matchAll(re)) {
		const r = d.createRange();
		r.setStart(...place(m.index, false));
		r.setEnd(...place(m.index + m[0].length, true));
		const el = r.startContainer.parentElement;
		if (el?.closest('.petrel-quote-hidden')) quoted++;
		// Newsletters hide a line for the preview in the list.
		else if (el?.checkVisibility?.() !== false) ranges.push(r);
		if (ranges.length >= 2000) break;
	}
	return { ranges, quoted };
}

type Hit = { id: string; n: number; range: Range };

/** The search in the open conversation: what is looked for, and where it is. */
export class Find {
	open = $state(false);
	query = $state('');
	/** Quotes are looked into when it is nowhere else. */
	deep = $state(false);
	// Counted rather than kept as state: messages report while their effects
	// are torn down, when state still reads as it was before.
	#found = new Map<string, { ranges: Range[]; quoted: number }>();
	#turn = $state(0);
	#at = $state.raw<{ id: string; n: number } | null>(null);
	#order: () => string[];
	#marked: (Window & typeof globalThis) | null = null;

	constructor(order: () => string[]) {
		this.#order = order;
	}

	hits = $derived.by<Hit[]>(() => (void this.#turn, this.#order()).flatMap((id) => (this.#found.get(id)?.ranges ?? []).map((range, n) => ({ id, n, range }))));
	/** Which of them is shown, from 0; -1 before. */
	index = $derived(this.hits.findIndex((h) => h.id === this.#at?.id && h.n === this.#at.n));
	quoted = $derived((void this.#turn, [...this.#found.values()].reduce((n, f) => n + f.quoted, 0)));

	/** A message says what it has; null when it is folded. */
	report(id: string, found: { ranges: Range[]; quoted: number } | null) {
		if (found) this.#found.set(id, found);
		else this.#found.delete(id);
		this.#turn++;
	}
	look(query: string) {
		this.query = query;
		this.deep = false;
		this.#at = null;
	}
	close() {
		this.open = false;
		this.look('');
		this.#mark(null);
	}
	/** Goes on or back, round at the end. */
	step(by: number) {
		const n = this.hits.length;
		if (n) this.to(this.hits[(Math.max(0, this.index) + by + n) % n]);
	}
	to(hit: Hit) {
		this.#at = { id: hit.id, n: hit.n };
	}
	#mark(range: Range | null) {
		const w = (range?.startContainer.ownerDocument?.defaultView ?? null) as (Window & typeof globalThis) | null;
		if (this.#marked && this.#marked !== w) this.#marked.CSS?.highlights?.delete('petrel-now');
		this.#marked = w;
		if (!range || !w?.CSS?.highlights) return;
		const h = new w.Highlight(range);
		h.priority = 1;
		w.CSS.highlights.set('petrel-now', h);
	}
	/** Where a place in a message is on the page. */
	#top(range: Range): number {
		const frame = range.startContainer.ownerDocument?.defaultView?.frameElement;
		return (frame?.getBoundingClientRect().top ?? 0) + range.getBoundingClientRect().top;
	}
	/** Marks the one shown and brings it into view: the first from where one
	 * is reading, at first. */
	show(box: HTMLElement) {
		const view = box.getBoundingClientRect();
		if (this.index < 0 && this.hits.length) this.to(this.hits.find((h) => this.#top(h.range) >= view.top) ?? this.hits[this.hits.length - 1]);
		const hit = this.hits[this.index];
		this.#mark(hit?.range ?? null);
		if (!hit) return;
		const top = this.#top(hit.range);
		if (top < view.top + 40 || top > view.bottom - 60) box.scrollTo({ top: box.scrollTop + top - view.top - view.height / 3 });
	}
}
