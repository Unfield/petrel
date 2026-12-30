import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { readFile } from 'node:fs/promises';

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



const shot = async (n: string) => { if (process.env.SHOTS) { await page.waitForTimeout(300); await page.screenshot({ path: `${process.env.SHOTS}/files-${n}.png` }); } };
const rows = () => page.locator('.list .row:not(.skeleton)');
const grid = () => page.getByTestId('files-grid');
const card = (name: string) => grid().locator('.fcard', { hasText: name });
const names = () => grid().locator('.fcard b').allTextContents();

test('pictures show themselves, and open large one after the other', async () => {
	await page.getByTestId('nav-files').click();
	await expect(card('IMG_2041.png').locator('img')).toBeVisible();
	await expect(grid().locator('h3').first()).toBeVisible();
	await shot('grid');
	await card('IMG_2041.png').locator('.fcard-main').click();
	const box = page.getByTestId('lightbox');
	await expect(box.locator('img')).toBeVisible();
	await expect(box).toContainText('IMG_2041.png');
	await page.keyboard.press('ArrowRight');
	await expect(box).toContainText('IMG_2042.png');
	await expect(box.locator('img')).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(box).toHaveCount(0);
	await expect(grid()).toBeVisible();
});

test('sorted by name, as a list, which stays', async () => {
	await page.getByTestId('files-sort').selectOption('name');
	const got = await names();
	expect(got).toEqual([...got].sort((a, b) => a.localeCompare(b, undefined, { numeric: true })));
	await expect(grid().locator('h3')).toHaveCount(0);
	await page.getByTestId('files-layout').click();
	await expect(grid()).toHaveClass(/rows/);
	await shot('list');
	await page.reload();
	await expect(grid()).toHaveClass(/rows/);
	await expect(page.getByTestId('files-sort')).toHaveValue('name');
	await page.getByTestId('files-layout').click();
	await page.getByTestId('files-sort').selectOption('newest');
});

test('found and opened with the keyboard alone', async () => {
	await expect(card('IMG_2041.png')).toBeVisible();
	await page.locator('body').press('/');
	await expect(page.getByTestId('files-search')).toBeFocused();
	await page.keyboard.type('photos img');
	await expect(grid().locator('.fcard')).toHaveCount(2);
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('ArrowRight');
	const second = (await names())[1];
	await page.keyboard.press('Enter');
	await expect(page.getByTestId('lightbox')).toContainText(second);
	await page.keyboard.press('Escape');
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('files-search')).toHaveValue('');
});

test('downloaded, and sent on in a new email', async () => {
	await card('IMG_2041.png').hover();
	const down = page.waitForEvent('download');
	await card('IMG_2041.png').getByTestId('files-download').click();
	expect((await down).suggestedFilename()).toBe('IMG_2041.png');
	await card('IMG_2041.png').hover();
	await card('IMG_2041.png').getByTestId('files-send').click();
	await expect(page.locator('.compose')).toContainText('IMG_2041.png');
	await shot('send');
	await page.locator('.compose').getByRole('button', { name: /discard|delete/i }).first().click();
	await card('IMG_2041.png').hover();
	await card('IMG_2041.png').getByTestId('files-show-mail').click();
	await expect(page.getByRole('heading', { name: /Photos from Sunday/ })).toBeVisible();
});

test('the menu of a right-click', async () => {
	const menu = page.getByTestId('file-menu');
	await page.getByTestId('nav-files').click();
	await card('IMG_2041.png').click({ button: 'right' });
	await expect(menu.getByRole('menuitem').first()).toHaveText('Open');
	await shot('menu');
	const down = page.waitForEvent('download');
	await menu.getByRole('menuitem', { name: 'Download' }).click();
	expect((await down).suggestedFilename()).toBe('IMG_2041.png');
	await expect(menu).toHaveCount(0);
	await card('IMG_2041.png').click({ button: 'right' });
	await menu.getByRole('menuitem', { name: 'Open' }).click();
	await expect(page.getByTestId('lightbox')).toContainText('IMG_2041.png');
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('lightbox')).toHaveCount(0);
	await page.goto('/mail');
});

test('a search goes on through older mail, and says how far', async () => {
	const asked: number[] = [];
	await page.route('**/api/mail/messages?*attachments=true*', async (route) => {
		const offset = Number(new URL(route.request().url()).searchParams.get('offset'));
		asked.push(offset);
		const messages = Array.from({ length: 100 }, (_, i) => {
			const n = offset + i;
			return { id: `1:old${n}`, threadId: `t${n}`, accountId: 1, mailboxRole: 'inbox', subject: `Report ${n}`, preview: '', date: new Date(Date.UTC(2026, 11, 1) - n * 864e5).toISOString(), from: [{ name: 'Ada', email: 'ada@x.test' }], to: [], cc: [], hasAttachment: true, seen: true, files: [n === 730 ? 'needle.pdf' : `report-${n}.pdf`] };
		});
		await route.fulfill({ json: { messages, total: 5000, errors: [] } });
	});
	await page.getByTestId('nav-files').click();
	await expect(card('report-0.pdf')).toBeVisible();
	expect(asked).toEqual([0]);
	await page.getByTestId('files-search').fill('needle');
	await expect(page.getByText(/Searched back to/)).toBeVisible();
	expect(asked).toEqual([0, 100, 200, 300, 400]);
	await shot('older');
	await page.getByTestId('files-older').click();
	await expect(card('needle.pdf')).toBeVisible();
	await page.unroute('**/api/mail/messages?*attachments=true*');
	await page.getByTestId('files-search').fill('');
});

test('on a phone', async () => {
	await page.setViewportSize({ width: 390, height: 780 });
	await page.goto('/mail?view=files');
	await expect(card('IMG_2041.png').locator('img')).toBeVisible();
	await shot('phone');
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await page.getByTestId('files-layout').click();
	await shot('phone-list');
});

test('several at once: as one ZIP, in one email', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail?view=files');
	if (await grid().evaluate((g) => g.classList.contains('rows'))) await page.getByTestId('files-layout').click();
	const bar = page.getByTestId('files-picked');
	await expect(card('IMG_2041.png')).toBeVisible();
	await card('IMG_2041.png').hover();
	await card('IMG_2041.png').getByRole('checkbox').click();
	await card('IMG_2042.png').locator('.fcard-main').click({ modifiers: ['ControlOrMeta'] });
	await expect(page.getByTestId('lightbox')).toHaveCount(0);
	await expect(bar).toContainText('2 files selected');
	await shot('picked');
	await card('IMG_2042.png').click({ button: 'right' });
	await expect(page.getByTestId('file-menu').getByRole('menuitem').first()).toHaveText('Download (2)');
	await page.keyboard.press('Escape');
	await expect(bar).toBeVisible(); // only the menu closed
	const down = page.waitForEvent('download');
	await bar.getByRole('button', { name: 'Download' }).click();
	const file = await down;
	expect(file.suggestedFilename()).toMatch(/^Files \d{4}-\d\d-\d\d\.zip$/);
	const zip = (await readFile(await file.path())).toString('latin1');
	expect(zip.startsWith('PK')).toBe(true);
	for (const n of ['IMG_2041.png', 'IMG_2042.png']) expect(zip).toContain(n);
	await expect(bar).toHaveCount(0);
	// From one to another, and what a search hides isn't meant.
	await card('IMG_2041.png').locator('.fcard-main').focus();
	await page.keyboard.press('x');
	await expect(bar).toContainText('1 file selected');
	await page.keyboard.press('ControlOrMeta+a');
	const all = await grid().locator('.fcard').count();
	await expect(bar).toContainText(`${all} files selected`);
	await page.keyboard.press('Escape');
	await expect(bar).toHaveCount(0);
	await grid().locator('.fcard-main').first().focus();
	await page.keyboard.press('Shift+ArrowRight');
	await expect(bar).toContainText('2 files selected');
	await page.keyboard.press('Escape');
	const [a, b] = [grid().locator('.fcard').nth(0), grid().locator('.fcard').nth(2)];
	await a.locator('.fcard-main').click({ modifiers: ['ControlOrMeta'] });
	await b.locator('.fcard-main').click({ modifiers: ['Shift'] });
	await expect(bar).toContainText('3 files selected');
	const three = (await names()).slice(0, 3);
	await bar.getByRole('button', { name: 'Send' }).click();
	for (const n of three) await expect(page.locator('.compose')).toContainText(n);
	await expect(bar).toHaveCount(0);
	await shot('send-several');
	await page.locator('.compose').getByRole('button', { name: /discard|delete/i }).first().click();
	// One that is gone meanwhile is said.
	const id = await page.evaluate(async () => (await (await fetch('/api/mail/messages?account=all&mailbox=all&attachments=true')).json()).messages.find((m: { files: string[] }) => m.files?.includes('IMG_2041.png')).id);
	const res = await page.request.post('/api/mail/attachments', { headers: { origin: new URL(page.url()).origin }, data: [{ id, name: 'IMG_2041.png' }, { id, name: 'gone.pdf' }] });
	expect(res.status()).toBe(200);
	expect((await res.body()).readUInt16LE((await res.body()).length - 12)).toBe(1);
	expect((await page.request.post('/api/mail/attachments', { headers: { origin: new URL(page.url()).origin }, data: [] })).status()).toBe(400);
	await page.setViewportSize({ width: 390, height: 780 });
	await card('IMG_2041.png').getByRole('checkbox').click();
	await shot('phone-picked');
	await page.goto('/mail');
	await page.setViewportSize({ width: 1280, height: 860 });
});
