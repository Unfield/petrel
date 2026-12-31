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

const shot = async (n: string) => process.env.SHOTS && (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/contacts-${n}.png` }));
const rows = () => page.locator('.list .row:not(.skeleton)');
const people = () => page.getByTestId('contacts-list');
const who = (name: string) => people().locator('li', { hasText: name });
const open = (name: string) => who(name).locator('.who-main').click();
const card = () => page.getByTestId('contact');
const field = (name: string) => card().getByRole('textbox', { name, exact: true });
const save = () => card().getByRole('button', { name: 'Save' }).click();
const group = (name: string) => page.getByRole('group', { name: 'Groups' }).getByRole('button', { name });

test('old links lead to the contacts beside the mail', async () => {
	await page.goto('/contacts');
	await page.waitForURL('**/mail?view=contacts');
	await expect(people()).toBeVisible();
	await shot('empty');
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	await page.keyboard.press('g');
	await page.keyboard.press('c');
	await expect(people()).toBeVisible();
});

test('a contact is added, with a group, and changed', async () => {
	await page.getByTestId('contact-add').click();
	await field('Name').fill('Mia Chen');
	await field('Email address').fill('Mia.Chen@northwind.test');
	await field('Phone').fill('+44 20 1234');
	await card().getByRole('textbox', { name: 'New group' }).fill('Design');
	await card().getByRole('textbox', { name: 'New group' }).press('Enter');
	await field('Notes').fill('Prefers mornings');
	await shot('form');
	await save();
	await expect(card().getByRole('heading', { name: 'Mia Chen' })).toBeVisible();
	await expect(page).toHaveURL(/person=mia\.chen/);
	await expect(who('Mia Chen')).toBeVisible();
	await expect(group('Design')).toBeVisible();
	// The mail with them is there.
	await expect(card().locator('.mails li', { hasText: 'Design crit' })).toBeVisible();
	await shot('person');
	await card().getByRole('button', { name: 'Edit' }).click();
	await field('Company').fill('Northwind');
	// Leaving asks, as there's something to lose.
	await page.getByTestId('contact-add').click();
	await page.getByTestId('ask').getByRole('button', { name: 'Keep editing' }).click();
	await expect(field('Company')).toHaveValue('Northwind');
	await save();
	await expect(card().locator('.hero')).toContainText('Northwind');
});

test('a file from Gmail is read, and what it is not', async () => {
	const file = page.getByTestId('contacts-file');
	await file.setInputFiles({ name: 'contacts.csv', mimeType: 'text/csv', buffer: Buffer.from('First Name,Last Name,E-mail 1 - Value,Labels\nAda,Lovelace,ada@engine.test,Engine\nCharles,Babbage,cb@engine.test,Engine\nÖrjan,Berg,orjan@berg.test,\n') });
	await expect(page.locator('.toast')).toContainText('Imported 3 contacts');
	await expect(people().locator('h3').first()).toHaveText('A');
	await expect(people().locator('h3', { hasText: /^O$/ })).toBeVisible();
	await file.setInputFiles({ name: 'x.csv', mimeType: 'text/csv', buffer: Buffer.from('nothing') });
	await expect(page.locator('.toast.error')).toContainText('No contacts found');
});

test('groups filter, are written to and renamed', async () => {
	await group('Engine').click();
	await expect(people().locator('li')).toHaveCount(2);
	await shot('group');
	await page.getByRole('button', { name: 'Rename group' }).click();
	const f = page.getByRole('textbox', { name: 'Rename group' });
	await f.fill('Machines');
	await f.press('Enter');
	await expect(group('Machines')).toHaveAttribute('aria-pressed', 'true');
	await expect(people().locator('li')).toHaveCount(2);
	await page.getByRole('button', { name: 'Write to Machines' }).click();
	await expect(page.locator('.compose')).toContainText('Ada Lovelace');
	await expect(page.locator('.compose')).toContainText('Charles Babbage');
	await page.locator('.compose').getByRole('button', { name: /discard/i }).click();
	await expect(page.locator('.compose')).toHaveCount(0);
	await group('All').click();
});

test('several are put in a group and removed, and come back', async () => {
	await who('Ada Lovelace').getByRole('checkbox').click();
	await who('Örjan Berg').getByRole('checkbox').click({ modifiers: ['Shift'] });
	const n = await people().locator('[aria-checked=true]').count();
	expect(n).toBeGreaterThanOrEqual(4);
	await shot('picked');
	await page.getByRole('button', { name: 'Group', exact: true }).click();
	await page.locator('.pop').getByRole('textbox', { name: 'New group' }).fill('Everyone');
	await page.locator('.pop').getByRole('textbox', { name: 'New group' }).press('Enter');
	await expect(group('Everyone')).toContainText(String(n));
	await page.keyboard.press('#');
	await expect(who('Ada Lovelace')).toHaveCount(0);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(who('Ada Lovelace')).toBeVisible();
	await open('Charles Babbage');
	await page.keyboard.press('Delete');
	await expect(who('Charles Babbage')).toHaveCount(0);
	// Closing the page doesn't bring them back, also when the new page is
	// told of them once more, by a list read before they were gone.
	const old = await (await page.request.get('/api/contacts/list?q=')).text();
	expect(old).toContain('Charles Babbage');
	let early = true;
	await page.route('**/api/contacts/list?q=', (r) => (early ? ((early = false), r.fulfill({ contentType: 'application/json', body: old })) : r.continue()));
	await page.reload();
	await expect(who('Ada Lovelace')).toBeVisible();
	await expect(who('Charles Babbage')).toHaveCount(0);
	expect(early).toBe(false);
	await page.unroute('**/api/contacts/list?q=');
});

test('search, keys and the way to a message and back', async () => {
	await page.keyboard.press('/');
	await page.keyboard.type('mia');
	await expect(people().locator('li')).toHaveCount(1);
	await page.keyboard.press('Enter');
	await expect(card().getByRole('heading', { name: 'Mia Chen' })).toBeVisible();
	await card().locator('.mails button', { hasText: 'Design crit' }).click();
	await expect(page.locator('.reader-pane')).toContainText('Design crit tomorrow');
	await page.goBack();
	await expect(card().getByRole('heading', { name: 'Mia Chen' })).toBeVisible();
	await page.getByTestId('contacts-search').fill('');
	await page.getByTestId('contacts-search').blur();
	const at = page.url();
	await page.keyboard.press('j');
	await expect.poll(() => page.url()).not.toBe(at);
	await card().getByRole('button', { name: 'Email', exact: true }).click();
	await expect(page.locator('.compose')).toBeVisible();
	await page.locator('.compose').getByRole('button', { name: /discard/i }).click();
});

test('shortcuts for mail leave it alone among the files', async () => {
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	const n = await rows().count();
	await page.keyboard.press('j');
	await page.getByTestId('nav-files').click();
	await expect(page.getByTestId('files-grid')).toBeVisible();
	await page.keyboard.press('#');
	await page.keyboard.press('g');
	await page.keyboard.press('#');
	await expect(page.locator('.toast.show')).toHaveCount(0);
	await page.goBack();
	await expect(rows()).toHaveCount(n);
});

test('on a phone, one at a time', async () => {
	await page.setViewportSize({ width: 390, height: 800 });
	await page.goto('/mail?view=contacts');
	await expect(who('Mia Chen')).toBeVisible();
	await shot('390');
	await open('Mia Chen');
	await expect(people()).toHaveCount(0);
	await expect(card().locator('.mails li').first()).toBeVisible();
	await shot('390-person');
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await card().getByRole('button', { name: 'Edit' }).click();
	expect(await card().locator('form').evaluate((f) => f.scrollWidth - f.clientWidth)).toBeLessThanOrEqual(0);
	await shot('390-form');
	await page.keyboard.press('Escape');
	await card().getByRole('button', { name: 'Back' }).click();
	await expect(who('Mia Chen')).toBeVisible();
	await page.setViewportSize({ width: 1440, height: 860 });
	await page.emulateMedia({ colorScheme: 'dark' });
	await open('Mia Chen');
	await expect(card().locator('.mails li').first()).toBeVisible();
	await shot('dark');
});

test('fields on a phone are large enough that it does not zoom in', async () => {
	const phone = await (await page.context().browser()!.newContext({ locale: 'en-US', viewport: { width: 390, height: 800 }, hasTouch: true, isMobile: true, storageState: await page.context().storageState() })).newPage();
	const small = () => phone.evaluate(() => [...document.querySelectorAll<HTMLElement>('input:not([type=checkbox], [type=file], [type=color], [type=range]), textarea, select')].filter((x) => x.offsetParent && parseFloat(getComputedStyle(x).fontSize) < 16).map((x) => x.outerHTML.slice(0, 120)));
	await phone.goto('/mail?view=contacts');
	await phone.getByTestId('contact-add').click();
	await expect(phone.getByRole('textbox', { name: 'Name', exact: true })).toBeVisible();
	expect(await small()).toEqual([]);
	for (const view of ['contacts', 'files', 'calendar']) {
		await phone.goto('/mail?view=' + view);
		await expect(phone.locator('input[type=search]:visible').first()).toBeVisible();
		expect(await small()).toEqual([]);
	}
	await phone.context().close();
});

test('birthdays stand in the calendar', async () => {
	await page.setViewportSize({ width: 1440, height: 860 });
	await page.goto('/mail?view=contacts');
	const now = new Date();
	await page.getByTestId('contact-add').click();
	await field('Name').fill(`Bea ${tag}`);
	await field('Email address').fill(`bea-${tag}@example.com`);
	const born = page.getByTestId('contact-birthday');
	await born.getByLabel('Day').fill('31');
	await born.getByLabel('Month').selectOption('2');
	await save();
	await expect(card().getByRole('alert')).toContainText('no such birthday');
	await expect(field('Email address')).toHaveAttribute('aria-invalid', 'false');
	await born.getByLabel('Day').fill(String(now.getDate()));
	await born.getByLabel('Month').selectOption(String(now.getMonth() + 1));
	await born.getByLabel('Year (optional)').fill(String(now.getFullYear() - 30));
	await shot('birthday-form');
	await save();
	await expect(card()).toContainText(String(now.getFullYear() - 30));
	await shot('birthday');

	await page.goto('/mail?view=calendar');
	const cake = page.getByTestId('cal-birthday').filter({ hasText: `Bea ${tag} turns 30` });
	for (const key of ['w', 'm', 'a', 'd']) {
		await page.keyboard.press(key);
		await expect(cake.first()).toBeVisible();
		await shot(`birthday-${key}`);
	}
	await page.getByTestId('cal-birthdays').click();
	await expect(cake).toHaveCount(0);
	await page.getByTestId('cal-birthdays').click();
	await cake.first().click();
	await expect(card()).toContainText(`Bea ${tag}`);
});

test('several addresses for one person', async () => {
	await page.goto('/mail?view=contacts');
	await page.getByTestId('contact-add').click();
	await field('Name').fill(`Noor ${tag}`);
	await field('Email address').fill(`noor-${tag}@work.example`);
	await card().getByRole('button', { name: 'Add another address' }).click();
	await field('Another email address').fill('mia.chen@northwind.test');
	await save();
	await expect(card().getByRole('alert')).toContainText('already belongs to Mia Chen');
	await field('Another email address').fill(`Noor-${tag}@home.example`);
	await shot('addresses-form');
	await save();
	await expect(card().locator('.facts')).toContainText(`noor-${tag}@home.example`);
	await expect(people().locator('li', { hasText: `Noor ${tag}` })).toHaveCount(1);
	await shot('addresses');
	// Each leads to them, and each is written to.
	await page.goto(`/mail?view=contacts&person=noor-${tag}@home.example`);
	await expect(card().getByRole('heading', { name: `Noor ${tag}` })).toBeVisible();
	await expect(page).toHaveURL(new RegExp(`person=noor-${tag}(@|%40)work`));
	await card().getByRole('button', { name: `Write to noor-${tag}@home.example` }).click();
	await expect(page.locator('.compose')).toContainText(`Noor ${tag}`);
	await page.locator('.compose').getByRole('button', { name: /discard/i }).click();
	await page.getByTestId('contacts-search').fill(`noor-${tag}@home`);
	await expect(people().locator('li')).toHaveCount(1);
	await page.getByTestId('contacts-search').fill('');
	// The other one becomes the main one.
	await card().getByRole('button', { name: 'Edit' }).click();
	await card().getByRole('button', { name: 'Use as main address' }).click();
	await save();
	await expect(page).toHaveURL(new RegExp(`person=noor-${tag}(@|%40)home`));
	await expect(card().locator('.facts li').nth(1)).toContainText(`noor-${tag}@work.example`);
});

test('an address someone else has: the two are merged from the form', async () => {
	const other = `mira-${tag}@old.example`;
	await page.goto('/mail?view=contacts');
	const create = async (name: string, email: string, phone: string) => {
		await page.getByTestId('contact-add').click();
		await field('Name').fill(name);
		await field('Email address').fill(email);
		await field('Phone').first().fill(phone);
	};
	await create(`Mira ${tag}`, other, '+49 40 111');
	await save();
	const mira = people().locator('li', { hasText: `Mira ${tag}` });
	await expect(mira).toHaveCount(1);
	// Someone new with her address: what was typed is added to her.
	await create(`M. Vogel ${tag}`, other, '+49 40 222');
	await save();
	const merge = card().getByTestId('merge-with');
	await expect(merge).toHaveText(`Merge with Mira ${tag}`);
	await shot('merge-with');
	await merge.click();
	await expect(card().getByRole('heading', { name: `Mira ${tag}` })).toBeVisible();
	await expect(card()).toContainText('+49 40 111');
	await expect(card()).toContainText('+49 40 222');
	await expect(people().locator('li', { hasText: `M. Vogel ${tag}` })).toHaveCount(0);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(card()).not.toContainText('+49 40 222');
	// Two that are there already.
	await create(`Vogel ${tag}`, `vogel-${tag}@new.example`, '+49 40 333');
	await save();
	await expect(card().getByRole('heading', { name: `Vogel ${tag}` })).toBeVisible();
	await card().getByRole('button', { name: 'Edit' }).click();
	await card().getByRole('button', { name: 'Add another address' }).click();
	await field('Another email address').fill(other);
	await save();
	await merge.click();
	await expect(card().getByRole('heading', { name: `Vogel ${tag}` })).toBeVisible();
	for (const x of [`vogel-${tag}@new.example`, other, '+49 40 333', '+49 40 111']) await expect(card()).toContainText(x);
	await expect(mira).toHaveCount(0);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(mira).toHaveCount(1);
	await expect(people().locator('li', { hasText: `Vogel ${tag}` })).toHaveCount(1);
});

test('duplicates are merged, kept apart, and come back', async () => {
	const file = page.getByTestId('contacts-file');
	await file.setInputFiles({ name: 'c.csv', mimeType: 'text/csv', buffer: Buffer.from(`Name,E-mail 1 - Value,Phone 1 - Value,Notes,Labels\nEmil ${tag},emil-${tag}@a.example,+49 30 1234567,Likes tea,Tea\n"${tag}, Emil",emil-${tag}@b.example,0170 999,,Jazz\n`) });
	await expect(page.locator('.toast')).toContainText('Imported 2');
	await page.getByRole('button', { name: 'More', exact: true }).last().click();
	await page.getByTestId('contacts-duplicates').click();
	const pair = page.getByTestId('duplicates').locator('.dupe', { hasText: `emil-${tag}@a.example` });
	await expect(pair).toContainText(`emil-${tag}@b.example`);
	await shot('duplicates');
	await pair.getByRole('button', { name: 'Merge' }).click();
	await expect(pair).toHaveCount(0);
	const mine = people().locator('li', { hasText: `emil-${tag}@` });
	await expect(mine).toHaveCount(1);
	await mine.locator('.who-main').click();
	for (const x of [`emil-${tag}@a.example`, `emil-${tag}@b.example`, '+49 30 1234567', '0170 999', 'Likes tea', 'Tea', 'Jazz']) await expect(card()).toContainText(x);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(mine).toHaveCount(2);
	await page.getByRole('button', { name: 'More', exact: true }).last().click();
	await page.getByTestId('contacts-duplicates').click();
	await pair.getByRole('button', { name: 'Not the same person' }).click();
	await expect(pair).toHaveCount(0);
	// By hand it still goes.
	for (const i of [0, 1]) await mine.nth(i).getByRole('checkbox').click();
	await page.getByRole('button', { name: 'Merge', exact: true }).click();
	await expect(mine).toHaveCount(1);
});

test('numbers, job, address and website', async () => {
	await page.setViewportSize({ width: 1280, height: 1000 });
	await page.goto('/mail?view=contacts');
	await page.getByTestId('contact-add').click();
	await field('Name').fill(`Ida ${tag}`);
	await field('Email address').fill(`ida-${tag}@work.example`);
	await card().getByLabel('Phone', { exact: true }).fill('+49 40 1111');
	await card().getByRole('button', { name: 'Add another number' }).click();
	await field('Another phone number').fill('+49 170 2222');
	await field('Company').fill('Harbor Works');
	await field('Job title').fill('Architect');
	await card().getByLabel('Address', { exact: true }).fill('Hafenstraße 12\n20457 Hamburg');
	await field('Website').fill('harbor.example/ida');
	await shot('details-form');
	await save();
	await expect(card().locator('.hero')).toContainText('Architect · Harbor Works');
	const facts = card().locator('.facts');
	await expect(facts.locator('a[href^="tel:"]')).toHaveText(['+49 40 1111', '+49 170 2222']);
	await expect(facts.getByRole('link', { name: 'Map' })).toHaveAttribute('href', /query=Hafenstra%C3%9Fe%2012%2C%2020457%20Hamburg$/);
	await expect(facts.getByRole('link', { name: 'harbor.example/ida' })).toHaveAttribute('href', 'https://harbor.example/ida');
	await shot('details');
	await page.setViewportSize({ width: 390, height: 844 });
	await expect(people()).toHaveCount(0); // one at a time
	await expect.poll(() => card().evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
	await shot('details-phone');
	await page.setViewportSize({ width: 1280, height: 860 });
	for (const q of ['architect', '2222', '20457']) {
		await page.getByTestId('contacts-search').fill(q);
		await expect(people().locator('li', { hasText: `Ida ${tag}` })).toHaveCount(1);
	}
	await page.getByTestId('contacts-search').fill('');
	// Taken away again.
	await card().getByRole('button', { name: 'Edit' }).click();
	await card().getByRole('button', { name: 'Remove number' }).click();
	await field('Website').fill('');
	await save();
	await expect(facts.locator('a[href^="tel:"]')).toHaveCount(1);
	await expect(facts.locator('a[target]')).toHaveCount(1);
});

test('selected like mail, with a menu, and edited on a double click', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail?view=contacts');
	const li = () => people().locator('li');
	const picked = () => people().locator('li.checked');
	const menu = page.getByTestId('contact-menu');
	await expect(li().nth(3)).toBeVisible();
	const all = await li().getByRole('checkbox').count();
	await page.keyboard.press('ControlOrMeta+a');
	await expect(picked()).toHaveCount(all);
	await page.keyboard.press('Escape');
	await expect(picked()).toHaveCount(0);
	// From the open one, with the mouse and with the keyboard.
	await li().nth(0).locator('.who-main').click();
	await li().nth(2).locator('.who-main').click({ modifiers: ['Shift'] });
	await expect(picked()).toHaveCount(3);
	// The menu is for all of them.
	await li().nth(1).click({ button: 'right' });
	await expect(menu.getByRole('menuitem')).toHaveText(['Write', 'Remove']);
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await expect(picked()).toHaveCount(3);
	await page.keyboard.press('Escape');
	await expect(picked()).toHaveCount(0);
	await page.keyboard.press('Shift+ArrowDown');
	await expect(picked()).toHaveCount(2);
	await page.keyboard.press('Escape');
	await li().nth(1).click({ button: 'right' });
	await expect(menu.getByRole('menuitem')).toHaveText(['Write', 'Edit', 'Remove']);
	await shot('menu');
	const name = (await li().nth(1).locator('b').textContent())!;
	await menu.getByRole('menuitem', { name: 'Edit' }).click();
	await expect(field('Name')).toHaveValue(name);
	await page.keyboard.press('Escape');
	await expect(field('Name')).toHaveCount(0);
	await li().nth(1).locator('.who-main').dblclick();
	await expect(field('Name')).toHaveValue(name);
	await page.keyboard.press('Escape');
	await expect(field('Name')).toHaveCount(0);
	// After Enter in the search, keys are shortcuts again.
	await page.keyboard.press('/');
	await page.keyboard.type(name);
	await page.keyboard.press('Enter');
	await page.keyboard.press('x');
	await expect(picked()).toHaveCount(1);
	await expect(page.getByTestId('contacts-search')).toHaveValue(name);
	await page.keyboard.press('Escape');
	await page.getByTestId('contacts-search').fill('');
});

test('a contact is there before the server has answered, and not lost if it fails', async () => {
	await page.goto('/mail?view=contacts');
	await expect(people().locator('li').first()).toBeVisible();
	const waiting: ((ok: boolean) => void)[] = [];
	await page.route('**/api/contacts/list', async (route) => {
		if (route.request().method() !== 'POST') return route.continue();
		if (await new Promise<boolean>((done) => waiting.push(done))) await route.continue();
		else await route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ message: 'Not today' }) });
	});
	await page.getByTestId('contact-add').click();
	await field('Name').fill(`Quinn ${tag}`);
	await field('Email address').fill(`quinn.${tag}@office.test`);
	await field('Notes').fill('Met in Oslo');
	await save();
	await expect(card().getByRole('heading', { name: `Quinn ${tag}` })).toBeVisible();
	await expect(who(`Quinn ${tag}`)).toHaveCount(1);
	await expect.poll(() => waiting.length).toBe(1);
	waiting[0](false);
	// The form again, with all that was typed.
	await expect(field('Notes')).toHaveValue('Met in Oslo');
	await expect(card()).toContainText('Not today');
	await expect(who(`Quinn ${tag}`)).toHaveCount(0);
	await save();
	await expect.poll(() => waiting.length).toBe(2);
	waiting[1](true);
	await expect(who(`Quinn ${tag}`)).toHaveCount(1);
	await page.unrouteAll({ behavior: 'wait' });
	await page.reload();
	await expect(who(`Quinn ${tag}`)).toHaveCount(1);
	await expect(card()).toContainText('Met in Oslo');
});

test('a group has its new name at once, and the old one if that fails', async () => {
	await page.goto('/mail?view=contacts');
	await page.getByTestId('contact-add').click();
	await field('Name').fill(`Rue ${tag}`);
	await field('Email address').fill(`rue.${tag}@office.test`);
	await save();
	await who(`Rue ${tag}`).getByRole('checkbox').click();
	await page.getByRole('button', { name: 'Group', exact: true }).click();
	const waiting: (() => void)[] = [];
	const held = async (route: import('@playwright/test').Route) => {
		await new Promise<void>((done) => waiting.push(done));
		if (route.request().url().endsWith('/group')) await route.fulfill({ status: 400, json: { message: 'Not today' } });
		else await route.continue();
	};
	await page.route('**/api/contacts/change', held);
	await page.route('**/api/contacts/group', held);
	await page.locator('.pop').getByRole('textbox', { name: 'New group' }).fill(`Crew ${tag}`);
	await page.locator('.pop').getByRole('textbox', { name: 'New group' }).press('Enter');
	await expect(group(`Crew ${tag}`)).toContainText('1');
	await expect.poll(() => waiting.length).toBe(1);
	waiting[0]();
	await group(`Crew ${tag}`).click();
	await page.getByRole('button', { name: 'Rename group' }).click();
	const f = page.getByRole('textbox', { name: 'Rename group' });
	await f.fill(`Band ${tag}`);
	await f.press('Enter');
	await expect(group(`Band ${tag}`)).toHaveAttribute('aria-pressed', 'true');
	await expect.poll(() => waiting.length).toBe(2);
	waiting[1]();
	await expect(group(`Crew ${tag}`)).toHaveAttribute('aria-pressed', 'true');
	await expect(group(`Band ${tag}`)).toHaveCount(0);
	await page.unrouteAll({ behavior: 'wait' });
});
