import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { connect } from 'node:net';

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



const shot = async (n: string) => { if (process.env.SHOTS) { await page.waitForTimeout(300); await page.screenshot({ path: `${process.env.SHOTS}/box-${n}.png` }); } };
const rows = () => page.locator('.list .row:not(.skeleton)');
const part = (id: string) => page.locator('#' + id);

test('from the settings straight to the vacation reply, and the reminder above the list', async () => {
	await expect(page.getByTestId('away')).toHaveCount(0);
	await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
	await page.getByRole('dialog').getByRole('button', { name: 'Mailboxes', exact: true }).click();
	await shot('settings');
	await page.getByRole('dialog').getByRole('link', { name: 'Vacation reply' }).click();
	await expect(part('vacation')).toBeInViewport();
	await part('vacation').getByRole('checkbox').check();
	await part('vacation').getByLabel('Last day').fill(new Date(Date.now() + 5 * 864e5).toISOString().slice(0, 10));
	await part('vacation').getByLabel('Message').fill('Back soon.');
	await part('vacation').getByRole('button', { name: 'Save' }).click();
	await expect(part('vacation').getByText('The vacation reply is on.')).toBeVisible();
	const save = part('vacation').getByRole('button', { name: 'Save' });
	expect((await save.boundingBox())!.width).toBeLessThan(200); // the list's styles stay in the list
	await page.goto('/mail');
	await expect(page.getByTestId('away')).toContainText('Your vacation reply is on until');
	await shot('away');
	await page.getByTestId('away-off').click();
	await expect(page.getByTestId('away')).toHaveCount(0);
	await page.getByRole('button', { name: 'Undo', exact: true }).click();
	await expect(page.getByTestId('away')).toBeVisible();
	await page.getByTestId('away').getByRole('link', { name: 'Change' }).click();
	await expect(part('vacation').getByLabel('Message')).toHaveValue('Back soon.');
});

test('a filter removed by mistake comes back where it was', async () => {
	for (const [name, value] of [['News', 'news'], ['Shop', 'shop']]) {
		await part('filters').getByRole('button', { name: 'New filter' }).click();
		await part('filters').getByLabel('Name').fill(name);
		await part('filters').getByLabel('Value').fill(value);
		await part('filters').getByRole('button', { name: 'Save' }).click();
		await expect(part('filters').locator('.rules li', { hasText: name })).toBeVisible();
	}
	const names = () => part('filters').locator('.rules li b').allTextContents();
	await part('filters').locator('.rules li', { hasText: 'News' }).getByRole('button', { name: 'Remove' }).click();
	await expect(part('filters').getByText('“News” removed.')).toBeVisible();
	expect(await names()).toEqual(['Shop']);
	await part('filters').scrollIntoViewIfNeeded();
	await shot('filters');
	await part('filters').getByRole('button', { name: 'Undo' }).click();
	await expect(part('filters').locator('.rules li')).toHaveCount(2);
	await page.reload();
	expect(await names()).toEqual(['News', 'Shop']);
});

test('a filter sets one of my labels, and runs on the inbox at once', async () => {
	await part('filters').getByRole('button', { name: 'New filter' }).click();
	await part('filters').getByLabel('Name').fill('Tag it');
	await part('filters').getByLabel('Value').fill('taylor');
	await expect(part('filters').getByLabel('Folder')).not.toHaveValue(/^INBOX$/i);
	await part('filters').getByLabel('Action').selectOption('label');
	await expect(part('filters').getByLabel('Label', { exact: true }).locator('option')).toHaveText(['Work', 'Personal']);
	await part('filters').getByLabel('Label', { exact: true }).selectOption('Personal');
	await part('filters').getByLabel('Also run it').check();
	await shot('filter-label');
	await part('filters').getByRole('button', { name: 'Save' }).click();
	await expect(part('filters').getByText(/“Tag it”: \d+ messages? sorted/)).toBeVisible();
	const li = part('filters').locator('.rules li', { hasText: 'Tag it' });
	await expect(li).toContainText('Label Personal');
	await li.getByRole('button', { name: 'Remove' }).click();
	await expect(li).toHaveCount(0);
});

test('a signature with a link, a colour and a logo stays as made', async () => {
	const sig = part('signature').getByRole('textbox', { name: 'Signature' });
	await sig.click();
	await page.keyboard.type('Sam Taylor');
	await page.keyboard.press('Shift+Home');
	await part('signature').getByRole('button', { name: 'Bold' }).click();
	await part('signature').getByLabel('Text color').evaluate((el: HTMLInputElement) => { el.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true })); el.value = '#0f9d8f'; el.dispatchEvent(new Event('change', { bubbles: true })); });
	await sig.press('ArrowRight');
	await page.keyboard.press('Enter');
	await part('signature').getByRole('button', { name: 'Insert link' }).click();
	await page.keyboard.type('petrel.test/sam');
	await shot('signature-link');
	await page.keyboard.press('Enter');
	await expect(sig.locator('a')).toHaveAttribute('href', 'https://petrel.test/sam');
	await sig.press('ControlOrMeta+ArrowDown');
	const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNgaPj/HwADggH/bmELjAAAAABJRU5ErkJggg==', 'base64');
	await part('signature').getByTestId('sig-picture').setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: png });
	await expect(sig.locator('img')).toHaveCount(1);
	await part('signature').getByRole('button', { name: 'Save' }).click();
	await expect(part('signature').getByRole('status').or(part('signature').getByText('Saved')).first()).toBeVisible();
	await page.reload();
	await expect(sig.locator('a')).toHaveAttribute('href', 'https://petrel.test/sam');
	await expect(sig.locator('img')).toHaveAttribute('src', /^data:image\/png/);
	expect(await sig.innerHTML()).toMatch(/bold|<b>/);
	expect(await sig.innerHTML()).toMatch(/15, ?157, ?143|#0f9d8f/);
	await shot('signature');
	await page.goto('/mail');
	await page.getByRole('button', { name: 'Compose' }).first().click();
	await expect(page.locator('.compose')).toContainText('Sam Taylor');
	await expect(page.locator('.compose [data-signature] img')).toHaveCount(1);
});

test('replies end with a signature of their own, or none', async () => {
	const choose = async (label: string) => {
		await page.goto('/settings/mailboxes');
		await page.getByRole('link', { name: 'sam@petrel.test' }).first().click();
		await part('signature').getByLabel('Signature in replies and forwards').selectOption({ label });
	};
	const save = async () => {
		await part('signature').getByRole('button', { name: 'Save' }).click();
		await expect(part('signature').getByText('Saved').first()).toBeVisible();
	};
	const reply = async () => {
		await page.goto('/mail');
		await rows().last().click();
		await page.locator('.reply-bar button').first().click();
		await expect(page.getByTestId('inline-reply').locator('.c-body')).toBeVisible();
		return page.getByTestId('inline-reply').locator('[data-signature]');
	};
	await choose('One of its own');
	await part('signature').getByRole('textbox', { name: 'Reply signature' }).click();
	await page.keyboard.type('Best, Sam');
	await part('signature').scrollIntoViewIfNeeded();
	await shot('reply-signature');
	await save();
	await page.reload();
	await expect(part('signature').getByRole('textbox', { name: 'Reply signature' })).toHaveText('Best, Sam');
	await expect(await reply()).toHaveText('Best, Sam');
	// A new line above it is not part of it.
	const text = page.getByTestId('inline-reply').locator('.c-body');
	await expect(text).toBeFocused();
	await page.keyboard.type('One');
	await page.keyboard.press('Enter');
	await page.keyboard.type('Two');
	await expect(text).toContainText('Two');
	await expect(text.locator('[data-signature]')).toHaveCount(1);
	await expect(text.locator('[data-signature]')).toHaveText('Best, Sam');
	await page.getByRole('button', { name: 'Compose' }).first().click();
	await expect(page.locator('.compose:not(.min) [data-signature]').last()).toContainText('Sam Taylor');
	await choose('None');
	await save();
	await expect(await reply()).toHaveCount(0);
	// The button still adds one.
	await page.getByTestId('inline-reply').getByTitle('Add signature').click();
	await expect(page.getByTestId('inline-reply').locator('[data-signature]')).toContainText('Sam Taylor');
	await choose('The same as in new messages');
	await save();
});

test('several signatures, one picked while writing', async () => {
	const more = part('signatures');
	await page.goto('/settings/mailboxes');
	await page.getByRole('link', { name: 'sam@petrel.test' }).first().click();
	for (const [name, text] of [['Short', 'Cheers, S.'], ['Sales', 'Sam Taylor, Sales']]) {
		await more.getByRole('button', { name: 'Add a signature' }).click();
		await more.getByLabel('Name').fill(name);
		await more.getByRole('textbox', { name: 'Signature text' }).click();
		await page.keyboard.type(text);
		if (name === 'Sales') await (await more.scrollIntoViewIfNeeded(), shot('signatures-edit'));
		await more.getByRole('button', { name: 'Save' }).click();
		await expect(more.locator('li', { hasText: name })).toContainText(text);
	}
	await more.locator('li', { hasText: 'Short' }).getByRole('button', { name: 'Edit' }).click();
	await expect(more.getByRole('textbox', { name: 'Signature text' })).toHaveText('Cheers, S.');
	await more.getByLabel('Name').fill('Brief');
	await more.getByRole('button', { name: 'Save' }).click();
	await expect(more.locator('li b')).toHaveText(['Brief', 'Sales']);
	await shot('signatures');

	await page.goto('/mail');
	await page.getByRole('button', { name: 'Compose' }).first().click();
	const box = page.locator('.compose');
	const sig = box.locator('[data-signature]');
	const menu = page.getByTestId('signature-menu');
	const pick = async (name: string | RegExp) => {
		await box.getByRole('button', { name: 'Signature', exact: true }).click();
		await menu.getByRole('menuitemradio', { name }).click();
		await expect(menu).toHaveCount(0);
	};
	await expect(sig).toContainText('Sam Taylor');
	await box.locator('.c-body').click({ position: { x: 30, y: 12 } }); // the first line, above it
	await page.keyboard.type('Hello');
	await pick('Brief');
	await expect(sig).toHaveText('Cheers, S.');
	await expect(box.locator('.c-body')).toContainText('Hello');
	await box.getByRole('button', { name: 'Signature', exact: true }).click();
	await expect(menu.getByRole('menuitemradio', { name: 'Brief' })).toHaveAttribute('aria-checked', 'true');
	await shot('signature-menu');
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await expect(box).toBeVisible();
	await pick('No signature');
	await expect(sig).toHaveCount(0);
	await pick('Sales');
	await expect(sig).toHaveText('Sam Taylor, Sales');
	await pick(/^Of sam@petrel.test/);
	await expect(sig.locator('img')).toHaveCount(1); // the address's own, with its logo
	await box.getByRole('button', { name: 'Discard draft' }).click();

	// On a phone it is in the menu.
	await page.getByRole('button', { name: 'Compose' }).first().click();
	await expect(sig).toBeVisible();
	await page.setViewportSize({ width: 390, height: 780 });
	await page.getByTestId('compose-more').click();
	await page.getByRole('menuitem', { name: 'Signature' }).click();
	await expect(menu).toBeVisible();
	await shot('signature-menu-phone');
	await menu.getByRole('menuitemradio', { name: 'Brief' }).click();
	await expect(sig).toHaveText('Cheers, S.');
	await page.setViewportSize({ width: 1440, height: 860 });

	await page.goto('/settings/mailboxes');
	await page.getByRole('link', { name: 'sam@petrel.test' }).first().click();
	for (const name of ['Brief', 'Sales']) {
		await more.locator('li', { hasText: name }).getByRole('button', { name: 'Remove' }).click();
		await page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click();
		await expect(more.locator('li', { hasText: name })).toHaveCount(0);
	}
});

test('on a phone', async () => {
	await page.setViewportSize({ width: 390, height: 780 });
	await page.goto('/mail');
	await expect(page.getByTestId('away')).toBeVisible();
	await shot('phone-away');
	await page.goto('/settings/mailboxes');
	await page.getByRole('link', { name: 'sam@petrel.test' }).first().click();
	await part('filters').scrollIntoViewIfNeeded();
	await shot('phone');
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	const [box, form] = [await part('vacation').locator('textarea').boundingBox(), await part('vacation').locator('form').boundingBox()];
	expect(box!.x + box!.width).toBeLessThanOrEqual(form!.x + form!.width + 1);
});

test('disconnecting asks first; a page that isn’t there leads back', async () => {
	await page.setViewportSize({ width: 390, height: 800 });
	await page.goto('/settings/mailboxes');
	const off = page.getByRole('button', { name: 'Disconnect' }).first();
	const b = (await off.boundingBox())!;
	expect(b.x + b.width).toBeLessThanOrEqual(390);
	await shot('list-phone');
	await page.setViewportSize({ width: 1280, height: 860 });
	await off.click();
	const box = page.getByRole('alertdialog');
	await expect(box).toContainText('Disconnect sam@petrel.test?');
	await shot('disconnect');
	await box.getByRole('button', { name: 'Cancel' }).click();
	await expect(off).toBeVisible();
	await page.getByRole('link', { name: 'Settings', exact: true }).last().click();
	await page.waitForURL(/mailboxes\/\d+/);
	await page.goto('/nowhere');
	await expect(page.getByRole('heading')).toHaveText('This page doesn’t exist');
	await shot('404');
	await page.getByRole('link', { name: 'Open your mail' }).click();
	await page.waitForURL('**/mail');
});

test('an encryption key is made, and removed only when sure', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/settings/encryption');
	await page.locator('input[name=passphrase]').first().fill('a long passphrase');
	await page.locator('input[name=again]').fill('a long passphrase');
	await page.getByRole('button', { name: 'Make key' }).click();
	const key = page.locator('.keys li', { hasText: 'sam@petrel.test' });
	await expect(key).toBeVisible();
	const box = page.getByRole('alertdialog');
	await key.getByRole('button', { name: 'Remove' }).click();
	await expect(box).toContainText('Delete this key?');
	await shot('key');
	await box.getByRole('button', { name: 'Cancel' }).click();
	await expect(box).toBeHidden();
	await expect(key).toBeVisible();
	await key.getByRole('button', { name: 'Remove' }).click();
	await box.getByRole('button', { name: 'Remove' }).click();
	await expect(key).toHaveCount(0);
});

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
	expect(await rule()).toMatchObject({ enabled: true, then: [{ type: 'move', value: 'Invoices' }] });
	await item('Invoices').click({ button: 'right' });
	await side.getByRole('menuitem', { name: 'Delete folder' }).click();
	await page.getByRole('button', { name: 'Delete', exact: true }).click();
	await expect(page.locator('.toast.show')).toContainText('The filter that used it is off now.');
	await shot('filter-off');
	expect(await rule()).toMatchObject({ enabled: false });
});

/** Hands a message to the dev server as another mail server would. */
function deliver(from: string, subject: string, days: number) {
	return new Promise<void>((done, fail) => {
		const date = new Date(Date.now() - days * 864e5).toUTCString();
		const steps = ['EHLO test', 'MAIL FROM:<x@example.test>', 'RCPT TO:<sam@petrel.test>', 'DATA', `From: ${from}\r\nTo: sam@petrel.test\r\nSubject: ${subject}\r\nMessage-ID: <${randomUUID()}@office.test>\r\nDate: ${date}\r\n\r\nHello\r\n.`, 'QUIT'];
		const s = connect(1587, '127.0.0.1');
		let buf = '';
		s.on('data', (d) => {
			buf += d;
			const last = buf.split('\r\n').at(-2) ?? '';
			if (!buf.endsWith('\r\n') || !/^\d{3} /.test(last)) return;
			buf = '';
			if (!/^[23]/.test(last)) return fail(new Error(last));
			const next = steps.shift();
			if (next) s.write(next + '\r\n');
			else (s.end(), done());
		});
		s.on('error', fail);
	});
}

test('a sender’s mail is swept: all but the newest, the old, or all with what is to come', async () => {
	const mine = (n: string) => rows().filter({ hasText: `Offer ${n} ${tag}` });
	const all = rows().filter({ hasText: new RegExp(`Offer \\w+ ${tag}`) });
	for (const [n, days] of [['one', 40], ['two', 12], ['three', 2], ['four', 0]] as const) await deliver(`Garden Shop <shop-${tag}@office.test>`, `Offer ${n} ${tag}`, days);
	await deliver(`Other Shop <my-shop-${tag}@office.test>`, `Offer other ${tag}`, 1);
	await page.goto('/mail');
	await expect(all).toHaveCount(5);
	const box = page.getByTestId('sweep');
	const toast = page.locator('.toast.show:not(.news)');
	const [account] = await (await page.request.get('/api/mail/accounts')).json();
	const rules = async () => (await (await page.request.get(`/api/mail/rules?account=${account.id}`)).json()).rules;
	const before = (await rules()).length;
	const open = async () => {
		await mine('four').click({ button: 'right' });
		await page.getByTestId('rm-sweep').click();
		await expect(box.getByTestId('sweep-all')).toHaveText('4');
	};
	const undo = async () => {
		await toast.getByRole('button', { name: 'Undo' }).click();
		await expect(all).toHaveCount(5);
	};
	await open();
	await expect(box.getByTestId('sweep-newest')).toHaveText('3');
	await expect(box.getByTestId('sweep-old')).toHaveText('2');
	await box.getByRole('combobox', { name: 'Age' }).selectOption('30');
	await expect(box.getByTestId('sweep-old')).toHaveText('1');
	await expect(box.getByRole('radio', { name: 'Older than' })).toBeChecked();
	await box.getByLabel('All but the newest').check();
	await expect(box.getByTestId('sweep-go')).toHaveText('Delete 3 messages');
	await shot('sweep');
	await box.getByTestId('sweep-go').click();
	await expect(box).toHaveCount(0);
	await expect(all).toHaveCount(2);
	await expect(mine('four')).toHaveCount(1);
	await undo();
	// The same, and on: Undo ends that too.
	const standing = async () => (await (await page.request.get('/api/mail/sweeps')).json()).filter((s: { email: string }) => s.email === `shop-${tag}@office.test`);
	const headers = { origin: new URL(page.url()).origin };
	await page.waitForTimeout(700);
	await open();
	await box.getByLabel('All but the newest').check();
	await box.getByTestId('sweep-later').check();
	await shot('sweep-goes-on');
	await box.getByTestId('sweep-go').click();
	await expect(toast).toContainText('Petrel keeps doing this.');
	expect(await standing()).toMatchObject([{ keep: 'newest', action: 'trash' }]);
	await undo();
	await expect.poll(async () => (await standing()).length).toBe(0);
	// One that is on shows in the dialog and the settings, and stops there.
	expect((await page.request.post('/api/mail/sweeps', { headers, data: { accountId: account.id, email: `shop-${tag}@office.test`, name: 'Garden Shop', keep: 'old', days: 0, action: 'archive' } })).status()).toBe(400);
	expect((await page.request.post('/api/mail/sweeps', { headers, data: { accountId: account.id, email: `Shop-${tag}@office.test`, name: 'Garden Shop', keep: 'old', days: 30, action: 'archive' } })).ok()).toBe(true);
	await page.waitForTimeout(700);
	await open();
	await expect(box.getByTestId('sweep-on')).toContainText('Archived after 30 days');
	await shot('sweep-on');
	await page.keyboard.press('Escape');
	await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
	await page.getByRole('button', { name: 'Mailboxes', exact: true }).last().click();
	const kept30 = page.getByTestId('sweeps').locator('.blocked-row').filter({ hasText: `shop-${tag}@office.test` });
	await expect(kept30).toContainText('Archived after 30 days');
	await kept30.scrollIntoViewIfNeeded();
	await shot('sweep-settings');
	await kept30.getByRole('button', { name: 'Stop' }).click();
	await expect(kept30).toHaveCount(0);
	expect(await standing()).toHaveLength(0);
	await page.goto('/mail');
	await expect(all).toHaveCount(5);
	// All of it, and what comes: a filter, gone again with Undo.
	await page.waitForTimeout(700);
	await mine('four').click();
	await page.locator('.tb[title="More"]').click();
	await page.getByTestId('open-sweep').click();
	await box.getByRole('radio', { name: 'Archive' }).check();
	await box.getByTestId('sweep-later').check();
	await shot('sweep-later');
	await box.getByTestId('sweep-go').click();
	await expect(toast).toContainText('New mail will go the same way.');
	await expect(all).toHaveCount(1);
	await expect(mine('other')).toHaveCount(1);
	const kept = await rules();
	expect(kept).toHaveLength(before + 1);
	expect(kept.at(-1)).toMatchObject({ enabled: true, any: true, if: [{ field: 'from', op: 'contains', value: `<shop-${tag}@office.test>` }, { op: 'is' }], then: [{ type: 'move', value: 'Archive' }] });
	await undo();
	await expect.poll(async () => (await rules()).length).toBe(before);
	// Escape leaves everything as it is.
	await page.waitForTimeout(700);
	await open();
	await page.setViewportSize({ width: 390, height: 780 });
	await shot('sweep-phone');
	await page.setViewportSize({ width: 1440, height: 860 });
	await page.keyboard.press('Escape');
	await expect(box).toHaveCount(0);
	await expect(all).toHaveCount(5);
	// The mailbox is shared with other tests: nothing stays behind.
	const { messages } = await (await page.request.get(`/api/mail/messages?account=all&mailbox=inbox&limit=50&q=${encodeURIComponent(`subject:${tag}`)}`)).json();
	expect(messages).toHaveLength(5);
	await page.request.post('/api/mail/actions', { headers: { origin: new URL(page.url()).origin }, data: { ids: messages.map((m: { id: string }) => m.id), action: 'trash' } });
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	await expect(all).toHaveCount(0);
});
