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

const rows = () => page.locator('.list .row:not(.skeleton)');
const nav = (n: string) => page.locator('aside, nav').getByRole('button', { name: new RegExp('^' + n) }).first();
const report = (n: string) => rows().filter({ hasText: `Status report ${n}` });
/** The server takes its time with lists: what shows sooner was kept. */
const slow = async (ms: number) => {
	await page.unroute('**/api/mail/messages?*');
	if (ms) await page.route('**/api/mail/messages?*', async (r) => (await new Promise((d) => setTimeout(d, ms)), r.continue().catch(() => {})));
};

test('a folder seen before is there at once, from its top', async () => {
	await nav('Archive').click();
	await expect(report('0001')).toBeVisible();
	await page.locator('.list').evaluate((l) => (l.scrollTop = 900));
	await slow(3000);
	await nav('Inbox').click();
	await expect(rows().filter({ hasText: 'Karen Taylor' }).first()).toBeVisible({ timeout: 700 });
	expect(await page.locator('.list').evaluate((l) => l.scrollTop)).toBe(0);
	await expect(report('0001')).toHaveCount(0);
	await nav('Archive').click();
	await expect(report('0001')).toBeVisible({ timeout: 700 });
	await expect(rows().filter({ hasText: 'Karen Taylor' })).toHaveCount(0);
	await slow(0);
});

test('a folder not seen before never shows the one before it', async () => {
	await slow(1200);
	await nav('Trash').click();
	await expect(report('0001')).toHaveCount(0, { timeout: 300 });
	await slow(0);
	await page.waitForTimeout(1300);
});

test('what was moved is gone from a kept list too, and Undo from elsewhere puts it back in its own folder', async () => {
	await nav('Archive').click();
	await expect(report('0002')).toBeVisible();
	await report('0002').click();
	await page.keyboard.press('#');
	await expect(report('0002')).toHaveCount(0);
	await slow(1500);
	await nav('Inbox').click();
	await expect(rows().filter({ hasText: 'Karen Taylor' }).first()).toBeVisible();
	await page.getByRole('button', { name: 'Undo', exact: true }).click();
	await page.waitForTimeout(300);
	await expect(report('0001')).toHaveCount(0); // the archive's mail stays in the archive
	await slow(0);
	await page.waitForTimeout(2200);
	await expect(rows().filter({ hasText: 'Karen Taylor' }).first()).toBeVisible();
	await nav('Archive').click();
	await expect(report('0002')).toBeVisible();
});

test('the next message is fetched ahead, and counts as read only when opened', async () => {
	await page.reload();
	const asked: string[] = [];
	const opened: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/mail/message?')) asked.push(r.url());
		if (r.url().endsWith('/api/mail/opened')) opened.push(r.postDataJSON().id);
	});
	await expect(report('0010')).toBeVisible();
	await report('0010').click();
	await expect.poll(() => asked.filter((u) => u.includes('peek=true')).length).toBe(2);
	expect(opened).toEqual([]);
	await page.waitForTimeout(400);
	const before = asked.length;
	await page.keyboard.press('j');
	await expect(page.locator('.list .row.open')).toContainText('Status report 0011');
	await expect.poll(() => opened.length).toBe(1);
	const id = opened[0];
	expect(asked.slice(0, before).filter((u) => u.includes(encodeURIComponent(id)))).toHaveLength(1);
	expect(asked.slice(before).filter((u) => u.includes(encodeURIComponent(id)))).toHaveLength(0);
});

test('a pointer resting on a folder fetches its list, one passing by does not', async () => {
	let asked: string[] = [];
	page.on('request', (r) => r.url().includes('/api/mail/messages?') && asked.push(new URL(r.url()).searchParams.get('mailbox')!));
	// On a busy computer the pointer may rest longer than it should: again then.
	await expect(async () => {
		await page.reload();
		await expect(rows().first()).toBeVisible();
		await page.waitForTimeout(500);
		asked = [];
		await nav('Drafts').hover();
		await nav('Spam').hover();
		await expect.poll(() => asked).toContain('junk');
		expect(asked).not.toContain('drafts');
	}).toPass({ timeout: 25_000 });
});

test('filters and searches replace the list only once they have an answer', async () => {
	await nav('Archive').click();
	await expect(report('0001')).toBeVisible();
	await slow(900);
	await page.locator('.chips').getByRole('button', { name: 'Has attachment' }).click();
	await expect(report('0001')).toBeVisible({ timeout: 300 });
	await expect(report('0001')).toHaveCount(0);
	await page.locator('.chips').getByRole('button', { name: 'Has attachment' }).click();
	await expect(report('0001')).toBeVisible({ timeout: 600 });
	await slow(0);
});

test('opening says nothing of new mail when none came', async () => {
	test.setTimeout(40_000);
	// The counts come late: until then there is nothing to compare with.
	await page.route('**/api/mail/accounts', async (r) => (await new Promise((d) => setTimeout(d, 700)), r.continue().catch(() => {})));
	type Counts = { mailboxes: { role: string; unread: number }[] }[];
	const unread = (list: Counts) => list.flatMap((a) => a.mailboxes).filter((b) => b.role === 'inbox').reduce((n, b) => n + b.unread, 0);
	const inbox = async () => ((await (await page.request.get('/api/mail/messages?account=all&mailbox=inbox&limit=100')).json()).messages as { id: string }[]).map((m) => m.id);
	// What the page itself was told, one after the other.
	let counts: Promise<number>[] = [];
	page.on('response', (r) => {
		if (r.url().endsWith('/api/mail/accounts') && r.ok()) counts.push(r.json().then(unread, () => NaN));
	});
	for (let i = 0; ; i++) {
		await page.goto('about:blank'); // no page listens for a moment, so Petrel starts to anew
		await page.waitForTimeout(500);
		counts = [];
		const before = await inbox();
		await page.goto('/mail');
		await expect(page.locator('.list .row:not(.skeleton)').first()).toBeVisible();
		const told = await page.locator('.toast', { hasText: 'New mail' }).waitFor({ timeout: 3000 }).then(() => true, () => false);
		// Another test may have written to this mailbox meanwhile, or just
		// before, and even read it again: then the notice was right, and this
		// says nothing.
		const seen = await Promise.all(counts);
		const now = await inbox();
		if (told && i < 5 && (seen.some((n, k) => k > 0 && n > seen[k - 1]) || now.some((id) => !before.includes(id)))) continue;
		expect(told).toBe(false);
		break;
	}
	await page.unroute('**/api/mail/accounts');
});
