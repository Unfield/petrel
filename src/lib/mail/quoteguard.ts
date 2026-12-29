/** Keeps a quoted message that is folded away out of reach of what's done to
 * the text above it: a selection ends before it, and deleting forward at the
 * end of the text doesn't pull it in. Nobody would see it happen. */
export const guardQuote = (folded: () => boolean) => (body: HTMLElement) => {
	const quoteOf = () => (folded() ? body.querySelector<HTMLElement>(':scope > blockquote') : null);
	/** Whether a place is in the quote, or after it. */
	const beyond = (quote: Element, node: Node, offset: number) => {
		if (quote.contains(node)) return true;
		if (node === body) return offset > [...body.childNodes].indexOf(quote);
		return !!(quote.compareDocumentPosition(node) & Node.DOCUMENT_POSITION_FOLLOWING);
	};
	const select = () => {
		const quote = quoteOf(), sel = getSelection(), last = quote?.previousSibling;
		if (!quote || !last || !sel?.focusNode || !sel.anchorNode || sel.isCollapsed || !body.contains(sel.anchorNode) || !body.contains(sel.focusNode)) return;
		if (!beyond(quote, sel.focusNode, sel.focusOffset) || beyond(quote, sel.anchorNode, sel.anchorOffset)) return;
		if (last instanceof HTMLBRElement) sel.extend(body, [...body.childNodes].indexOf(last));
		else sel.extend(last, last instanceof Element ? last.childNodes.length : (last.textContent?.length ?? 0));
	};
	const before = (e: InputEvent) => {
		const quote = /^delete.*Forward$/.test(e.inputType) && getSelection()?.isCollapsed ? quoteOf() : null;
		if (quote && e.getTargetRanges().some((r) => beyond(quote, r.endContainer, r.endOffset) && !beyond(quote, r.startContainer, r.startOffset))) e.preventDefault();
	};
	document.addEventListener('selectionchange', select);
	body.addEventListener('beforeinput', before);
	return () => {
		document.removeEventListener('selectionchange', select);
		body.removeEventListener('beforeinput', before);
	};
};
