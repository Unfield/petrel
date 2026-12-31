import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';

// Needs `go run ./cmd/devmail`: PETREL_DEVMAIL=1 npm run test:e2e
test.skip(!process.env.PETREL_DEVMAIL, 'needs cmd/devmail');
test.describe.configure({ mode: 'default' });
let page: Page;
const tag = randomUUID().slice(0, 4);

test.beforeAll(async ({ browser }) => {
	test.setTimeout(30_000);
	page = await (await browser.newContext({ locale: 'en-US', viewport: { width: 1440, height: 860 } })).newPage();
	page.setDefaultTimeout(6000);
	await page.goto('/signup');
	await page.locator('input[type=email]').fill(`${randomUUID()}@petrel.test`);
	const name = page.locator('form input:visible').first();
	if ((await name.getAttribute('type')) !== 'email') await name.fill('Sam Taylor');
	for (const x of await page.locator('input[type=password]').all()) await x.fill(randomUUID());
	await page.locator('form button[type=submit]').first().click();
	await page.waitForURL('**/mail');
	await page.goto('/settings/mailboxes');
	await page.getByRole('button', { name: 'Use the dev mail server' }).click();
	for (const f of await page.locator('input:visible').all()) if ((await f.inputValue()) === 'sam@petrel.test') await f.fill('sam@petrel.test');
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Connect', exact: true }).click();
	await expect(page.getByRole('button', { name: /disconnect|remove/i }).first()).toBeVisible();
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
});

const shot = async (n: string) => { if (process.env.SHOTS) { await page.waitForTimeout(900); await page.screenshot({ path: `${process.env.SHOTS}/net-${n}.png` }); } };
const rows = () => page.locator('.list .row:not(.skeleton)');
const nav = (n: string) => page.locator('aside, nav').getByRole('button', { name: new RegExp('^' + n) }).first();
const box = () => page.locator('.compose').last();
const net = () => page.getByTestId('net');
const kept = () => page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('petrel-kept-')).length);
async function write(subject: string, text: string) {
	await page.locator('.compose-btn').click();
	await box().locator('input[id^="to"]').fill('sam@petrel.test');
	await page.keyboard.press('Enter');
	await box().getByPlaceholder('Subject').fill(subject);
	await box().locator('.c-body').click();
	await page.keyboard.type(text);
}
const count = async (folder: string, subject: string) => (await (await page.request.get(`/api/mail/messages?account=all&mailbox=${folder}&limit=100`)).json()).messages.filter((m: { subject: string }) => m.subject === subject).length;

test('a draft whose save failed says so, and is saved once the connection is back', async () => {
	await write(`Draft ${tag}`, 'First words.');
	await page.context().setOffline(true);
	await page.keyboard.type(' And more.');
	await expect(net()).toContainText('No connection');
	await expect(box().getByText('Kept on this device')).toBeVisible({ timeout: 8000 });
	await shot('draft');
	await page.context().setOffline(false);
	await expect(net()).toHaveCount(0);
	await expect(box().getByText('Draft saved')).toBeVisible();
	expect(await count('drafts', `Draft ${tag}`)).toBe(1);
	expect(await kept()).toBe(0);
	await box().locator('.c-head .tb').last().click();
});

test('closed without a connection: it goes to Drafts later, even after a reload', async () => {
	await write(`Closed ${tag}`, 'Do not lose me.');
	await page.context().setOffline(true);
	await box().locator('.c-head .tb').last().click();
	await expect.poll(kept).toBe(1);
	await page.context().setOffline(false);
	await expect.poll(kept).toBe(0);
	expect(await count('drafts', `Closed ${tag}`)).toBe(1);
	// The tab goes in the middle of a sentence, before anything was saved.
	await write(`Crash ${tag}`, 'Half a sen');
	await expect.poll(kept).toBe(1);
	await page.reload();
	await expect(page.getByText('A draft that hadn’t been saved is in Drafts now.')).toBeVisible({ timeout: 9000 });
	expect(await count('drafts', `Crash ${tag}`)).toBe(1);
	expect(await kept()).toBe(0);
});

test('a tab closed before the answer to its last save leaves one draft', async () => {
	test.setTimeout(40_000);
	const lose = async (what: () => Promise<void>) => {
		let arrived = () => {};
		const saved = new Promise<void>((done) => (arrived = done));
		await page.route('**/api/mail/draft', async (r) => {
			await r.fetch(); // it's saved, but the page goes before it hears of it
			arrived();
			await r.abort('connectionreset').catch(() => {});
		});
		await what();
		await saved;
		await page.reload();
		await page.unroute('**/api/mail/draft');
		await expect(page.getByText('A draft that hadn’t been saved is in Drafts now.')).toBeVisible({ timeout: 9000 });
		await expect.poll(kept).toBe(0);
	};
	// Its first save.
	await lose(() => write(`Twice ${tag}`, 'Once.'));
	expect(await count('drafts', `Twice ${tag}`)).toBe(1);
	// A later one, of a window whose draft was saved before.
	await write(`Later ${tag}`, 'One.');
	await expect(box().getByText('Draft saved')).toBeVisible({ timeout: 9000 });
	await lose(async () => {
		await box().locator('.c-body').click();
		await page.keyboard.type(' Two.');
	});
	expect(await count('drafts', `Later ${tag}`)).toBe(1);
});

test('sent without a connection it waits, can be taken back, and goes when it is back', async () => {
	test.setTimeout(40_000);
	await write(`Wait ${tag}`, 'On its way.');
	await page.context().setOffline(true);
	await page.keyboard.press('ControlOrMeta+Enter');
	await expect(net()).toContainText('One message is waiting to be sent.', { timeout: 9000 });
	await shot('waiting');
	await page.getByTestId('net-edit').click();
	await expect(box().locator('.c-body')).toContainText('On its way.');
	await expect(net()).not.toContainText('waiting');
	await page.keyboard.press('ControlOrMeta+Enter');
	await expect(net()).toContainText('One message is waiting', { timeout: 9000 });
	await page.context().setOffline(false);
	await expect(page.getByText('Message sent')).toBeVisible();
	await expect(net()).toHaveCount(0);
	await expect.poll(() => count('inbox', `Wait ${tag}`)).toBe(1);
	expect(await count('drafts', `Wait ${tag}`)).toBe(0);
	expect(await kept()).toBe(0);
});

test('an answer lost on the way does not send the message twice', async () => {
	test.setTimeout(40_000);
	await write(`Once ${tag}`, 'Only once.');
	let lost = 0;
	await page.route('**/api/mail/send', async (r) => {
		if (lost++) return r.continue();
		await r.fetch(); // it arrives, but its answer doesn't
		await r.abort('connectionreset');
	});
	await page.keyboard.press('ControlOrMeta+Enter');
	await expect(page.getByText('Message sent')).toBeVisible({ timeout: 12_000 });
	expect(lost).toBe(2);
	await page.unroute('**/api/mail/send');
	await expect.poll(() => count('inbox', `Once ${tag}`)).toBe(1);
	expect(await count('drafts', `Once ${tag}`)).toBe(0);
	await page.waitForTimeout(800);
	expect(await count('inbox', `Once ${tag}`)).toBe(1);
});

test('signed out while writing: the text stays, and goes on after signing in', async () => {
	await write(`Session ${tag}`, 'Still here.');
	const cookies = await page.context().cookies();
	await page.context().clearCookies();
	await nav('Archive').click();
	await expect(net()).toContainText('You’ve been signed out.');
	await expect(net().getByRole('link', { name: 'Sign in' })).toHaveAttribute('target', '_blank');
	await expect(box().locator('.c-body')).toContainText('Still here.');
	await expect(page.getByText('This folder isn’t loaded yet')).toBeVisible();
	await expect(page.getByText('All caught up')).toHaveCount(0);
	await shot('signedout');
	await page.context().addCookies(cookies);
	await page.evaluate(() => dispatchEvent(new Event('focus')));
	await expect(net()).toHaveCount(0);
	await expect(rows().filter({ hasText: 'Status report 0001' })).toBeVisible();
	await expect.poll(() => count('drafts', `Session ${tag}`), { timeout: 9000 }).toBe(1);
});

test('going through folders without a connection stays in Petrel, Back and Forward too', async () => {
	await box().locator('.c-head .tb').last().click();
	await nav('Inbox').click();
	await expect(rows().filter({ hasText: 'Karen Taylor' }).first()).toBeVisible();
	const loads: string[] = [];
	page.on('request', (r) => r.url().includes('/mail?') && !r.url().includes('/api/') && loads.push(r.url()));
	await page.context().setOffline(true);
	await nav('Archive').click();
	await expect(rows().filter({ hasText: 'Status report 0001' })).toBeVisible();
	await expect(page).toHaveURL(/folder=archive/);
	await nav('Trash').click();
	await page.goBack();
	await expect(rows().filter({ hasText: 'Status report 0001' })).toBeVisible();
	await page.goBack();
	await expect(rows().filter({ hasText: 'Karen Taylor' }).first()).toBeVisible();
	await page.goForward();
	await expect(rows().filter({ hasText: 'Status report 0001' })).toBeVisible();
	expect(loads).toEqual([]);
	await page.context().setOffline(false);
	await expect(net()).toHaveCount(0);
	// Out of the mail and back: the router's part.
	await page.locator('a[href="/settings/mailboxes"]').first().click();
	await expect(page).toHaveURL(/settings\/mailboxes/);
	await page.goBack();
	await expect(rows().filter({ hasText: 'Status report 0001' })).toBeVisible();
	await page.goBack();
	await expect(rows().filter({ hasText: 'Karen Taylor' }).first()).toBeVisible();
});

test('mail that came while the connection was away shows by itself', async () => {
	await nav('Inbox').click();
	await expect(rows().first()).toBeVisible();
	await page.setViewportSize({ width: 390, height: 780 });
	await page.context().setOffline(true);
	await expect(net()).toBeVisible();
	await shot('phone');
	const acc = (await (await page.request.get('/api/mail/accounts')).json())[0].id;
	await page.request.post('/api/mail/send', { data: { accountId: acc, to: 'sam@petrel.test', subject: `Meanwhile ${tag}`, html: '<p>Hi</p>', text: 'Hi' } });
	await page.context().setOffline(false);
	await expect(rows().filter({ hasText: `Meanwhile ${tag}` })).toBeVisible();
});

test('what fails says so in words, and can be tried again', async () => {
	await page.setViewportSize({ width: 1440, height: 860 });
	await page.goto('/mail');
	await expect(rows().filter({ hasText: 'Karen Taylor' }).first()).toBeVisible();
	const broken = (url: string, status = 500) => page.route(url, (r) => r.fulfill({ status, contentType: 'text/plain', body: 'x' }));
	const says = page.getByText('The server has a problem right now.');
	// A search: not the inbox as its results.
	await broken('**/api/mail/messages*');
	await page.keyboard.press('/');
	await page.keyboard.type('Taylor');
	await page.keyboard.press('Enter');
	await expect(says).toBeVisible();
	await expect(rows()).toHaveCount(0);
	await shot('failed-search');
	await page.unroute('**/api/mail/messages*');
	await page.locator('.list-error').getByRole('button', { name: 'Try again' }).click();
	await expect(rows().filter({ hasText: 'Karen Taylor' }).first()).toBeVisible();
	await expect(says).toHaveCount(0);
	// A message.
	await page.goto('/mail');
	await broken('**/api/mail/message?*');
	await rows().filter({ hasText: 'Karen Taylor' }).first().click();
	await expect(page.locator('.msg-error')).toContainText('The server has a problem');
	// Clicked while it still fails: new mail in the meantime loads it by itself.
	const tried = page.waitForRequest('**/api/mail/message?*');
	await page.locator('.msg-error').getByRole('button', { name: 'Try again' }).click();
	await tried;
	await page.unroute('**/api/mail/message?*');
	await expect(async () => {
		if (await page.locator('.msg-error').isVisible()) await page.locator('.msg-error').getByRole('button', { name: 'Try again' }).click({ timeout: 500 });
		await expect(page.locator('.msg-body').first()).toBeVisible({ timeout: 1000 });
	}).toPass({ timeout: 8000 });
	// The server restarts: nobody notices.
	let n = 0;
	await page.route('**/api/mail/messages*', (r) => (n++ ? r.continue() : r.fulfill({ status: 503, body: '' })));
	await nav('Sent').click();
	await expect.poll(() => n).toBeGreaterThan(1);
	await expect(page.locator('.list-error')).toHaveCount(0);
	await page.unroute('**/api/mail/messages*');
});

test('a file that did not upload holds the message back', async () => {
	await write(`File ${tag}`, 'Here is the report.');
	await page.route('**/api/mail/upload', (r) => r.abort('internetdisconnected'));
	await box().locator('input[type=file]').first().setInputFiles({ name: 'report.txt', mimeType: 'text/plain', buffer: Buffer.from('numbers') });
	const again = page.getByTestId('upload-again');
	await expect(again).toBeVisible();
	await page.keyboard.press('ControlOrMeta+Enter');
	await expect(page.getByText('“report.txt” wasn’t uploaded.')).toBeVisible();
	await expect(box()).toBeVisible();
	await shot('upload');
	await page.unroute('**/api/mail/upload');
	await again.click();
	await expect(again).toHaveCount(0);
	await expect(box().locator('.c-file')).toContainText('7 B');
	await box().locator('.c-body').click();
	const sent = page.waitForRequest('**/api/mail/send');
	await page.keyboard.press('ControlOrMeta+Enter');
	expect((await sent).postDataJSON().attachments).toHaveLength(1);
	await expect(page.getByText('Message sent')).toBeVisible();
});

test('a setting the server did not take is sent again', async () => {
	let n = 0;
	await page.route('**/api/mail/prefs', (r) => (n++ ? r.continue() : r.fulfill({ status: 500, body: '' })));
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/mail/prefs') && r.ok(), { timeout: 15_000 });
	await nav('Inbox').click();
	await rows().filter({ hasText: 'Karen Taylor' }).first().click();
	await page.locator('.pc-trigger').first().hover();
	await page.getByTestId('card-vip').click();
	await saved;
	expect(n).toBe(2);
	await page.unroute('**/api/mail/prefs');
});
