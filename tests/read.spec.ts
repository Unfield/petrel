import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';

// Needs `go run ./cmd/devmail -many 700`: PETREL_DEVMAIL=1 npm run test:e2e
test.skip(!process.env.PETREL_DEVMAIL, 'needs cmd/devmail');
test.describe.configure({ mode: 'default' });
let page: Page;

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext({ locale: 'en-US' })).newPage();
	await page.goto('/signup');
	await page.locator('input[type=email]').fill(`${randomUUID()}@petrel.test`);
	const name = page.locator('form input:visible').first();
	if ((await name.getAttribute('type')) !== 'email') await name.fill('Sam Taylor');
	for (const x of await page.locator('input[type=password]').all()) await x.fill(randomUUID());
	await page.locator('form button[type=submit]').first().click();
	await page.waitForURL('**/mail');
	await page.goto('/settings/mailboxes');
	await page.getByRole('button', { name: 'Use the dev mail server' }).click();
	for (const f of await page.locator('input:visible').all()) if ((await f.inputValue()) === 'sam@petrel.test') await f.fill('sam.taylor@northwind.test');
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Connect', exact: true }).click();
	await expect(page.getByRole('button', { name: /disconnect|remove/i }).first()).toBeVisible();
});

const shot = async (n: string) => process.env.SHOTS && (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/read-${n}.png` }));
const inline = () => page.getByTestId('inline-reply');
const body = () => page.locator('.compose:not(.min) .c-body');
async function roadmap() {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await expect(page.locator('.reader-inner h1')).toContainText('Q4 roadmap');
}

test('a conversation says when the rest of it could not be loaded', async () => {
	const thread = (url: URL) => url.pathname === '/api/mail/thread';
	await page.route(thread, (r) => r.fulfill({ status: 502, contentType: 'application/json', body: '{"message":"Down"}' }));
	await roadmap();
	const note = page.getByTestId('thread-partial');
	await expect(note).toBeVisible();
	expect(await page.locator('.msg').count()).toBeLessThan(3);
	await shot('partial');
	// Again, and it still fails.
	await note.getByRole('button', { name: 'Try again' }).click();
	await expect(note.getByRole('button', { name: 'Try again' })).toBeEnabled();
	await expect(note).toBeVisible();
	await page.setViewportSize({ width: 390, height: 800 });
	await shot('partial-phone');
	await page.setViewportSize({ width: 1280, height: 800 });
	// Another conversation, whole, doesn't say so.
	await page.unroute(thread);
	await page.locator('.row', { hasText: 'API rate limits' }).click();
	await expect(page.locator('.reader-inner h1')).toContainText('API rate limits');
	await expect(note).toHaveCount(0);
	await page.route(thread, (r) => r.fulfill({ status: 502, contentType: 'application/json', body: '{"message":"Down"}' }));
	await roadmap();
	await expect(note).toBeVisible();
	await page.unroute(thread);
	await note.getByRole('button', { name: 'Try again' }).click();
	await expect(page.locator('.msg')).toHaveCount(3);
	await expect(note).toHaveCount(0);
	// What was loaded before stays, and says nothing.
	await page.route(thread, (r) => r.fulfill({ status: 502, contentType: 'application/json', body: '{"message":"Down"}' }));
	const again = page.waitForResponse((r) => thread(new URL(r.url())));
	await page.evaluate(() => (dispatchEvent(new Event('offline')), dispatchEvent(new Event('online'))));
	await again;
	await page.waitForTimeout(200);
	await expect(page.locator('.msg')).toHaveCount(3);
	await expect(note).toHaveCount(0);
	await page.unroute(thread);
});

test('a conversation starts at what is new, with details on demand', async () => {
	await roadmap();
	await expect(page.locator('.msg')).toHaveCount(3);
	await expect(page.locator('.msg:not(.collapsed)')).toHaveCount(1);
	await expect(page.locator('.msg').last().locator('.mh-who')).toContainText('Jonas');
	await page.getByTestId('details').click();
	const d = page.locator('.mh-details');
	await expect(d).toContainText('anna');
	await expect(d).toContainText('@northwind.test');
	await shot('details');
	await page.getByTestId('details').click();
	await expect(d).toHaveCount(0);
});

test('an answer is written under the conversation', async () => {
	await roadmap();
	await page.keyboard.press('a');
	await expect(inline()).toBeVisible();
	await expect(inline().locator('.c-body')).toBeFocused();
	await expect(page.locator('.reply-bar')).toHaveCount(0);
	await expect(inline().locator('.rcpt .who')).toHaveCount(3);
	await page.keyboard.type('Sounds good to me');
	// The line being written is above the buttons, also as it grows.
	const clear = () => page.evaluate(() => {
		const at = getSelection()!.getRangeAt(0).getBoundingClientRect();
		const box = document.querySelector('.reader-scroll')!.getBoundingClientRect();
		return at.bottom <= document.querySelector('.compose.inline .c-foot')!.getBoundingClientRect().top && at.top >= box.top;
	});
	await expect.poll(clear).toBe(true);
	await shot('inline');
	for (let i = 0; i < 12; i++) {
		await page.keyboard.press('Enter');
		await page.keyboard.type(`Line ${i}`);
		await expect.poll(clear).toBe(true);
	}
	await expect(inline().locator('.c-body.folded > blockquote')).toHaveCount(1);
	expect(await inline().locator('.c-body > blockquote').evaluate((e) => e.clientHeight)).toBe(0);
	await shot('inline-long');
	// Typing over everything leaves the quote below, which isn't seen.
	await page.keyboard.press('ControlOrMeta+a');
	await page.keyboard.type('Sounds good to me');
	await expect(inline().locator('.c-body')).not.toContainText('Line');
	expect(await inline().locator('.c-body').evaluate((e) => [...e.childNodes].filter((n) => (n as Element).tagName !== 'BLOCKQUOTE').map((n) => n.textContent).join(''))).toContain('Sounds good to me');
	// The quote is folded, but there.
	await expect(page.getByTestId('unfold')).toBeVisible();
	await expect(inline().locator('.c-body > blockquote')).toHaveCount(1);
	// Another conversation: it waits as a window; back again: under it.
	await page.locator('.row', { hasText: 'API rate limits' }).click();
	await expect(inline()).toHaveCount(0);
	await expect(page.locator('.compose.min')).toBeVisible();
	await shot('waiting');
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await expect(inline().locator('.c-body')).toContainText('Sounds good to me');
	// The same key goes on with it.
	await page.locator('.reader-inner h1').click();
	await page.keyboard.press('a');
	await expect(page.locator('.compose')).toHaveCount(1);
	await expect(inline().locator('.c-body')).toBeFocused();
	await page.keyboard.type('!');
	// With Shift into a window of its own, and back as a small one.
	const [win] = await Promise.all([page.waitForEvent('popup'), page.getByTestId('pop-out').click({ modifiers: ['Shift'] })]);
	await expect(win.locator('.c-body')).toContainText('Sounds good to me!');
	await expect(page.locator('.compose')).toHaveCount(0);
	await Promise.all([win.waitForEvent('close'), win.getByTestId('dock').click().catch(() => {})]);
	await expect(inline()).toHaveCount(0);
	await expect(page.locator('.composes .c-body')).toContainText('Sounds good to me!');
	await shot('popped');
	const [sent] = await Promise.all([page.waitForRequest((r) => r.url().endsWith('/api/mail/send'), { timeout: 20000 }), page.locator('.compose').getByRole('button', { name: 'Send', exact: true }).click()]);
	const b = sent.postDataJSON();
	expect(b.html).toContain('<blockquote');
	expect(b.text).toContain('pilot group'); // the folded quote goes along as text too
	expect(b.to).toContain('jonas');
	await expect(page.locator('.compose')).toHaveCount(0);
	// It joins the conversation, though it's in Sent.
	await expect(page.locator('.msg').last().locator('.mh-who')).toContainText('sam.taylor', { timeout: 20000 });
	await expect(page.locator('.msg:not(.collapsed)')).toHaveCount(2);
	await shot('answered');
});

test('what is typed while an answer opens goes into it', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	await expect(page.locator('.row', { hasText: 'Q4 roadmap' })).toBeVisible();
	// However long the message takes to come.
	await page.evaluate(() => {
		const w = window as unknown as { real: typeof fetch };
		w.real = window.fetch;
		window.fetch = async (...a) => (/\/api\/mail\/(message|attachment|part)\b/.test(String(a[0])) && (await new Promise((ok) => setTimeout(ok, 900))), w.real(...a));
	});
	const acted: string[] = [];
	page.on('request', (r) => r.url().endsWith('/api/mail/actions') && acted.push(r.postData() ?? ''));
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).click();
	await page.keyboard.type('Hello # there');
	await expect(inline()).toHaveCount(1);
	await page.keyboard.type(', we agree');
	await expect(body()).toContainText('Hello # there, we agree');
	await expect(page.locator('.reader-inner h1')).toContainText('Q4 roadmap');
	expect(acted.filter((x) => /archive|delete|move/.test(x))).toEqual([]);
	await page.evaluate(() => (window.fetch = (window as unknown as { real: typeof fetch }).real));
	// Saved once, thrown away, and gone from the server too.
	await expect(page.locator('.compose')).toContainText('Draft saved', { timeout: 10_000 });
	await page.locator('.c-foot > .tb').last().click();
	await expect(inline()).toHaveCount(0);
	const drafts = async () => ((await (await page.request.get('/api/mail/messages?account=all&mailbox=drafts&limit=50')).json()).messages as { preview: string }[]).filter((m) => m.preview.includes('Hello # there'));
	await expect.poll(drafts, { timeout: 10_000 }).toEqual([]);
});

/** The message itself takes a while, or fails. */
const slowMessage = (ms: number, fail = false) =>
	page.evaluate(([ms, fail]) => {
		const w = window as unknown as { real?: typeof fetch };
		w.real ??= window.fetch;
		window.fetch = async (...a) => {
			if (/\/api\/mail\/message\?/.test(String(a[0]))) {
				await new Promise((ok) => setTimeout(ok, ms as number));
				if (fail) throw new TypeError('Failed to fetch');
			}
			return w.real!(...a);
		};
	}, [ms, fail] as const);

test('a double click on Reply opens one answer, and a forward needs the whole message', async () => {
	await page.goto('/mail');
	const row = page.locator('.row', { hasText: 'Q4 roadmap' });
	await expect(row).toBeVisible();
	await slowMessage(700);
	await row.click();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).dblclick();
	await expect(inline()).toHaveCount(1);
	await page.waitForTimeout(400);
	await expect(page.locator('.compose')).toHaveCount(1);
	await page.locator('.c-foot > .tb').last().click();
	await expect(page.locator('.compose')).toHaveCount(0);
	await page.goto('/mail');
	await expect(row).toBeVisible();
	await slowMessage(100, true);
	await row.click();
	await page.locator('.reply-bar').getByRole('button', { name: 'Forward', exact: true }).click();
	await expect(page.locator('.toast.show')).toContainText('couldn’t be loaded');
	await expect(page.locator('.compose')).toHaveCount(0);
});

test('a file arrives in an answer left meanwhile', async () => {
	await roadmap();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).click();
	await expect(inline()).toHaveCount(1);
	await page.keyboard.type('Numbers attached');
	let go = () => {};
	const wait = new Promise<void>((ok) => (go = ok));
	await page.route('**/api/mail/upload', async (r) => (await wait, r.continue()));
	await page.locator('.compose input[type=file]').first().setInputFiles({ name: 'numbers.txt', mimeType: 'text/plain', buffer: Buffer.from('1 2 3') });
	await expect(page.locator('.compose')).toContainText('numbers.txt');
	await page.locator('.row', { hasText: 'API rate limits' }).click();
	await expect(page.locator('.reader-inner h1')).toContainText('API rate limits');
	const drafted = page.waitForRequest((r) => r.url().endsWith('/api/mail/draft') && r.postDataJSON().attachments.length === 1, { timeout: 12_000 });
	go();
	const draft = (await drafted).postDataJSON();
	expect(draft.attachments[0].upload).toBeTruthy();
	expect(draft.text).toContain('Numbers attached');
	await page.unrouteAll({ behavior: 'wait' });
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await expect(inline()).toContainText('numbers.txt');
	await expect(body()).toContainText('Numbers attached');
	await page.locator('.c-foot > .tb').last().click();
	await expect(inline()).toHaveCount(0);
	const left = async () => ((await (await page.request.get('/api/mail/messages?account=all&mailbox=drafts&limit=50')).json()).messages as { preview: string }[]).filter((m) => m.preview.includes('Numbers attached')).length;
	await expect.poll(left, { timeout: 10_000 }).toBe(0);
});

test('an unfinished answer is kept as one draft, and never twice', async () => {
	await roadmap();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).click();
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/mail/draft'));
	await page.keyboard.type('Half a thought');
	await page.locator('.row', { hasText: 'API rate limits' }).click(); // before it was saved
	expect((await saved).status()).toBeLessThan(300);
	await page.locator('.nav-item', { hasText: 'Drafts' }).click();
	const row = page.locator('.row', { hasText: 'Half a thought' });
	await expect(row).toHaveCount(1);
	await row.click();
	await expect(page.locator('.compose')).toHaveCount(1);
	await expect(body()).toContainText('Half a thought');
	await body().click();
	await page.locator('.compose').getByTitle('Discard draft').or(page.locator('.c-foot > .tb').last()).first().click();
	await expect(row).toHaveCount(0);
});

test('what is typed into an answer still opening is kept when one goes elsewhere', async () => {
	let go = () => {};
	const held = new Promise<void>((done) => (go = done));
	await page.route(/\/api\/mail\/(message|thread|messages\/full)\?/, async (r) => (await held, r.continue().catch(() => {})));
	await roadmap();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).click();
	await page.keyboard.type('Typed early');
	await page.locator('.row', { hasText: 'API rate limits' }).click();
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/mail/draft'), { timeout: 12_000 });
	go();
	expect((await saved).request().postDataJSON().text).toContain('Typed early');
	await page.unrouteAll({ behavior: 'wait' });
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await expect(body()).toContainText('Typed early');
	await page.locator('.c-foot > .tb').last().click();
	await expect(page.locator('.compose')).toHaveCount(0);
	const left = async () => ((await (await page.request.get('/api/mail/messages?account=all&mailbox=drafts&limit=50')).json()).messages as { preview: string }[]).filter((m) => m.preview.includes('Typed early')).length;
	await expect.poll(left, { timeout: 10_000 }).toBe(0);
});

test('one message can be deleted, or left unread from', async () => {
	await roadmap();
	await page.locator('.msg.collapsed', { hasText: 'Thanks Anna' }).click();
	await expect(page.locator('.msg').nth(1)).not.toHaveClass(/collapsed/);
	await page.locator('.msg').nth(1).getByTestId('message-menu').click();
	const menu = page.locator('.msg-menu');
	await expect(menu).toBeVisible();
	await shot('menu');
	const box = (await menu.boundingBox())!;
	expect(box.y).toBeGreaterThanOrEqual(0);
	expect(box.y + box.height).toBeLessThanOrEqual(800);
	const n = await page.locator('.msg').count();
	await page.getByTestId('trash-message').click();
	await expect(page.locator('.msg')).toHaveCount(n - 1);
	await expect(page.locator('.msg', { hasText: 'Thanks Anna' })).toHaveCount(0);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(page.locator('.msg', { hasText: 'Thanks Anna' })).toHaveCount(1);
	await page.waitForTimeout(1200); // the move back is done
	await page.locator('.msg').last().getByTestId('message-menu').click();
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await page.locator('.msg:not(.collapsed)', { hasText: 'Jonas Weber' }).first().getByTestId('message-menu').click();
	await page.getByTestId('unread-from').click();
	await expect(page.locator('.row.unread', { hasText: 'Q4 roadmap' })).toHaveCount(1);
});

test('on a phone an answer fills the screen', async () => {
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await shot('phone');
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).click();
	await expect(inline()).toHaveCount(0);
	await expect(page.locator('.compose:not(.min)')).toBeVisible();
	await shot('phone-reply');
});

test('keys and menus go on working after a click into the text of a message', async () => {
	await page.setViewportSize({ width: 1440, height: 860 });
	// On a phone writing is a step of its own to go back from: it is gone first.
	await page.waitForFunction(() => !history.state?.petrelCover);
	await roadmap();
	const text = page.locator('.msg:not(.collapsed)').last().frameLocator('iframe.mbody').locator('body');
	const inText = () => text.click({ position: { x: 40, y: 8 } });
	const title = page.locator('.reader-inner h1');
	const first = await title.textContent();
	await inText();
	await page.keyboard.press('j');
	await expect(title).not.toHaveText(first!);
	await page.keyboard.press('k');
	await expect(title).toHaveText(first!);
	// A menu closes when you click beside it, also there.
	await page.getByTestId('message-menu').last().click();
	await expect(page.getByTestId('message-menu').last()).toHaveAttribute('aria-expanded', 'true');
	await inText();
	await expect(page.getByTestId('message-menu').last()).toHaveAttribute('aria-expanded', 'false');
	// So does the reader's, and the one of the account in the top bar.
	const more = page.locator('.reader-head button[title="More"]');
	await more.click();
	await expect(more).toHaveAttribute('aria-expanded', 'true');
	await inText();
	await expect(more).toHaveAttribute('aria-expanded', 'false');
	const account = page.getByRole('banner').getByRole('button').last();
	await account.click();
	await expect(page.locator('[popover]:popover-open')).toHaveCount(1);
	await inText();
	await expect(page.locator('[popover]:popover-open')).toHaveCount(0);
	await account.click();
	await expect(page.locator('[popover]:popover-open')).toHaveCount(1);
	await inText();
	// Marking and copying the text stays the browser's.
	await inText();
	await page.keyboard.press('ControlOrMeta+a');
	expect(await text.evaluate((b) => b.ownerDocument.getSelection()!.toString().trim().length / (b as HTMLElement).innerText.trim().length)).toBeGreaterThan(0.5);
	await expect(page.locator('.row.checked, .row [aria-checked=true]')).toHaveCount(0);
	await inText();
	await page.keyboard.press('ControlOrMeta+k');
	await expect(page.getByRole('dialog').first()).toBeVisible();
	await page.keyboard.press('Escape');
	await inText();
	await page.keyboard.press('r');
	await expect(inline().locator('.c-body')).toBeFocused();
	await expect(inline().locator('.c-body')).not.toContainText(/^r/);
	await inline().getByRole('button', { name: /discard|delete/i }).first().click();
});

test('what is done to an answer leaves the folded quote alone', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'API rate limits' }).click();
	await page.keyboard.press('r');
	await expect(body()).toBeFocused();
	const own = () => body().evaluate((e) => [...e.childNodes].filter((n) => (n as Element).tagName !== 'BLOCKQUOTE').map((n) => (n as Element).outerHTML ?? n.textContent).join(''));
	const quote = body().locator(':scope > blockquote');
	const whole = await quote.innerHTML();
	const kept = async () => {
		expect(await quote.innerHTML()).toBe(whole);
		await expect(page.getByTestId('unfold')).toBeVisible();
	};
	// Deleting forward stops at the end of the text.
	await page.keyboard.type('One two');
	for (let i = 0; i < 4; i++) await page.keyboard.press('Delete');
	await kept();
	expect(await own()).toContain('One two');
	// Within the text it deletes as ever.
	await page.keyboard.press(process.platform === 'darwin' ? 'Meta+ArrowLeft' : 'Home');
	await page.keyboard.press('Delete');
	await expect(body()).toContainText('ne two');
	await expect(body()).not.toContainText('One two');
	// So does a selection.
	for (let i = 0; i < 4; i++) await page.keyboard.press('Shift+ArrowDown');
	await page.waitForTimeout(100);
	await page.keyboard.type('New');
	await kept();
	expect((await own()).replace(/<[^>]+>/g, '').trim()).toBe('New');
	// Cut and pasted, it comes back as it was, without the page's styles.
	await page.keyboard.press('ControlOrMeta+a');
	await page.keyboard.press('ControlOrMeta+b');
	await page.keyboard.press('ControlOrMeta+x');
	expect((await own()).replace(/<[^>]+>/g, '').trim()).toBe('');
	await page.keyboard.press('ControlOrMeta+v');
	await kept();
	const back = await own();
	expect(back).toMatch(/<b>New<\/b>/);
	expect(back).not.toContain('style=');
});
