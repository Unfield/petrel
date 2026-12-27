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
