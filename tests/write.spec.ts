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
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Connect', exact: true }).click();
	await expect(page.getByRole('button', { name: /disconnect|remove/i }).first()).toBeVisible();
});

const shot = async (n: string) => process.env.SHOTS && (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/write-${n}.png` }));
const line = (f: string) => page.locator(`.compose:not(.min) .rcpts:has(input[id^="${f}"])`);
const chips = (f: string) => line(f).locator('.rcpt .who');
const body = () => page.locator('.compose:not(.min) .c-body');

async function compose() {
	await page.goto('/mail');
	await page.locator('.compose-btn').click();
	await expect(line('to').locator('input')).toBeFocused();
}

test('recipients become chips that can be changed and moved', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await compose();
	const to = line('to').locator('input');
	await page.keyboard.type('anna@firma.de, ');
	await page.keyboard.type('bob@firma.de ');
	await page.keyboard.type('nonsense');
	await page.keyboard.press('Enter');
	await expect(chips('to')).toHaveText(['anna@firma.de', 'bob@firma.de', 'nonsense']);
	await expect(line('to').locator('.rcpt.bad')).toHaveCount(1);
	// Twice is once.
	await page.keyboard.type('ANNA@firma.de,');
	await expect(chips('to')).toHaveCount(3);
	await shot('chips');
	// Backspace marks the last one, and again removes it.
	await page.keyboard.press('Backspace');
	await expect(line('to').locator('.rcpt.bad')).toBeFocused();
	await page.keyboard.press('Backspace');
	await expect(chips('to')).toHaveCount(2);
	// Enter on one makes it text again.
	await page.keyboard.press('Enter');
	await expect(to).toHaveValue('bob@firma.de');
	await page.keyboard.type('carl@firma.de');
	await page.keyboard.press('Tab');
	await expect(chips('to')).toHaveText(['anna@firma.de', 'carl@firma.de']);
	// A pasted list, with a comma in a name.
	await to.focus();
	await to.evaluate((el) => {
		const d = new DataTransfer();
		d.setData('text/plain', '"Fischer, Lena" <lena@firma.de>; Dora <dora@firma.de>\nemil@firma.de');
		el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true }));
	});
	await expect(chips('to')).toHaveText(['anna@firma.de', 'carl@firma.de', 'Fischer, Lena', 'Dora', 'emil@firma.de']);
	// Not writing there: the first ones and how many more.
	await page.locator('.compose input[placeholder="Subject"]').click();
	await expect(chips('to')).toHaveCount(3);
	await expect(line('to').locator('.rest')).toHaveText('+2 more');
	await shot('folded');
	await line('to').locator('.rest').click();
	await expect(chips('to')).toHaveCount(5);
	await page.locator('.compose .cc-toggle').click();
	await to.focus();
	await line('to').locator('.rcpt', { hasText: 'Dora' }).dragTo(line('cc'));
	await expect(chips('cc')).toHaveText(['Dora']);
	await to.focus();
	await expect(chips('to')).toHaveCount(4);
	// Several at once: from the one clicked to the one clicked with Shift.
	const names = await chips('to').allTextContents();
	await line('to').locator('.rcpt').nth(1).click();
	await line('to').locator('.rcpt').nth(3).click({ modifiers: ['Shift'] });
	await expect(page.getByTestId('chip-menu')).toHaveCount(0);
	await expect(line('to').locator('.rcpt.picked')).toHaveCount(3);
	await shot('picked');
	await line('to').locator('.rcpt').nth(2).dragTo(line('cc'));
	await expect(chips('cc')).toHaveText(['Dora', ...names.slice(1)]);
	await to.focus();
	await expect(chips('to')).toHaveText(names.slice(0, 1));
});

test('a suggestion is chosen with the keyboard', async () => {
	await compose();
	await page.keyboard.type('lena');
	await expect(page.locator('.compose .ac > .ac-list')).toBeVisible();
	await shot('suggest');
	await page.keyboard.press('Enter');
	await expect(chips('to').first()).toHaveText('Lena Fischer');
	await expect(line('to').locator('input')).toBeFocused();
	await expect(line('to').locator('input')).toHaveValue('');
});

test('links and lists while writing', async () => {
	await compose();
	await body().click();
	await page.keyboard.type('See the plan');
	for (let i = 0; i < 4; i++) await page.keyboard.press('Shift+ArrowLeft');
	await page.keyboard.press('ControlOrMeta+k');
	const ed = page.getByTestId('link-editor');
	await expect(ed.locator('input').first()).toHaveValue('plan');
	await page.keyboard.type('keel.run/plan');
	await shot('link');
	await page.keyboard.press('Enter');
	await expect(body().locator('a')).toHaveAttribute('href', 'https://keel.run/plan');
	await expect(body()).toContainText('See the plan');
	await body().locator('a').click();
	await expect(ed).toBeVisible();
	await ed.getByRole('button', { name: 'Remove' }).click();
	await expect(body().locator('a')).toHaveCount(0);
	await page.keyboard.press('Enter');
	await page.keyboard.type('- one');
	await page.keyboard.press('Enter');
	await page.keyboard.type('two');
	await expect(body().locator('ul li')).toHaveText(['one', 'two']);
	await expect(body()).toContainText('See the plan');
	// An address pasted over words links them.
	for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+ArrowLeft');
	await body().evaluate((el) => {
		const d = new DataTransfer();
		d.setData('text/plain', 'https://example.com/a?b=1&c=2');
		el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true }));
	});
	await expect(body().locator('li a')).toHaveAttribute('href', 'https://example.com/a?b=1&c=2');
	await expect(body().locator('li a')).toHaveText('two');
	await shot('list');
});

test('asks about a missing subject and a wrong address before sending', async () => {
	await compose();
	await page.keyboard.type('wrong,sam@petrel.test,');
	await body().click();
	await page.keyboard.type('Hello');
	await page.locator('.compose').getByRole('button', { name: 'Send', exact: true }).click();
	await expect(page.getByText('“wrong” is not an email address')).toBeVisible();
	await line('to').locator('.rcpt.bad button').click();
	await page.locator('.compose').getByRole('button', { name: 'Send', exact: true }).click();
	const ask = page.getByRole('button', { name: 'Send without a subject' });
	await expect(ask).toBeVisible();
	await expect(page.locator('.compose input[placeholder="Subject"]')).toBeFocused();
	await shot('subject');
	await ask.click();
	await expect(page.locator('.compose')).toHaveCount(0);
});

test('says when colleagues and someone outside are on one message', async () => {
	await compose();
	const note = page.getByTestId('outside');
	await page.keyboard.type('anna@firma.de,');
	await expect(chips('to')).toHaveCount(1);
	await expect(note).toHaveCount(0); // only outside: just mail
	await page.keyboard.type('mia@petrel.test,');
	await expect(note).toContainText('anna@firma.de is outside your company');
	await expect(line('to').locator('.rcpt.out .who')).toHaveText(['anna@firma.de']);
	await shot('outside');
	await page.emulateMedia({ colorScheme: 'dark' });
	await page.setViewportSize({ width: 390, height: 780 });
	await shot('outside-phone');
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.emulateMedia({ colorScheme: null });
	await note.getByRole('button', { name: 'Remove' }).click();
	await expect(chips('to')).toHaveText(['mia@petrel.test']);
	await expect(note).toHaveCount(0);
	// Meant so: not said again for those, but for the next.
	await line('to').locator('input').click();
	await page.keyboard.type('bob@firma.de,');
	await note.getByRole('button', { name: 'That is intended' }).click();
	await expect(note).toHaveCount(0);
	await expect(line('to').locator('.rcpt.out')).toHaveCount(1);
	await line('to').locator('input').click();
	await page.keyboard.type('carl@firma.de,');
	await expect(note).toContainText('carl@firma.de');
});

test('a draft to a name with a comma opens and saves again', async () => {
	await compose();
	const to = line('to').locator('input');
	await to.fill('"Fischer, Lena" <lena.f@firma.de>,');
	await expect(chips('to')).toHaveText(['Fischer, Lena']);
	await page.locator('.compose input[placeholder="Subject"]').fill('Comma draft');
	await page.locator('.compose').getByTitle('Save and close').or(page.locator('.compose .c-head .tb').last()).first().click();
	await expect(page.locator('.compose')).toHaveCount(0);
	await page.goto('/mail?folder=drafts');
	await page.locator('.nav-item', { hasText: 'Drafts' }).click();
	await page.locator('.row', { hasText: 'Comma draft' }).click();
	await expect(chips('to')).toHaveText(['Fischer, Lena']);
	const [res] = await Promise.all([page.waitForResponse((r) => /draft/.test(r.url()) && r.request().method() === 'POST'), body().pressSequentially('More')]);
	expect(res.status()).toBeLessThan(300);
});

test('replying keeps names', async () => {
	await page.goto('/mail');
	await page.getByText('Lena Fischer').first().click();
	await expect(page.locator('.reader-inner h1')).toBeVisible();
	await page.keyboard.press('r');
	await expect(chips('to')).toHaveText(['Lena Fischer']);
	await expect(body()).toBeFocused();
	await shot('reply');
});

test('rare options are in a menu, and show once they are on', async () => {
	await compose();
	const box = page.locator('.compose');
	await page.getByTestId('compose-more').click();
	await shot('more');
	await page.getByTestId('important').click();
	await expect(box.getByTitle('High importance: on')).toBeVisible();
	await page.getByTestId('compose-more').click();
	await page.getByTestId('vote').click();
	await expect(page.getByTestId('vote-line')).toBeVisible();
	// The whole bar is one row, however many are asked for.
	const send = (await box.getByRole('button', { name: 'Send', exact: true }).boundingBox())!;
	const bin = (await page.locator('.c-foot > .tb').last().boundingBox())!;
	expect(Math.abs(send.y + send.height / 2 - bin.y - bin.height / 2)).toBeLessThan(4);
	// Many recipients scroll, the text keeps its room.
	await line('to').locator('input').click();
	for (let i = 0; i < 40; i++) await page.keyboard.type(`person.${i}@firma.de,`);
	expect((await line('to').boundingBox())!.height).toBeLessThan(150);
	await expect(line('to').locator('input')).toBeInViewport();
	await shot('many');
});

test('marked text is quoted on its own, also into an answer begun', async () => {
	await page.goto('/mail');
	await page.getByText('Lena Fischer').first().click();
	const text = page.frameLocator('iframe.mbody').last().locator('body');
	const words = (await text.innerText()).trim().split(/\n+/).filter((l) => l.trim().length > 20);
	const quote = page.getByTestId('quote-marked');
	await expect(quote).toHaveCount(0);
	await text.getByText(words[0].slice(0, 25)).first().click({ clickCount: 3 });
	await expect(quote).toBeVisible();
	await shot('marked');
	await quote.click();
	await expect(quote).toHaveCount(0);
	const parts = body().locator(':scope > div > blockquote');
	await expect(parts).toHaveCount(1);
	await expect(parts.first()).toContainText(words[0].slice(0, 25));
	// Writing goes on below the part, and the whole message stays folded.
	await expect(body()).toBeFocused();
	await page.keyboard.type('Yes to this.');
	await expect(parts.first()).not.toContainText('Yes to this.');
	await expect(page.getByTestId('unfold')).toBeVisible();
	const order = async () => {
		const all = await body().innerText();
		return [words[0].slice(0, 25), 'Yes to this.', 'And here.'].map((x) => all.indexOf(x));
	};
	// A second part goes below what was written.
	await text.getByText(words[0].slice(0, 25)).first().click({ clickCount: 3 });
	await quote.click();
	await expect(parts).toHaveCount(2);
	await expect(page.locator('.compose')).toHaveCount(1);
	await page.keyboard.type('And here.');
	const [a, b, c] = await order();
	expect(a).toBeGreaterThanOrEqual(0);
	expect(b).toBeGreaterThan(a);
	expect(c).toBeGreaterThan(b);
	await expect(parts.last()).not.toContainText('And here.');
	await shot('quoted');
	// Clicking elsewhere takes the button away.
	await text.getByText(words[0].slice(0, 25)).first().click({ clickCount: 3 });
	await expect(quote).toBeVisible();
	await page.locator('.reader-inner h1').click();
	await expect(quote).toHaveCount(0);
});

test('a picture in the text gets a size and a description', async () => {
	await compose();
	await body().click();
	await body().evaluate(async (el) => {
		const c = Object.assign(document.createElement('canvas'), { width: 900, height: 500 });
		const g = c.getContext('2d')!;
		g.fillStyle = '#7aa2f7';
		g.fillRect(0, 0, 900, 500);
		const blob = await new Promise<Blob>((r) => c.toBlob((b) => r(b!), 'image/png'));
		const d = new DataTransfer();
		d.items.add(new File([blob], 'plan.png', { type: 'image/png' }));
		el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true }));
	});
	const img = body().locator('img');
	await expect(img).toBeVisible();
	await img.click();
	const menu = page.getByTestId('picture-menu');
	await menu.getByRole('button', { name: 'Small' }).click();
	await expect(img).toHaveAttribute('width', '240');
	expect((await img.boundingBox())!.width).toBeCloseTo(240, 0);
	await menu.getByRole('textbox').fill('Floor plan');
	await expect(img).toHaveAttribute('alt', 'Floor plan');
	await shot('picture');
	await menu.getByRole('button', { name: 'Original' }).click();
	expect(await img.getAttribute('width')).toBeNull();
	// Dragging a corner, and the arrow keys on it.
	const was = (await img.boundingBox())!;
	const grip = menu.getByRole('slider').last();
	await expect.poll(async () => {
		const b = (await grip.boundingBox())!;
		return Math.abs(b.x + b.width / 2 - was.x - was.width);
	}).toBeLessThan(3);
	const g = (await grip.boundingBox())!;
	await page.mouse.move(g.x + g.width / 2, g.y + g.height / 2);
	await page.mouse.down();
	await page.mouse.move(g.x - 120, g.y, { steps: 4 });
	await shot('picture-drag');
	await page.mouse.up();
	const now = (await img.boundingBox())!;
	expect(now.width).toBeLessThan(was.width - 100);
	expect(now.width / now.height).toBeCloseTo(900 / 500, 1);
	await expect(img).toHaveAttribute('width', String(Math.round(now.width)));
	await expect(menu).toBeVisible();
	await grip.press('ArrowRight');
	await expect(img).toHaveAttribute('width', String(Math.round(now.width) + 10));
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await expect(page.locator('.compose')).toHaveCount(1);
	await img.click();
	await menu.getByRole('button', { name: 'Remove picture' }).click();
	await expect(img).toHaveCount(0);
	await expect(menu).toHaveCount(0);
});

test('a message goes out in the font set', async () => {
	await page.goto('/mail');
	await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
	await page.getByRole('dialog', { name: 'Settings' }).getByRole('button', { name: 'Writing', exact: true }).click();
	const style = page.getByTestId('text-style');
	await style.locator('select').first().selectOption('serif');
	await style.locator('select').nth(1).selectOption('large');
	await expect(style.locator('.sample')).toHaveCSS('font-size', '18px');
	await shot('settings');
	await page.waitForTimeout(900);
	await compose();
	await page.keyboard.type('sam.taylor@northwind.test,');
	await page.locator('.compose:not(.min) input[placeholder="Subject"]').fill('In my font');
	await body().click();
	await page.keyboard.type('Hello there');
	await expect(body()).toHaveCSS('font-size', '18px');
	const sent = page.waitForRequest((r) => r.url().endsWith('/api/mail/send'), { timeout: 15_000 });
	await page.locator('.compose:not(.min)').getByRole('button', { name: 'Send', exact: true }).click();
	const html = (await sent).postDataJSON().html as string;
	expect(html).toMatch(/^<div style="[^"]*Georgia[^"]*font-size: ?18px[^"]*">.*Hello there/s);
});

test('a sent message goes into a new one, and its file onto another', async () => {
	await compose();
	await page.keyboard.type('anna@firma.de,');
	const subject = 'Again ' + randomUUID().slice(0, 4);
	await page.locator('.compose:not(.min) input[placeholder="Subject"]').fill(subject);
	await body().click();
	await page.keyboard.type('Please find it here');
	await page.locator('.compose:not(.min) input[type=file]').first().setInputFiles({ name: 'plan.txt', mimeType: 'text/plain', buffer: Buffer.from('the plan') });
	await expect(page.locator('.compose:not(.min) .c-file .c-progress')).toHaveCount(0);
	const gone = page.waitForResponse((r) => r.url().endsWith('/api/mail/send'), { timeout: 15_000 });
	await page.locator('.compose:not(.min)').getByRole('button', { name: 'Send', exact: true }).click();
	expect((await gone).ok()).toBe(true);
	await page.goto('/mail?folder=sent');
	await page.locator('.row', { hasText: subject }).first().click();
	await page.getByTestId('message-menu').last().click();
	await shot('as-new-menu');
	await page.getByTestId('edit-as-new').click();
	await expect(chips('to')).toHaveText(['anna@firma.de']);
	await expect(body()).toContainText('Please find it here');
	await expect(page.locator('.compose:not(.min) .c-file')).toContainText('plan.txt');
	await expect(page.locator('.compose:not(.min) input[placeholder="Subject"]')).toHaveValue(subject);
	await shot('as-new');
	// Its file, dragged onto a message that has none.
	await page.locator('.compose:not(.min) .c-file').getByRole('button', { name: 'Remove' }).click();
	await expect(page.locator('.compose:not(.min) .c-file')).toHaveCount(0);
	const data = await page.evaluateHandle(() => new DataTransfer());
	await page.locator('[data-att]').first().dispatchEvent('dragstart', { dataTransfer: data });
	expect(await data.evaluate((d) => d.getData('DownloadURL'))).toMatch(/^text\/plain:plan\.txt:http.*attachment/);
	await body().dispatchEvent('drop', { dataTransfer: data });
	await expect(page.locator('.compose:not(.min) .c-file')).toContainText('plan.txt');
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/mail/draft'));
	expect((await saved).ok()).toBe(true);
});

test('everything from one person, from the menu of a conversation', async () => {
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'Lena Fischer' }).first().click({ button: 'right' });
	await shot('from-menu');
	await page.getByTestId('rm-from').click();
	await expect(page).toHaveURL(/q=from/);
	await expect(page.locator('.list .row:not(.skeleton)').first()).toContainText('Lena Fischer');
});

test('a table is picked, filled with Tab, and changed', async () => {
	await compose();
	await page.keyboard.type('sam.taylor@northwind.test,');
	await page.locator('.compose:not(.min) input[placeholder="Subject"]').fill('Numbers');
	await body().click();
	await page.keyboard.type('Here they are:');
	await page.getByTestId('compose-more').click();
	await page.getByTestId('table').click();
	await page.getByTestId('table-menu').getByRole('menuitem', { name: '3 × 2', exact: true }).hover();
	await shot('table-size');
	await page.getByTestId('table-menu').getByRole('menuitem', { name: '3 × 2', exact: true }).click();
	const cells = body().locator('td');
	await expect(cells).toHaveCount(6);
	for (const x of ['Month', 'Sold', 'Left', 'May', '12', '3', 'June']) {
		await page.keyboard.type(x);
		if (x !== 'June') await page.keyboard.press('Tab');
	}
	// Tab after the last cell began a row.
	await expect(cells).toHaveText(['Month', 'Sold', 'Left', 'May', '12', '3', 'June', '', '']);
	await page.getByTestId('table-edit').click();
	await shot('table-edit');
	await page.getByRole('menuitem', { name: 'Insert column to the right' }).click();
	await expect(cells).toHaveCount(12);
	await page.keyboard.press('Shift+Tab');
	await page.getByTestId('table-edit').click();
	await page.getByRole('menuitem', { name: 'Delete column' }).click();
	await expect(cells).toHaveCount(9);
	await page.getByTestId('table-edit').click();
	await page.getByRole('menuitem', { name: 'Delete row' }).click();
	await expect(cells).toHaveCount(6);
	const gone = page.waitForRequest((r) => r.url().endsWith('/api/mail/send'), { timeout: 15_000 });
	await page.locator('.compose:not(.min)').getByRole('button', { name: 'Send', exact: true }).click();
	expect((await gone).postDataJSON().html).toMatch(/<table[^>]*border-collapse.*Month/s);
});

test('Tab moves a line of a list in and out', async () => {
	await compose();
	await body().click();
	await page.keyboard.type('- one');
	await page.keyboard.press('Enter');
	await page.keyboard.press('Tab');
	await page.keyboard.type('under one');
	await expect(body().locator('ul ul')).toContainText('under one');
	await page.keyboard.press('Shift+Tab');
	await expect(body().locator('ul ul')).toHaveCount(0);
	await expect(body()).toBeFocused();
});

/** Pastes as another program would hand it over. */
const pasteHTML = (html: string, text: string, picture = false) =>
	body().evaluate((el, [h, t, p]) => {
		const d = new DataTransfer();
		d.setData('text/html', h as string);
		d.setData('text/plain', t as string);
		if (p) d.items.add(new File([new Uint8Array([137, 80, 78, 71])], 'image.png', { type: 'image/png' }));
		el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true }));
	}, [html, text, picture] as const);

test('pasted text takes the look of the message', async () => {
	await compose();
	await body().click();
	await pasteHTML(
		'<html><head><style>p{color:red}</style></head><body><!--StartFragment--><b style="font-weight:normal" id="docs-internal-guid-1"><p style="background:#000"><span style="font-family:Comic Sans MS;font-size:30pt;color:#fff;font-weight:700">Loud</span><span style="font-weight:400"> and </span><a href="https://petrel.test/x" style="color:pink">a link</a> <a href="javascript:alert(1)">no</a></p></b><blockquote>Said</blockquote><img src="file:///C:/x.png"><!--EndFragment--></body></html>',
		'Loud and a link no'
	);
	await expect(body()).toContainText('Loud and a link no');
	await expect(body().locator('b')).toHaveText('Loud');
	await expect(body().locator('a')).toHaveCount(1);
	await expect(body().locator('blockquote, img, style')).toHaveCount(0);
	expect(await body().innerHTML()).not.toMatch(/Comic|30pt|pink|javascript|background/i);
	await page.keyboard.press('ControlOrMeta+z');
	await expect(body()).not.toContainText('Loud');
});

test('cells from Excel are a table, and a list from Word is a list', async () => {
	await compose();
	await body().click();
	await pasteHTML('<table width=128><colgroup><col></colgroup><tr height=20><td style="font-family:Calibri;color:black">Month</td><td align=right>Sold</td></tr><tr><td>May</td><td align=right>12</td></tr></table>', 'Month\tSold\nMay\t12', true);
	await expect(body().locator('td')).toHaveText(['Month', 'Sold', 'May', '12']);
	await expect(body().locator('img')).toHaveCount(0);
	await expect(body().locator('td').first()).toHaveCSS('border-top-style', 'solid');
	await expect(body().locator('td').last()).toHaveCSS('text-align', 'right');
	await compose();
	await body().click();
	const li = (l: number, sign: string, text: string) => `<p class=MsoListParagraph style='mso-list:l0 level${l} lfo1'><span style='mso-list:Ignore'>${sign}<span>&nbsp;&nbsp;</span></span>${text}<o:p></o:p></p>`;
	await pasteHTML(`<p class=MsoNormal>Before<o:p></o:p></p>${li(1, '1.', 'One')}${li(2, '·', 'Under')}${li(1, '2.', 'Two')}<p class=MsoNormal>After</p>`, 'Before One Under Two After');
	await expect(body().locator('ol > li')).toHaveCount(2);
	await expect(body().locator('ol > li > ul > li')).toHaveText('Under');
	await shot('pasted');
});

test('what was copied from the message keeps its colour', async () => {
	await compose();
	await body().click();
	await page.keyboard.type('Red');
	await page.keyboard.press('ControlOrMeta+a');
	await page.evaluate(() => document.execCommand('foreColor', false, '#cc0000'));
	await page.evaluate(() => document.execCommand('copy'));
	const paste = (x: string) => pasteHTML(`<span style="color:#cc0000">${x}</span>`, x);
	await paste('Red');
	await expect(body().locator('[style*="204"], [style*="cc0000"], font')).not.toHaveCount(0);
	await page.keyboard.press('ControlOrMeta+a');
	await page.keyboard.press('Delete');
	await paste('Blue');
	await expect(body()).toContainText('Blue');
	expect(await body().innerHTML()).not.toMatch(/span style="color/);
});

test('pasted HTML is cleaned, whatever it says it is', async () => {
	const evil =
		'<p onclick="window.pwned=1">Hi<img src="x:" onerror="window.pwned=1"><img src="https://petrel.test/a.png" onerror="window.pwned=1" onload="window.pwned=1"></p>' +
		'<iframe src="https://petrel.test"></iframe><form action="https://petrel.test"><input name="p"><button>Go</button></form><svg onload="window.pwned=1"><a href="javascript:window.pwned=1">s</a></svg>' +
		'<math><mtext><table><mglyph><style><img src=x onerror=window.pwned=1></style></mglyph></table></mtext></math><!--<img src=x onerror=window.pwned=1>-->' +
		'<a href="javascript:window.pwned=1">l</a><a href=" java\nscript:window.pwned=1">m</a><div id="x" class="modal-wrap" style="position:fixed;inset:0;background-image:url(https://petrel.test/b.png);border-image:url(https://petrel.test/c.png)">d</div>';
	const clean = async () => {
		const found = await body().evaluate((e) => {
			const all = [...e.querySelectorAll('*')];
			return {
				tags: all.map((x) => x.tagName.toLowerCase()).filter((x) => /^(iframe|form|input|button|svg|math|style|script|mglyph|mtext)$/.test(x)),
				attributes: all.flatMap((x) => [...x.attributes].map((a) => a.name)).filter((x) => /^on|^id$|^class$/.test(x)),
				text: /javascript:|java\s*script|url\(|position|onerror/i.test(e.innerHTML)
			};
		});
		expect(found).toEqual({ tags: [], attributes: [], text: false });
		expect(await page.evaluate(() => (window as unknown as { pwned?: number }).pwned)).toBeUndefined();
	};
	await compose();
	await body().click();
	// HTML alone, without its text, before anything was copied here.
	await pasteHTML(evil, '');
	await expect(body()).toContainText('Hi');
	await clean();
	// The same text as was copied here, but not the same HTML.
	await page.keyboard.press('ControlOrMeta+a');
	await page.keyboard.type('Mine');
	await page.keyboard.press('ControlOrMeta+a');
	await page.evaluate(() => document.execCommand('copy'));
	await pasteHTML(`<b>Mine</b>${evil}`, 'Mine');
	await expect(body().locator('b').first()).toHaveText('Mine');
	await expect(body()).toContainText('Hi');
	await clean();
});

test('recipients have a menu, and are picked and copied together', async () => {
	await compose();
	await page.keyboard.type('Mia Chen <mia@firma.de>, bob@firma.de, carl@firma.de,');
	await expect(chips('to')).toHaveCount(3);
	const menu = page.getByTestId('chip-menu');
	await chips('to').first().click();
	await expect(menu).toContainText('mia@firma.de');
	await shot('chip');
	// At its chip, not beside it.
	expect(Math.abs((await menu.boundingBox())!.x - (await line('to').locator('.rcpt').first().boundingBox())!.x)).toBeLessThan(2);
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await expect(page.locator('.compose:not(.min)')).toBeVisible();
	await chips('to').nth(1).click();
	await menu.getByRole('menuitem', { name: 'Edit address' }).click();
	await page.keyboard.type('rob@firma.de,');
	await expect(chips('to')).toHaveText(['Mia Chen', 'carl@firma.de', 'rob@firma.de']);
	await chips('to').nth(1).click();
	await menu.getByRole('menuitem', { name: 'Remove' }).click();
	await expect(chips('to')).toHaveText(['Mia Chen', 'rob@firma.de']);
	// All of them, cut from here and pasted there.
	await page.keyboard.press('ControlOrMeta+a');
	await expect(line('to').locator('.rcpt.picked')).toHaveCount(2);
	await page.keyboard.press('ControlOrMeta+x');
	await expect(chips('to')).toHaveCount(0);
	await page.locator('.compose:not(.min) .cc-toggle').click();
	await line('bcc').locator('input').focus();
	await page.keyboard.press('ControlOrMeta+v');
	await expect(chips('bcc')).toHaveText(['Mia Chen', 'rob@firma.de']);
	// Some of them, with Shift.
	await page.keyboard.type('zoe@firma.de,');
	await page.keyboard.press('ArrowLeft');
	await page.keyboard.press('Shift+ArrowLeft');
	await expect(line('bcc').locator('.rcpt.picked')).toHaveCount(2);
	await page.keyboard.press('Backspace');
	await expect(chips('bcc')).toHaveText(['Mia Chen']);
	// Typing goes on in the field.
	await page.keyboard.type('yan@firma.de,');
	await expect(chips('bcc')).toHaveCount(2);
});

test('a mistyped provider is noticed and put right', async () => {
	await compose();
	await page.keyboard.type('mia@gmial.com, tom@mail.com, eva@outlook.dk, ben@web.de, jo@gmail.con,');
	const hints = page.locator('.compose:not(.min)').getByTestId('meant');
	await expect(hints).toHaveText(['Did you mean mia@gmail.com?', 'Did you mean jo@gmail.com?']);
	await shot('meant');
	await hints.first().click();
	await expect(hints).toHaveCount(1);
	await expect(chips('to').first()).toHaveText('mia@gmail.com');
	await expect(chips('to')).toHaveCount(5);
});

test('a suggestion can be taken out for good', async () => {
	await compose();
	await page.keyboard.type('lena');
	const options = page.locator('.compose:not(.min) .ac-list [role=option]');
	await expect(options.first()).toBeVisible();
	const n = await options.count();
	await page.locator('.compose:not(.min) .ac-list .opt').first().hover();
	await shot('forget');
	const told = page.waitForResponse((r) => r.url().endsWith('/contacts/forget'));
	await page.keyboard.press('Shift+Delete');
	expect((await told).ok()).toBe(true);
	await expect(options).toHaveCount(n - 1);
	await page.keyboard.press('Backspace');
	await page.waitForTimeout(400);
	await expect(options.filter({ hasText: 'Lena Fischer' })).toHaveCount(n - 1);
});

test('typed addresses become links, and undo gives them back', async () => {
	await compose();
	await body().click();
	const links = () => body().locator('a').evaluateAll((l) => l.map((a) => [a.textContent, a.getAttribute('href')]));
	await page.keyboard.type('See https://keel.run/a_(b), or (www.petrel.test). Ask mia@office.test! ');
	expect(await links()).toEqual([['https://keel.run/a_(b)', 'https://keel.run/a_(b)'], ['www.petrel.test', 'https://www.petrel.test'], ['mia@office.test', 'mailto:mia@office.test']]);
	// The cursor stays where one writes, outside of the link.
	await page.keyboard.type('Then www.end.test');
	await page.keyboard.press('Enter');
	await page.keyboard.type('next line');
	await expect(body()).toContainText('See https://keel.run/a_(b), or (www.petrel.test). Ask mia@office.test! Then www.end.test');
	expect((await links()).at(-1)).toEqual(['www.end.test', 'https://www.end.test']);
	expect(await body().evaluate((b) => (b as HTMLElement).innerText.split('\n').find((x) => x.includes('next')))).toBe('next line');
	// Neither names of files nor prices.
	await page.keyboard.type(' plan.md 3.50 a@b www. https:// ');
	expect((await links()).length).toBe(4);
	await page.keyboard.type('www.no.test ');
	expect((await links()).length).toBe(5);
	await page.keyboard.press('ControlOrMeta+z');
	expect((await links()).length).toBe(4);
	// Writing goes on behind it.
	await page.keyboard.type('stays');
	await expect(body()).toContainText('www.no.test stays');
	await page.keyboard.type(' www.line.test');
	await page.keyboard.press('Enter');
	expect((await links()).length).toBe(5);
	await page.keyboard.press('ControlOrMeta+z');
	await page.keyboard.type('below');
	await expect(body()).toContainText('stays www.line.test');
	expect(await body().evaluate((b) => (b as HTMLElement).innerText.split('\n').includes('below'))).toBe(true);
	await shot('typed-links');
});

test('buttons show the format where the cursor is', async () => {
	await compose();
	await body().click();
	const bold = page.locator('.compose').getByRole('button', { name: /^Bold/ });
	await expect(bold).toHaveAttribute('aria-pressed', 'false');
	await page.keyboard.press('ControlOrMeta+b');
	await expect(bold).toHaveAttribute('aria-pressed', 'true');
	await page.keyboard.type('fat');
	await bold.click();
	await expect(bold).toHaveAttribute('aria-pressed', 'false');
	await page.keyboard.type(' thin');
	for (let i = 0; i < 6; i++) await page.keyboard.press('ArrowLeft');
	await expect(bold).toHaveAttribute('aria-pressed', 'true');
	await page.locator('.compose').getByRole('button', { name: 'Formatting' }).click();
	const menu = page.locator('.pop.fmt');
	await expect(menu.getByRole('menuitemcheckbox', { name: 'Align left' })).toHaveAttribute('aria-checked', 'true');
	await menu.getByRole('menuitemcheckbox', { name: 'Centre' }).click();
	await menu.getByRole('menuitemcheckbox', { name: 'Numbered list' }).click();
	await expect(menu.getByRole('menuitemcheckbox', { name: 'Numbered list' })).toHaveAttribute('aria-checked', 'true');
	await expect(menu.getByRole('menuitemcheckbox', { name: 'Align left' })).toHaveAttribute('aria-checked', 'false');
	// A list keeps the message's font, and the symbols have no frames of their own.
	expect(await body().evaluate((b) => getComputedStyle(b.querySelector('li')!).fontFamily === getComputedStyle(b).fontFamily)).toBe(true);
	await expect(menu.getByRole('menuitemcheckbox', { name: 'Centre' })).toHaveCSS('border-top-width', '0px');
	await shot('format');
	await page.keyboard.press('Escape');
	await shot('format-list');
});

test('sending later can be looked at without a recipient, who is then asked for', async () => {
	await page.setViewportSize({ width: 390, height: 780 });
	await page.goto('/mail');
	await page.locator('.fab').click();
	const menu = page.locator('.later-pop');
	await page.locator('.compose .btn.later').click();
	await expect(menu).toBeVisible();
	await expect(page.locator('.toast.show', { hasText: 'recipient' })).toHaveCount(0); // mail and reminders may come any time
	await menu.locator('button[role=menuitem]').first().click();
	await expect(menu).toBeHidden();
	const toast = page.locator('.toast.show:not(.news)');
	await expect(toast).toContainText('recipient');
	await expect(line('to').locator('input')).toBeFocused();
	await shot('later-asked');
	await page.waitForTimeout(300);
	const [a, b] = [await toast.boundingBox(), await page.locator('.compose .c-foot').boundingBox()];
	expect(a!.y + a!.height).toBeLessThanOrEqual(b!.y + 1);
	await page.setViewportSize({ width: 1280, height: 800 });
});

test('a message waiting to be sent gets another time, and is written on', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	await compose();
	const subject = `Later ${randomUUID().slice(0, 6)}`;
	await line('to').locator('input').fill('lena@example.com,');
	await page.getByPlaceholder('Subject').last().fill(subject);
	await body().click();
	await page.keyboard.type('See you then');
	await page.locator('.compose .btn.later').click();
	await expect(page.getByTestId('when-field')).toBeFocused();
	await page.keyboard.type('tomorrow 8:00');
	await expect(page.locator('.later-pop .typed')).toContainText('8:00');
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/write-later-typed.png` });
	await page.keyboard.press('Enter');
	const toast = page.locator('.toast.show:not(.news)');
	await expect(toast).toContainText('Will be sent tomorrow');
	await page.locator('.nav-item', { hasText: 'Scheduled' }).click();
	const list = page.getByRole('dialog', { name: 'Scheduled' });
	const li = list.locator('li', { hasText: subject });
	await expect(li).toContainText(/tomorrow, 0?8:00/);
	await li.getByRole('button', { name: 'Change time' }).click();
	const times = page.getByTestId('sl-times');
	await shot('scheduled-times');
	// Escape closes the times, not the list.
	await page.keyboard.press('Escape');
	await expect(times).toHaveCount(0);
	await expect(list).toBeVisible();
	await li.getByRole('button', { name: 'Change time' }).click();
	await expect(times.getByTestId('when-field')).toBeFocused();
	await page.keyboard.type('tomorrow 1pm');
	await page.keyboard.press('Enter');
	await expect(li).toContainText(/tomorrow, 0?1:00/);
	await toast.getByRole('button', { name: 'Undo' }).click();
	await expect(li).toContainText(/tomorrow, 0?8:00/);
	await page.setViewportSize({ width: 390, height: 780 });
	await shot('scheduled-phone');
	await page.setViewportSize({ width: 1280, height: 800 });
	await li.getByRole('button', { name: 'Edit' }).click();
	await expect(list).toHaveCount(0);
	await expect(body()).toContainText('See you then');
	await expect(page.locator('.nav-item', { hasText: 'Scheduled' })).toHaveCount(0);
	await page.goto('/mail');
});

test('emoji by name: offered while typing, taken with Enter, and undone', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await compose();
	const list = page.getByTestId('emoji-list');
	await body().click();
	await page.keyboard.type('Thanks :th');
	await expect(list.getByRole('option').first()).toBeVisible();
	await page.keyboard.type('umbsu');
	await expect(list.getByRole('option')).toHaveText(['👍thumbs up']);
	await shot('emoji-list');
	await page.keyboard.press('Enter');
	await expect(list).toBeHidden();
	await expect(body()).toContainText('Thanks 👍');
	await page.keyboard.type(' and :Tada: at 10:30, note:abc :x');
	await expect(body()).toContainText('Thanks 👍 and 🎉 at 10:30, note:abc :x');
	await expect(list).toBeHidden();
	// German words too; the arrow keys choose, Escape leaves it as typed.
	await page.keyboard.type(' :herz');
	await expect(list.getByRole('option')).toHaveCount(6);
	const second = (await list.locator('i').nth(1).textContent())!;
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('Tab');
	await expect(body()).toContainText(`:x ${second}`);
	await page.keyboard.press('ControlOrMeta+z');
	await expect(body()).toContainText(':x :herz');
	await page.keyboard.press('End');
	await page.keyboard.type(' :smi');
	await expect(list).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(list).toBeHidden();
	await expect(page.locator('.compose')).toBeVisible();
	await expect(body()).toContainText(':smi');
	// At the lower edge the list stands above the line.
	await page.keyboard.press('Enter');
	for (let i = 0; i < 14; i++) await page.keyboard.press('Enter');
	await page.keyboard.type(':heart');
	await expect(list).toBeVisible();
	const box = (await list.boundingBox())!;
	expect(box.y + box.height).toBeLessThanOrEqual(800);
	await shot('emoji-low');
	await page.keyboard.press('Escape');
});

test('the emoji panel is searched, and puts the emoji where the cursor was', async () => {
	await compose();
	await body().click();
	await page.keyboard.type('ab');
	await page.keyboard.press('ArrowLeft');
	await page.getByTestId('emoji').click();
	const pop = page.getByTestId('emoji-pop');
	await pop.getByRole('searchbox').click();
	await page.keyboard.type('coff');
	await expect(pop.locator('.grid button')).toHaveText(['☕']);
	await shot('emoji-search');
	await page.keyboard.press('Enter');
	await expect(body()).toContainText('a☕b');
	await pop.getByRole('searchbox').fill('qqqq');
	await expect(pop).toContainText('No emoji found');
	await page.keyboard.press('Escape');
	await expect(pop).toBeHidden();
});

test('someone new on a reply is offered the files it leaves out', async () => {
	// Searched for: other tests' mail may have pushed it off the first page.
	await page.goto('/mail?q=' + encodeURIComponent('subject:"Flight confirmation"'));
	await page.locator('.row', { hasText: 'Skyline Travel' }).first().click();
	await expect(page.locator('.msg-body').last()).toBeVisible();
	await page.keyboard.press('r');
	await expect(chips('to')).toHaveCount(1);
	const hint = page.getByTestId('original-files');
	await expect(hint).toBeHidden();
	await line('to').locator('input').click();
	await page.keyboard.type('Nina New <nina@firma.de>,');
	await expect(hint).toContainText('Nina New didn’t get the files');
	await expect.poll(async () => (await hint.boundingBox())!.y + (await hint.boundingBox())!.height).toBeLessThanOrEqual((await page.locator('.compose .c-foot').boundingBox())!.y + 1);
	await shot('original-files');
	await hint.getByRole('button', { name: 'Attach them (1)' }).click();
	await expect(page.locator('.c-file')).toContainText('E-ticket-K7Q2XZ.pdf');
	await expect(hint).toBeHidden();
	// Taken off, the menu has them still.
	await page.locator('.c-file').getByRole('button', { name: 'Remove' }).click();
	await page.getByTestId('compose-more').click();
	await page.getByTestId('add-originals').click();
	await expect(page.locator('.c-file')).toHaveCount(1);
	const sent = page.waitForRequest((r) => r.url().endsWith('/api/mail/send'));
	await page.locator('.compose .btn.primary').first().click();
	expect(((await sent).postDataJSON().attachments as { part: string }[])[0].part).toBeTruthy();
	await expect(page.locator('.compose')).toHaveCount(0);
});

test('the plain-text side keeps lists, links, tables and quotes', async () => {
	await compose();
	// Written all at once, as phones do.
	await line('to').locator('input').fill('sam@petrel.test,');
	await expect(line('to').locator('input')).toHaveValue('');
	await expect(line('to').locator('.rcpt')).toHaveCount(1);
	const subject = `Plain ${randomUUID().slice(0, 6)}`;
	await page.locator('.compose').getByPlaceholder('Subject').fill(subject);
	await body().click();
	await page.keyboard.press('ControlOrMeta+a');
	await page.keyboard.press('Backspace');
	const k = (...keys: string[]) => keys.reduce((p, x) => p.then(() => page.keyboard.press(x)), Promise.resolve());
	await page.keyboard.type('Hi,');
	await k('Enter', 'Enter');
	await page.keyboard.type('- one');
	await k('Enter');
	await page.keyboard.type('two');
	await k('Enter', 'Tab');
	await page.keyboard.type('under');
	await k('Enter', 'Enter', 'Enter');
	await page.keyboard.type('1. first');
	await k('Enter');
	await page.keyboard.type('then');
	await k('Enter', 'Enter');
	// Word's table, with a paragraph in every cell.
	await pasteHTML('<p>See <a href="https://petrel.test/prices">Prices</a> or <a href="https://petrel.test/">petrel.test</a></p><table><tr><td><p>Pen</p></td><td><p align=right>2 €</p></td></tr><tr><td><p>Ink</p></td><td><p>9 €</p></td></tr></table><p>Bye</p>', 'x');
	await expect(body().locator('td p')).toHaveCount(0);
	await expect(body().locator('td').nth(1)).toHaveCSS('text-align', 'right');
	await shot('plain');
	const sent = page.waitForRequest('**/api/mail/send');
	await page.keyboard.press('ControlOrMeta+Enter');
	expect((await sent).postDataJSON().text).toBe('Hi,\n\n- one\n- two\n   - under\n1. first\n2. then\nSee Prices <https://petrel.test/prices> or petrel.test\n\nPen | 2 €\nInk | 9 €\n\nBye');
	await expect(page.getByText('Message sent')).toBeVisible();
	// An answer quotes it, and the list shows only what the answer says.
	await expect(page.locator('.row', { hasText: subject }).first()).toBeVisible({ timeout: 10_000 });
	await page.locator('.row', { hasText: subject }).first().click();
	await expect(page.locator('.msg-body').first()).toBeVisible();
	await page.keyboard.press('r');
	await expect(body()).toBeFocused();
	await page.keyboard.type('Thanks!');
	const answer = page.waitForRequest('**/api/mail/send');
	await page.keyboard.press('ControlOrMeta+Enter');
	const text: string = (await answer).postDataJSON().text;
	expect(text).toMatch(/^Thanks!\n\n+> On .* wrote:\n/);
	expect(text).toContain('\n> - one\n> - two\n');
	expect(text.split('\n').slice(2).every((l) => !l || l.startsWith('>'))).toBe(true);
});

test('joined lines, emptied messages, pasted bold and lists in lists stay clean', async () => {
	const k = async (...keys: string[]) => { for (const x of keys) await page.keyboard.press(x); };
	const empty = async () => { await body().click(); await k('ControlOrMeta+a', 'Backspace'); };
	await compose();
	await empty();
	await pasteHTML('<h1>Head</h1><p>and <b>more</b></p>', 'x');
	await k('Home', 'Backspace');
	await expect(body().locator('h1')).toHaveText('Headand more');
	await expect(body().locator('[style*="font-size"]')).toHaveCount(0);
	await k('ControlOrMeta+z');
	await expect(body().locator('h1')).toHaveText('Head');
	await expect(body().locator('p')).toHaveText('and more');
	await empty();
	await page.keyboard.type('New');
	await expect(body().locator('h1')).toHaveCount(0);
	await empty();
	await pasteHTML('<p>so <b><i>bold</i></b></p>', 'x');
	await page.keyboard.type(' on');
	await k('Enter');
	await page.keyboard.type('End');
	await expect(body().locator('i')).toHaveText('bold');
	await expect(body().locator('p').last()).toHaveText('End');
	await expect(body().locator('p').last()).toHaveCSS('font-weight', '400');
	await empty();
	await page.keyboard.type('- a');
	await k('Enter', 'Tab');
	await page.keyboard.type('b');
	await line('to').locator('input').fill('sam@petrel.test,');
	await page.locator('.compose').getByPlaceholder('Subject').fill('Clean');
	const sent = page.waitForRequest('**/api/mail/send');
	await k('ControlOrMeta+Enter');
	expect((await sent).postDataJSON().html).toMatch(/<li>a<ul><li>b<\/li><\/ul><\/li>/);
	await expect(page.getByText('Message sent')).toBeVisible();
});

test('attached files can be looked at, and photos made smaller', async () => {
	await compose();
	const win = page.locator('.compose:not(.min)');
	const files = win.locator('.c-file');
	const photo = Buffer.from(await page.evaluate(() => {
		const c = document.createElement('canvas');
		c.width = 3200; c.height = 2400;
		const g = c.getContext('2d')!;
		const d = g.createImageData(c.width, c.height);
		for (let i = 0; i < d.data.length; i += 4) { d.data[i] = Math.random() * 255; d.data[i + 1] = i % 255; d.data[i + 2] = Math.random() * 90; d.data[i + 3] = 255; }
		g.putImageData(d, 0, 0);
		return c.toDataURL('image/jpeg', 0.95).split(',')[1];
	}), 'base64');
	expect(photo.length).toBeGreaterThan(3_000_000);
	await win.locator('input[type=file]').first().setInputFiles([{ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('to look at') }, { name: 'beach.jpg', mimeType: 'image/jpeg', buffer: photo }]);
	await expect(files.locator('.c-progress')).toHaveCount(0);
	await files.filter({ hasText: 'notes.txt' }).locator('a').click();
	const box = page.getByTestId('lightbox');
	await expect(box.locator('pre')).toHaveText('to look at');
	await page.keyboard.press('ArrowRight');
	await expect.poll(() => box.locator('img').evaluate((i) => (i as HTMLImageElement).naturalWidth)).toBe(3200);
	expect(await box.evaluate((el) => el.getBoundingClientRect().width - innerWidth)).toBe(0);
	await shot('file-large');
	await page.keyboard.press('Escape');
	await expect(box).toHaveCount(0);
	await expect(win).toBeVisible(); // only the picture closes

	const size = () => page.evaluate(async () => (await (await fetch((document.querySelector('.compose:not(.min) .c-file:nth-child(2) a') as HTMLAnchorElement).href)).blob()).size);
	await shot('big-photo');
	await win.getByTestId('big-photos').getByRole('button', { name: 'Shrink the photo' }).click();
	await expect(win.getByTestId('shrunk')).toContainText('smaller now');
	await expect(files.locator('.c-progress')).toHaveCount(0);
	expect(await size()).toBeLessThan(photo.length / 2);
	await expect.poll(() => files.nth(1).locator('img').evaluate((i) => (i as HTMLImageElement).naturalWidth)).toBe(2048);
	await shot('shrunk');
	await win.getByRole('button', { name: 'Send the originals' }).click();
	await expect(win.getByTestId('shrunk')).toHaveCount(0);
	expect(await size()).toBe(photo.length);

	// Too much for a mail server is said at once, not after sending.
	const big = (name: string) => ({ name, mimeType: 'application/zip', buffer: Buffer.alloc(13 * 1024 * 1024) });
	await win.locator('input[type=file]').first().setInputFiles([big('a.zip'), big('b.zip')]);
	await expect(win.getByTestId('too-much')).toContainText('25 MB');
	await expect(files.locator('.c-progress')).toHaveCount(0);
	await shot('too-much');
	await files.filter({ hasText: 'b.zip' }).getByRole('button', { name: 'Remove' }).click();
	await expect(win.getByTestId('too-much')).toHaveCount(0);
	expect(await page.evaluate(async () => (await fetch('/api/mail/upload?id=nothing')).status)).toBe(404);
	await win.getByRole('button', { name: /Discard/ }).first().click();
});

test('new mail to many people says that they see each other', async () => {
	await compose();
	const note = page.getByTestId('crowd');
	for (let i = 0; i < 9; i++) await page.keyboard.type(`guest${i}@firma${i}.de,`);
	await expect(chips('to')).not.toHaveCount(0);
	await expect(note).toHaveCount(0);
	await page.keyboard.type('guest9@firma9.de,');
	await expect(note).toContainText('10 people will see each other’s addresses.');
	await shot('crowd');
	await page.emulateMedia({ colorScheme: 'dark' });
	await page.setViewportSize({ width: 390, height: 780 });
	await shot('crowd-phone');
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.emulateMedia({ colorScheme: null });
	await note.getByRole('button', { name: 'Move to Bcc' }).click();
	await expect(note).toHaveCount(0);
	await expect(chips('to')).toHaveCount(0);
	await expect(chips('bcc').first()).toHaveText('guest0@firma0.de');
});

test('a file too large to attach goes as a link', async () => {
	await compose();
	const win = page.locator('.compose:not(.min)');
	const note = win.getByTestId('too-big');
	const pick = () => win.locator('input[type=file]').first().setInputFiles({ name: 'film.mov', mimeType: 'video/quicktime', buffer: Buffer.alloc(26 * 1024 * 1024) });
	await pick();
	await expect(note).toContainText('film.mov (26 MB) is too large to attach');
	await expect(win.locator('.c-file')).toHaveCount(0);
	// With the provider's file picker (PETREL_FILES=keel Office=https://office.test/pick).
	if (await note.getByRole('button', { name: 'Send as a link' }).count()) {
		await shot('too-big');
		let knows = 'link';
		await page.context().route('https://office.test/**', (r) => {
			const mode = new URL(r.request().url()).searchParams.get('mode')!;
			const is = mode === 'link' ? knows : mode;
			const links = `{ type: 'filepicker.links', links: [{ name: 'film.mov', url: 'https://office.test/s/abc' }] }`;
			return r.fulfill({ contentType: 'text/html', body: `<script>
				const say = (m) => opener.postMessage(m, '*');
				onmessage = (e) => { const f = e.data.files[0]; if (f.data.size !== 26 * 1024 * 1024) return; say('${is}' === 'link' ? ${links} : { type: 'filepicker.saved', count: 1, location: 'My files' }); close(); };
				say({ type: 'filepicker.ready', mode: '${is}' });
				if ('${is}' === 'open' && '${mode}' === 'open') { say(${links}); close(); }
			</script>` });
		});
		await note.getByRole('button', { name: 'Send as a link' }).click();
		const link = body().locator('a[href="https://office.test/s/abc"]');
		await expect(link).toHaveText('film.mov');
		await expect(note).toHaveCount(0);
		// A picker that only knows save: the link is picked after it.
		knows = 'open';
		await pick();
		await note.getByRole('button', { name: 'Send as a link' }).click();
		await expect(note).toContainText('Saved in My files.');
		await shot('too-big-kept');
		await note.getByRole('button', { name: 'Pick the link' }).click();
		await expect(link).toHaveCount(2);
		await expect(note).toHaveCount(0);
		await page.context().unroute('https://office.test/**');
	}
	await win.getByRole('button', { name: /Discard/ }).first().click();
});

test('on a phone the buttons are one row, the rest is in the menu by name', async () => {
	await page.emulateMedia({ colorScheme: 'light' });
	for (const width of [360, 390]) {
		await page.setViewportSize({ width, height: 780 });
		await page.goto('/mail');
		await page.locator('.fab').click();
		await expect(line('to').locator('input')).toBeFocused();
		const all = await page.locator('.c-foot button:visible').evaluateAll((l) => l.map((b) => { const r = b.getBoundingClientRect(); return { mid: Math.round(r.top + r.height / 2), left: r.left, right: r.right }; }));
		expect(Math.max(...all.map((x) => x.mid)) - Math.min(...all.map((x) => x.mid))).toBeLessThan(3);
		expect(all.every((x) => x.left >= 0 && x.right <= width)).toBe(true);
	}
	const more = page.getByTestId('compose-more');
	await page.locator('.compose input[placeholder="Subject"]').fill('Free');
	await body().click();
	await page.keyboard.type('Hello there');
	// Bold is with the other formats.
	await page.keyboard.press('ControlOrMeta+a');
	await page.getByTitle('Formatting').click();
	await shot('phone-format');
	expect(await page.locator('.pop.fmt').evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
	expect(await page.locator('.pop.fmt .icons button').evaluateAll((l) => l.every((b) => b.getBoundingClientRect().right <= b.closest('.pop')!.getBoundingClientRect().right))).toBe(true);
	await page.getByRole('menuitemcheckbox', { name: 'Bold' }).click();
	await expect(body().locator('b, strong, [style*="bold"]').first()).toContainText('Hello');
	await page.keyboard.press('Escape');
	await body().click();
	await more.click();
	await shot('phone-more');
	await page.getByTestId('more-templates').click();
	const tpl = page.locator('.tpl-pop');
	await expect(tpl).toBeInViewport({ ratio: 1 });
	await tpl.locator('input').click();
	await page.keyboard.press('Escape');
	await expect(tpl).toHaveCount(0);
	await more.click();
	await page.getByTestId('more-availability').click();
	const av = page.getByTestId('availability-pop');
	await expect(av.locator('.av-chip').first()).toBeVisible();
	await expect(av).toBeInViewport({ ratio: 1 });
	await shot('phone-free');
	await av.locator('.av-chip').first().click();
	await av.getByTestId('availability-insert').click();
	await expect(body().locator('li')).toHaveCount(1);
	await more.click();
	await page.getByTestId('more-link').click();
	await expect(page.locator('.link-pop').first()).toBeVisible();
	await shot('phone-link');
	await page.keyboard.press('Escape');
	await page.setViewportSize({ width: 1280, height: 860 });
	await expect(page.getByTestId('availability')).toBeVisible();
});

test('Esc keeps the draft and closes the window, and Undo opens it again', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await compose();
	await page.keyboard.type('esc.one@example.com');
	await page.keyboard.press('Enter');
	await page.getByPlaceholder('Subject').fill('Closed with Esc');
	await page.keyboard.press('Tab');
	await page.keyboard.type('Half a thought');
	// A menu closes by itself first.
	await page.locator('.compose').getByRole('button', { name: 'Formatting' }).click();
	await expect(page.locator('.pop.fmt')).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(page.locator('.pop.fmt')).toHaveCount(0);
	await expect(page.locator('.compose')).toHaveCount(1);
	await body().focus();
	await page.keyboard.press('Escape');
	await expect(page.locator('.compose')).toHaveCount(0);
	await expect(page.locator('.toast')).toContainText('Draft saved');
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(body()).toContainText('Half a thought');
	await expect(page.getByPlaceholder('Subject')).toHaveValue('Closed with Esc');
	await expect(line('to').locator('.rcpt')).toHaveCount(1);
	// Saved once more, it is still one draft.
	await body().focus();
	await page.keyboard.press('Escape');
	await expect(page.locator('.toast')).toContainText('Draft saved');
	await page.goto('/mail?folder=drafts');
	await expect(page.locator('.list .row', { hasText: 'Closed with Esc' })).toHaveCount(1);
	await page.goto('/mail');
});

test('a message is written in a window of its own, and handed back', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	const subject = `Apart ${randomUUID().slice(0, 6)}`;
	const opened = async (how: () => Promise<unknown>) => {
		const [win] = await Promise.all([page.waitForEvent('popup'), how()]);
		win.setDefaultTimeout(8000);
		await expect(win.locator('.compose .c-body')).toBeVisible();
		await expect(page.locator('.compose')).toHaveCount(0);
		return win;
	};
	/** It closes on the key or click, before that is acknowledged. */
	const closing = async (w: Page, act: Promise<unknown>) => void (await Promise.all([w.waitForEvent('close'), act.catch((e: Error) => { if (!/closed/.test(e.message)) throw e; })]));
	const drafts = async () => ((await (await page.request.get('/api/mail/messages?account=all&mailbox=drafts&limit=50')).json()) as { messages: { subject: string }[] }).messages.filter((m) => m.subject === subject).length;
	// Begun here, gone on with there, to the letter.
	await page.locator('.compose-btn').click();
	await line('to').locator('input').fill('apart@example.com,');
	await page.getByPlaceholder('Subject').fill(subject);
	await body().click();
	await page.keyboard.type('Begun here');
	let win = await opened(() => page.getByTestId('write-apart').click());
	await expect(win.locator('.c-body')).toContainText('Begun here');
	await expect(win.locator('.rcpt .who')).toHaveText('apart@example.com');
	await expect(win).toHaveTitle(new RegExp(subject));
	await expect(win.locator('.sidebar, .list-pane, .tern-appbar')).toHaveCount(0);
	await win.locator('.c-body').click();
	await win.keyboard.press('End');
	await win.keyboard.type(', gone on with there');
	if (process.env.SHOTS) await win.screenshot({ path: `${process.env.SHOTS}/write-apart.png` });
	// Reloading at once loses nothing.
	await win.reload();
	await expect(win.locator('.c-body')).toContainText('Begun here, gone on with there');
	await expect.poll(drafts, { timeout: 12_000 }).toBe(1);
	// Back into the page, and out again by Shift and a click under it.
	await closing(win, win.getByTestId('dock').click());
	await expect(body()).toContainText('gone on with there');
	await expect(page.getByPlaceholder('Subject')).toHaveValue(subject);
	win = await opened(() => page.getByTestId('write-apart').click());
	// Escape keeps the draft; the note and its Undo are on the page.
	await win.locator('.c-body').click();
	await closing(win, win.keyboard.press('Escape'));
	await expect(page.locator('.toast')).toContainText('Draft saved');
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(body()).toContainText('gone on with there');
	await expect.poll(drafts).toBe(1);
	// The window's own X, just after typing.
	win = await opened(() => page.getByTestId('write-apart').click());
	await win.locator('.c-body').click();
	await win.keyboard.press('End');
	await win.keyboard.type(' LASTWORD');
	await win.close({ runBeforeUnload: true });
	await expect(page.locator('.toast')).toContainText(/draft/i);
	await expect.poll(drafts).toBe(1);
	await page.goto('/mail?folder=drafts');
	await page.locator('.list .row', { hasText: subject }).click();
	await expect(body()).toContainText('LASTWORD');
	// Sent from there: Undo opens it here, and then it goes for good.
	win = await opened(() => page.getByTestId('write-apart').click());
	const send = (w: Page) => w.locator('.compose').getByRole('button', { name: 'Send', exact: true }).click();
	await closing(win, send(win));
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(body()).toContainText('LASTWORD');
	win = await opened(() => page.getByTestId('write-apart').click());
	await closing(win, send(win));
	await expect(page.locator('.toast')).toContainText('Message sent', { timeout: 12_000 });
	await expect.poll(drafts).toBe(0);
	// Shift+C begins one there. Thrown away, it is gone.
	await page.goto('/mail');
	await expect(page.locator('.list .row').first()).toBeVisible();
	win = await opened(() => page.keyboard.press('Shift+C'));
	await win.getByPlaceholder('Subject').fill(subject);
	await closing(win, win.getByRole('button', { name: 'Discard draft' }).click());
	await expect(page.locator('.toast')).toContainText('Draft discarded');
	expect(await drafts()).toBe(0);
	// With that page gone, the window sends by itself, and closes after.
	const other = await page.context().newPage();
	await other.goto('/mail');
	const [last] = await Promise.all([other.waitForEvent('popup'), other.locator('.compose-btn').click({ modifiers: ['Shift'] })]);
	await expect(last.locator('.c-body')).toBeVisible();
	await other.close();
	await last.locator('.rcpts input').first().fill('apart@example.com,');
	await last.getByPlaceholder('Subject').fill(subject);
	await last.locator('.c-body').click();
	await last.keyboard.type('Alone');
	const closed = last.waitForEvent('close', { timeout: 25_000 });
	await send(last);
	await expect(last.locator('.toast')).toContainText('Undo');
	await closed;
	const sent = (await (await page.request.get('/api/mail/messages?account=all&mailbox=sent&limit=50')).json()) as { messages: { subject: string }[] };
	expect(sent.messages.filter((m) => m.subject === subject)).toHaveLength(2);
});

test('messages are dragged from the list into a message, onto the calendar and the tasks', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	// One of its own: the mailbox is shared with the other tests.
	const name = `Ferry ${randomUUID().slice(0, 6)}`;
	const [acc] = (await (await page.request.get('/api/mail/accounts')).json()) as { id: number; mailboxes: { id: string; role: string }[] }[];
	const eml = `From: "Skyline Travel" <bookings@skyline-travel.test>\r\nTo: sam@petrel.test\r\nSubject: ${name}, Dec 12\r\nDate: ${new Date().toUTCString()}\r\nMessage-ID: <${randomUUID()}@skyline-travel.test>\r\nContent-Type: text/plain\r\n\r\nYour ferry leaves on Dec 12.\r\n`;
	const put = await page.request.post(`/api/mail/import?account=${acc.id}&mailbox=${encodeURIComponent(acc.mailboxes.find((x) => x.role === 'inbox')!.id)}`, { multipart: { file: { name: 'm.eml', mimeType: 'message/rfc822', buffer: Buffer.from(eml) } } });
	expect(await put.json()).toMatchObject({ imported: 1 });
	await compose();
	const row = (text: string) => page.locator('.list .row', { hasText: text }).first();
	const lift = async (text: string) => {
		const d = await page.evaluateHandle(() => new DataTransfer());
		await row(text).dispatchEvent('dragstart', { dataTransfer: d });
		return d;
	};
	const files = page.locator('.compose:not(.min) .c-file');
	const one = await lift(name);
	expect(await one.evaluate((d) => d.getData('DownloadURL'))).toMatch(new RegExp(`^message/rfc822:${name}, Dec 12\\.eml:http.*/api/mail/raw\\?id=.*download=1$`));
	await body().dispatchEvent('dragover', { dataTransfer: one });
	await expect(page.locator('.c-drop')).toBeVisible();
	await shot('drop-mail');
	await body().dispatchEvent('drop', { dataTransfer: one });
	await expect(page.locator('.c-drop')).toHaveCount(0);
	await expect(files).toHaveText([new RegExp(`${name}, Dec 12\\.eml`)]);
	expect((await body().innerText()).trim(), 'its subject is not typed in').toBe('');
	// Twice is once.
	await body().dispatchEvent('drop', { dataTransfer: one });
	await expect(files).toHaveCount(1);
	// It arrives whole.
	const subject = `Carried ${randomUUID().slice(0, 6)}`;
	await line('to').locator('input').fill('anna@firma.de,');
	await page.getByPlaceholder('Subject').fill(subject);
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/mail/draft'));
	await body().click();
	await page.keyboard.type('See what I dragged here');
	const { id } = (await (await saved).json()) as { id: string };
	const raw = await (await page.request.get('/api/mail/raw?id=' + encodeURIComponent(id))).text();
	expect(raw).toContain('message/rfc822');
	expect(raw).toMatch(new RegExp(`From: "Skyline Travel"[\\s\\S]*Subject: ${name}[\\s\\S]*Your ferry leaves`));
	await page.locator('.compose:not(.min)').getByRole('button', { name: 'Discard draft' }).click();
	// The tasks take one from the sidebar, closed as they are.
	const nav = (name: string) => page.locator('.sidebar .nav-item', { hasText: name }).first();
	const task = await lift(name);
	await nav('Tasks').dispatchEvent('dragenter', { dataTransfer: task });
	await expect(nav('Tasks')).toHaveClass(/drop-hover/);
	await nav('Tasks').dispatchEvent('drop', { dataTransfer: task });
	await expect(page.locator('.toast')).toContainText(/task/i);
	// The calendar opens a new event with who wrote and what.
	await nav('Calendar').dispatchEvent('drop', { dataTransfer: await lift(name) });
	const event = page.locator('.ev-dialog:not(.ask)');
	await expect(event.locator('.ev-title')).toHaveValue(new RegExp(name));
	await shot('drop-event');
	await page.keyboard.press('Escape');
	await page.goto('/mail');
});

test('on a phone, recipients fold up, but not a wrong address', async () => {
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/mail');
	await page.locator('.fab').click();
	await line('to').locator('input').focus();
	for (const a of ['anna.margarethe.mustermann@example.com', 'bernd@example.com', 'clara@example.com']) {
		await page.keyboard.type(a);
		await page.keyboard.press('Enter');
	}
	await expect(line('to').locator('.rcpt')).toHaveCount(3);
	await page.getByPlaceholder('Subject').focus();
	await expect(line('to').locator('.rcpt')).toHaveCount(1);
	await expect(line('to').locator('.rest')).toHaveText('+2 more');
	await shot('phone-folded');
	// All on one line, beside each other.
	expect((await line('to').boundingBox())!.height).toBeLessThan(50);
	await line('to').locator('.rest').click();
	await expect(line('to').locator('.rcpt')).toHaveCount(3);
	await page.keyboard.type('not an address');
	await page.keyboard.press('Enter');
	await page.getByPlaceholder('Subject').focus();
	await expect(line('to').locator('.rcpt.bad')).toBeVisible();
	await page.locator('.compose').getByRole('button', { name: 'Discard draft' }).click();
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
});

test('a copy to myself, and as much of a message in the list as the settings say', async () => {
	const settings = page.getByRole('dialog', { name: 'Settings' });
	const set = async (at: string, row: string, name: string) => {
		await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
		await settings.getByRole('button', { name: at, exact: true }).click();
		const saved = page.waitForResponse((r) => r.url().includes('/api/mail/prefs') && r.request().method() !== 'GET');
		await settings.getByTestId(row).getByRole('radio', { name, exact: true }).click();
		await saved;
		await settings.getByTestId(row).scrollIntoViewIfNeeded();
		await shot('set-' + row);
		await page.keyboard.press('Escape');
		await expect(settings).toHaveCount(0);
	};
	// Another address to write from.
	const alias = `copy-${randomUUID().slice(0, 4)}@petrel.test`;
	const accounts = await (await page.request.get('/api/mail/accounts')).json();
	const own = accounts.find((a: { email: string }) => a.email === 'sam@petrel.test');
	await page.goto(`/settings/mailboxes/${own.id}`);
	await page.getByRole('button', { name: 'Add an address to send as' }).click();
	const form = page.locator('form[action="?/identity"]').last();
	await form.locator('input[name=email]').fill(alias);
	await form.locator('button[type=submit]').click();
	await expect(page.getByRole('button', { name: 'Add an address to send as' })).toBeVisible();

	await page.goto('/mail');
	await set('Writing', 'copy-me', 'Bcc');
	await page.locator('.compose-btn').click();
	await expect(chips('bcc')).toHaveText(['sam@petrel.test']);
	await expect(line('to').locator('input')).toBeFocused();
	await shot('copy-me');
	// To me alone isn't to anyone.
	await page.getByPlaceholder('Subject').fill('Copy to me');
	await page.locator('.compose .send, .compose button', { hasText: /^Send$/ }).first().click();
	await expect(page.locator('.toast.show')).toContainText(/recipient/i);
	// Written from the other address, that one gets it.
	const from = page.locator('.compose select.from');
	await from.selectOption({ label: await from.locator('option', { hasText: alias }).first().innerText() });
	await expect(chips('bcc')).toHaveText([alias]);
	// Taken off, it stays off.
	await line('bcc').locator('.rcpt').first().focus();
	await page.keyboard.press('Backspace');
	await expect(chips('bcc')).toHaveCount(0);
	await from.selectOption({ index: 0 });
	await expect(chips('bcc')).toHaveCount(0);
	await page.locator('.compose').getByRole('button', { name: 'Discard draft' }).click();
	// An answer has it too.
	await set('Writing', 'copy-me', 'Cc');
	const flight = '/mail?q=' + encodeURIComponent('subject:"Flight confirmation"');
	await page.goto(flight);
	await page.locator('.row', { hasText: 'Flight confirmation' }).first().click();
	await expect(page.locator('.reader-inner h1')).toContainText('Flight confirmation');
	await page.keyboard.press('r');
	await expect(chips('cc')).toHaveText([/sam@petrel\.test|Sam/]);
	await page.locator('.compose').getByRole('button', { name: 'Discard draft' }).click();
	await set('Writing', 'copy-me', 'No');

	// Lines in the list.
	await page.goto(flight);
	const row = page.locator('.list .row', { hasText: 'Flight confirmation' }).first();
	const snip = row.locator('.r-snip');
	const height = async () => (await snip.boundingBox())!.height;
	await set('Appearance', 'preview-lines', 'None');
	await expect(row).toBeVisible();
	await expect(snip).toBeHidden();
	await set('Appearance', 'preview-lines', '1');
	const one = await height();
	await set('Appearance', 'preview-lines', '3');
	expect(await height()).toBeGreaterThan(one * 1.8);
	await shot('lines-3');
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto(flight);
	await expect(row).toBeVisible();
	await shot('lines-phone');
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	await set('Appearance', 'preview-lines', 'Automatic');
});

test('Tab goes from To to the subject, and Cc and Bcc have keys', async () => {
	await page.goto('/mail');
	await expect(page.locator('.list .row:not(.skeleton)').first()).toBeVisible();
	await expect(async () => {
		await page.keyboard.press('c');
		await expect(page.locator('.compose')).toHaveCount(1, { timeout: 1000 });
	}).toPass();
	const box = page.locator('.compose');
	await expect(box.locator('input[id^=to]')).toBeFocused();
	await page.keyboard.type('mira@example.com');
	await page.keyboard.press('Tab');
	await expect(box.getByPlaceholder('Subject')).toBeFocused();
	await page.keyboard.press('ControlOrMeta+Shift+b');
	await expect(box.locator('input[id^=bcc]')).toBeFocused();
	await page.keyboard.press('ControlOrMeta+Shift+c');
	await expect(box.locator('input[id^=cc]')).toBeFocused();
	await box.getByRole('button', { name: 'Discard draft' }).click();
	await expect(box).toHaveCount(0);
});

test('an attachment goes out under the name given to it', async () => {
	await page.goto('/mail');
	await expect(page.locator('.list .row:not(.skeleton)').first()).toBeVisible();
	await page.locator('.compose-btn').click();
	const box = page.locator('.compose');
	const subject = `Renamed ${randomUUID().slice(0, 6)}`;
	await box.locator('input[id^=to]').fill('sam@petrel.test,');
	await box.getByPlaceholder('Subject').fill(subject);
	await box.locator('input[type=file]').first().setInputFiles({ name: 'scan 0001.txt', mimeType: 'text/plain', buffer: Buffer.from('signed') });
	const file = box.locator('.c-file');
	await file.hover();
	await file.getByRole('button', { name: 'Rename' }).click();
	const field = box.getByRole('textbox', { name: 'File name' });
	await expect(field).toBeFocused();
	// Escape leaves the name, and the window open.
	await page.keyboard.type('Wrong');
	await page.keyboard.press('Escape');
	await expect(file).toContainText('scan 0001.txt');
	await file.hover();
	await file.getByRole('button', { name: 'Rename' }).click();
	await page.keyboard.type('Contract signed'); // over the name, not its ending
	await shot('rename-file');
	await page.keyboard.press('Enter');
	await expect(file).toContainText('Contract signed.txt');
	await box.getByRole('button', { name: 'Send', exact: true }).click();
	await expect(box).toHaveCount(0);
	await expect.poll(async () => ((await (await page.request.get(`/api/mail/messages?account=all&mailbox=inbox&q=${encodeURIComponent(subject)}`)).json()).messages ?? []).length, { timeout: 20_000 }).toBeGreaterThan(0);
	await page.goto(`/mail?q=${encodeURIComponent(subject)}`);
	await page.locator('.list .row:not(.skeleton)').first().click();
	await expect(page.locator('.reader-scroll')).toContainText('Contract signed.txt');
});

test('a draft opened again while it is being saved has what was written last', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await compose();
	await page.keyboard.type('again@example.com,');
	await page.getByPlaceholder('Subject').fill('Opened again at once');
	await body().click();
	await page.keyboard.type('First words');
	await page.keyboard.press('Escape');
	await expect(page.locator('.toast')).toContainText('Draft saved');
	await page.goto('/mail?folder=drafts');
	const row = page.locator('.list .row', { hasText: 'Opened again at once' });
	await row.click();
	await expect(body()).toContainText('First words');
	await page.route('**/api/mail/draft', async (r) => {
		await new Promise((done) => setTimeout(done, 1500));
		await r.continue();
	});
	await body().click();
	await page.keyboard.press('ControlOrMeta+End');
	await page.keyboard.type(' and the last');
	await page.keyboard.press('Escape');
	await expect(page.locator('.compose')).toHaveCount(0);
	await row.click();
	await expect(body()).toContainText('First words and the last');
	await expect(page.locator('.compose')).toHaveCount(1);
	// Its save is done, and the list may not know of it: the newest opens.
	await page.waitForResponse((r) => r.url().endsWith('/api/mail/draft'));
	await page.unrouteAll({ behavior: 'wait' });
	await body().click();
	await page.keyboard.press('ControlOrMeta+End');
	await page.keyboard.type(' of all');
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/mail/draft'));
	await page.keyboard.press('Escape');
	await saved;
	await row.click();
	await expect(body()).toContainText('First words and the last of all');
	await page.keyboard.press('Escape');
	await page.goto('/mail?folder=drafts');
	await expect(row).toHaveCount(1);
	await page.goto('/mail');
});
