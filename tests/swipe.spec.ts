import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';

// Needs `go run ./cmd/devmail -many 700`: PETREL_DEVMAIL=1 npm run test:e2e
test.skip(!process.env.PETREL_DEVMAIL, 'needs cmd/devmail');
test.describe.configure({ mode: 'serial' });
let page: Page;

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext({ locale: 'en-US', hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 } })).newPage();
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

const rows = () => page.locator('.list .row[data-id]');

/** A finger across the row, by dx pixels. */
async function swipe(row: ReturnType<typeof rows>, dx: number, name = '') {
	// In the middle, wherever other tests' mail has pushed it.
	await row.evaluate((el) => el.scrollIntoView({ block: 'center' }));
	const b = (await row.boundingBox())!;
	const cdp = await page.context().newCDPSession(page);
	const y = b.y + b.height / 2;
	const x = b.x + b.width / 2 - dx / 2;
	const at = (x: number) => [{ x: Math.round(x), y: Math.round(y) }];
	await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: at(x) });
	for (let i = 1; i <= 12; i++) {
		await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: at(x + (dx * i) / 12) });
		await page.waitForTimeout(16);
	}
	await page.waitForTimeout(150); // no flick: how far counts
	await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: at(x + dx) });
	if (name && process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` });
	await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
}

test('swiping archives, deletes, and lets go when too short', async () => {
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	const row = (s: string) => rows().filter({ hasText: s });
	// Other tests' mail may have pushed the older ones off the first page.
	const more = page.getByRole('button', { name: 'Load more' });
	await expect(async () => {
		if (!(await row('Book club').count()) || !(await row('Photos from Sunday').count())) await more.click({ timeout: 1000 });
		await expect(row('Book club')).toHaveCount(1, { timeout: 1500 });
		await expect(row('Photos from Sunday')).toHaveCount(1, { timeout: 1500 });
	}).toPass({ timeout: 15_000 });
	await swipe(row('Book club'), 60);
	await page.waitForTimeout(400);
	await expect(row('Book club')).toHaveCount(1);
	expect(await row('Book club').getAttribute('style')).not.toContain('translate');
	await expect(page.locator('.swipe-under')).toHaveCount(0);
	await swipe(row('Book club'), 220, 'swipe-right');
	await expect(row('Book club')).toHaveCount(0);
	await expect(page.locator('.reader-head')).toBeHidden(); // a swipe is no tap
	await page.locator('.toast button').first().click();
	await expect(row('Book club')).toHaveCount(1);
	await swipe(row('Photos from Sunday'), -220, 'swipe-left');
	await expect(row('Photos from Sunday')).toHaveCount(0);
	await page.goto('/mail?folder=trash');
	await expect(row('Photos from Sunday')).toHaveCount(1);
	await swipe(row('Photos from Sunday'), -220); // nothing to do there
	await page.waitForTimeout(800);
	await expect(row('Photos from Sunday')).toHaveCount(1);
});
