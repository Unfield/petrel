import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';

// Needs cmd/devmail: PETREL_DEVMAIL=1 npm run test:e2e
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

/** Controls inside el that stick out of the screen. */
const outside = (sel: string) =>
	page.locator(sel).evaluate((el) => [...el.querySelectorAll('button, a, input')].map((x) => ({ x, r: x.getBoundingClientRect() })).filter(({ r }) => r.width && (r.left < -0.5 || r.right > innerWidth + 0.5 || r.bottom > innerHeight + 0.5)).map(({ x }) => x.getAttribute('title') || x.textContent));

for (const width of [320, 390]) {
	test(`reading: every button is reachable at ${width} px`, async () => {
		await page.setViewportSize({ width, height: 844 });
		await page.goto('/mail');
		await page.getByText('Lena Fischer').first().click();
		await expect(page.locator('.reader-head')).toBeVisible();
		expect(await outside('.reader-head')).toEqual([]);
		for (const b of await page.locator('.reader-head > .pop-wrap > .tb').all()) {
			await b.click();
			await expect(page.locator('.reader-head .pop')).toBeVisible();
			const box = (await page.locator('.reader-head .pop').boundingBox())!;
			expect(box.x).toBeGreaterThanOrEqual(0);
			expect(box.x + box.width).toBeLessThanOrEqual(width);
			await b.click();
		}
		await page.locator('.reader-head > .pop-wrap > .tb').last().click();
		await expect(page.getByTestId('more-junk')).toBeVisible();
	});

	test(`writing: fills the phone, attach and discard are reachable at ${width} px`, async () => {
		await page.setViewportSize({ width, height: 844 });
		await page.goto('/mail');
		await page.locator('.fab').click();
		// It slides in.
		await expect(async () => {
			const box = (await page.locator('.compose').boundingBox())!;
			expect([box.x, box.y, box.width, box.height].map(Math.round)).toEqual([0, 0, width, 844]);
		}).toPass({ timeout: 3000 });
		expect(await outside('.compose')).toEqual([]);
		await expect(page.locator('.c-foot').getByTitle('Attach files')).toBeInViewport({ ratio: 1 });
		if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/compose-${width}.png` });
	});
}

test('Back closes what covers the page, not the page below', async () => {
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/mail');
	const reader = page.locator('.reader-head');
	const compose = page.locator('.compose');
	await page.getByText('Lena Fischer').first().click();
	await expect(reader).toBeVisible();
	const at = page.url();
	expect(at).toContain('open=');
	// Writing is kept as a draft, and the conversation is still there.
	await page.getByRole('button', { name: 'Reply', exact: true }).last().click();
	await expect(compose).toBeVisible();
	await page.locator('.c-body').click();
	await page.keyboard.type('On my way back');
	await page.goBack();
	await expect(compose).toHaveCount(0);
	await expect(page.locator('.toast.show')).toContainText('Draft saved');
	await expect(reader).toBeVisible();
	expect(page.url()).toBe(at);
	// Closed by its button, no step is left over: Back goes to the list.
	await page.locator('.toast.show').getByRole('button', { name: 'Undo' }).click();
	await expect(compose).toBeVisible();
	await compose.getByRole('button', { name: 'Discard draft' }).click();
	await expect(compose).toHaveCount(0);
	await expect.poll(() => page.evaluate(() => !!history.state?.petrelCover)).toBe(false);
	await expect(reader).toBeVisible();
	await page.goBack();
	await expect(reader).toHaveCount(0);
	await expect(page.locator('.list .row:not(.skeleton)').first()).toBeVisible();
	// The menu and the settings, too.
	const menu = page.locator('.drawer-open');
	await page.getByRole('button', { name: 'Open navigation' }).first().click();
	await expect(menu).toHaveCount(1);
	await page.goBack();
	await expect(menu).toHaveCount(0);
	await page.locator('button[title*="ettings"]').first().click();
	await expect(page.locator('.settings')).toBeVisible();
	await page.goBack();
	await expect(page.locator('.settings')).toHaveCount(0);
	// A folder chosen in the menu takes one step back, not two.
	await page.getByRole('button', { name: 'Open navigation' }).first().click();
	await page.locator('.sidebar').getByText('Sent', { exact: true }).first().click();
	await expect(page).toHaveURL(/folder=sent/);
	await expect(menu).toHaveCount(0);
	await page.goBack();
	await expect(page).toHaveURL(/\/mail$/);
	await expect(page.locator('.list-head')).toContainText('Inbox');
});

test('writing on a wide screen: nothing is cut off', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	await page.locator('.compose-btn').click();
	await expect(page.locator('.compose')).toBeVisible();
	const foot = (await page.locator('.compose').boundingBox())!;
	const last = (await page.locator('.c-foot > .tb').last().boundingBox())!;
	expect(last.x + last.width).toBeLessThanOrEqual(foot.x + foot.width);
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/compose-wide.png` });
});

test('on a phone the date stands beside the sender, and the button to write makes room', async () => {
	await page.setViewportSize({ width: 390, height: 500 });
	await page.goto('/mail');
	const fab = page.locator('.fab');
	const list = page.locator('.list');
	await expect(page.getByText('Lena Fischer').first()).toBeVisible();
	const wide = (await fab.boundingBox())!.width;
	await list.evaluate((el) => el.scrollTo(0, 120));
	await expect(fab).toHaveClass(/small/);
	await expect.poll(async () => (await fab.boundingBox())!.width).toBeLessThan(60);
	await expect(fab).toHaveAccessibleName('Compose');
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/phone-fab.png` });
	await list.evaluate((el) => el.scrollTo(0, 0));
	await expect.poll(async () => Math.round((await fab.boundingBox())!.width)).toBe(Math.round(wide));

	await page.getByText('Lena Fischer').first().click();
	const head = page.locator('header.msg-head').first();
	await expect(head.locator('.mh-near')).toBeVisible();
	const rows = await head.evaluate((el) => ['.mh-who', '.mh-side'].map((q) => el.querySelector(q)!.getBoundingClientRect()).map((r) => [r.top, r.bottom, r.left, r.right]));
	expect(rows[1][0]).toBeLessThan(rows[0][1]);
	expect(rows[1][2]).toBeGreaterThanOrEqual(rows[0][3]);
	expect(rows[1][3]).toBeLessThanOrEqual(390);
	await expect(head.getByTitle('Forward')).toBeHidden();
	await head.getByTestId('message-menu').click();
	await expect(page.getByRole('menuitem', { name: 'Forward', exact: true })).toBeVisible();
	await page.keyboard.press('Escape');
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/phone-head.png` });
});
