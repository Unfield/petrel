import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';

// Needs `go run ./cmd/devmail -many 700`: PETREL_DEVMAIL=1 npm run test:e2e
test.skip(!process.env.PETREL_DEVMAIL, 'needs cmd/devmail');
test.describe.configure({ mode: 'serial' });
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
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Connect', exact: true }).click();
	await expect(page.getByRole('button', { name: /disconnect|remove/i }).first()).toBeVisible();
});


test('a label with an umlaut and a cup is set, found and taken off', async () => {
	await page.goto('/mail');
	const row = rows().first();
	const id = await row.getAttribute('data-id');
	const same = page.locator(`.list .row[data-id="${id}"]`);
	await row.locator('.av-btn').click();
	await page.keyboard.press('l');
	const menu = page.getByTestId('label-menu');
	await menu.getByRole('textbox').fill('Büro ☕');
	const sent = page.waitForResponse((r) => r.url().includes('/api/mail/actions'));
	await menu.getByTestId('label-create').click();
	expect((await sent).ok()).toBe(true);
	const item = page.locator('.sidebar .nav-item, aside .nav-item').filter({ hasText: 'Büro ☕' }).first();
	await item.click();
	await expect(rows()).toHaveCount(1);
	// As the server has it, its name is still known.
	await page.reload();
	await expect(rows()).toHaveCount(1);
	await page.goto('/mail');
	await expect(same).toContainText('Büro ☕');
	await shot('label-umlaut');
	// It stands before the subject, and takes no line of its own.
	const [chip, text] = [(await same.locator('.r-subj .lchip').boundingBox())!, (await same.locator('.r-text').boundingBox())!];
	expect(chip.y).toBeGreaterThanOrEqual(text.y - 1);
	expect(chip.y + chip.height).toBeLessThanOrEqual(text.y + text.height + 1);
	await same.locator('.av-btn').click();
	await page.keyboard.press('l');
	await menu.getByRole('menuitemcheckbox', { name: 'Büro ☕' }).click();
	await expect(same).not.toContainText('Büro ☕');
	await page.keyboard.press('Escape');
	await page.goto('/mail');
});
const rows = () => page.locator('.list .row[data-id]');
const checked = () => page.locator('.list .row.checked');
const shot = async (name: string) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png`, animations: 'disabled' });
const archive = async () => {
	await page.goto('/mail?folder=archive');
	await expect(rows().nth(49)).toBeAttached();
};

test('dates head the list', async () => {
	await page.goto('/mail');
	// The newest message is about an hour old: from yesterday, just after midnight.
	const { messages } = await (await page.request.get('/api/mail/messages?account=all&mailbox=inbox&limit=1')).json();
	const today = new Date(messages[0].date).toDateString() === new Date().toDateString();
	await expect(page.locator('.l-group').first()).toHaveText(today ? 'Today' : 'Yesterday');
	await shot('list-inbox');
	await archive();
	const heads = await page.locator('.l-group').allTextContents();
	expect(new Set(heads).size).toBe(heads.length);
	await shot('list-archive');
});

test('Shift and Ctrl select, shortcuts act on the selection', async () => {
	await archive();
	await rows().nth(1).locator('.av-btn').click();
	await rows().nth(5).click({ modifiers: ['Shift'] });
	await expect(checked()).toHaveCount(5);
	await rows().nth(3).click({ modifiers: ['Shift'] }); // shorter again
	await expect(checked()).toHaveCount(3);
	await rows().nth(8).click({ modifiers: ['ControlOrMeta'] });
	await expect(checked()).toHaveCount(4);
	await expect(page.locator('.row.open')).toHaveCount(0);
	await page.keyboard.press('Shift+ArrowDown');
	await page.keyboard.press('Shift+ArrowDown');
	await expect(checked()).toHaveCount(6);
	await page.keyboard.press('Shift+ArrowUp');
	await expect(checked()).toHaveCount(5);
	await shot('list-range');
	await page.keyboard.press('s');
	await expect(page.locator('.row.checked .r-star.on')).toHaveCount(5);
	await page.keyboard.press('s');
	await expect(page.locator('.row.checked .r-star.on')).toHaveCount(0);
	const first = await checked().first().getAttribute('data-id');
	await page.keyboard.press('#');
	await expect(page.locator(`.row[data-id="${first}"]`)).toHaveCount(0);
	await page.locator('.toast button').first().click(); // Undo
	await expect(page.getByText('Status report 0002', { exact: true })).toBeAttached();
});

test('scrolling loads more, and a refresh keeps it', async () => {
	await archive();
	for (const n of [100, 150, 200]) {
		await rows().last().scrollIntoViewIfNeeded();
		await expect.poll(() => rows().count()).toBeGreaterThanOrEqual(n);
	}
	const before = await rows().count();
	const refreshed = page.waitForResponse((r) => r.url().includes('/api/mail/messages?') && r.url().includes('offset=0'));
	await page.locator('.list-head .tb').last().click();
	await refreshed;
	await page.waitForTimeout(300);
	expect(await rows().count()).toBeGreaterThanOrEqual(before);
	const ids = await rows().evaluateAll((l) => l.map((x) => (x as HTMLElement).dataset.id));
	expect(new Set(ids).size).toBe(ids.length);
});

test('a message further down, deleted and put back, can still be opened', async () => {
	await archive();
	await rows().last().scrollIntoViewIfNeeded();
	await expect.poll(() => rows().count()).toBeGreaterThanOrEqual(100);
	const text = (await rows().nth(70).locator('.r-subj').textContent())!.trim();
	const row = page.locator(`.list .row[data-id="${await rows().nth(70).getAttribute('data-id')}"]`);
	await expect(row).toHaveCount(1);
	await row.locator('.av-btn').click();
	await page.keyboard.press('#');
	await expect(row).toHaveCount(0);
	const back = page.waitForResponse((r) => r.url().includes('/api/mail/messages?') && r.url().includes('offset=0'));
	await page.locator('.toast.show:not(.news)').getByRole('button', { name: 'Undo' }).click();
	await expect(row).toHaveCount(1);
	await back;
	await page.waitForTimeout(500);
	// It has a new ID since: what is asked for is there.
	const read = page.waitForResponse((r) => r.url().includes('/api/mail/message?'));
	await row.click();
	expect((await read).status()).toBe(200);
	await expect(page.locator('.reader-inner h1')).toHaveText(text);
	await expect(page.locator('.reader-inner .msg')).toHaveCount(1);
});

test('a refresh keeps mail whose date is older than when it came in', async () => {
	// 53 messages in the order they came in; the 50th was held up on its way
	// and is older than two of those below it.
	const list = await (await page.request.get('/api/mail/messages?account=all&mailbox=archive&limit=1')).json();
	const day = (n: number) => new Date(Date.now() - n * 864e5).toISOString();
	const all = Array.from({ length: 53 }, (_, i) => ({ ...list.messages[0], id: `x~${i}`, threadId: `x${i}`, subject: `Came in ${i}`, date: day(i === 49 ? 51.5 : i) }));
	await page.route('**/api/mail/messages?*', async (r) => {
		const from = Number(new URL(r.request().url()).searchParams.get('offset'));
		const messages = all.slice(from, from + 50);
		await r.fulfill({ json: { messages, total: all.length, next: from + messages.length, errors: [] } });
	});
	await page.goto('/mail?folder=archive');
	await expect(rows().first()).toBeVisible();
	await rows().last().scrollIntoViewIfNeeded();
	await expect(rows()).toHaveCount(53);
	await expect(rows().nth(51)).toContainText('Came in 49');
	const refreshed = page.waitForResponse((r) => r.url().includes('/api/mail/messages?') && r.url().includes('offset=0'));
	await page.locator('.list-head .tb').last().click();
	await refreshed;
	await page.waitForTimeout(300);
	await expect(rows()).toHaveCount(53);
	await page.unroute('**/api/mail/messages?*');
});

test('a whole folder is selected and moved, and back', async () => {
	await archive();
	await page.locator('.list-head > .icon-btn').click();
	await shot('list-all');
	await page.getByTestId('select-everything').click();
	await expect.poll(() => checked().count(), { timeout: 20_000 }).toBeGreaterThanOrEqual(700);
	const n = await checked().count();
	await shot('list-everything');
	await page.keyboard.press('#');
	await expect(rows()).toHaveCount(0);
	await page.locator('.toast button').first().click();
	await expect.poll(() => rows().count()).toBeGreaterThanOrEqual(50);
	await page.waitForTimeout(3000);
	await archive();
	await page.locator('.list-head > .icon-btn').click();
	await page.getByTestId('select-everything').click();
	await expect.poll(() => checked().count(), { timeout: 20_000 }).toBe(n);
});

test('everything is selected while more is loading, and not asked for forever', async () => {
	// Scrolled to the end, with the next page held on its way.
	let go: (() => void) | undefined;
	let asked = 0;
	const more = (url: URL) => url.pathname === '/api/mail/messages' && Number(url.searchParams.get('offset') ?? 0) > 0;
	await page.route(more, async (route) => {
		if (!asked++) await new Promise<void>((done) => (go = done));
		await route.continue();
	});
	await archive();
	await page.locator('.list').first().evaluate((el) => (el.scrollTop = el.scrollHeight));
	await expect.poll(() => !!go).toBe(true);
	await page.locator('.list-head > .icon-btn').click();
	await page.getByTestId('select-everything').click();
	// The page still answers.
	expect(await page.evaluate(() => 1 + 1)).toBe(2);
	go!();
	await expect.poll(() => checked().count(), { timeout: 20_000 }).toBeGreaterThanOrEqual(700);
	await page.unrouteAll({ behavior: 'wait' });
	// The server can't be reached: what is there is selected.
	asked = 0;
	await archive();
	await page.route(more, (route) => (asked++, route.fulfill({ status: 500, contentType: 'application/json', body: '{"message":"Down"}' })));
	await page.locator('.list-head > .icon-btn').click();
	await page.getByTestId('select-everything').click();
	await page.waitForTimeout(700);
	expect(asked).toBeLessThan(5);
	await expect.poll(() => checked().count()).toBeGreaterThanOrEqual(50);
	await page.unrouteAll({ behavior: 'wait' });
});

test('everything is selected also when the list is refreshed on the way', async () => {
	const isMore = (url: string) => Number(new URL(url).searchParams.get('offset') ?? 0) > 0;
	const list = (url: URL) => url.pathname === '/api/mail/messages';
	let go: (() => void) | undefined;
	await archive();
	await page.route(list, async (route) => {
		if (!go && isMore(route.request().url())) await new Promise<void>((done) => (go = done));
		await route.continue();
	});
	await page.locator('.list-head > .icon-btn').click();
	await page.getByTestId('select-everything').click();
	await expect.poll(() => !!go).toBe(true);
	// Back online: the list is asked for again, and the page on its way is older.
	const fresh = page.waitForResponse((r) => list(new URL(r.url())) && !isMore(r.url()), { timeout: 6000 });
	await page.evaluate(() => (dispatchEvent(new Event('offline')), dispatchEvent(new Event('online'))));
	await fresh;
	go!();
	await expect.poll(() => checked().count(), { timeout: 8000 }).toBeGreaterThanOrEqual(700);
	await page.unrouteAll({ behavior: 'wait' });
});

test('emptying the trash shows at once, comes back if it fails, and leaves other folders alone', async () => {
	const waiting: ((ok: boolean) => void)[] = [];
	await page.route('**/api/mail/folders', async (route) => {
		const ok = await new Promise<boolean>((done) => waiting.push(done));
		await route.fulfill({ status: ok ? 200 : 400, contentType: 'application/json', body: JSON.stringify(ok ? { changed: 1 } : { message: 'Not today' }) });
	});
	const act = async (ids: string[], action: string) => ((await (await page.request.post('/api/mail/actions', { data: { ids, action }, headers: { origin: new URL(page.url()).origin } })).json()).moved ?? {}) as Record<string, string>;
	const { messages } = await (await page.request.get('/api/mail/messages?account=all&mailbox=archive&limit=1&offset=0')).json();
	const id = messages[0].id as string;
	const there = (await act([id], 'trash'))[id] ?? id;
	await page.goto('/mail?folder=trash');
	await expect(rows().first()).toBeVisible();
	const empty = async () => {
		await page.locator('.empty-btn').click();
		await page.getByTestId('ask').getByRole('button', { name: 'Delete for good', exact: true }).click();
		await expect(rows()).toHaveCount(0);
	};
	// A refresh is on its way with what was in there, and arrives after.
	let arrive: (() => void) | undefined;
	const list = (url: URL) => url.pathname === '/api/mail/messages';
	await page.route(list, async (route) => {
		const response = await route.fetch();
		if (!arrive) await new Promise<void>((done) => (arrive = done));
		await route.fulfill({ response });
	});
	await page.evaluate(() => (dispatchEvent(new Event('offline')), dispatchEvent(new Event('online'))));
	await expect.poll(() => !!arrive).toBe(true);
	await empty();
	await expect.poll(() => waiting.length).toBe(1);
	const late = page.waitForResponse((r) => list(new URL(r.url())));
	arrive!();
	await late;
	await page.waitForTimeout(200);
	await expect(rows()).toHaveCount(0);
	await page.unroute(list);
	waiting[0](false);
	await expect(rows().first()).toBeVisible();
	await empty();
	await expect.poll(() => waiting.length).toBe(2);
	await page.keyboard.press('g');
	await page.keyboard.press('i');
	await expect(rows().first()).toBeVisible();
	const inbox = await rows().count();
	waiting[1](true);
	await expect(page.locator('.toast.show')).toBeVisible();
	await page.waitForTimeout(150);
	expect(await rows().count()).toBeGreaterThanOrEqual(Math.min(inbox, 5));
	await page.unrouteAll({ behavior: 'wait' });
	await act([there], 'archive');
	await page.goto('/mail');
});

test('V finds a folder and moves the selection there', async () => {
	await archive();
	await rows().nth(0).locator('.av-btn').click();
	await rows().nth(2).click({ modifiers: ['Shift'] });
	await page.keyboard.press('v');
	await expect(page.getByTestId('move-menu')).toBeVisible();
	await shot('list-move');
	await page.keyboard.type('tra');
	await page.keyboard.press('Enter');
	await expect(page.locator('.toast.show')).toContainText('3');
	await expect(page.getByTestId('move-menu')).toHaveCount(0);
	await page.keyboard.press('z');
	await expect(rows().nth(2)).toBeVisible();
	// Reading one, the same key opens the reader's menu; Escape closes it.
	await rows().nth(0).click();
	await expect(page.locator('.reader-head')).toBeVisible();
	await page.keyboard.press('v');
	await expect(page.locator('.reader-head').getByTestId('move-menu')).toBeVisible();
	await shot('reader-move');
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('move-menu')).toHaveCount(0);
});

test('the list can be sorted, and keeps that for the folder', async () => {
	await archive();
	const sort = async (name: string) => {
		await page.getByTestId('sort').click();
		if (name === 'Oldest first') await shot('list-sort');
		await page.getByRole('menuitemradio', { name }).click();
	};
	await sort('Oldest first');
	await expect(rows().first()).toContainText('Status report 0700');
	await page.reload();
	await expect(rows().first()).toContainText('Status report 0700');
	await rows().last().scrollIntoViewIfNeeded();
	await expect.poll(() => rows().count()).toBeGreaterThanOrEqual(100);
	await sort('Sender (A–Z)');
	await expect(rows().first()).toContainText('Anna Berg');
	await expect(page.locator('.l-group')).toHaveCount(0);
	await sort('Newest first');
	await expect(rows().first()).toContainText('Status report 0001');
});

test('mail in files is dropped on a folder, or into the list', async () => {
	const tag = randomUUID().slice(0, 6);
	// A minute apart, or their order would be anyone's guess, here and in what follows.
	let minute = 0;
	const eml = (n: string) => `From: Ada <ada@example.com>\r\nTo: sam@petrel.test\r\nSubject: Filed ${n} ${tag}\r\nDate: ${new Date(Date.now() - 60e3 * minute++).toUTCString()}\r\nMessage-ID: <${n}.${tag}@example.com>\r\nContent-Type: text/plain\r\n\r\nKept in a file.\r\n`;
	const files = (list: [string, string, string][]) => page.evaluateHandle((l) => { const d = new DataTransfer(); for (const [n, x, type] of l) d.items.add(new File([x], n, { type })); return d; }, list);
	const toast = page.locator('.toast');
	const nav = (name: string) => page.locator('.sidebar .nav-item', { hasText: name }).first();
	await page.goto('/mail?folder=archive');
	await expect(rows().first()).toBeVisible();
	const two = await files([['one.eml', eml('one'), 'message/rfc822'], ['two.eml', eml('two'), 'message/rfc822'], ['photo.png', 'x', 'image/png']]);
	await page.locator('.list-pane .list').dispatchEvent('dragover', { dataTransfer: two });
	await expect(page.locator('.list-pane > .drop')).toHaveText('Drop to put the mail in Archive');
	await shot('list-drop');
	await page.locator('.list-pane .list').dispatchEvent('drop', { dataTransfer: two });
	await expect(page.locator('.list-pane > .drop')).toHaveCount(0);
	await expect(toast).toContainText('Imported 2 messages into Archive.');
	await expect(rows().filter({ hasText: tag })).toHaveCount(2);
	// It keeps being read, and no new mail is told of.
	await expect(rows().filter({ hasText: `Filed one ${tag}` })).not.toHaveClass(/unread/);
	// A folder in the sidebar takes them too; one for drafts doesn't.
	const three = await files([['three.eml', eml('three'), 'message/rfc822']]);
	await nav('Drafts').dispatchEvent('dragenter', { dataTransfer: three });
	await expect(nav('Drafts')).not.toHaveClass(/drop-hover/);
	await nav('Trash').dispatchEvent('dragenter', { dataTransfer: three });
	await expect(nav('Trash')).toHaveClass(/drop-hover/);
	await nav('Trash').dispatchEvent('drop', { dataTransfer: three });
	await expect(nav('Trash')).not.toHaveClass(/drop-hover/);
	await expect(toast).toContainText('Imported 1 message into Trash.');
	await nav('Trash').click();
	await expect(rows().filter({ hasText: `Filed three ${tag}` })).toHaveCount(1);
	// What isn't mail is not made into some.
	await nav('Archive').dispatchEvent('drop', { dataTransfer: await files([['notes.txt', 'Hello', '']]) });
	await expect(toast).toContainText('Only mail in .eml or .mbox files');
	await nav('Archive').dispatchEvent('dragenter', { dataTransfer: await files([['photo.png', 'x', 'image/png']]) });
	await expect(nav('Archive')).not.toHaveClass(/drop-hover/);
});

test('a double click opens a conversation in its own window', async () => {
	await archive();
	const subject = 'Status report 0004';
	const popup = page.waitForEvent('popup');
	await rows().filter({ hasText: subject }).dblclick();
	const win = await popup;
	await expect(win.locator('.reader-head')).toBeVisible();
	await expect(win.locator('h1')).toHaveText(subject);
	await expect(win).toHaveTitle(new RegExp(subject));
	await expect(win.locator('.sidebar, .list-pane, .tern-appbar')).toHaveCount(0);
	if (process.env.SHOTS) await win.screenshot({ path: `${process.env.SHOTS}/window.png` });
	await win.reload();
	await expect(win.locator('h1')).toHaveText(subject);
	const closed = win.waitForEvent('close');
	// It closes on the key going down, before Playwright lets go of it.
	await win.keyboard.press('#').catch((e: Error) => { if (!/closed/.test(e.message)) throw e; });
	await closed;
	await page.goto('/mail?folder=trash');
	await expect(rows().filter({ hasText: subject })).toHaveCount(1);
});

test('a conversation far back opens from its address', async () => {
	await archive();
	for (let i = 0; i < 3; i++) {
		const n = await rows().count();
		await rows().last().scrollIntoViewIfNeeded();
		await expect.poll(() => rows().count()).toBeGreaterThan(n);
	}
	await rows().last().click();
	const subject = await page.locator('.reader-inner h1').textContent();
	await expect(page).toHaveURL(/open=/);
	await page.reload();
	await expect(page.locator('.reader-inner h1')).toHaveText(subject!);
});

test('new mail leaves a note with Undo in place', async () => {
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	await page.waitForTimeout(800);
	const list = (await (await page.request.get('/api/mail/accounts')).json()) as { id: number; email: string }[];
	await rows().first().hover();
	await rows().first().locator('.av-btn').click();
	await page.keyboard.press('e');
	const undo = page.locator('.toast.show button', { hasText: 'Undo' });
	await expect(undo).toBeVisible();
	// Every note there is from now on.
	const said: string[] = [];
	await page.exposeFunction('heard', (x: string) => said.push(x));
	await page.evaluate(() => new MutationObserver(() => (window as unknown as { heard: (x: string) => void }).heard(document.querySelector('.toast')?.textContent ?? '')).observe(document.querySelector('.toast')!, { subtree: true, childList: true, characterData: true }));
	const title = `News ${Date.now()}`;
	// Two: the one archived may have been unread, and only more unread is new.
	for (const x of [`${title} a`, title]) await page.request.post('/api/mail/send', { data: { accountId: list[0].id, to: list[0].email, subject: x, text: 'Hi', html: 'Hi' } });
	await expect(rows().filter({ hasText: title })).toHaveCount(2, { timeout: 5000 });
	await page.waitForTimeout(700);
	expect(said.filter((x) => x.includes('New mail'))).toEqual([]);
	await undo.click();
});

test('the right-click menu stays when the list moves, and goes when it is scrolled', async () => {
	await page.goto('/mail?folder=archive');
	await expect(rows().nth(20)).toBeVisible();
	const menu = page.locator('[role=menu]', { hasText: 'Archive' }).or(page.getByTestId('rm-from')).first();
	await rows().nth(3).click({ button: 'right' });
	await expect(menu).toBeVisible();
	await page.locator('.list[role=listbox]').evaluate((l) => (l.scrollTop += 60));
	await page.waitForTimeout(300);
	await expect(menu).toBeVisible();
	const b = (await rows().nth(5).boundingBox())!;
	await page.mouse.move(b.x + 20, b.y + 20);
	await page.mouse.wheel(0, 200);
	await expect(menu).toHaveCount(0);
});

test('the head of the list keeps its words apart from its buttons, and more filters are in reach', async () => {
	const ctx = await page.context().browser()!.newContext({ locale: 'de-DE', viewport: { width: 1280, height: 800 }, storageState: await page.context().storageState() });
	const p = await ctx.newPage();
	// In every frame, both measured at once: buttons come as the page loads.
	await p.addInitScript(() => {
		const seen = ((window as unknown as { gaps: number[] }).gaps = [] as number[]);
		const look = () => {
			const words = document.querySelector('.list-sub')?.getBoundingClientRect();
			const button = document.querySelector('.list-head .spacer ~ *')?.getBoundingClientRect();
			if (words && button) seen.push(button.left - words.right);
			requestAnimationFrame(look);
		};
		look();
	});
	for (let i = 0; i < 5; i++) {
		await p.goto('/mail?folder=junk');
		await expect(p.locator('.list-sub')).toContainText('ungelesen');
		await expect(p.locator('.list-head').getByTitle('Alle als gelesen markieren')).toBeVisible();
		await p.waitForTimeout(100);
		const gaps = await p.evaluate(() => (window as unknown as { gaps: number[] }).gaps);
		expect(gaps.length).toBeGreaterThan(3);
		expect(Math.min(...gaps)).toBeGreaterThanOrEqual(-1);
	}
	const chips = p.locator('.chips');
	await chips.hover();
	await p.mouse.wheel(0, 400);
	await expect.poll(() => chips.evaluate((e) => e.scrollLeft)).toBeGreaterThan(0);
	const last = (await chips.locator('.chip').last().boundingBox())!, all = (await chips.boundingBox())!;
	expect(last.x + last.width).toBeLessThanOrEqual(all.x + all.width);
	await ctx.close();
});

test('the keyboard pages through a message and the list', async () => {
	const top = (s: string) => page.locator(s).evaluate((e) => Math.round(e.scrollTop));
	const atEnd = () => page.locator('.reader-scroll').evaluate((e) => e.scrollTop >= e.scrollHeight - e.clientHeight - 2);
	await page.setViewportSize({ width: 1280, height: 420 });
	// The list, while nothing is open.
	await page.goto('/mail?folder=archive');
	await expect(page.locator('.list .row:not(.skeleton)').first()).toBeVisible();
	await page.keyboard.press('PageDown');
	await expect.poll(() => top('.list')).toBeGreaterThan(80);
	await page.keyboard.press('Home');
	await expect.poll(() => top('.list')).toBe(0);
	// A message: down, back up, and from its end to the next one.
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'Flight confirmation' }).click();
	await expect(page.locator('.reader-inner h1')).toContainText('Flight confirmation');
	await expect(page.locator('.msg-body iframe').first()).toBeVisible();
	await page.keyboard.press('Home');
	await expect.poll(() => top('.reader-scroll')).toBe(0);
	await page.keyboard.press('Space');
	await expect.poll(() => top('.reader-scroll')).toBeGreaterThan(80);
	await page.waitForTimeout(400);
	await page.keyboard.press('Shift+Space');
	await expect.poll(() => top('.reader-scroll')).toBe(0);
	await page.keyboard.press('End');
	await expect.poll(atEnd).toBe(true);
	await expect(page.locator('.reader-inner h1')).toContainText('Flight confirmation');
	await page.keyboard.press('Space');
	await expect(page.locator('.reader-inner h1')).not.toContainText('Flight confirmation');
	// On a button, Space presses it.
	const pick = rows().first().locator('.av-btn');
	await pick.focus();
	await page.keyboard.press('Space');
	await expect(page.locator('.row.checked')).toHaveCount(1);
	await page.keyboard.press('Escape');
	await expect(page.locator('.row.checked')).toHaveCount(0);
	await page.setViewportSize({ width: 1280, height: 800 });
});

test('Ctrl+A selects the conversations, and a search hands over the keys', async () => {
	const all = page.locator('.list .row:not(.skeleton)');
	await page.goto('/mail');
	await expect(all.first()).toBeVisible();
	// Other tests' mail comes in meanwhile: no fixed number of rows.
	const other = all.filter({ hasText: 'Wochenende in Hamburg' });
	await expect(other).toHaveCount(1);
	await page.keyboard.press('ControlOrMeta+a');
	await expect(other).toHaveClass(/checked/);
	expect(await page.locator('.row.checked').count()).toBeGreaterThan(3);
	await page.keyboard.press('Escape');
	await page.keyboard.press('/');
	await page.keyboard.type('flight');
	// In the box it is for the box.
	await page.keyboard.press('ControlOrMeta+a');
	await expect(page.locator('.row.checked')).toHaveCount(0);
	await page.keyboard.press('ArrowRight');
	// The keys wait for the results, however long they take.
	await page.route('**/api/mail/messages?**', async (r) => (await new Promise((ok) => setTimeout(ok, 700)), r.continue()));
	await page.keyboard.press('Enter');
	await page.keyboard.press('j');
	await expect(page.locator('.reader-inner h1')).toContainText('Flight');
	await expect(page.locator('.msearch input')).toHaveValue('flight');
	await expect(other).toHaveCount(0);
	await page.unrouteAll({ behavior: 'wait' });
	await page.keyboard.press('Escape');
	await expect(page.locator('.msearch input')).toHaveValue('');
	await expect(other).toHaveCount(1);
});

test('the keyboard stays in dialogs and menus, and comes back', async () => {
	const inside = (s: string) => page.evaluate((x) => !!document.activeElement?.closest(x), s);
	const on = () => page.evaluate(() => (document.activeElement?.textContent ?? '').trim());
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	const gear = page.locator('header').getByRole('button', { name: 'Settings' });
	await gear.focus();
	for (const [key, box] of [['?', '.help'], ['ControlOrMeta+k', '.palette']]) {
		await page.keyboard.press(key);
		await expect.poll(() => inside(box)).toBe(true);
		// It opened once, and what's typed goes to its field.
		if (box === '.palette') {
			await page.waitForTimeout(200);
			await expect(page.locator('.palette input')).toBeFocused();
		}
		for (let i = 0; i < 6; i++) await page.keyboard.press(i % 2 ? 'Shift+Tab' : 'Tab');
		await page.keyboard.press('Tab');
		await page.keyboard.press('Tab');
		expect(await inside(box)).toBe(true);
		await page.keyboard.press('Escape');
		await expect(page.locator(box)).toHaveCount(0);
		await expect(gear).toBeFocused();
	}
	// A menu: arrows go through it and around, Tab stays.
	await page.keyboard.press('j');
	await expect(page.locator('.reader-inner h1')).toBeVisible();
	// Behind a dialog, shortcuts do nothing: the open message stays. (Others arrive
	// meanwhile, so counting tells nothing.)
	const open = page.locator(`.list .row[data-id="${await rows().first().getAttribute('data-id')}"]`);
	const title = await page.locator('.reader-inner h1').textContent();
	await page.keyboard.press('ControlOrMeta+k');
	await page.keyboard.type('subscriptions');
	await page.keyboard.press('Enter');
	await expect(page.getByTestId('subscriptions')).toBeVisible();
	await page.keyboard.press('#');
	await page.waitForTimeout(300);
	await expect(page.locator('.reader-inner h1')).toHaveText(title!);
	await expect(open).toHaveCount(1);
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('subscriptions')).toHaveCount(0);
	await page.getByRole('button', { name: 'Snooze (B)' }).focus();
	await page.keyboard.press('Enter');
	const menu = page.locator('.pop.snooze');
	await expect(menu).toBeVisible();
	await page.keyboard.press('ArrowDown');
	const first = await on();
	expect(await inside('.pop.snooze')).toBe(true);
	await page.keyboard.press('End');
	expect(await on()).toContain('Next week');
	await page.keyboard.press('ArrowDown');
	expect(await on()).toBe(first);
	await page.keyboard.press('Shift+Tab');
	expect(await inside('.pop.snooze')).toBe(true);
	// A time can be typed.
	const words = page.getByTestId('when-field');
	await words.fill('whenever');
	await expect(menu).toContainText('No time found');
	await words.fill('in 3 days');
	await expect(menu.locator('.typed')).toContainText('8:00');
	await shot('snooze-typed');
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Snooze (B)' })).toBeFocused();
	// On a row: right-click, then the keys.
	await rows().first().click({ button: 'right' });
	await page.keyboard.press('ArrowDown');
	expect(await on()).toBe('Reply');
	await page.keyboard.press('Escape');
	await expect(rows().first()).toBeFocused();
});

test('an answer that comes late doesn’t bring an old folder list back', async () => {
	await page.goto('/mail');
	const side = page.locator('nav.sidebar');
	await expect(side.getByRole('button', { name: 'New folder' })).toBeVisible();
	let hold = true, release = () => {}, late = () => {};
	const held = new Promise<void>((done) => (release = done)), answered = new Promise<void>((done) => (late = done));
	await page.route('**/api/mail/accounts', async (route) => {
		if (!hold) return route.continue();
		hold = false;
		const old = await route.fetch(); // as it was before
		await held;
		await route.fulfill({ response: old });
		late();
	});
	await page.getByRole('button', { name: 'Refresh' }).click();
	await expect.poll(() => hold).toBe(false);
	const name = `Late ${randomUUID().slice(0, 4)}`;
	await side.getByRole('button', { name: 'New folder' }).click();
	await page.keyboard.type(name);
	await page.keyboard.press('Enter');
	const folder = side.locator(`.nav-item[title="${name}"]`);
	await expect(folder).toBeVisible();
	await page.waitForTimeout(1200); // its own refresh is through
	release();
	await answered;
	await page.waitForTimeout(300);
	await expect(folder).toBeVisible();
	await page.unroute('**/api/mail/accounts');
	await folder.click({ button: 'right' });
	await side.getByRole('menuitem', { name: 'Delete' }).click();
	await page.getByTestId('ask').getByRole('button', { name: /delete/i }).click();
	await expect(folder).toHaveCount(0);
});

test('folders inside others: made, closed, moved, found and deleted', async () => {
	const side = page.locator('nav.sidebar');
	const row = (path: string) => side.locator('.folder-row.tree').filter({ has: page.locator(`.nav-item[title="${path}"]`) }).first();
	const item = (path: string) => row(path).locator('.nav-item');
	const menu = (path: string) => row(path).getByRole('menu');
	const type = async (name: string) => { await page.keyboard.type(name); await page.keyboard.press('Enter'); };
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.goto('/mail');
	await side.getByRole('button', { name: 'New folder' }).click();
	await type('Clients');
	await expect(item('Clients')).toHaveClass(/active/);
	await item('Clients').click({ button: 'right' });
	await menu('Clients').getByRole('menuitem', { name: 'New subfolder' }).click();
	await type('2026');
	await expect(item('Clients / 2026')).toHaveClass(/active/);
	await side.getByRole('button', { name: 'New folder' }).click();
	await type('Private');
	await expect(item('Private')).toBeVisible();
	await item('Clients').click({ button: 'right' });
	await shot('folders-menu');
	await page.keyboard.press('Escape');
	// Closed, and still after a reload.
	await row('Clients').getByRole('button', { name: 'Hide folders: Clients' }).click();
	await expect(item('Clients / 2026')).toHaveCount(0);
	await page.reload();
	await expect(item('Clients')).toBeVisible();
	await expect(item('Clients / 2026')).toHaveCount(0);
	await row('Clients').getByRole('button', { name: 'Show folders: Clients' }).click();
	// A favorite goes along when its folder is dragged elsewhere.
	await item('Clients / 2026').click({ button: 'right' });
	await menu('Clients / 2026').getByRole('menuitem', { name: /favorites/i }).click();
	const favs = side.getByRole('list', { name: /favorites/i });
	await expect(favs.getByText('2026')).toBeVisible();
	await item('Clients / 2026').dragTo(item('Private'));
	await expect(item('Private / 2026')).toBeVisible();
	await expect(item('Clients / 2026')).toHaveCount(0);
	await favs.getByText('2026').click();
	await expect(item('Private / 2026')).toHaveClass(/active/);
	// From the menu, with the open folder.
	await item('Private / 2026').click({ button: 'right' });
	await menu('Private / 2026').getByRole('menuitem', { name: 'Move folder to' }).click();
	const goals = page.getByTestId('folder-move');
	await expect(goals.getByRole('menuitem')).toHaveText(['Top level', 'Clients']);
	await shot('folders-move');
	await goals.getByRole('menuitem', { name: 'Clients' }).click();
	await expect(item('Clients / 2026')).toHaveClass(/active/);
	// Named with the folder it is in.
	await page.goto('/mail');
	await rows().first().locator('.av-btn').click();
	await page.keyboard.press('v');
	await expect(page.getByTestId('move-menu').getByRole('textbox')).toBeFocused();
	await page.keyboard.type('clients /');
	await expect(page.getByTestId('move-menu').getByRole('menuitem')).toHaveText(['Clients / 2026']);
	await page.keyboard.press('Escape');
	await page.keyboard.press('Escape');
	await shot('folders');
	await item('Clients').click({ button: 'right' });
	await menu('Clients').getByRole('menuitem', { name: 'Delete folder' }).click();
	await expect(page.getByRole('alertdialog').or(page.getByRole('dialog'))).toContainText('with its subfolders');
	await page.getByRole('button', { name: 'Delete', exact: true }).click();
	await expect(item('Clients')).toHaveCount(0);
	await expect(item('Clients / 2026')).toHaveCount(0);
	await item('Private').click({ button: 'right' });
	await menu('Private').getByRole('menuitem', { name: 'Delete folder' }).click();
	await page.getByRole('button', { name: 'Delete', exact: true }).click();
	await expect(item('Private')).toHaveCount(0);
	// The inbox read, from its menu.
	const inbox = side.locator('.folder-row').filter({ has: page.locator('.nav-item[title="Inbox"]') }).first();
	await inbox.click({ button: 'right' });
	await expect(inbox.getByRole('menuitem', { name: 'Mark all as read' })).toBeVisible();
	await page.keyboard.press('Escape');
	const spam = side.locator('.folder-row').filter({ has: page.locator('.nav-item[title="Spam"]') }).first();
	await spam.click({ button: 'right' });
	await spam.getByRole('menuitem', { name: 'Empty spam' }).click();
	await expect(page.getByText('Delete everything in this folder for good?')).toBeVisible();
	await page.getByRole('button', { name: 'Cancel' }).click();
});

test('folders change at once, one after the other, and go back if they can’t', async () => {
	const side = page.locator('nav.sidebar');
	const x = randomUUID().slice(0, 4);
	const item = (path: string) => side.locator(`.folder-row.tree .nav-item[title="${path}"]`);
	const choose = async (path: string, what: string) => {
		await item(path).click({ button: 'right' });
		await side.getByRole('menuitem', { name: what }).click();
	};
	const type = async (name: string) => {
		await page.keyboard.press('ControlOrMeta+a');
		await page.keyboard.type(name);
		await page.keyboard.press('Enter');
	};
	const quick = { timeout: 700 };
	let release = () => {};
	let held = Promise.resolve();
	const hold = () => (held = new Promise<void>((done) => (release = done)));
	const asked: { op: string; folder?: string; name?: string }[] = [];
	let refuse = false;
	await page.route('**/api/mail/folders', async (route) => {
		asked.push(route.request().postDataJSON());
		await held;
		if (refuse) return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ message: 'Not today' }) });
		await route.continue();
	});
	await page.goto('/mail');
	// Made: there at once, to be opened once the server has it.
	hold();
	await side.getByRole('button', { name: 'New folder' }).click();
	await type(`Quick ${x}`);
	await expect(item(`Quick ${x}`)).toBeVisible(quick);
	await expect(item(`Quick ${x}`)).toBeDisabled();
	await shot('folder-making');
	// Elsewhere by then: it doesn't open by itself.
	await side.locator('.nav-item[title="Sent"]').click();
	release();
	await expect(item(`Quick ${x}`)).toBeEnabled();
	await expect(page.locator('.toast.show:not(.news)')).toContainText('Folder created');
	await expect(side.locator('.nav-item[title="Sent"]')).toHaveClass(/active/);
	// Renamed twice while the first is on its way, with the folder open.
	await item(`Quick ${x}`).click();
	await expect(item(`Quick ${x}`)).toHaveClass(/active/);
	hold();
	asked.length = 0;
	await choose(`Quick ${x}`, 'Rename');
	await type(`Second ${x}`);
	await expect(item(`Second ${x}`)).toBeVisible(quick);
	await expect(item(`Quick ${x}`)).toHaveCount(0);
	await choose(`Second ${x}`, 'Rename');
	await type(`Third ${x}`);
	await expect(item(`Third ${x}`)).toBeVisible(quick);
	expect(asked).toHaveLength(1);
	release();
	await expect.poll(() => asked.length).toBe(2);
	const names = async () => ((await (await page.request.get('/api/mail/accounts')).json()) as { mailboxes: { name: string }[] }[]).flatMap((a) => a.mailboxes.map((b) => b.name)).filter((n) => n.includes(x));
	await expect.poll(names).toEqual([`Third ${x}`]);
	expect(asked[1].folder).not.toBe(asked[0].folder);
	await expect(item(`Third ${x}`)).toHaveClass(/active/);
	await expect(page.locator('.toast.show:not(.news)')).toContainText('Folder renamed');
	// Refused: the name is as it was, and what was typed is still there.
	refuse = true;
	await choose(`Third ${x}`, 'Rename');
	await type(`No ${x}`);
	await expect(page.locator('.toast.show:not(.news)')).toContainText('Not today');
	const field = side.getByRole('textbox', { name: 'Folder name' });
	await expect(field).toHaveValue(`No ${x}`);
	await shot('folder-refused');
	await page.keyboard.press('Escape');
	await expect(item(`Third ${x}`)).toBeVisible();
	const drop = async () => {
		await choose(`Third ${x}`, 'Delete folder');
		await page.getByRole('button', { name: 'Delete', exact: true }).click();
	};
	await drop();
	await expect(page.locator('.toast.show:not(.news)')).toContainText('Not today');
	await expect(item(`Third ${x}`)).toBeVisible();
	refuse = false;
	// Deleted while it is open: gone at once, and the inbox is there.
	await item(`Third ${x}`).click();
	hold();
	await drop();
	await expect(item(`Third ${x}`)).toHaveCount(0, quick);
	await expect(side.locator('.nav-item[title="Inbox"]')).toHaveClass(/active/, quick);
	release();
	await expect.poll(names).toEqual([]);
	await page.unroute('**/api/mail/folders');
});

// Here, after the one above: made at the same time in the same mailbox, one
// test's folder moved the other's away from under the mouse.
test('a filter follows its folder, and rests when that is deleted', async () => {
	const side = page.locator('nav.sidebar');
	const item = (n: string) => side.locator(`.folder-row.tree .nav-item[title="${n}"]`);
	const [account] = await (await page.request.get('/api/mail/accounts')).json();
	const rule = async () => (await (await page.request.get(`/api/mail/rules?account=${account.id}`)).json()).rules.find((r: { name: string }) => r.name === 'Follows');
	await page.goto('/mail');
	await side.getByRole('button', { name: 'New folder' }).click();
	await page.keyboard.type('Bills');
	await page.keyboard.press('Enter');
	await expect(item('Bills')).toBeVisible();
	const res = await page.request.post('/api/mail/rules', { headers: { origin: new URL(page.url()).origin }, data: { account: account.id, rule: { name: 'Follows', if: [{ field: 'subject', op: 'contains', value: 'bill' }], then: [{ type: 'move', value: 'Bills' }] } } });
	expect(res.status()).toBe(200);
	await item('Bills').click({ button: 'right' });
	await side.getByRole('menuitem', { name: 'Rename' }).click();
	await page.keyboard.press('ControlOrMeta+a');
	await page.keyboard.type('Invoices');
	await page.keyboard.press('Enter');
	await expect(item('Invoices')).toBeVisible();
	await expect.poll(rule).toMatchObject({ enabled: true, then: [{ type: 'move', value: 'Invoices' }] }); // the name shows before the server has it
	await item('Invoices').click({ button: 'right' });
	await side.getByRole('menuitem', { name: 'Delete folder' }).click();
	await page.getByRole('button', { name: 'Delete', exact: true }).click();
	await expect(page.locator('.toast.show')).toContainText('The filter that used it is off now.');
	await shot('filter-off');
	expect(await rule()).toMatchObject({ enabled: false });
});

test('hours, the first day of a week and the shortcuts are as the settings say', async () => {
	const settings = page.getByRole('dialog', { name: 'Settings' });
	const set = async (at: string, row: string, name?: string) => {
		await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
		await settings.getByRole('button', { name: at, exact: true }).click();
		const saved = page.waitForResponse((r) => r.url().includes('/api/mail/prefs') && r.request().method() !== 'GET');
		const el = settings.getByTestId(row);
		await (name ? el.getByRole('radio', { name, exact: true }) : el).click();
		await saved;
		await el.scrollIntoViewIfNeeded();
		await shot('set-' + row);
		await page.keyboard.press('Escape');
		await expect(settings).toHaveCount(0);
	};
	await page.goto('/mail?view=calendar&cal=week&date=2027-06-02');
	const heads = page.locator('main');
	await expect(heads).toContainText('9 AM');
	await expect(heads).toContainText('May 30 – Jun 5, 2027');
	await set('Appearance', 'clock', '13:00');
	await expect(heads).toContainText('09:00');
	await expect(heads).not.toContainText('9 AM');
	await set('Calendar', 'week-start', 'Monday');
	await expect(heads).toContainText('May 31 – Jun 6, 2027');
	await set('Calendar', 'week-start', 'Saturday');
	await expect(heads).toContainText('May 29 – Jun 4, 2027');
	await shot('set-calendar');
	await page.reload(); // kept
	await expect(heads).toContainText('May 29 – Jun 4, 2027');
	await expect(heads).toContainText('09:00');
	// In a message too.
	await page.goto('/mail');
	await rows().first().click();
	await expect(page.locator('.reader-inner')).toContainText(/\d\d:\d\d/);
	await expect(page.locator('.reader-inner .msg-date, .reader-inner time').first()).not.toContainText(/AM|PM/);
	// Without the shortcuts, letters do nothing; arrows still do.
	await page.goto('/mail');
	await set('Reading', 'keys');
	await expect(rows().first()).toBeVisible();
	await page.keyboard.press('c');
	await page.keyboard.press('/');
	await page.waitForTimeout(300);
	await expect(page.locator('.compose')).toHaveCount(0);
	await expect(page.locator('.msearch input').first()).not.toBeFocused();
	await page.keyboard.press('ArrowDown');
	await expect(page.locator('.list .row.cursor, .list .row.open, .list .row.sel, .list .row[aria-current=true]').first()).toBeVisible();
	await page.getByRole('button', { name: /^Account/ }).click();
	await page.getByRole('menuitem', { name: /shortcuts/i }).click();
	await shot('keys-off');
	await page.getByRole('button', { name: 'Turn on' }).click();
	await page.keyboard.press('Escape');
	await page.keyboard.press('c');
	await expect(page.locator('.compose')).toHaveCount(1);
	await page.keyboard.press('Escape');
	// Automatic again.
	await set('Appearance', 'clock', 'Automatic');
	await set('Calendar', 'week-start', 'Automatic');
	await page.goto('/mail?view=calendar&cal=week&date=2027-06-02');
	await expect(heads).toContainText('9 AM');
	await expect(heads).toContainText('May 30 – Jun 5, 2027');
});

test('colleagues are shown with their pictures, and with initials where one is missing', async () => {
	const face = await page.evaluate(() => {
		const c = Object.assign(document.createElement('canvas'), { width: 256, height: 256 });
		const g = c.getContext('2d')!;
		for (const [color, x, y, r] of [['#7cc4d8', 128, 128, 200], ['#3b2a22', 128, 96, 62], ['#e8b796', 128, 108, 50], ['#22577a', 128, 250, 84]] as const) {
			g.fillStyle = color;
			g.beginPath();
			g.arc(x, y, r, 0, 7);
			g.fill();
		}
		return c.toDataURL('image/jpeg').split(',')[1];
	});
	const at = (user: string) => `/api/people/picture?account=1&user=${user}&v=1`;
	const junk = ((await (await page.request.get('/api/mail/messages?account=all&mailbox=junk&limit=5')).json()).messages as { from: { email: string }[] }[]).map((m) => m.from[0].email.toLowerCase());
	expect(junk.length).toBeGreaterThan(0);
	await page.route('**/api/people/pictures', (r) => r.fulfill({ json: [{ url: at('usr_mia'), addresses: junk }, { url: at('usr_mia'), addresses: ['mia.chen@northwind.test'] }, { url: at('usr_gone'), addresses: ['jonas.weber@northwind.test'] }] }));
	await page.route('**/api/people/picture?*', (r) => (r.request().url().includes('usr_mia') ? r.fulfill({ contentType: 'image/jpeg', body: Buffer.from(face, 'base64') }) : r.fulfill({ status: 404 })));
	await archive();
	const of = (name: string) => rows().filter({ has: page.locator('.name', { hasText: name }) }).first();
	const img = of('Mia Chen').locator('.av img');
	await expect(img).toBeVisible();
	await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(256);
	await expect(of('Jonas Weber').locator('.av')).toHaveText('JW');
	await expect(of('Jonas Weber').locator('.av img')).toHaveCount(0);
	// The check mark lies over the picture.
	await of('Mia Chen').locator('.av-btn').click();
	const top = await of('Mia Chen').locator('.av').evaluate((e) => {
		const b = e.getBoundingClientRect();
		return !!document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2)?.closest('.chk');
	});
	expect(top).toBe(true);
	await shot('pictures-list');
	await of('Mia Chen').locator('.av-btn').click();
	await of('Mia Chen').click();
	const head = page.locator('.reader .msg-head, .msg-head').last();
	await expect(head.locator('.av img')).toBeVisible();
	await head.locator('.pc-trigger').hover();
	await expect(page.getByTestId('person-card').locator('.av img')).toBeVisible();
	await page.waitForTimeout(300);
	await shot('pictures-mail');
	await page.mouse.move(5, 5);
	await page.goto('/mail?view=contacts&person=mia.chen@northwind.test');
	await expect(page.locator('.av.huge img')).toBeVisible();
	await shot('pictures-contact');
	// In Spam nobody is taken for who they say they are.
	const asked = page.waitForResponse('**/api/people/pictures');
	await page.goto('/mail?folder=junk');
	await asked;
	await expect(rows().first()).toBeVisible();
	await page.waitForTimeout(300);
	await expect(page.locator('.list .av img')).toHaveCount(0);
	await page.unrouteAll({ behavior: 'wait' });
});

test('Z undoes one move after another, at once, and Back finds the place in the list again', async () => {
	await archive();
	const subject = (n: number) => rows().nth(n).locator('.r-subj').textContent();
	const [a, b, c] = [await subject(0), await subject(1), await subject(2)];
	for (let i = 0; i < 2; i++) {
		await rows().first().locator('.av-btn').click();
		await page.keyboard.press('#');
		await expect.poll(() => subject(0)).toBe(i ? c : b);
	}
	await expect(page.locator('.toast.show')).toContainText('trash');
	// Back in the list before the server has answered.
	let let_go = () => {};
	const held = new Promise<void>((o) => (let_go = o));
	await page.route('**/api/mail/actions', async (r) => (await held, r.continue()));
	await page.keyboard.press('z');
	await expect.poll(() => subject(0), { timeout: 1500 }).toBe(b);
	await page.keyboard.press('z');
	await expect.poll(() => subject(0), { timeout: 1500 }).toBe(a);
	expect(await subject(1)).toBe(b);
	await expect(page.locator('.toast.show')).toContainText('Undone:');
	const moved = Promise.all([a, b].map(() => page.waitForResponse((r) => r.url().includes('/api/mail/actions'))));
	let_go();
	expect((await moved).every((r) => r.ok())).toBe(true);
	await page.unrouteAll({ behavior: 'wait' });
	await page.reload();
	await expect.poll(() => subject(0)).toBe(a);
	expect(await subject(1)).toBe(b);
	// The star can be clicked with the mouse on the row.
	await rows().nth(1).hover();
	await rows().nth(1).locator('.r-star').click();
	await expect(rows().nth(1).locator('.r-star')).toHaveClass(/on/);
	await shot('list-hover');
	await rows().nth(1).locator('.r-star').click();
	await expect(rows().nth(1).locator('.r-star')).not.toHaveClass(/on/);
	const top = () => page.locator('.list').evaluate((e) => Math.round(e.scrollTop));
	const firstSeen = () => page.locator('.list').evaluate((e) => {
		const box = e.getBoundingClientRect();
		// A date may stand at the first of these.
		const row = [50, 90].map((y) => document.elementFromPoint(box.left + box.width / 2, box.top + y)?.closest('.row')).find(Boolean);
		return row ? `${row.querySelector('.r-subj')!.textContent} ${Math.round(row.getBoundingClientRect().top - box.top)}` : '';
	});
	const nav = (name: string) => page.locator('.sidebar').getByText(name, { exact: true }).first().click();
	for (const name of ['Calendar', 'Sent']) {
		await page.locator('.list').evaluate((e) => (e.scrollTop = 1200));
		await page.waitForTimeout(300);
		const was = await firstSeen();
		expect(was).toContain('Status report');
		await nav(name);
		await expect(page).not.toHaveURL(/folder=archive/);
		await page.goBack();
		await expect(rows().first()).toBeVisible();
		await expect.poll(firstSeen).toBe(was);
		await page.waitForTimeout(700); // and after the server's answer
		expect(await firstSeen()).toBe(was);
	}
	// Asked for anew, it starts at the top.
	await nav('Sent');
	await nav('Archive');
	await expect(rows().first()).toBeVisible();
	expect(await top()).toBe(0);
});

test('of two quick changes the last one counts, also when the first is slow', async () => {
	await page.goto('/mail');
	const row = page.locator('.list .row').first();
	await expect(row).toBeVisible();
	const star = row.locator('.r-star');
	const was = await star.evaluate((e) => e.classList.contains('on'));
	const on = (is: boolean) => (is ? expect(star).toHaveClass(/\bon\b/) : expect(star).not.toHaveClass(/\bon\b/));
	const seen: string[] = [];
	await page.route('**/api/mail/actions', async (r) => {
		const { action } = r.request().postDataJSON() as { action: string };
		if (!action.endsWith('flag')) return r.continue();
		seen.push(action);
		if (seen.length === 1) await new Promise((done) => setTimeout(done, 1500));
		await r.continue();
	});
	const last = page.waitForResponse((r) => r.url().endsWith('/api/mail/actions') && r.request().postDataJSON().action === (was ? 'flag' : 'unflag'));
	await star.click();
	await on(!was);
	await star.click();
	await on(was);
	await last;
	expect(seen).toEqual(was ? ['unflag', 'flag'] : ['flag', 'unflag']);
	await page.unrouteAll({ behavior: 'wait' });
	await page.reload();
	await on(was);
});
