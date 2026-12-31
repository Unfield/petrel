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
	for (const f of await page.locator('input:visible').all()) if ((await f.inputValue()) === 'sam@petrel.test') await f.fill('sam.taylor@northwind.test');
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Connect', exact: true }).click();
	await expect(page.getByRole('button', { name: /disconnect|remove/i }).first()).toBeVisible();
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
});


const shot = async (n: string) => { if (process.env.SHOTS) { await page.waitForTimeout(300); await page.screenshot({ path: `${process.env.SHOTS}/${n}.png` }); } };
const rows = () => page.locator('.list .row:not(.skeleton)');
const dialog = () => page.getByRole('dialog', { name: 'Settings' });
const open = async () => { await page.getByRole('button', { name: 'Settings', exact: true }).first().click(); await expect(dialog()).toBeVisible(); };

test('settings by category, and what a search finds', async () => {
	await open();
	await expect(dialog().getByText('Accent color')).toBeVisible();
	await expect(dialog().getByText('Working hours')).toHaveCount(0);
	await shot('set-look');
	for (const [name, text] of [['Reading', 'Conversation view'], ['Writing', 'Undo send'], ['Notifications', 'Desktop notifications'], ['Calendar', 'Second time zone'], ['Labels & colors', 'Conditional formatting'], ['Quick steps', 'Add'], ['Mailboxes', 'sam.taylor@northwind.test']]) {
		await dialog().getByRole('button', { name, exact: true }).click();
		await expect(dialog().locator('.s-body').getByText(text).first()).toBeVisible();
		await shot('set-' + name.split(' ')[0].toLowerCase());
	}
	await dialog().getByRole('searchbox').fill('time');
	await expect(dialog().getByText('Second time zone')).toBeVisible();
	await expect(dialog().getByText('Accent color')).toHaveCount(0);
	await shot('set-search');
	await dialog().getByRole('searchbox').fill('xyzzy');
	await expect(dialog().getByText('No setting for “xyzzy”.')).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(dialog()).toHaveCount(0);
});

test('keys of one’s own: changed, swapped, kept and reset', async () => {
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	const help = page.getByRole('dialog', { name: 'Keyboard shortcuts' });
	const key = (id: string) => help.locator(`[data-key="${id}"]`);
	const active = () => page.locator('.list .row.cursor, .list .row[aria-selected=true]').count();
	await page.keyboard.press('?');
	await expect(key('next')).toHaveText('J');
	await shot('keys');
	// Next takes a free key: J does nothing any more.
	await key('next').click();
	await expect(key('next')).toHaveText('Press a key …');
	await page.keyboard.press('g');
	await expect(help).toContainText('This key can’t be used here.');
	await page.keyboard.press('w');
	await expect(key('next')).toHaveText('W');
	// Archive takes Reply's: they change places.
	await key('archive').click();
	await shot('keys-press');
	await page.keyboard.press('r');
	await expect(key('archive')).toHaveText('R');
	await expect(key('reply')).toHaveText('E');
	await expect(help).toContainText('“Reply” is now E.');
	// Shift and a letter, and Esc leaves it as it is, with the help open.
	await key('star').click();
	await page.keyboard.press('Shift+S');
	await expect(key('star')).toHaveText(/Shift\s*S/);
	await key('mute').click();
	await page.keyboard.press('Escape');
	await expect(key('mute')).toHaveText('M');
	await expect(help).toBeVisible();
	await page.waitForTimeout(700);
	await shot('keys-own');
	await page.keyboard.press('Escape');
	await expect(help).toHaveCount(0);
	// They work, also after a reload.
	await page.waitForTimeout(800);
	await page.reload();
	await expect(rows().first()).toBeVisible();
	await expect(page.locator('.reader-empty, .pm').first()).toContainText('press W and K');
	await page.keyboard.press('j');
	await page.waitForTimeout(150);
	expect(await active()).toBe(0);
	await page.keyboard.press('w');
	await expect.poll(active).toBeGreaterThan(0);
	await page.keyboard.press('Enter');
	await expect(page.locator('.reader-inner h1')).toBeVisible();
	const n = await rows().count();
	await page.keyboard.press('e');
	await expect(page.locator('.compose').first()).toBeVisible();
	expect(await rows().count()).toBe(n);
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	// One by one, then all.
	await page.keyboard.press('?');
	await key('next').click();
	await page.keyboard.press('Backspace');
	await expect(key('next')).toHaveText('J');
	await page.getByTestId('keys-reset').click();
	await expect(key('archive')).toHaveText('E');
	await expect(key('star')).toHaveText('S');
	await expect(page.getByTestId('keys-reset')).toHaveCount(0);
	await page.keyboard.press('Escape');
});

test('mail shortcuts rest while the settings are open', async () => {
	await expect(rows().first()).toBeVisible();
	const n = await rows().count();
	await page.keyboard.press('j');
	await open();
	await dialog().getByRole('button', { name: 'Reading', exact: true }).click();
	await page.keyboard.press('#');
	await page.keyboard.press('e');
	await page.waitForTimeout(300);
	await expect(rows()).toHaveCount(n);
	// Tab stays inside.
	for (let i = 0; i < 40; i++) await page.keyboard.press('Tab');
	expect(await page.evaluate(() => !!document.activeElement?.closest('.settings'))).toBe(true);
	await page.keyboard.press('Escape');
});

test('reset leaves what the user made, and can be undone', async () => {
	await open();
	await dialog().getByRole('radio', { name: 'Compact' }).click();
	await dialog().getByRole('button', { name: 'Labels & colors', exact: true }).click();
	await dialog().getByRole('button', { name: 'Add label' }).click();
	const labels = dialog().locator('.label-row');
	await expect(labels).toHaveCount(3);
	await dialog().getByRole('button', { name: 'Quick steps', exact: true }).click();
	await dialog().getByTestId('qs-add').click();
	await dialog().getByRole('button', { name: 'Reset' }).click();
	await expect(dialog().locator('.qs-step')).toHaveCount(1);
	await dialog().getByRole('button', { name: 'Labels & colors', exact: true }).click();
	await expect(labels).toHaveCount(3);
	await dialog().getByRole('button', { name: 'Appearance', exact: true }).click();
	await expect(dialog().getByRole('radio', { name: 'Comfortable' })).toBeChecked();
	await page.getByRole('button', { name: 'Undo', exact: true }).click();
	await expect(dialog().getByRole('radio', { name: 'Compact' })).toBeChecked();
	await page.keyboard.press('Escape');
});

test('quick steps are suggested until they are there', async () => {
	await open();
	await dialog().getByRole('button', { name: 'Quick steps', exact: true }).click();
	const ready = dialog().getByTestId('qs-ready');
	const steps = dialog().locator('.qs-step');
	const before = await steps.count();
	await expect(ready.getByRole('button', { name: /^Done/ })).toHaveCount(0); // the one above does that
	await shot('set-quick-ready');
	await ready.getByRole('button', { name: /Read and delete/ }).click();
	await expect(steps).toHaveCount(before + 1);
	await expect(steps.last().getByLabel('Name')).toHaveValue('Read and delete');
	await expect(steps.last().getByLabel('Move', { exact: true })).toHaveValue('trash');
	await expect(ready.getByRole('button', { name: /Read and delete/ })).toHaveCount(0);
	await steps.last().getByRole('button', { name: 'Remove' }).click();
	await expect(ready.getByRole('button', { name: /Read and delete/ })).toBeVisible();
	await page.keyboard.press('Escape');
});

test('settings of a newer version survive a change here', async () => {
	const saved = async () => (await page.request.get('/api/mail/prefs')).json();
	const res = await page.request.post('/api/mail/prefs', { data: { ...(await saved()), writeFont: 'serif', fromTomorrow: { a: 1 } }, headers: { origin: new URL(page.url()).origin } });
	expect(res.ok()).toBe(true);
	await page.goto('/mail');
	await open();
	await dialog().getByRole('button', { name: 'Writing', exact: true }).click();
	// One this version knows can still be cleared.
	await dialog().getByTestId('text-style').locator('select').first().selectOption('');
	await expect.poll(async () => (await saved()).writeFont).toBeUndefined();
	expect((await saved()).fromTomorrow).toEqual({ a: 1 });
	await page.keyboard.press('Escape');
});

test('from the command palette, and on a phone', async () => {
	await page.keyboard.press('ControlOrMeta+k');
	await page.keyboard.type('Settings: Cal');
	await page.keyboard.press('Enter');
	await expect(dialog().getByText('Working hours')).toBeVisible();
	await page.keyboard.press('Escape');
	await page.setViewportSize({ width: 390, height: 780 });
	await open();
	await expect(dialog().getByRole('button', { name: 'Reading', exact: true })).toBeVisible();
	await expect(dialog().getByText('Accent color')).toBeHidden();
	await shot('set-phone');
	await dialog().getByRole('button', { name: 'Appearance', exact: true }).click();
	await expect(dialog().getByText('Accent color')).toBeVisible();
	await shot('set-phone-look');
	await dialog().getByRole('button', { name: 'Back to all settings' }).click();
	await dialog().getByRole('searchbox').fill('swipe');
	await expect(dialog().getByText('Swipe left')).toBeVisible();
	await shot('set-phone-search');
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await dialog().getByRole('button', { name: 'Close settings' }).first().click();
	await expect(dialog()).toHaveCount(0);
	// Closing it is a step back, which has to be through.
	await expect.poll(() => page.evaluate(() => !!history.state?.petrelCover)).toBe(false);
});

test('one of several by the arrow keys, and Tab goes past the others', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail');
	await open();
	await dialog().getByRole('button', { name: 'Reading', exact: true }).click();
	const group = dialog().getByTestId('advance');
	const on = group.locator('[aria-checked=true]');
	const was = await on.textContent();
	await on.focus();
	await page.keyboard.press('ArrowRight');
	await expect(on).not.toHaveText(was!);
	await expect(on).toBeFocused();
	await expect(group.locator('[tabindex="0"]')).toHaveCount(1);
	await page.keyboard.press('ArrowLeft');
	await expect(on).toHaveText(was!);
	await page.keyboard.press('Tab');
	expect(await group.evaluate((g) => g.contains(document.activeElement))).toBe(false);
	await page.keyboard.press('Escape');
});

test('messages can be shown larger', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	const size = async (name: string) => {
		await page.locator('button[title*="ettings"]').first().click();
		await page.locator('.settings').getByRole('button', { name: 'Reading', exact: true }).click();
		await page.getByTestId('read-size').getByRole('radio', { name, exact: true }).click();
		if (process.env.SHOTS && name === 'Normal') {
			await page.getByTestId('read-size').scrollIntoViewIfNeeded();
			await page.screenshot({ path: `${process.env.SHOTS}/set-reading.png` });
			await page.locator('.settings').getByRole('button', { name: 'Writing', exact: true }).click();
			await page.getByTestId('text-style').scrollIntoViewIfNeeded();
			await page.screenshot({ path: `${process.env.SHOTS}/set-writing.png` });
		}
		await page.keyboard.press('Escape');
		await expect(page.locator('.settings')).toHaveCount(0);
	};
	const frame = page.locator('iframe.mbody').last();
	const zoom = () => frame.evaluate((f: HTMLIFrameElement) => f.contentDocument!.body.style.zoom);
	// Neither a text nor a laid out message is cut off.
	const fits = () => frame.evaluate((f: HTMLIFrameElement) => f.contentDocument!.documentElement.scrollWidth <= f.clientWidth + 1 && f.contentDocument!.body.getBoundingClientRect().height <= f.clientHeight + 1);
	for (const who of ['Status report 0004 in:archive', 'INV-2048 from:billing@cloudnest.test']) {
		await page.goto('/mail?q=' + encodeURIComponent(who));
		await page.locator('.list .row:not(.skeleton)').first().click();
		await expect(frame).toBeVisible();
		await size('Very large');
		await expect.poll(async () => Number(await zoom())).toBeGreaterThan(1);
		await expect.poll(fits).toBe(true);
		if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/set-huge-${who[0] === 'S' ? 'D' : 'C'}.png` });
		await size('Normal');
		await expect.poll(fits).toBe(true);
		expect(Number((await zoom()) || 1)).toBeLessThanOrEqual(1);
	}
});
