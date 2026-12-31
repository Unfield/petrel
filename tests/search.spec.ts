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

const shot = async (n: string) => process.env.SHOTS && (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/search-${n}.png` }));
const box = () => page.getByRole('combobox', { name: 'Search mail' });
const rows = () => page.locator('.list .row:not(.skeleton)');
const title = () => page.locator('.list-title');
async function inbox() {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
}

test('people are suggested while typing, and chosen with the keyboard', async () => {
	await inbox();
	await page.keyboard.press('/');
	await box().pressSequentially('davi');
	const person = page.getByRole('option', { name: /david\.okafor@northwind\.test/ });
	await expect(person).toBeVisible();
	await shot('people');
	await page.keyboard.press('ArrowUp');
	await expect(person).toHaveAttribute('aria-selected', 'true');
	await page.keyboard.press('Enter');
	await expect(box()).toHaveValue('from:david.okafor@northwind.test');
	await expect(page.getByTestId('search-suggestions')).toHaveCount(0);
	await expect(title()).toHaveText('Search results');
	await expect(rows().filter({ hasNotText: 'David' })).toHaveCount(0);
	await expect(rows().first()).toBeVisible();
	await expect(page.locator('.sidebar .nav-item.active')).toHaveCount(0);
	// An operator is completed, and goes on.
	await box().fill('');
	await box().pressSequentially('sub');
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('Enter');
	await expect(box()).toHaveValue('subject:');
	await box().pressSequentially('roadmap');
	await page.keyboard.press('Enter');
	await expect(page.locator('mark.hit').first()).toHaveText(/roadmap/i);
	await shot('results');
});

test('a search has its own address, and a folder leaves it', async () => {
	await inbox();
	await box().fill('invoice');
	await page.keyboard.press('Enter');
	await expect(page).toHaveURL(/q=invoice/);
	await expect(rows().first()).toContainText('INV-2048');
	await rows().first().click();
	await expect(page.locator('.reader-inner h1')).toContainText('INV-2048');
	await expect(page).toHaveURL(/open=/);
	await page.reload();
	await expect(box()).toHaveValue('invoice');
	await expect(page.locator('.reader-inner h1')).toContainText('INV-2048');
	await page.goBack();
	await expect(page.locator('.reader-inner h1')).toHaveCount(0);
	await expect(box()).toHaveValue('invoice');
	await page.goBack();
	await expect(box()).toHaveValue('');
	await expect(title()).toContainText('Inbox');
	await page.goForward();
	await expect(box()).toHaveValue('invoice');
	await page.locator('.sidebar').getByRole('button', { name: 'Sent', exact: true }).click();
	await expect(box()).toHaveValue('');
	await expect(title()).toHaveText('Sent');
	await expect(page).not.toHaveURL(/q=/);
});

test('minus and in: narrow a search', async () => {
	await inbox();
	await box().fill('roadmap');
	await page.keyboard.press('Enter');
	await expect(rows().filter({ hasText: 'Q4 roadmap' })).toHaveCount(1);
	await box().fill('roadmap -from:jonas -from:anna');
	const answered = page.waitForResponse((r) => r.url().includes('from%3Aanna'));
	await page.keyboard.press('Enter');
	await answered;
	await expect(page.locator('.r-from .name', { hasText: /^(Anna|Jonas)/ })).toHaveCount(0); // “To: Anna” is mine
	await box().fill('in:sent roadmap');
	await page.keyboard.press('Enter');
	await expect(rows().first()).toContainText('Sent');
	await expect(rows()).toHaveCount(1);
});

test('a search is kept in the sidebar', async () => {
	await inbox();
	await box().fill('has:attachment invoice');
	await page.keyboard.press('Enter');
	await page.getByTestId('save-search').click();
	const form = page.getByTestId('save-search-form');
	await form.getByRole('textbox').fill('Invoices');
	await shot('save');
	await page.keyboard.press('Enter');
	const saved = page.getByTestId('saved-search');
	await expect(saved).toHaveText('Invoices');
	await expect(saved).toHaveClass(/active/);
	await expect(title()).toHaveText('Invoices');
	await shot('saved');
	await page.waitForTimeout(1200); // saved on the server
	await inbox();
	await expect(title()).toContainText('Inbox');
	await saved.click();
	await expect(rows().first()).toContainText('INV-2048');
	await saved.click({ button: 'right' });
	await page.getByRole('menuitem', { name: 'Rename' }).click();
	await page.locator('.naming input').fill('Bills');
	await page.keyboard.press('Enter');
	await expect(saved).toHaveText('Bills');
	await saved.click({ button: 'right' });
	await page.getByRole('menuitem', { name: 'Remove' }).click();
	await expect(saved).toHaveCount(0);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(saved).toHaveText('Bills');
});

test('a search that finds nothing offers where else to look', async () => {
	await inbox();
	await box().fill('zebrafinch');
	await page.keyboard.press('Enter');
	const ways = page.getByTestId('search-ways');
	await expect(ways.getByRole('button')).toHaveText(['Search Trash', 'Search Spam']);
	await page.locator('.chips .chip', { hasText: 'Unread' }).click();
	await expect(ways.getByRole('button')).toHaveText(['Clear filters', 'Search Trash', 'Search Spam']);
	await shot('nothing');
	await ways.getByRole('button', { name: 'Clear filters' }).click();
	await expect(ways.getByRole('button')).toHaveCount(2);
	await page.locator('.chips .chip', { hasText: 'Only in' }).click();
	await ways.getByRole('button', { name: 'Search all folders' }).click();
	await expect(ways.getByRole('button')).toHaveCount(2);
	await ways.getByRole('button', { name: 'Search Spam' }).click();
	await expect(box()).toHaveValue('in:spam zebrafinch');
	await expect(ways.getByRole('button')).toHaveCount(0);
});

test('a note leaves the Send button free', async () => {
	await inbox();
	await rows().first().click();
	await page.locator('.reply-bar button').first().click();
	const send = page.getByTestId('inline-reply').getByRole('button', { name: 'Send', exact: true });
	await expect(send).toBeVisible();
	await page.locator('.list-head').getByTitle('Refresh').click();
	const toast = page.locator('.toast.show');
	await expect(toast).toBeVisible();
	await page.waitForTimeout(300);
	const a = (await toast.boundingBox())!, b = (await send.boundingBox())!;
	expect(a.x + a.width <= b.x || a.y + a.height <= b.y || a.y >= b.y + b.height).toBe(true);
	const foot = (await page.locator('a[href="/settings/mailboxes"]').first().boundingBox())!;
	expect(a.y + a.height).toBeLessThanOrEqual(foot.y);
	await shot('toast');
});

test('searching on a phone', async () => {
	await inbox();
	await page.setViewportSize({ width: 390, height: 844 });
	if (!(await box().isVisible())) await page.getByRole('button', { name: /search/i }).first().click();
	await box().fill('');
	await box().pressSequentially('ann');
	await expect(page.getByTestId('search-suggestions')).toBeVisible();
	await shot('phone');
	const r = (await page.getByTestId('search-suggestions').boundingBox())!;
	expect(r.x).toBeGreaterThanOrEqual(0);
	expect(r.x + r.width).toBeLessThanOrEqual(390);
	await page.setViewportSize({ width: 1280, height: 800 });
});

test('OR, groups, names of files and spaces after a colon', async () => {
	await inbox();
	const find = async (q: string) => {
		const found = page.waitForResponse((r) => new URL(r.url()).searchParams.get('q') === q && r.ok());
		await box().fill(q);
		await page.keyboard.press('Enter');
		await found;
		await page.waitForTimeout(400);
	};
	await find('subject:(roadmap OR INV-2048)');
	await expect(rows().filter({ hasText: 'Q4 roadmap' }).first()).toBeVisible();
	await expect(rows().filter({ hasText: 'INV-2048' }).first()).toBeVisible();
	await expect(rows().filter({ hasText: 'Flight' })).toHaveCount(0);
	await expect(page.locator('.list mark', { hasText: 'INV-2048' }).first()).toBeVisible();
	await shot('either');
	await page.getByTestId('search-options').click();
	await expect(page.getByTestId('search-options-panel').getByLabel('Has the words')).toHaveValue('subject:(roadmap OR INV-2048)');
	await page.keyboard.press('Escape');
	await find('filename:inv-2048');
	await expect(rows()).toHaveCount(1);
	await expect(rows().first()).toContainText('INV-2048');
	await find('subject: roadmap');
	await expect(rows().first()).toContainText('roadmap');
	await find('roadmap -has:attachment');
	await expect(rows().first()).toBeVisible();
	await expect(rows().filter({ hasText: 'Roadmap-Q4.pdf' })).toHaveCount(0);
});

test('the options write a search with folder, days, kind and words left out', async () => {
	await inbox();
	const panel = page.getByTestId('search-options-panel');
	await page.getByTestId('search-options').click();
	await panel.getByLabel('Has the words').fill('roadmap');
	await panel.getByLabel('Doesn’t have').fill('lunch "no plan"');
	await panel.getByLabel('Search in').selectOption({ label: 'Inbox' });
	await panel.getByRole('combobox', { name: 'Date' }).selectOption('range');
	await panel.getByLabel('First day', { exact: true }).fill('2020-01-01');
	await panel.getByLabel('Last day', { exact: true }).fill('2030-12-31');
	await panel.getByRole('combobox', { name: 'Attachment' }).selectOption({ label: 'PDF' });
	await shot('options');
	expect(await panel.evaluate((e) => e.scrollWidth - e.clientWidth)).toBe(0);
	await page.getByTestId('search-options-go').click();
	await expect(box()).toHaveValue('in:inbox after:2020-01-01 before:2031-01-01 has:pdf roadmap -lunch -"no plan"');
	await expect(rows().first()).toContainText('Roadmap-Q4.pdf');
	await expect(rows()).toHaveCount(1);
	// Opened again, the fields say the same.
	await page.getByTestId('search-options').click();
	await expect(panel.getByLabel('Doesn’t have')).toHaveValue('lunch "no plan"');
	await expect(panel.getByLabel('Search in')).toHaveValue('inbox');
	await expect(panel.getByLabel('Last day', { exact: true })).toHaveValue('2030-12-31');
	await expect(panel.getByRole('combobox', { name: 'Attachment' })).toHaveValue('pdf');
	await panel.getByRole('combobox', { name: 'Attachment' }).selectOption({ label: 'Video' });
	await page.getByTestId('search-options-go').click();
	await expect(rows()).toHaveCount(0);
	await page.setViewportSize({ width: 390, height: 780 });
	if (!(await box().isVisible())) await page.getByRole('button', { name: /search/i }).first().click();
	await page.getByTestId('search-options').click();
	await shot('options-phone');
	expect(await panel.evaluate((e) => e.scrollWidth - e.clientWidth)).toBe(0);
	await page.keyboard.press('Escape');
	await page.setViewportSize({ width: 1280, height: 800 });
});

test('folders in a search: in OR, left out, and offered by name', async () => {
	await inbox();
	const find = async (q: string) => {
		const found = page.waitForResponse((r) => new URL(r.url()).searchParams.get('q') === q && r.ok());
		await box().fill(q);
		await page.keyboard.press('Enter');
		await found;
		await page.waitForTimeout(400);
	};
	await find('(in:sent roadmap) OR subject:INV-2048');
	await expect(rows()).toHaveCount(2);
	await find('roadmap -in:inbox -in:drafts'); // another test may be writing an answer to it
	await expect(rows()).toHaveCount(1);
	await expect(rows().first()).toContainText('Sent');
	await box().fill('roadmap in:se');
	const offered = page.getByTestId('search-suggestions').getByRole('option', { name: /Sent/ });
	await expect(offered).toBeVisible();
	await shot('folders');
	await offered.click();
	await expect(box()).toHaveValue('roadmap in:sent');
	await expect(rows()).toHaveCount(1);
});
