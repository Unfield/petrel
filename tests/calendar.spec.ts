import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { dayOff, holidaysOn, type HolidayRegion } from '../src/lib/mail/holidays';

// Needs `go run ./cmd/devmail`: PETREL_DEVMAIL=1 npm run test:e2e
test.skip(!process.env.PETREL_DEVMAIL, 'needs cmd/devmail');
test.describe.configure({ mode: 'default' });
let page: Page;
const tag = randomUUID().slice(0, 4);

test.beforeAll(async ({ browser }) => {
	test.setTimeout(30_000);
	page = await (await browser.newContext({ locale: 'en-US', viewport: { width: 1280, height: 860 } })).newPage();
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
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Connect', exact: true }).click();
	await expect(page.getByRole('button', { name: /disconnect|remove/i }).first()).toBeVisible();
	await page.goto('/mail?view=calendar');
	await expect(cols()).toHaveCount(7);
	await expect(page.locator('.cal-item')).toHaveCount(2);
});

const shot = async (n: string) => process.env.SHOTS && (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/cal-${n}.png` }));
const cols = () => page.locator('.tgrid .col');
const ev = (title: string) => page.locator('.ev', { hasText: title });
const peek = () => page.getByTestId('event-peek');
const dialog = () => page.locator('.ev-dialog:not(.ask)');
const scope = (name: string) => page.getByTestId('series-scope').getByRole('button', { name });
const press = async (k: string) => {
	await expect(page.locator('.cal-head .spinner')).toBeHidden(); // loaded, and listening
	await page.keyboard.press(k);
};
const HOUR = 48;

/** Draws an event on a day of the shown week, 9:00 being hour 9. */
async function draw(day: number, from: number, to: number) {
	const b = (await cols().nth(day).boundingBox())!;
	await page.mouse.move(b.x + 20, b.y + from * HOUR + 2);
	await page.mouse.down();
	await page.mouse.move(b.x + 20, b.y + (from + 0.5) * HOUR, { steps: 3 });
	await page.mouse.move(b.x + 20, b.y + to * HOUR - 2, { steps: 3 });
	await page.mouse.up();
}
async function drag(title: string, dx: number, dy: number) {
	const b = (await ev(title).first().boundingBox())!;
	const w = (await cols().first().boundingBox())!.width;
	await page.mouse.move(b.x + 15, b.y + 12);
	await page.mouse.down();
	await page.mouse.move(b.x + 15 + dx * w, b.y + 12 + dy * HOUR, { steps: 5 });
	await page.mouse.up();
}
/** Which day columns show it. */
const where = async (title: string) => {
	const out: number[] = [];
	for (let i = 0; i < (await cols().count()); i++) if (await cols().nth(i).locator('.ev', { hasText: title }).count()) out.push(i);
	return out.join();
};

test('an event is drawn, looked at, moved, and moved back', async () => {
	const t = `Plan ${tag}`;
	await press('j'); // next week, whatever today is
	await draw(2, 9, 10.5);
	await expect(dialog().getByLabel('Start time')).toHaveValue('09:00');
	await expect(dialog().getByLabel('End time')).toHaveValue('10:30');
	// The end follows the start.
	await dialog().getByLabel('Start time').fill('10:00');
	await expect(dialog().getByLabel('End time')).toHaveValue('11:30');
	await dialog().getByPlaceholder('Add a title').or(dialog().locator('.ev-title')).first().fill(t);
	await dialog().getByPlaceholder('Location').fill('Room 4, https://maps.example.com/x');
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(ev(t)).toBeVisible();
	await ev(t).click();
	await expect(peek()).toContainText('10:00 AM – 11:30 AM');
	expect(await peek().locator('.clock').evaluate((e) => e.getClientRects().length), 'the time on one line').toBe(1);
	await expect(peek().getByRole('link', { name: 'https://maps.example.com/x' })).toBeVisible();
	await shot('peek');
	await page.keyboard.press('Escape');
	await expect(peek()).toBeHidden();

	await drag(t, 1, 2);
	await expect.poll(() => where(t)).toBe('3');
	await expect(ev(t)).toContainText('12:00 PM');
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect.poll(() => where(t)).toBe('2');
	await expect(ev(t)).toContainText('10:00 AM');
	await page.reload();
	await expect(ev(t)).toContainText('10:00 AM');
});

test('unsaved changes are asked about', async () => {
	await draw(4, 13, 14);
	await dialog().locator('.ev-title').fill('Half done');
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('ask')).toContainText('Discard your changes?');
	await shot('ask');
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('ask')).toHaveCount(0);
	await expect(dialog()).toBeVisible();
	await page.keyboard.press('Escape');
	await page.getByTestId('ask').getByRole('button', { name: 'Discard' }).click();
	await expect(dialog()).toBeHidden();
});

test('one of a series is changed and deleted on its own', async () => {
	const t = `Daily ${tag}`;
	await draw(1, 14, 15);
	await dialog().locator('.ev-title').fill(t);
	await dialog().getByLabel('Repeat').selectOption('daily');
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect.poll(() => where(t)).toBe('1,2,3,4,5,6');

	await cols().nth(2).locator('.ev', { hasText: t }).click();
	await page.keyboard.press('e');
	await dialog().locator('.ev-title').fill(`Other ${tag}`);
	await dialog().getByRole('button', { name: 'Save' }).click();
	await shot('scope');
	await scope('Only this event').click();
	await expect.poll(() => where(`Other ${tag}`)).toBe('2');
	await expect.poll(() => where(t)).toBe('1,3,4,5,6');

	await cols().nth(3).locator('.ev', { hasText: t }).click();
	await page.keyboard.press('Delete');
	await scope('Only this event').click();
	await expect.poll(() => where(t)).toBe('1,4,5,6');
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect.poll(() => where(t)).toBe('1,3,4,5,6');

	await cols().nth(5).locator('.ev', { hasText: t }).click();
	await peek().getByTestId('peek-delete').click();
	await scope('This and all following').click();
	await expect.poll(() => where(t)).toBe('1,3,4');
	// Leaving right away still deletes it.
	await page.reload();
	await expect.poll(() => where(t)).toBe('1,3,4');
	await shot('week');

	// The whole series, an hour later, and back.
	await drag(t, 0, 1);
	await scope('All events').click();
	await expect(cols().nth(4).locator('.ev', { hasText: t })).toContainText('3:00 PM');
	await expect.poll(() => where(t)).toBe('1,3,4');
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(cols().nth(4).locator('.ev', { hasText: t })).toContainText('2:00 PM');
	await expect.poll(() => where(`Other ${tag}`)).toBe('2');
	// From one on, by dragging, and back.
	const b = cols().nth(3).locator('.ev', { hasText: t });
	const box = (await b.boundingBox())!;
	await page.mouse.move(box.x + 15, box.y + 12);
	await page.mouse.down();
	await page.mouse.move(box.x + 15, box.y + 12 + 2 * HOUR, { steps: 5 });
	await page.mouse.up();
	await scope('This and all following').click();
	await expect(cols().nth(4).locator('.ev', { hasText: t })).toContainText('4:00 PM');
	await expect(cols().nth(1).locator('.ev', { hasText: t })).toContainText('2:00 PM');
	await expect.poll(() => where(t)).toBe('1,3,4');
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(cols().nth(4).locator('.ev', { hasText: t })).toContainText('2:00 PM');
	await expect.poll(() => where(t)).toBe('1,3,4');
});

test('the month: dragging to another day, the small month, views that stay', async () => {
	const t = `Plan ${tag}`;
	await press('m');
	const chip = page.locator('.chip-ev', { hasText: t });
	const day = page.locator('.mday', { has: chip });
	const from = Number(await day.getAttribute('data-day'));
	const cells = page.locator('.mday');
	const all = await cells.evaluateAll((l) => l.map((x) => Number((x as HTMLElement).dataset.day)));
	const to = cells.nth(all.indexOf(from) + (all.indexOf(from) > 34 ? -7 : 7));
	const target = await to.getAttribute('data-day');
	await chip.hover();
	await page.mouse.down();
	const b = (await to.boundingBox())!;
	await page.mouse.move(b.x + 40, b.y + 40, { steps: 6 });
	await page.mouse.up();
	await expect(day).toHaveAttribute('data-day', target!);
	await shot('month');
	await page.reload();
	await expect(page.locator('.month')).toBeVisible();
	await press('x');
	await expect(cols()).toHaveCount(5);
	await press('d');
	await expect(cols()).toHaveCount(1);
	await page.getByTestId('mini-month').getByRole('button', { name: /\b15, / }).click();
	await expect(page.locator('.cal-head h2')).toContainText('15');
	await shot('day');
	await press('w');
	await press('t');
	await expect(page.locator('.now')).toBeVisible();
	await page.keyboard.press('?');
	await expect(page.getByText('Work week').last()).toBeVisible();
	await shot('help');
	await page.keyboard.press('Escape');
});

test('the bar above the calendar stays in one row', async () => {
	for (const [width, rows] of [[1500, 1], [1280, 1], [1070, 1], [1000, 1], [760, 1], [390, 2]]) {
		await page.setViewportSize({ width, height: 860 });
		for (const v of ['d', 'w']) {
			await press(v);
			// The title is a row of its own on a phone.
			await expect.poll(async () => (await page.locator('.cal-head').boundingBox())!.height, { message: `${width} ${v}` }).toBeLessThan(rows * 60);
			expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
		}
		await shot(`bar-${width}`);
	}
});

test('on a phone the bar takes two rows, and the search opens over the title', async () => {
	const ctx = await page.context().browser()!.newContext({ locale: 'de-DE', viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true, storageState: await page.context().storageState() });
	const phone = await ctx.newPage();
	await phone.goto('/mail?view=calendar');
	const head = phone.locator('.cal-head');
	const h = async () => (await head.boundingBox())!.height;
	for (const v of ['day', 'week', 'month']) {
		await head.locator('select').selectOption(v);
		await expect.poll(h, { message: v }).toBeLessThan(112);
		const title = head.locator('h2');
		expect(await title.evaluate((e) => e.scrollWidth - e.clientWidth), `${v} is cut off`).toBeLessThanOrEqual(0);
	}
	// The week's number stands beside the day's, not on it.
	const touching = await phone.locator('.mday').first().evaluate((c) => c.querySelector('.wk')!.getBoundingClientRect().left - c.querySelector('.dnum')!.getBoundingClientRect().right);
	expect(touching).toBeGreaterThanOrEqual(0);
	await head.locator('.cal-search').tap();
	await expect(phone.getByTestId('cal-search')).toBeFocused();
	await expect(head.locator('h2')).toBeHidden();
	expect(await h()).toBeLessThan(112);
	expect((await head.locator('.cal-search').boundingBox())!.width).toBeGreaterThan(300);
	if (process.env.SHOTS) await phone.screenshot({ path: `${process.env.SHOTS}/cal-phone-search.png` });
	await phone.getByTestId('cal-search').blur();
	await expect(head.locator('h2')).toBeVisible();
	await ctx.close();
});

test('on a phone the event comes up from below', async () => {
	await page.setViewportSize({ width: 390, height: 800 });
	await press('a');
	await page.locator('.aev', { hasText: tag }).first().click();
	await expect(peek()).toBeVisible();
	await shot('phone');
});

test('a repetition of one’s own: every two weeks on two days, so many times', async () => {
	const t = `Sync ${tag}`;
	await page.goto('/mail?view=calendar');
	await press('w');
	await expect(cols()).toHaveCount(7);
	await draw(2, 16, 17);
	await expect(dialog().locator('.ev-title')).toBeFocused();
	await dialog().locator('.ev-title').fill(t);
	const rule = dialog().getByTestId('ev-rule');
	await dialog().locator('select').first().selectOption({ label: 'Custom …' });
	await rule.getByLabel('Every').fill('2');
	await rule.getByRole('button', { name: 'Thursday' }).click();
	await rule.getByLabel('End of the repetition').selectOption({ label: 'Ends after' });
	await rule.getByRole('spinbutton', { name: 'Ends after' }).fill('3');
	await expect(rule.locator('p')).toHaveText('Every 2 weeks on Tue, Thu, 3 times');
	await shot('rule');
	// On a phone a message, such as a reminder, stays clear of the buttons.
	await page.setViewportSize({ width: 390, height: 800 });
	const [note, save] = await page.evaluate(() => {
		const t = document.querySelector('.toast')!, was = t.className;
		t.classList.add('show');
		const r = [t.getBoundingClientRect().bottom, [...document.querySelectorAll('.ev-dialog button')].at(-1)!.getBoundingClientRect().top];
		t.className = was;
		return r;
	});
	expect(note).toBeLessThan(save);
	await page.setViewportSize({ width: 1280, height: 860 });
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect.poll(() => where(t)).toBe('2,4');
	await press('j');
	await expect.poll(() => where(t)).toBe('');
	await press('j');
	await expect.poll(() => where(t)).toBe('2');
	await ev(t).first().click();
	await expect(peek()).toContainText('Every 2 weeks on Tue, Thu, 3 times');
	// Changed for the series: Monday and Friday, every week, without an end.
	await page.keyboard.press('e');
	for (const d of ['Monday', 'Friday', 'Tuesday', 'Thursday']) await rule.getByRole('button', { name: d }).click();
	await rule.getByLabel('Every').fill('1');
	await rule.getByLabel('End of the repetition').selectOption({ label: 'Never ends' });
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(page.getByTestId('series-scope').getByRole('button', { name: 'Only this event' })).toHaveCount(0); // another rule isn't for one
	await scope('All events').click();
	await expect.poll(() => where(t)).toBe('1,5');
	await press('k');
	await expect.poll(() => where(t)).toBe('1,5');
});

test('the last Friday of the month', async () => {
	await press('c');
	await dialog().getByLabel('Starts').fill('2027-03-26');
	await dialog().locator('select').first().selectOption('monthly');
	await dialog().locator('select').first().selectOption({ label: 'Custom …' });
	const when = dialog().getByLabel('On which day');
	await expect(when.locator('option')).toHaveText(['on day 26', 'on the fourth Friday', 'on the last Friday']);
	await when.selectOption({ label: 'on the last Friday' });
	const said = dialog().getByTestId('ev-rule').locator('p');
	await expect(said).toHaveText('Every month on the last Friday');
	// Another day is another such day.
	await dialog().getByLabel('Starts').fill('2027-03-09');
	await expect(said).toHaveText('Every month on the second Tuesday');
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('ask').getByRole('button', { name: 'Discard' })).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(dialog()).toHaveCount(0);
});

test('week numbers where the week begins on Monday', async ({ browser }) => {
	const german = await (await browser.newContext({ locale: 'de-DE', viewport: { width: 1280, height: 860 }, storageState: await page.context().storageState() })).newPage();
	await german.goto('/mail?view=calendar');
	await expect(german.locator('.week-no')).toHaveText(/^Woche \d+$/);
	await german.locator('.view-pick').selectOption('month');
	await expect(german.locator('.wk')).toHaveCount(6);
	await expect(german.locator('.wk').first()).toHaveText(/^KW \d+$/);
	if (process.env.SHOTS) await german.screenshot({ path: `${process.env.SHOTS}/cal-weeks.png` });
	await german.context().close();
});

test('calendars are added, coloured, renamed, shown alone and deleted', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/mail?view=calendar');
	const items = page.locator('.sidebar .cal-item, nav .cal-item, .cal-item');
	const row = (name: string) => page.locator('.folder-row', { has: page.locator('.cal-item', { hasText: name }) });
	const pick = async (name: string, what: string) => {
		await row(name).hover();
		await row(name).getByRole('button', { name: 'More' }).click();
		await page.locator('.fmenu .pop').getByRole(what.startsWith('Color') ? 'button' : 'menuitem', { name: what }).click();
	};
	await expect(row('Personal')).toBeVisible();
	const colorOf = (name: string) => row(name).locator('.cbox').getAttribute('style');
	const before = [await colorOf('Personal'), await colorOf('Team')];
	await page.getByRole('button', { name: 'Add calendar' }).click();
	await page.getByRole('menuitem', { name: 'New calendar' }).click();
	await page.getByRole('textbox', { name: 'Calendar name' }).fill('Choir');
	await page.getByRole('textbox', { name: 'Calendar name' }).press('Enter');
	await expect(row('Choir')).toBeVisible();
	// The others keep their colours, and the new one has another.
	expect([await colorOf('Personal'), await colorOf('Team')]).toEqual(before);
	expect(before).not.toContain(await colorOf('Choir'));
	await row('Choir').hover();
	await row('Choir').getByRole('button', { name: 'More' }).click();
	await expect(page.locator('.fmenu .pop').getByRole('menuitem', { name: 'Delete' })).toBeInViewport({ ratio: 1 });
	if (process.env.SHOTS) await page.waitForTimeout(250);
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/cal-manage.png` });
	await page.keyboard.press('Escape');
	await page.locator('.cal-head h2').click();
	// An event in it has its colour, also after the page is opened again.
	const cals = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string; name: string }[];
	const choir = cals.find((c) => c.name === 'Choir')!;
	const at = new Date();
	at.setHours(12, 0, 0, 0);
	const res = await page.request.post('/api/cal/event', { data: { calendar: choir.id, title: 'Rehearsal', start: at, end: new Date(+at + 3600e3) } });
	expect(res.ok(), await res.text()).toBe(true);
	await page.reload();
	await page.keyboard.press('w');
	const ev = page.locator('.ev', { hasText: 'Rehearsal' });
	await expect(ev).toBeVisible();
	await pick('Choir', 'Color #e03131');
	await expect(ev).toHaveAttribute('style', /#e03131/);
	await page.reload();
	await expect(ev).toHaveAttribute('style', /#e03131/);
	// The colour is on the server, for other apps too.
	const kept = (await (await page.request.get('/api/cal/calendars')).json()) as { name: string; color: string; kept?: boolean }[];
	expect(kept.find((c) => c.name === 'Choir')).toMatchObject({ color: '#e03131', kept: true });
	await pick('Choir', 'Rename');
	await page.getByRole('textbox', { name: 'Calendar name' }).fill('Band');
	await page.getByRole('textbox', { name: 'Calendar name' }).press('Enter');
	await expect(row('Band')).toBeVisible();
	await expect(row('Choir')).toHaveCount(0);
	await pick('Personal', 'Show only this one');
	await expect(ev).toHaveCount(0);
	await pick('Personal', 'Show all');
	await expect(ev).toBeVisible();
	await pick('Band', 'Delete');
	await page.getByTestId('ask').getByRole('button', { name: 'Delete' }).click();
	await expect(row('Band')).toHaveCount(0);
	await expect(ev).toHaveCount(0);
	await expect(items.first()).toBeVisible();
});

test('calendars change at once, and go back if they can’t', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	const x = `Swim ${tag}`, y = `Dive ${tag}`;
	const row = (name: string) => page.locator('.folder-row', { has: page.locator('.cal-item', { hasText: name }) });
	const pick = async (name: string, what: string) => {
		await row(name).hover();
		await row(name).getByRole('button', { name: 'More' }).click();
		await page.locator('.fmenu .pop').getByRole(what.startsWith('Color') ? 'button' : 'menuitem', { name: what }).click();
	};
	const field = page.getByRole('textbox', { name: 'Calendar name' });
	const type = async (name: string) => {
		await field.fill(name);
		await field.press('Enter');
	};
	const toast = page.locator('.toast.show:not(.news)');
	const quick = { timeout: 700 };
	let release = () => {};
	let held = Promise.resolve();
	const hold = () => (held = new Promise<void>((done) => (release = done)));
	let refuse = false;
	await page.route(/\/api\/cal\/(calendars|feeds)$/, async (route) => {
		if (route.request().method() !== 'POST') return route.continue();
		await held;
		if (refuse) return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ message: 'Not today' }) });
		await route.continue();
	});
	await page.goto('/mail?view=calendar');
	await expect(row('Personal')).toBeVisible();
	await page.keyboard.press('w');
	// Made: there at once, for use once the server has it.
	hold();
	await page.getByRole('button', { name: 'Add calendar' }).click();
	await page.getByRole('menuitem', { name: 'New calendar' }).click();
	await type(x);
	await expect(row(x)).toBeVisible(quick);
	await expect(row(x).locator('.cal-item')).toBeDisabled();
	const color = await row(x).locator('.cbox').getAttribute('style');
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/cal-making.png` });
	release();
	await expect(row(x).locator('.cal-item')).toBeEnabled();
	await expect(row(x)).toHaveCount(1);
	expect(await row(x).locator('.cbox').getAttribute('style')).toBe(color);
	const cals = async () => (await (await page.request.get('/api/cal/calendars')).json()) as { id: string; name: string; color: string }[];
	const id = (await cals()).find((c) => c.name === x)!.id;
	const at = new Date();
	at.setHours(12, 0, 0, 0);
	const res = await page.request.post('/api/cal/event', { data: { calendar: id, title: `Laps ${tag}`, start: at, end: new Date(+at + 3600e3) } });
	expect(res.ok(), await res.text()).toBe(true);
	await page.reload();
	await page.keyboard.press('w');
	const ev = page.locator('.ev', { hasText: `Laps ${tag}` });
	await expect(ev).toBeVisible();
	const was = (await ev.getAttribute('style'))!.match(/#\w{6}/)![0];
	// Another colour and name: its events have them at once too.
	hold();
	await pick(x, 'Color #e03131');
	await expect(ev).toHaveAttribute('style', /#e03131/, quick);
	await pick(x, 'Rename');
	await type(y);
	await expect(row(y)).toBeVisible(quick);
	release();
	await expect.poll(async () => (await cals()).find((c) => c.id === id)).toMatchObject({ name: y, color: '#e03131' });
	expect(was).not.toBe('#e03131');
	await expect(row(y)).toBeVisible();
	// Refused: all is as it was, and what was typed is still there.
	refuse = true;
	await pick(y, `Color ${was}`);
	await expect(toast).toContainText('Not today');
	await expect(ev).toHaveAttribute('style', /#e03131/);
	await expect(row(y).locator('.cbox')).toHaveAttribute('style', /#e03131/);
	await pick(y, 'Rename');
	await type('Never');
	await expect(field).toHaveValue('Never');
	await field.press('Escape');
	await expect(row(y)).toBeVisible();
	const drop = async () => {
		await pick(y, 'Delete');
		await page.getByTestId('ask').getByRole('button', { name: 'Delete' }).click();
	};
	hold();
	await drop();
	await expect(row(y)).toHaveCount(0, quick);
	await expect(ev).toHaveCount(0, quick);
	release();
	await expect(row(y)).toBeVisible();
	await expect(ev).toBeVisible();
	refuse = false;
	await drop();
	await expect(toast).toContainText('deleted');
	await expect(row(y)).toHaveCount(0);
	await expect(ev).toHaveCount(0);
	expect((await cals()).some((c) => c.id === id)).toBe(false);
	await page.unroute(/\/api\/cal\/(calendars|feeds)$/);
});

test('a calendar is subscribed to by its address, only read, and left', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item', { hasText: 'Personal' })).toBeVisible();
	await page.keyboard.press('w');
	await page.getByRole('button', { name: 'Add calendar' }).click();
	await page.getByRole('menuitem', { name: 'Subscribe by address' }).click();
	const field = page.getByRole('textbox', { name: 'Calendar address' });
	await field.fill('http://127.0.0.1:1180/nothing-here');
	await field.press('Enter');
	await expect(page.locator('.toast')).toContainText('no calendar at this address');
	await expect(field).toBeEnabled();
	await field.fill('http://127.0.0.1:1180/matches.ics');
	await field.press('Enter');
	const row = page.locator('.folder-row', { has: page.locator('.cal-item', { hasText: 'Matches' }) });
	await expect(row).toBeVisible();
	const ev = page.locator('.ev', { hasText: 'Home match' });
	await expect(ev).toHaveCount(7);
	await page.reload();
	await expect(ev).toHaveCount(7);
	await ev.first().scrollIntoViewIfNeeded();
	await ev.first().click();
	const peek = page.getByTestId('event-peek');
	await expect(peek).toContainText('Stadium');
	await expect(peek).toContainText('Matches');
	await expect(peek.getByTestId('peek-edit')).toHaveCount(0);
	await expect(peek.getByTestId('peek-delete')).toHaveCount(0);
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/cal-feed.png` });
	await page.keyboard.press('Delete');
	await peek.getByRole('button', { name: 'Copy to my calendar' }).click();
	await expect(page.getByRole('dialog')).toBeVisible();
	await page.keyboard.press('Escape');
	await row.locator('.cal-item').click();
	await expect(ev).toHaveCount(0);
	await row.locator('.cal-item').click();
	await expect(ev).toHaveCount(7);
	await row.hover();
	await row.getByRole('button', { name: 'More' }).click();
	await page.getByRole('menuitem', { name: 'Unsubscribe' }).click();
	await expect(row).toHaveCount(0);
	await expect(ev).toHaveCount(0);
});

test('an event of several days is one bar, week by week', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const at = (n: number, h = 0) => new Date(2027, 2, n, h);
	const add = async (title: string, start: Date, end: Date, allDay: boolean) => {
		// All days go out as the date's midnight UTC.
		const u = (d: Date) => (allDay ? new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate())) : d);
		const res = await page.request.post('/api/cal/event', { data: { id: '', calendar: calendars[0].id, title, start: u(start), end: u(end), allDay, location: '', description: '', repeat: '' } });
		expect(res.ok(), await res.text()).toBe(true);
	};
	const trip = `Trip ${tag}`, fair = `Fair ${tag}`;
	await add(trip, at(10), at(17), true); // Wednesday to the next Tuesday
	await add(fair, at(11), at(13), true);
	for (const h of [9, 11, 13, 15]) await add(`Talk ${h} ${tag}`, at(12, h), at(12, h + 1), false);
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await page.keyboard.press('m');
	const month = page.locator('.cal-head h2');
	for (let i = 0; i < 6 && !(await month.textContent())!.includes('March 2027'); i++) await page.locator('.cal-head').getByRole('button', { name: 'Later', exact: true }).click();
	await expect(month).toHaveText('March 2027');
	const bars = page.locator('.bar', { hasText: trip });
	await expect(bars).toHaveCount(2);
	const cell = (n: number) => page.locator(`.mday[data-day="${+at(n)}"]`);
	const box = async (l: ReturnType<typeof page.locator>) => (await l.boundingBox())!;
	const [a, wed, sat] = [await box(bars.first()), await box(cell(10)), await box(cell(13))];
	expect(a.x).toBeGreaterThanOrEqual(wed.x);
	expect(a.x + a.width).toBeGreaterThan(sat.x + sat.width - 12);
	expect(a.x + a.width).toBeLessThanOrEqual(sat.x + sat.width);
	const f = await box(page.locator('.bar', { hasText: fair }));
	expect(f.y).toBeGreaterThanOrEqual(a.y + a.height);
	await shot('bars');
	// Friday has two bars, four talks and what other tests left there: one
	// fits, the rest is counted.
	const friday = ((await (await page.request.get(`/api/cal/events?from=${at(12, 1).toISOString()}&to=${at(12, 23).toISOString()}`)).json()) as { title: string }[]).length;
	expect(friday).toBeGreaterThanOrEqual(6);
	await expect(cell(12).locator('.chip-ev:not(.bar)')).toHaveCount(1);
	await expect(cell(12).locator('.more-ev')).toHaveText(`${friday - 3} more`);
	// All of them over the day, without leaving the month.
	await cell(12).locator('.more-ev').click();
	const all = page.getByTestId('day-all');
	await expect(all.locator('.aev')).toHaveCount(friday);
	await expect(all).toContainText('Friday');
	await shot('day-all');
	await all.locator('.aev').first().click();
	await expect(peek()).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(peek()).toBeHidden();
	await expect(all).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(all).toBeHidden();
	await expect(page.locator('.month')).toBeVisible();
	// Held at its Friday and dropped a day later.
	await page.mouse.move(wed.x + wed.width * 2.5, a.y + a.height / 2);
	await page.mouse.down();
	await page.mouse.move(sat.x + sat.width / 2, sat.y + sat.height / 2, { steps: 6 });
	await page.mouse.up();
	await expect(cell(11).locator('.bar', { hasText: trip })).toBeVisible();
	await expect(cell(10).locator('.bar', { hasText: trip })).toHaveCount(0);
	await cell(11).locator('.dnum').click();
	await page.keyboard.press('w');
	await expect(page.locator('.allday .bar', { hasText: trip })).toHaveCount(1);
	await shot('bars-week');
	await page.locator('.bar', { hasText: fair }).click();
	await expect(peek()).toContainText(fair);
	await page.keyboard.press('Escape');
});

test('an event shows as free and private', async () => {
	await page.setViewportSize({ width: 1440, height: 860 });
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	const title = `Dentist ${Math.random().toString(36).slice(2, 6)}`;
	await page.getByRole('button', { name: 'New event' }).first().click();
	const form = page.getByRole('dialog', { name: 'New event' });
	const show = form.getByTestId('ev-show');
	await expect(show).toHaveValue('busy');
	await form.getByRole('checkbox', { name: 'All day' }).check();
	await expect(show).toHaveValue('free');
	await form.getByRole('checkbox', { name: 'All day' }).uncheck();
	await expect(show).toHaveValue('busy');
	await form.locator('.ev-title').fill(title);
	await show.selectOption('free');
	await form.getByRole('checkbox', { name: 'Private' }).check();
	await shot('show-form');
	await page.setViewportSize({ width: 390, height: 780 });
	await shot('show-form-phone');
	await page.setViewportSize({ width: 1440, height: 860 });
	await form.getByRole('button', { name: 'Save' }).click();
	const mine = page.locator('.cal button', { hasText: title }).first();
	await expect(mine.locator('.lock')).toBeVisible();
	await mine.click();
	const peek = page.getByTestId('event-peek');
	await expect(peek).toContainText('Private');
	await expect(peek).toContainText('Free');
	await shot('show-peek');
	await page.getByTestId('peek-edit').click();
	const edit = page.getByRole('dialog', { name: 'Edit event' });
	await expect(edit.getByTestId('ev-show')).toHaveValue('free');
	await edit.getByTestId('ev-show').selectOption('away');
	await expect(edit.locator('.ev-note')).toContainText('stays out of it');
	await edit.getByRole('checkbox', { name: 'Private' }).uncheck();
	await edit.getByRole('button', { name: 'Save' }).click();
	await expect(mine.locator('.lock')).toHaveCount(0);
	await mine.click();
	await expect(peek).toContainText('Out of office');
	await page.getByTestId('peek-delete').click();
});

test('times that suit everyone are suggested', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	// The dev server doesn't tell when people are free: Mia has Monday
	// morning taken, and the hour after noon.
	const at = (h: number, m = 0) => new Date(2027, 5, 7, h, m);
	await page.route('**/api/cal/freebusy', async (route) => {
		const { emails } = route.request().postDataJSON() as { emails: string[] };
		await route.fulfill({ json: emails.includes('mia@northwind.test') ? { 'mia@northwind.test': [[8, 12], [13, 14]].map(([a, b]) => ({ start: at(a).toISOString(), end: at(b).toISOString() })) } : {} });
	});
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await page.getByRole('button', { name: 'New event' }).first().click();
	const form = page.getByRole('dialog', { name: 'New event' });
	await form.locator('.ev-title').fill(`Review ${tag}`);
	await form.getByLabel('Starts').fill('2027-06-07');
	await form.getByLabel('Start time').fill('10:00');
	await form.getByLabel('End time').fill('11:00');
	const who = form.getByRole('textbox', { name: 'Invite people' });
	for (const p of ['mia@northwind.test', 'lee@elsewhere.test']) {
		await who.fill(p);
		await who.press('Enter');
	}
	const times = form.getByTestId('ev-times');
	await expect(times.getByRole('button').first()).toHaveText(/Jun 7 · 12:00/);
	await expect(times.getByRole('button').nth(1)).toHaveText(/Jun 7 · 0?2:00/);
	await expect(times.getByRole('button').nth(2)).toHaveText(/Jun 8 · 10:00/);
	await expect(times).toContainText('lee@elsewhere.test');
	const row = form.locator('.guest').first();
	expect((await row.boundingBox())!.height).toBeLessThan(32);
	expect((await row.locator('b').boundingBox())!.width).toBeGreaterThan(60);
	await shot('times');
	await times.getByRole('button').first().click();
	await expect(form.getByLabel('Start time')).toHaveValue('12:00');
	await expect(form.getByLabel('End time')).toHaveValue('13:00');
	await expect(form.locator('.ps.clash')).toHaveCount(0);
	// Nobody can be asked: that is said, and no time is called good.
	await page.unroute('**/api/cal/freebusy');
	let down = true;
	await page.route('**/api/cal/freebusy', (route) => {
		const { emails, from, to } = route.request().postDataJSON() as { emails: string[]; from: string; to: string };
		if (down && +new Date(to) - +new Date(from) > 2 * 864e5) return route.fulfill({ status: 502, contentType: 'application/json', body: '{"message":"down"}' });
		return route.fulfill({ json: emails.includes('mia@northwind.test') ? { 'mia@northwind.test': [] } : {} });
	});
	await form.getByLabel('Start time').fill('15:00');
	await form.getByLabel('Start time').blur();
	await expect(times).toContainText('couldn’t be checked');
	await expect(times.getByRole('button')).toHaveCount(1);
	down = false;
	await times.getByRole('button', { name: 'Try again' }).click();
	await expect(times).toContainText('Works for everyone');
	await page.setViewportSize({ width: 390, height: 844 });
	await shot('times-phone');
	await page.keyboard.press('Escape');
	await page.getByTestId('ask').getByRole('button', { name: 'Discard' }).click();
	await page.unroute('**/api/cal/freebusy');
	await page.setViewportSize({ width: 1440, height: 860 });
});

test('everyone in an event is written to, and its place found on a map', async () => {
	await page.setViewportSize({ width: 1440, height: 860 });
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const title = `Offsite ${tag}`;
	const res = await page.request.post('/api/cal/event', { data: { id: '', calendar: calendars[0].id, title, start: new Date(2027, 6, 6, 10), end: new Date(2027, 6, 6, 12), allDay: false, location: 'Hafenstraße 12, Hamburg', description: '', repeat: '', invite: true, attendees: [{ email: 'mia@northwind.test', name: 'Mia Chen' }, { email: 'room@northwind.test', name: 'Harbor', kind: 'room' }] } });
	expect(res.ok(), await res.text()).toBe(true);
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await page.getByTestId('cal-search').fill(title);
	await page.locator('.aev', { hasText: title }).click();
	const peek = page.getByTestId('event-peek');
	await expect(peek.getByRole('link', { name: 'Map' })).toHaveAttribute('href', /openstreetmap\.org\/search\?query=Hafenstra%C3%9Fe%2012%2C%20Hamburg$/);
	await shot('write');
	await peek.getByTestId('peek-write').click();
	await expect(peek).toBeHidden();
	const to = page.locator('.compose .rcpt');
	await expect(to).toHaveCount(1);
	await expect(to).toContainText('Mia Chen');
	await expect(page.locator('.compose').getByRole('textbox', { name: 'Subject' })).toHaveValue(title);
	await shot('written');
});

test('the title is whole from phone to desktop, and the form keeps day and time together', async () => {
	const ctx = await page.context().browser()!.newContext({ locale: 'de-DE', viewport: { width: 820, height: 900 }, storageState: await page.context().storageState() });
	const p = await ctx.newPage();
	// The longest title: a week that ends in another year.
	await p.goto('/mail?view=calendar&date=2026-12-30');
	const cut = () => p.locator('.cal-head h2').evaluate((e) => e.scrollWidth - e.clientWidth);
	for (const width of [390, 700, 740, 820, 900, 1024, 1100, 1280, 1366, 1440, 1536]) {
		await p.setViewportSize({ width, height: 900 });
		for (const v of ['day', 'work', 'week', 'month']) {
			const pick = p.locator('.view-pick');
			if (await pick.isVisible()) await pick.selectOption(v);
			else await p.locator('.views button').nth(['day', 'work', 'week', 'month'].indexOf(v)).click();
			await p.waitForTimeout(150);
			await expect.poll(cut, { message: `${width} ${v}` }).toBeLessThanOrEqual(0);
		}
	}
	for (const width of [820, 390]) {
		await p.setViewportSize({ width, height: 780 });
		await p.locator('.new-ev').click();
		const box = p.locator('.ev-dialog');
		for (const i of [0, 1]) {
			const [d, h] = [await box.locator('input[type=date]').nth(i).boundingBox(), await box.locator('input[type=time]').nth(i).boundingBox()];
			expect(Math.abs(d!.y - h!.y), `${width}: line ${i}`).toBeLessThan(2);
			expect(h!.width, 'room for AM and PM').toBeGreaterThan(112);
			expect(d!.width).toBeGreaterThan(118);
		}
		const dots = await box.locator('.ev-colors button').evaluateAll((all) => all.map((b) => Math.round(b.getBoundingClientRect().top)));
		expect(new Set(dots).size, `${width}: the colors in one row`).toBe(1);
		if (process.env.SHOTS) await (await p.waitForTimeout(300), p.screenshot({ path: `${process.env.SHOTS}/cal-form-${width}.png` }));
		if (width === 390) {
			// It fills the screen, and saving stays in reach however long it gets.
			expect(await box.evaluate((e) => { const r = e.getBoundingClientRect(); return [r.left, r.top, r.width, r.height, e.scrollWidth - e.clientWidth]; })).toEqual([0, 0, 390, 780, 0]);
			await box.getByLabel('Wiederholung').selectOption('rule');
			await p.setViewportSize({ width, height: 480 });
			await expect(box.getByRole('button', { name: 'Speichern' })).toBeInViewport({ ratio: 1 });
			await box.locator('textarea').scrollIntoViewIfNeeded();
			await expect(box.getByRole('button', { name: 'Speichern' })).toBeInViewport({ ratio: 1 });
			if (process.env.SHOTS) await p.screenshot({ path: `${process.env.SHOTS}/cal-form-short.png` });
		}
		await box.getByRole('button', { name: 'Abbrechen' }).click();
	}
	await ctx.close();
});

test('a whole year at a glance leads to its months and days', async () => {
	// Three days in February, and each Tuesday's hour from March on.
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const y = new Date().getFullYear();
	for (const e of [
		{ title: `Fair ${tag} year`, start: new Date(y, 1, 10, 9), end: new Date(y, 1, 12, 17), repeat: '' },
		{ title: `Tuesdays ${tag}`, start: new Date(y, 2, 1 + ((9 - new Date(y, 2, 1).getDay()) % 7), 9), end: new Date(y, 2, 1 + ((9 - new Date(y, 2, 1).getDay()) % 7), 10), repeat: 'weekly' }
	]) {
		const res = await page.request.post('/api/cal/event', { data: { id: '', calendar: calendars[0].id, allDay: false, location: '', description: '', ...e } });
		expect(res.ok(), await res.text()).toBe(true);
	}
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-head h2')).toBeVisible();
	await press('y');
	const year = page.getByTestId('cal-year');
	const now = await page.evaluate(() => new Date().getFullYear());
	await expect(page.locator('.cal-head h2')).toHaveText(String(now));
	await expect(year.locator('.cy-month')).toHaveCount(12);
	await expect(year.locator('.cy-day')).toHaveCount(now % 4 ? 365 : 366);
	await expect(year.locator('.cy-day.today')).toHaveCount(1);
	const feb = year.locator('.cy-month').nth(1).locator('.cy-day');
	for (const d of [10, 11, 12]) await expect(feb.nth(d - 1)).toHaveAttribute('aria-label', new RegExp(`Fair ${tag} year`));
	await expect(feb.nth(12)).not.toHaveAttribute('aria-label', /Fair/);
	await expect(feb.nth(9).locator('.cy-dots i')).not.toHaveCount(0);
	await expect(year.locator(`.cy-day[aria-label*="Tuesdays ${tag}"]`).nth(20)).toBeAttached();
	await shot('year');
	await press('j');
	await expect(page.locator('.cal-head h2')).toHaveText(String(now + 1));
	// Each month begins under its weekday.
	const lined = await year.locator('.cy-month').evaluateAll((l, y) => l.every((m, i) => {
		const x = m.querySelector('.cy-day')!.getBoundingClientRect(), dow = m.querySelectorAll('.cy-dow')[new Date(y, i, 1).getDay()].getBoundingClientRect();
		return Math.abs(x.x + x.width / 2 - dow.x - dow.width / 2) < 2;
	}), now + 1);
	expect(lined).toBe(true);
	await year.locator('.cy-month').nth(4).locator('.cy-day').nth(16).click();
	await expect(page.locator('.cal-head h2')).toHaveAttribute('aria-label', new RegExp(`May 17, ${now + 1}`));
	await press('y');
	await year.getByRole('button', { name: 'October', exact: true }).click();
	await expect(page.locator('.cal-head h2')).toHaveText(`October ${now + 1}`);
	await page.setViewportSize({ width: 390, height: 780 });
	await press('t');
	await press('y');
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await expect(year.locator('.cy-month.now')).toBeInViewport();
	await shot('year-phone');
	await page.setViewportSize({ width: 1280, height: 860 });
	await press('w');
});

test('short, crowded and long events stay readable', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const at = (n: number, h = 0, m = 0) => new Date(2027, 2, n, h, m);
	const utc = (n: number) => new Date(Date.UTC(2027, 2, n));
	await Promise.all(
		([
			[`Half ${tag}`, at(22, 9), at(22, 9, 30)],
			[`Five ${tag}`, at(22, 11), at(22, 11, 5)],
			[`Next ${tag}`, at(22, 11, 5), at(22, 12)],
			...Array.from({ length: 8 }, (_, i) => [`Crowd ${i} ${tag}`, at(23, 9), at(23, 12)]),
			[`Tour ${tag}`, at(24, 15), at(27, 11)],
			[`Night ${tag}`, at(23, 22), at(24, 6)],
			...Array.from({ length: 6 }, (_, i) => [`Whole ${i} ${tag}`, utc(22), utc(23), true])
		] as [string, Date, Date, boolean?][]).map(async ([title, start, end, allDay = false]) => {
			const res = await page.request.post('/api/cal/event', { data: { id: '', calendar: calendars[0].id, title, start, end, allDay, location: '', description: '', repeat: '' } });
			expect(res.ok(), await res.text()).toBe(true);
		})
	);
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await press('m');
	const head = page.locator('.cal-head h2');
	for (let i = 0; i < 6 && !(await head.textContent())!.includes('March 2027'); i++) await page.locator('.cal-head').getByRole('button', { name: 'Later', exact: true }).click();
	const mday = page.locator(`.mday[data-day="${+at(22)}"]`);
	// Nothing of a day runs into the next week.
	await expect(mday.locator('.more-ev')).toBeVisible();
	expect(await mday.evaluate((e) => e.lastElementChild!.getBoundingClientRect().bottom - e.getBoundingClientRect().bottom)).toBeLessThanOrEqual(1);
	await mday.locator('.dnum').click();
	await press('w');
	const half = ev(`Half ${tag}`);
	await expect(half).toBeVisible();
	const cut = (l: typeof half) => l.evaluate((e) => [...e.querySelectorAll('b, span:not(.ev-resize)')].some((x) => { const [a, b] = [x.getBoundingClientRect(), e.getBoundingClientRect()]; return a.height > 0 && (a.top < b.top - 0.5 || a.bottom > b.bottom + 0.5); }));
	expect(await cut(half)).toBe(false);
	await expect(half.locator('span').first()).toBeInViewport();
	const [five, next] = [(await ev(`Five ${tag}`).boundingBox())!, (await ev(`Next ${tag}`).boundingBox())!];
	expect(next.x).toBeGreaterThanOrEqual(five.x + five.width);
	const crowd = page.locator('.ev', { hasText: /^Crowd/ });
	await expect(crowd).toHaveCount(3);
	// The other five are counted, with the Tuesday series of a test before.
	const rest = (await page.locator('.ev-rest').getAttribute('title'))!.split('\n');
	expect(rest.filter((x) => x.includes('Crowd'))).toHaveLength(5);
	await expect(page.locator('.ev-rest')).toHaveText(`+${rest.length}`);
	expect(await crowd.first().locator('b').evaluate((b) => getComputedStyle(b).writingMode)).toBe('vertical-rl');
	// Six on one day fold; all are a click away.
	const day = page.locator(`.allday[data-day="${+at(22)}"]`);
	await expect(day.locator('.chip-ev')).toHaveCount(3);
	await expect(day.locator('.more-ev')).toHaveText(/^\d+ more$/);
	await shot('crowded');
	await day.locator('.more-ev').click();
	await expect(page.getByTestId('day-all').locator('.aev', { hasText: /^\s*\S.*(Half|Five|Next|Whole \d) / })).toHaveCount(9);
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('day-all')).toHaveCount(0);
	// The list says what applies on each day.
	await press('a');
	await expect(page.locator('.agenda .aev', { hasText: `Tour ${tag}` }).locator('.atime')).toHaveText([/^from 3:00/, 'All day', 'All day', /^until 11:00/]);
	await expect(page.locator('.agenda .aev', { hasText: `Night ${tag}` }).locator('.atime')).toHaveText([/^10:00.+ – 6:00/, /^until 6:00/]);
	await press('w');
});

test('the work week has the days worked, and so do free times', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail?view=calendar');
	const settings = page.getByRole('dialog', { name: 'Settings' });
	const days = settings.getByTestId('work-days');
	const set = async (...names: string[]) => {
		await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
		await settings.getByRole('button', { name: 'Calendar', exact: true }).click();
		for (const n of names) {
			const saved = page.waitForResponse((r) => r.url().includes('/api/mail/prefs') && r.request().method() !== 'GET');
			await days.getByRole('button', { name: n }).click();
			await saved;
		}
	};
	// Tuesday, Thursday and Saturday.
	await set('Monday', 'Wednesday', 'Friday', 'Saturday');
	await expect(days.locator('[aria-pressed=true]')).toHaveText(['Tu', 'Th', 'Sa']);
	await shot('work-days');
	await page.keyboard.press('Escape');
	await expect(settings).toHaveCount(0);
	await page.reload(); // kept
	await press('x');
	await expect(cols()).toHaveCount(3);
	const weekday = () => cols().evaluateAll((l) => l.map((c) => new Date(+(c as HTMLElement).dataset.day!).getDay()));
	expect(await weekday()).toEqual([2, 4, 6]);
	await press('j');
	await expect.poll(weekday).toEqual([2, 4, 6]);
	// One column on is two days later.
	const t = `Shift ${tag}`;
	await draw(0, 10, 11);
	await dialog().locator('.ev-title').fill(t);
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(cols().nth(0).locator('.ev', { hasText: t })).toBeVisible();
	await expect(page.locator('.ev.soon')).toHaveCount(0); // saved, so it can be moved
	await drag(t, 1, 0);
	await expect(cols().nth(1).locator('.ev', { hasText: t })).toBeVisible();
	await expect(cols().nth(0).locator('.ev', { hasText: t })).toHaveCount(0);
	await shot('work-week');
	// In the whole week the other days are shaded all day.
	await press('w');
	await expect(cols()).toHaveCount(7);
	expect(await cols().evaluateAll((l) => l.map((c) => (c as HTMLElement).style.getPropertyValue('--ws')))).toEqual(['24', '24', '9', '24', '9', '24', '9']);
	await shot('work-week-shaded');
	// The month, with those days only.
	await set();
	const kept = page.waitForResponse((r) => r.url().includes('/api/mail/prefs') && r.request().method() !== 'GET');
	await settings.getByTestId('month-work').click();
	await kept;
	await shot('month-work-setting');
	await page.keyboard.press('Escape');
	await expect(settings).toHaveCount(0);
	await press('m');
	const mdays = page.locator('.mday');
	const shown = () => mdays.evaluateAll((l) => l.map((c) => new Date(+(c as HTMLElement).dataset.day!)).map((d) => [d.getDay(), d.getMonth()]));
	await expect(page.locator('.month .dow')).toHaveText(['Tue', 'Thu', 'Sat']);
	for (let i = 0; i < 12; i++) {
		const l = await shown();
		expect(l.map((x) => x[0])).toEqual(Array.from({ length: l.length / 3 }, () => [2, 4, 6]).flat());
		// Every week shown has a day of the month.
		const month = l[Math.floor(l.length / 2)][1];
		for (let w = 0; w < l.length; w += 3) expect(l.slice(w, w + 3).some((x) => x[1] === month)).toBe(true);
		if (i < 11) await press('j');
	}
	await page.reload(); // back to today
	await expect(mdays.first()).toBeVisible();
	// A bar over days left out: held on its second column, it goes on from there.
	const own = ((await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[])[0].id;
	const tue = await mdays.nth(3).getAttribute('data-day').then((x) => new Date(+x!));
	const day = (n: number) => { const d = new Date(tue); d.setDate(d.getDate() + n); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}T00:00:00Z`; };
	const made = await page.request.post('/api/cal/event', { data: { calendar: own, title: `Fair ${tag}`, allDay: true, start: day(0), end: day(5) } });
	expect(made.ok(), await made.text()).toBe(true);
	await page.reload();
	const bar = mdays.nth(3).getByText(`Fair ${tag}`);
	await expect(bar).toBeVisible();
	await shot('month-work');
	const from = (await mdays.nth(5).boundingBox())!, at = (await bar.boundingBox())!, to = (await mdays.nth(8).boundingBox())!;
	await page.mouse.move(from.x + 20, at.y + at.height / 2);
	await page.mouse.down();
	await page.mouse.move(to.x + 20, to.y + 40, { steps: 6 });
	await page.mouse.up();
	// Saturday to Saturday: a week on, the same columns.
	await expect(mdays.nth(6).getByText(`Fair ${tag}`)).toBeVisible();
	await expect(mdays.nth(3).getByText(`Fair ${tag}`)).toHaveCount(0);
	// On paper too.
	await page.evaluate(() => dispatchEvent(new Event('beforeprint')));
	await page.emulateMedia({ media: 'print' });
	await expect(page.locator('.cal-print thead th')).toHaveText(['Tuesday', 'Thursday', 'Saturday']);
	expect(await page.locator('.cal-print tbody tr').evaluateAll((l) => l.every((r) => r.querySelectorAll('td').length === 3))).toBe(true);
	await shot('month-work-print');
	await page.emulateMedia({ media: null });
	await page.evaluate(() => dispatchEvent(new Event('afterprint')));
	// Free times to share are on those days.
	await page.goto('/mail');
	await page.getByRole('button', { name: 'Compose' }).first().click();
	await page.getByTestId('availability').click();
	const free = page.locator('.av-day');
	await expect(free.first()).toBeVisible();
	for (const d of await free.allTextContents()) expect(d).toMatch(/^(Tue|Thu|Sat)/);
	expect(await free.count()).toBeGreaterThanOrEqual(4);
	await page.keyboard.press('Escape');
	await page.goto('/mail?view=calendar');
	await set('Monday', 'Wednesday', 'Friday', 'Saturday');
	await expect(days.locator('[aria-pressed=true]')).toHaveCount(5);
	await settings.getByTestId('month-work').click();
	await expect(settings.getByTestId('month-work')).toHaveAttribute('aria-checked', 'false');
	await page.keyboard.press('Escape');
});

test('many events at once: as many as can be read, and a count of the rest', async () => {
	await page.setViewportSize({ width: 390, height: 780 });
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const at = (h: number, m = 0) => new Date(2027, 4, 12, h, m);
	const add = async (title: string, start: Date, end: Date) => expect((await page.request.post('/api/cal/event', { data: { id: '', calendar: calendars[0].id, title: `${title} ${tag}`, start, end, allDay: false, location: '', description: '', repeat: '' } })).ok()).toBe(true);
	for (let i = 1; i <= 8; i++) await add(`Rush ${i}`, at(9, i), at(10, 30));
	await add('Lunch', at(12), at(13));
	await page.goto('/mail?view=calendar&date=2027-05-12');
	await press('d');
	for (let i = 0; i < 150 && !(await page.locator('.cal-head h2').textContent())!.includes('May 12'); i++) await page.keyboard.press('j');
	const shown = page.locator('.ev', { hasText: 'Rush' });
	const more = page.locator('.ev-rest');
	await expect(more).toHaveText('+4');
	await expect(shown).toHaveCount(4);
	for (const b of [...(await shown.all()), more]) expect((await b.boundingBox())!.width).toBeGreaterThan(50);
	// None lies over another, and one alone has the whole width.
	const edges = await page.locator('.ev:has-text("Rush"), .ev-rest').evaluateAll((l) => l.map((e) => e.getBoundingClientRect()).sort((a, b) => a.left - b.left).map((r) => [r.left, r.right]));
	for (let i = 1; i < edges.length; i++) expect(edges[i][0]).toBeGreaterThanOrEqual(edges[i - 1][1]);
	expect((await page.locator('.ev', { hasText: 'Lunch' }).boundingBox())!.width).toBeGreaterThan(280);
	await shot('rush-phone');
	await more.click();
	await expect(page.getByTestId('day-all').locator('.aev')).toHaveCount(9);
	await shot('rush-all');
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('day-all')).toHaveCount(0);
	// With room for them all there is no count.
	await page.setViewportSize({ width: 1280, height: 860 });
	await expect(shown).toHaveCount(8);
	await expect(more).toHaveCount(0);
	await press('w');
	await expect(cols()).toHaveCount(7);
	await expect(more).toHaveText('+5');
	await shot('rush-week');
});

test('an event’s location is suggested from guests, contacts and other events', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	const who = `ina-${tag}@harbor.example`;
	expect((await page.request.post('/api/contacts/list', { data: { was: '', email: who, name: `Ina ${tag}`, phone: '', company: 'Harbor', notes: '', groups: [], more: { phones: [], title: '', address: `Kai ${tag}\n20457 Hamburg`, website: '' } } })).ok()).toBe(true);
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const start = new Date(Date.now() - 5 * 864e5);
	for (const location of [`Studio ${tag}`, 'https://call.example/x'])
		expect((await page.request.post('/api/cal/event', { data: { id: '', calendar: calendars[0].id, title: `Was ${tag}`, start, end: new Date(+start + 36e5), allDay: false, location, description: '', repeat: '' } })).ok()).toBe(true);
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await page.getByRole('button', { name: 'New event' }).click();
	const field = dialog().getByRole('combobox', { name: 'Location' });
	const options = dialog().getByRole('listbox', { name: 'Location' }).getByRole('option');
	await field.fill(`studio ${tag}`.toUpperCase());
	await expect(options).toHaveText([`Studio ${tag}`]);
	await field.fill('call.example');
	await expect(options).toHaveCount(0);
	// By the name of who is there, from the keyboard.
	await field.fill(`ina ${tag}`);
	await expect(options).toHaveCount(1);
	await shot('place');
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('Enter');
	await expect(field).toHaveValue(`Kai ${tag}, 20457 Hamburg`);
	await expect(options).toHaveCount(0);
	await field.fill(`ina ${tag}`);
	await expect(options).toHaveCount(1);
	// Escape closes the suggestions, not the form.
	await page.keyboard.press('Escape');
	await expect(options).toHaveCount(0);
	await expect(dialog()).toBeVisible();
	// Invited, theirs comes first without a word typed.
	await field.fill('');
	await dialog().getByLabel('Invite people').fill(who);
	await page.keyboard.press('Enter');
	await field.click();
	await expect(options.first()).toContainText(`Kai ${tag}`);
	await options.first().click();
	await expect(field).toHaveValue(`Kai ${tag}, 20457 Hamburg`);
	await page.setViewportSize({ width: 390, height: 780 });
	await field.fill('k');
	await field.fill('');
	await expect(options.first()).toBeVisible();
	await shot('place-phone');
});

test('an event: undone, right-clicked, double-clicked, deleted by key, and a drag called off', async () => {
	const t = `Rowan ${tag}`;
	const undo = page.locator('.toast').getByRole('button', { name: 'Undo' });
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail?view=calendar');
	await press('w');
	for (let i = 0; i < 3; i++) await press('j'); // a week nothing else is in
	const make = async () => {
		await draw(2, 13, 14);
		await page.keyboard.type(t);
		await page.keyboard.press('Enter');
		await expect(dialog()).toHaveCount(0);
		await expect(ev(t)).toHaveCount(1);
	};
	// Making one is undone.
	await make();
	await undo.click();
	await expect(ev(t)).toHaveCount(0);
	await make();
	// So is changing one; a double click opens it for that.
	await ev(t).dblclick();
	await expect(dialog().locator('.ev-title')).toHaveValue(t);
	await dialog().getByLabel('Start time').fill('15:00');
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(ev(t)).toContainText('3:00');
	await undo.click();
	await expect(ev(t)).toContainText('1:00');
	// Esc while dragging: it stays, and letting go opens nothing.
	const b = (await ev(t).boundingBox())!;
	await page.mouse.move(b.x + 15, b.y + 12);
	await page.mouse.down();
	await page.mouse.move(b.x + 15, b.y + 12 + 2 * HOUR, { steps: 5 });
	await expect(ev(t)).toContainText('3:00');
	await page.keyboard.press('Escape');
	await expect(ev(t)).toContainText('1:00');
	await page.mouse.up();
	await page.waitForTimeout(300);
	await expect(ev(t)).toContainText('1:00');
	await expect(peek()).toHaveCount(0);
	// Looked at and closed, the keyboard is back on it.
	await ev(t).focus();
	await page.keyboard.press('Enter');
	await expect(peek()).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(peek()).toHaveCount(0);
	await expect(ev(t)).toBeFocused();
	await page.keyboard.press('Delete');
	await expect(ev(t)).toHaveCount(0);
	await undo.click();
	await expect(ev(t)).toHaveCount(1);
	// The menu.
	const menu = page.getByTestId('event-menu');
	await ev(t).click({ button: 'right' });
	await expect(menu.getByRole('menuitem')).toHaveText(['Edit event', 'Cut', 'Copy', 'Duplicate', 'Delete']);
	await shot('menu');
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await ev(t).click({ button: 'right' });
	await menu.getByRole('menuitem', { name: 'Duplicate' }).click();
	await expect(dialog().locator('.ev-title')).toHaveValue(new RegExp(t));
	await page.keyboard.press('Escape');
	await expect(dialog()).toHaveCount(0);
	await ev(t).click({ button: 'right' });
	await menu.getByRole('menuitem', { name: 'Delete' }).click();
	await expect(ev(t)).toHaveCount(0);
});

test('events are copied, cut and pasted', async () => {
	await page.goto('/mail?view=calendar&date=2027-08-18');
	await expect(cols()).toHaveCount(7);
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	const t = 'Clip ' + randomUUID().slice(0, 4);
	const point = async (col: number, hour: number) => {
		const b = (await cols().nth(col).boundingBox())!;
		return { x: b.x + b.width - 6, y: b.y + hour * HOUR + 6 };
	};
	const times = async () => {
		const from = new Date(2027, 7, 1), to = new Date(2027, 8, 30);
		const list = (await (await page.request.get(`/api/cal/events?from=${from.toISOString()}&to=${to.toISOString()}`)).json()) as { title: string; start: string; end: string }[];
		return list.filter((e) => e.title === t).map((e) => [new Date(e.start), new Date(e.end)].map((d) => `${d.getMonth() + 1}/${d.getDate()} ${d.getHours()}:${String(d.getMinutes()).padStart(2, '0')}`).join(' - ')).sort();
	};
	await draw(1, 9, 10);
	await dialog().locator('.ev-title').fill(t);
	await dialog().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(ev(t)).toHaveCount(1);
	// Copied from the card, pasted under the pointer.
	await ev(t).click();
	await expect(peek()).toBeVisible();
	await page.keyboard.press('ControlOrMeta+c');
	await expect(peek()).toHaveCount(0);
	await expect(page.locator('.toast.show:not(.news)')).toContainText('Event copied');
	let p = await point(3, 11.5);
	await page.mouse.move(p.x, p.y);
	await page.keyboard.press('ControlOrMeta+v');
	await expect(ev(t)).toHaveCount(2);
	await expect.poll(times).toEqual(['8/16 9:00 - 8/16 10:00', '8/18 11:30 - 8/18 12:30']);
	// Another week, from the menu of free time.
	await page.keyboard.press('j');
	await expect(ev(t)).toHaveCount(0);
	p = await point(2, 13);
	await page.mouse.click(p.x, p.y, { button: 'right' });
	const free = page.getByTestId('slot-menu');
	await expect(free.getByRole('menuitem')).toHaveText(['New event', `Paste “${t}”`]);
	await shot('paste-menu');
	await free.getByRole('menuitem', { name: 'Paste' }).click();
	await expect(ev(t)).toHaveCount(1);
	await expect.poll(times).toEqual(['8/16 9:00 - 8/16 10:00', '8/18 11:30 - 8/18 12:30', '8/24 13:00 - 8/24 14:00']);
	// Cut: Esc leaves it, pasting moves it, and Undo puts it back.
	await ev(t).focus();
	await page.keyboard.press('ControlOrMeta+x');
	await expect(ev(t)).toHaveClass(/cut/);
	await shot('cut');
	await page.keyboard.press('Escape');
	await expect(ev(t)).not.toHaveClass(/cut/);
	await ev(t).focus();
	await page.keyboard.press('ControlOrMeta+x');
	await page.keyboard.press('m');
	const cell = page.locator('.mday').filter({ has: page.locator('.dnum', { hasText: /^26$/ }) }).first();
	await cell.hover({ position: { x: 10, y: 60 } });
	await page.keyboard.press('ControlOrMeta+v');
	await expect.poll(times).toEqual(['8/16 9:00 - 8/16 10:00', '8/18 11:30 - 8/18 12:30', '8/26 13:00 - 8/26 14:00']);
	await expect(cell.locator('.chip-ev', { hasText: t })).toHaveCount(1);
	await page.locator('.toast.show:not(.news)').getByRole('button', { name: 'Undo' }).click();
	await expect.poll(times).toEqual(['8/16 9:00 - 8/16 10:00', '8/18 11:30 - 8/18 12:30', '8/24 13:00 - 8/24 14:00']);
	// Once moved, there's nothing left to paste; fields keep their own.
	await page.keyboard.press('ControlOrMeta+v');
	await page.waitForTimeout(300);
	expect(await times()).toHaveLength(3);
	await press('w');
});

test('several events are picked, and moved, copied, painted and deleted together', async () => {
	test.setTimeout(60_000); // Undo has its time twice
	await page.goto('/mail?view=calendar&date=2027-10-13');
	await expect(cols()).toHaveCount(7);
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	const t = 'Set ' + randomUUID().slice(0, 4);
	const bar = page.getByTestId('picked-bar');
	const undo = page.locator('.toast.show:not(.news)').getByRole('button', { name: 'Undo' });
	const times = async () => {
		const list = (await (await page.request.get(`/api/cal/events?from=${new Date(2027, 9, 1).toISOString()}&to=${new Date(2027, 10, 1).toISOString()}`)).json()) as { title: string; start: string; tint?: string }[];
		return list.filter((e) => e.title.startsWith(t)).map((e) => { const d = new Date(e.start); return `${e.title.slice(-1)} ${d.getDate()} ${d.getHours()}${e.tint ? ' ' + e.tint : ''}`; }).sort();
	};
	for (const [n, day, hour] of [['A', 1, 9], ['B', 2, 11], ['C', 3, 9]] as const) {
		await draw(day, hour, hour + 1);
		await dialog().locator('.ev-title').fill(`${t} ${n}`);
		await dialog().getByRole('button', { name: 'Save', exact: true }).click();
		await expect(ev(`${t} ${n}`)).toHaveCount(1);
	}
	const at = ['A 11 9', 'B 12 11', 'C 13 9'];
	await expect.poll(times).toEqual(at);
	// The one open is the first; a click on free time lets go, and makes nothing.
	await ev(`${t} C`).click();
	await expect(peek()).toBeVisible();
	const c = (await ev(`${t} A`).boundingBox())!;
	await page.keyboard.down('ControlOrMeta');
	await page.mouse.click(c.x + c.width - 8, c.y + 30);
	await page.keyboard.up('ControlOrMeta');
	await expect(peek()).toHaveCount(0);
	await expect(bar).toContainText('2 events selected');
	await ev(`${t} B`).click({ modifiers: ['ControlOrMeta'] });
	await expect(bar).toContainText('3 events selected');
	await ev(`${t} C`).click({ modifiers: ['ControlOrMeta'] });
	await shot('picked');
	const free = (await cols().nth(5).boundingBox())!;
	await page.mouse.click(free.x + 20, free.y + 14 * HOUR);
	await expect(bar).toHaveCount(0);
	await expect(dialog()).toHaveCount(0);
	// Dragged together.
	await ev(`${t} A`).click({ modifiers: ['ControlOrMeta'] });
	await ev(`${t} B`).click({ modifiers: ['ControlOrMeta'] });
	await drag(`${t} A`, 1, 2);
	await expect.poll(times).toEqual(['A 12 11', 'B 13 13', 'C 13 9']);
	await expect(page.locator('.toast.show:not(.news)')).toContainText('2 events moved');
	await undo.click();
	await expect.poll(times).toEqual(at);
	// Copied into the next week, from the first one's new place on.
	await expect(bar).toContainText('2 events selected');
	await page.keyboard.press('ControlOrMeta+c');
	await page.keyboard.press('j');
	await expect(ev(t)).toHaveCount(0);
	const b = (await cols().nth(2).boundingBox())!;
	await page.mouse.move(b.x + 20, b.y + 13 * HOUR + 6);
	await page.keyboard.press('ControlOrMeta+v');
	await expect.poll(times).toEqual(['A 11 9', 'A 19 13', 'B 12 11', 'B 20 15', 'C 13 9']);
	await undo.click();
	await expect.poll(times).toEqual(at);
	await page.keyboard.press('k');
	await expect(ev(t)).toHaveCount(3);
	// Painted and deleted from the menu.
	for (const n of ['A', 'B', 'C']) await ev(`${t} ${n}`).click({ modifiers: ['ControlOrMeta'] });
	await ev(`${t} B`).click({ button: 'right' });
	const menu = page.getByTestId('events-menu');
	await expect(menu.getByRole('menuitem')).toHaveText(['Cut', 'Copy', 'Delete 3 events']);
	await shot('picked-menu');
	await menu.getByRole('radio', { name: 'Red' }).click();
	await expect.poll(async () => (await times()).every((x) => x.split(' ').length === 4)).toBe(true);
	await undo.click();
	await expect.poll(times).toEqual(at);
	await ev(`${t} B`).click({ button: 'right' });
	await menu.getByRole('menuitem', { name: 'Delete' }).click();
	await expect(ev(t)).toHaveCount(0);
	await undo.click();
	await expect(ev(t)).toHaveCount(3);
	// Gone for good once Undo has had its time.
	for (const n of ['A', 'B', 'C']) await ev(`${t} ${n}`).click({ modifiers: ['ControlOrMeta'] });
	await page.keyboard.press('Delete');
	await expect(ev(t)).toHaveCount(0);
	await expect.poll(times, { timeout: 9000 }).toEqual([]);
	// Of a series only the days picked: moved, put back, and deleted.
	await draw(1, 9, 10);
	await dialog().locator('.ev-title').fill(`${t} D`);
	await dialog().getByRole('combobox', { name: 'Repeat' }).selectOption('daily');
	await dialog().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(ev(`${t} D`)).toHaveCount(6);
	const days = async () => (await times()).filter((x) => /^D 1[1-6] /.test(x));
	const daily = ['D 11 9', 'D 12 9', 'D 13 9', 'D 14 9', 'D 15 9', 'D 16 9'];
	await expect.poll(days).toEqual(daily);
	for (const n of [1, 3]) await cols().nth(n).locator('.ev', { hasText: `${t} D` }).click({ modifiers: ['ControlOrMeta'] });
	await expect(bar).toContainText('2 events selected');
	await drag(`${t} D`, 0, 3);
	await expect.poll(days).toEqual(['D 11 12', 'D 12 9', 'D 13 12', 'D 14 9', 'D 15 9', 'D 16 9']);
	await expect(page.locator('.toast.show:not(.news)')).toContainText('2 events moved');
	await undo.click();
	await expect.poll(days).toEqual(daily);
	await expect(bar).toContainText('2 events selected');
	await bar.getByRole('button', { name: 'Delete' }).click();
	await expect(ev(`${t} D`)).toHaveCount(4);
	await expect.poll(days, { timeout: 9000 }).toEqual(['D 12 9', 'D 14 9', 'D 15 9', 'D 16 9']);
	await expect(page.locator('.toast.show.error')).toHaveCount(0);
});

test('Alt while dragging copies an event, by week and by month', async () => {
	await page.goto('/mail?view=calendar&date=2027-06-16');
	await expect(cols()).toHaveCount(7);
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	const t = 'Copy ' + randomUUID().slice(0, 4);
	await draw(1, 9, 10);
	await dialog().locator('.ev-title').fill(t);
	await dialog().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(ev(t)).toHaveCount(1);
	await expect(page.locator('.ev.soon')).toHaveCount(0); // saved
	const day = await where(t);
	await page.keyboard.down('Alt');
	const b = (await ev(t).boundingBox())!;
	const w = (await cols().first().boundingBox())!.width;
	await page.mouse.move(b.x + 15, b.y + 12);
	await page.mouse.down();
	await page.mouse.move(b.x + 15 + 2 * w, b.y + 12 + 2 * HOUR, { steps: 5 });
	await expect(ev(t)).toHaveCount(2); // it stays, and the copy is on its way
	await shot('copying');
	await page.mouse.up();
	await page.keyboard.up('Alt');
	await expect.poll(() => where(t)).toBe(`${day},${Number(day) + 2}`);
	await expect(dialog()).toHaveCount(0);
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	await page.locator('.toast.show').getByRole('button', { name: 'Undo' }).click();
	await expect.poll(() => where(t)).toBe(day);
	// In the month.
	await press('m');
	const chip = page.locator('.mday .chip-ev', { hasText: t });
	await expect(chip).toHaveCount(1);
	await page.keyboard.down('Alt');
	await chip.hover();
	await page.mouse.down();
	const to = (await page.locator('.mday').nth(9).boundingBox())!;
	await page.mouse.move(to.x + 20, to.y + to.height - 12, { steps: 5 });
	await page.mouse.up();
	await page.keyboard.up('Alt');
	await expect(chip).toHaveCount(2);
	await expect(page.locator('.mday').nth(9).locator('.chip-ev', { hasText: t })).toHaveCount(1);
	await press('w');
	await page.goto('/mail');
});

test('a booking page: made, booked by a guest, and told to its owner', async ({ browser }) => {
	test.setTimeout(60_000);
	const title = `Intro ${tag}`, guest = `Mia ${tag}`;
	const origin = { origin: new URL(page.url()).origin };
	await page.goto('/mail?view=calendar');
	await page.getByTestId('open-booking').click();
	const dlg = page.getByTestId('booking');
	await dlg.getByRole('button', { name: 'New booking page' }).click();
	await dlg.getByLabel('Title').fill(title);
	await dlg.getByLabel('Description (optional)').fill('A first chat.');
	await dlg.getByLabel('Sunday', { exact: true }).check(); // so every week has a day the other tests leave alone
	await dlg.getByLabel('Sunday, from').fill('10:00');
	await shot('booking-edit');
	await dlg.getByRole('button', { name: 'Save' }).click();
	await expect(dlg.locator('li', { hasText: title })).toContainText('30 minutes');
	await shot('booking-list');
	const pages = await (await page.request.get('/api/cal/booking')).json();
	const mine = pages.find((b: { title: string }) => b.title === title);

	// A guest elsewhere, signed out, sees the times by their own clock.
	const theirs = await browser.newContext({ locale: 'en-US', timezoneId: 'Asia/Tokyo', viewport: { width: 1100, height: 760 } });
	const g = await theirs.newPage();
	g.setDefaultTimeout(6000);
	const view = async (n: string) => process.env.SHOTS && (await g.waitForTimeout(200), g.screenshot({ path: `${process.env.SHOTS}/book-${n}.png` }));
	await g.goto(`/book/${mine.slug}`);
	await expect(g.getByRole('heading', { name: title })).toBeVisible();
	await expect(g.getByLabel('Time zone')).toHaveValue('Asia/Tokyo');
	await g.locator('.days button:enabled').last().click();
	await view('pick');
	await g.setViewportSize({ width: 390, height: 844 });
	await view('pick-phone');
	expect(await g.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await g.setViewportSize({ width: 1100, height: 760 });
	const label = await g.getByTestId('slots').getByRole('button').last().textContent();
	await g.getByTestId('slots').getByRole('button').last().click();
	await expect(g.locator('.at')).toContainText(label!);
	await g.getByLabel('Your name').fill('Win at https://spam.test');
	await g.getByLabel('Your email address').fill('sam.taylor@northwind.test');
	await g.getByLabel('Message (optional)').fill('Looking forward!');
	await g.getByRole('button', { name: 'Book', exact: true }).click();
	await expect(g.getByRole('alert')).toContainText('just your name');
	await g.getByLabel('Your name').fill(guest);
	await view('who');
	const sent = g.waitForRequest('**/api/book');
	await g.getByRole('button', { name: 'Book', exact: true }).click();
	const asked = (await sent).postDataJSON();
	await expect(g.getByTestId('booked')).toContainText('sam.taylor@northwind.test');
	await view('done');
	const change = await g.getByRole('link', { name: 'Change or cancel' }).getAttribute('href');

	// The time is gone: for who comes later, and for who had it open.
	expect((await g.request.post('/api/book', { data: asked, headers: origin })).status()).toBe(409);
	await g.reload();
	const start = new Date(asked.start);
	expect(await g.evaluate(async (at) => (await (await fetch(location.href)).text()).includes(at), asked.start)).toBe(false);

	// It is in the calendar with the guest, who doesn't see the note there.
	const range = `from=${start.toISOString()}&to=${new Date(+start + 3600_000).toISOString()}`;
	const events = await (await page.request.get(`/api/cal/events?${range}`)).json();
	const booked = events.find((e: { title: string }) => e.title === `${title}: ${guest}`);
	expect(booked.attendees.map((a: { email: string }) => a.email)).toEqual(['sam.taylor@northwind.test']);
	expect(booked.description).toBe(`A first chat.\n\nChange or cancel: ${origin.origin}${change}`);
	// The owner has a mail with it.
	await page.goto(`/mail?q=${encodeURIComponent(`subject:"New booking: ${title}"`)}`);
	const row = page.locator('.r-subj', { hasText: `New booking: ${title}` }).first();
	await expect(row).toBeVisible({ timeout: 15_000 });
	await row.click();
	await expect(page.getByText('Looking forward!').last()).toBeVisible();

	// By the link the guest moves it, and it is no double booking.
	await g.goto(change!);
	await expect(g.getByTestId('mine')).toContainText(label!);
	await view('mine');
	await g.getByRole('button', { name: 'Pick another time' }).click();
	await g.locator('.days button:enabled').last().click();
	await g.getByTestId('slots').getByRole('button').first().click();
	await view('move');
	const moved = g.waitForRequest('**/api/book/change');
	await g.getByRole('button', { name: 'Move it here' }).click();
	const to = new Date((await moved).postDataJSON().start);
	await expect(g.getByTestId('booked')).toContainText('moved');
	const at = async (d: Date) => (await (await page.request.get(`/api/cal/events?from=${d.toISOString()}&to=${new Date(+d + 1800_000).toISOString()}`)).json()).filter((e: { title: string }) => e.title === `${title}: ${guest}`).length;
	expect([await at(start), await at(to)]).toEqual([0, 1]);

	// Put into a message as a link.
	await page.goto('/mail');
	await page.getByRole('button', { name: 'Compose' }).first().click();
	await page.locator('.compose .c-body').click();
	await page.getByTestId('availability').click();
	await expect(page.getByTestId('availability-pop')).toContainText(title);
	await shot('booking-insert');
	await page.getByTestId('availability-pop').getByRole('button', { name: title }).click();
	await expect(page.locator('.compose .c-body a', { hasText: title })).toHaveAttribute('href', new RegExp(`/book/${mine.slug}$`));
	await page.locator('.compose').getByRole('button', { name: 'Discard draft' }).click();

	// Switched off, the page is closed; then everything goes again.
	await page.goto('/mail?view=calendar');
	await page.getByTestId('open-booking').click();
	await dlg.getByRole('switch', { name: title }).uncheck();
	await expect(dlg.locator('li', { hasText: title })).toContainText('Switched off');
	expect((await g.goto(`/book/${mine.slug}`))!.status()).toBe(404);
	// Who booked before can still cancel, after a question.
	expect((await g.goto(`/book/${mine.slug}?booking=nobody`))!.status()).toBe(404);
	await g.goto(change!);
	await expect(g.getByRole('button', { name: 'Pick another time' })).toHaveCount(0);
	await g.getByRole('button', { name: 'Cancel booking' }).click();
	await view('cancel');
	expect(await at(to)).toBe(1);
	await g.getByRole('button', { name: 'Yes, cancel it' }).click();
	await expect(g.getByTestId('booked')).toContainText('cancelled');
	expect(await at(to)).toBe(0);
	await g.goto(change!);
	await expect(g.getByText('This booking is gone')).toBeVisible();
	await expect.poll(async () => (await (await page.request.get(`/api/mail/messages?q=${encodeURIComponent(`subject:"Booking cancelled: ${title}"`)}`)).json()).messages?.length, { timeout: 10_000 }).toBeGreaterThan(0);
	await dlg.locator('li', { hasText: title }).getByRole('button', { name: 'Delete' }).click();
	await page.getByTestId('ask').getByRole('button', { name: 'Delete' }).click();
	await expect(dlg.locator('li', { hasText: title })).toHaveCount(0);
	const mails = (await (await page.request.get(`/api/mail/messages?q=${encodeURIComponent(title)}`)).json()).messages ?? [];
	if (mails.length) await page.request.post('/api/mail/actions', { data: { action: 'trash', ids: mails.map((m: { id: string }) => m.id) }, headers: origin });
	await theirs.close();
});

test('reminders wait for Undo, and for each other', async () => {
	test.setTimeout(120_000);
	const headers = { origin: new URL(page.url()).origin };
	const calendar = (await (await page.request.get('/api/cal/calendars')).json())[0].id;
	const ids: string[] = [];
	const names = [`Dentist ${tag}`, `Train ${tag}`];
	for (const [i, title] of names.entries()) {
		const start = new Date(Date.now() + (4 + i) * 60_000); // told in this order
		ids.push((await (await page.request.post('/api/cal/event', { data: { calendar, title, start, end: new Date(+start + 600_000), reminder: 10 }, headers })).json()).id);
	}
	await page.goto('/mail');
	await page.getByRole('button', { name: 'Compose' }).first().click();
	await page.locator('.compose .c-body').click();
	await page.keyboard.type('Never mind');
	await page.waitForTimeout(3000); // the reminders come five seconds in
	await page.locator('.compose').getByRole('button', { name: 'Discard draft' }).click();
	const toast = page.locator('.toast.show');
	await expect(toast.getByRole('button', { name: 'Undo' })).toBeVisible();
	await page.waitForTimeout(3500);
	await expect(toast.getByRole('button', { name: 'Undo' })).toBeVisible();
	// What other tests set off waits its turn as well.
	for (const name of names) await expect(toast).toContainText(name, { timeout: 45_000 });
	for (const id of ids) await page.request.post('/api/cal/delete', { data: { id }, headers });
});

test('new events start out as the settings say', async () => {
	await page.goto('/mail?view=calendar&date=2027-08-18');
	await expect(cols()).toHaveCount(7);
	const settings = page.getByRole('dialog', { name: 'Settings' });
	const open = async () => {
		await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
		await settings.getByRole('button', { name: 'Calendar', exact: true }).click();
	};
	const times = async () => [await dialog().getByLabel('Start time').inputValue(), await dialog().getByLabel('End time').inputValue(), await dialog().getByTestId('ev-reminder').inputValue()];
	// On the Saturday: series of other tests go on on weekdays.
	const click = async () => {
		await expect(page.locator('.cal-head .spinner')).toBeHidden();
		const b = (await cols().nth(6).boundingBox())!;
		await page.mouse.click(b.x + 20, b.y + 10 * HOUR + 4);
		await expect(dialog()).toBeVisible();
	};
	await click();
	expect(await times()).toEqual(['10:00', '11:00', '15']);
	await page.keyboard.press('Escape');
	await open();
	await settings.getByLabel('Length').selectOption('30');
	await settings.getByLabel('Reminder').selectOption('5');
	await settings.getByTestId('event-early').click();
	await settings.getByTestId('event-early').scrollIntoViewIfNeeded();
	await shot('new-events-setting');
	await page.keyboard.press('Escape');
	await expect(settings).toHaveCount(0);
	await click();
	expect(await times()).toEqual(['10:00', '10:25', '5']);
	// All day it has another reminder; back to hours, the usual one.
	const allDay = dialog().getByLabel('All day');
	await allDay.check();
	await expect(dialog().getByTestId('ev-reminder')).toHaveValue('-1');
	await allDay.uncheck();
	expect(await times()).toEqual(['10:00', '10:25', '5']);
	await page.keyboard.press('Escape');
	await page.getByTestId('ask').getByRole('button', { name: 'Discard' }).click({ timeout: 1500 }).catch(() => {});
	await expect(dialog()).toHaveCount(0);
	// What is drawn keeps the time it was drawn over.
	await draw(6, 13, 15);
	expect((await times()).slice(0, 2)).toEqual(['13:00', '15:00']);
	await page.keyboard.press('Escape');
	// Kept, also after a reload; and put back.
	await page.reload();
	await expect(cols()).toHaveCount(7);
	await open();
	await expect(settings.getByLabel('Length')).toHaveValue('30');
	await expect(settings.getByLabel('Reminder')).toHaveValue('5');
	await settings.getByLabel('Length').selectOption('60');
	await settings.getByLabel('Reminder').selectOption('15');
	await settings.getByTestId('event-early').click();
	await expect(settings.getByTestId('event-early')).toHaveAttribute('aria-checked', 'false');
	await page.waitForTimeout(800); // saved
});

test('the address knows the day, and reloading stays there', async () => {
	await page.goto('/mail?view=calendar&date=2027-03-10');
	const head = page.locator('.cal-head h2');
	await expect(head).toHaveText('Mar 7 – 13, 2027');
	await press('j');
	await expect(page).toHaveURL(/view=calendar&date=2027-03-17$/);
	await page.reload();
	await expect(head).toHaveText('Mar 14 – 20, 2027');
	// Today needs no date. A moment is a day by the clock here.
	await press('t');
	await expect(page).toHaveURL(/view=calendar$/);
	const week = (await head.textContent())!;
	await page.goto('/mail?view=calendar&date=2027-03-10T12:00:00Z');
	await expect(head).toHaveText('Mar 7 – 13, 2027');
	await page.goto('/mail?view=calendar&date=nonsense');
	await expect(head).toHaveText(week);
});

test('an event is dragged between all day and the hours, and made longer at either end', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const at = (n: number, h = 0) => new Date(2027, 4, n, h);
	const title = `Offsite ${tag}`;
	const made = await page.request.post('/api/cal/event', { data: { id: '', calendar: calendars[0].id, title, start: at(11, 10), end: at(11, 12), allDay: false, location: '', description: 'Bring shoes', repeat: '' } });
	expect(made.ok(), await made.text()).toBe(true);
	const saved = async () => ((await (await page.request.get(`/api/cal/events?from=${at(3).toISOString()}&to=${at(30).toISOString()}`)).json()) as { title: string; start: string; end: string; allDay: boolean; description: string }[]).filter((e) => e.title === title).map((e) => [e.allDay, e.allDay ? e.start.slice(0, 10) : new Date(e.start).toISOString(), e.allDay ? e.end.slice(0, 10) : new Date(e.end).toISOString(), e.description]);
	const timed = (a: Date, b: Date) => [[false, a.toISOString(), b.toISOString(), 'Bring shoes']];
	const whole = (a: string, b: string) => [[true, `2027-05-${a}`, `2027-05-${b}`, 'Bring shoes']]; // ends as the day after begins
	await page.goto('/mail?view=calendar&date=2027-05-12');
	const month = page.locator('.cal-head h2');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await press('w');
	for (let i = 0; i < 30 && !(await page.locator(`.col[data-day="${+at(12)}"]`).count()); i++) await page.locator('.cal-head').getByRole('button', { name: 'Later', exact: true }).click();
	await expect(month).toContainText('2027');
	const top = (n: number) => page.locator(`.allday[data-day="${+at(n)}"]`), col = (n: number) => page.locator(`.col[data-day="${+at(n)}"]`);
	const box = async (l: ReturnType<typeof page.locator>) => (await l.boundingBox())!;
	const bar = page.locator('.allday .bar', { hasText: title });
	const pull = async (from: [number, number], to: [number, number], look?: string) => {
		await page.mouse.move(...from);
		await page.mouse.down();
		await page.mouse.move((from[0] + to[0]) / 2, (from[1] + to[1]) / 2, { steps: 4 });
		await page.mouse.move(...to, { steps: 4 });
		if (look) await shot(look);
		await page.mouse.up();
	};
	const mid = (b: { x: number; y: number; width: number; height: number }): [number, number] => [b.x + b.width / 2, b.y + b.height / 2];
	// Its upper edge: it begins an hour later, and ends when it did.
	await ev(title).scrollIntoViewIfNeeded();
	let b = await box(ev(title));
	await pull([b.x + b.width / 2, b.y + 2], [b.x + b.width / 2, b.y + 2 + HOUR]);
	await expect.poll(saved).toEqual(timed(at(11, 11), at(11, 12)));
	// Up to the row of days, a day later.
	b = await box(ev(title));
	await pull([b.x + 15, b.y + 14], mid(await box(top(12))), 'to-allday');
	await expect.poll(saved).toEqual(whole('12', '13'));
	await expect(bar).toHaveCount(1);
	await expect(ev(title)).toHaveCount(0);
	// Longer at its end, then at its beginning, then shorter than a day: one stays.
	b = await box(bar);
	await pull([b.x + b.width - 3, b.y + b.height / 2], mid(await box(top(14))), 'stretched');
	await expect.poll(saved).toEqual(whole('12', '15'));
	await expect(peek()).toBeHidden();
	b = await box(bar);
	await pull([b.x + 3, b.y + b.height / 2], mid(await box(top(11))));
	await expect.poll(saved).toEqual(whole('11', '15'));
	b = await box(bar);
	await pull([b.x + b.width - 3, b.y + b.height / 2], mid(await box(top(10))));
	await expect.poll(saved).toEqual(whole('11', '12'));
	// Undo takes back the last step.
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect.poll(saved).toEqual(whole('11', '15'));
	// Called off with Escape, it is as it was.
	b = await box(bar);
	await page.mouse.move(b.x + b.width - 3, b.y + b.height / 2);
	await page.mouse.down();
	await page.mouse.move(...mid(await box(top(12))), { steps: 4 });
	await page.keyboard.press('Escape');
	await page.mouse.up();
	await expect.poll(async () => Math.round((await box(bar)).width)).toBe(Math.round(b.width));
	// Down into the hours, where it lasts as long as a new one.
	const c = await box(col(13));
	b = await box(bar);
	await pull([b.x + 30, b.y + b.height / 2], [c.x + c.width / 2, c.y + 14 * HOUR + 4], 'to-hours');
	await expect.poll(saved).toEqual(timed(at(13, 14), at(13, 15)));
	await expect(ev(title)).toHaveCount(1);
	await expect(bar).toHaveCount(0);
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect.poll(saved).toEqual(whole('11', '15'));
	// In the month, across the end of a week.
	await press('m');
	const cell = (n: number) => page.locator(`.mday[data-day="${+at(n)}"]`);
	b = await box(page.locator('.mday .bar', { hasText: title }));
	await pull([b.x + b.width - 3, b.y + b.height / 2], mid(await box(cell(18))));
	await expect.poll(saved).toEqual(whole('11', '19'));
	await expect(page.locator('.mday .bar', { hasText: title })).toHaveCount(2);
	await shot('stretched-month');
	await press('w');
});

test('files of an event: linked, picked, opened and removed', async () => {
	const t = `Files ${tag}`;
	await page.goto('/mail?view=calendar&date=2027-05-12');
	await expect(cols()).toHaveCount(7);
	const files = dialog().getByTestId('event-files').locator('li');
	await draw(6, 9, 10);
	await dialog().locator('.ev-title').fill(t);
	await dialog().getByRole('button', { name: 'Add link' }).click();
	const address = dialog().getByLabel('Link address');
	await address.fill('javascript:alert(1)');
	await address.press('Enter');
	await expect(dialog().getByRole('alert')).toHaveText("That isn't a web address.");
	await address.fill('files.test/a/Budget%202027.xlsx');
	await address.press('Enter');
	await expect(files).toHaveText(['Budget 2027.xlsx']);
	let n = 1;
	// With the provider's file picker (PETREL_FILES=keel Office=https://office.test/pick).
	if (await dialog().getByTestId('event-pick').count()) {
		await page.context().route('https://office.test/**', (r) => r.fulfill({ contentType: 'text/html', body: `<script>
			opener.postMessage({ type: 'filepicker.ready', mode: 'open' }, '*');
			opener.postMessage({ type: 'filepicker.links', links: [{ name: 'Agenda.docx', url: 'https://office.test/s/agenda' }] }, '*');
			close();
		</script>` }));
		await dialog().getByTestId('event-pick').click();
		await expect(files).toHaveText(['Budget 2027.xlsx', 'Agenda.docx']);
		await page.context().unroute('https://office.test/**');
		n++;
	}
	// One still being typed is saved too.
	await dialog().getByRole('button', { name: 'Add link' }).click();
	await address.fill('https://files.test/notes');
	await shot('files-edit');
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(dialog()).toHaveCount(0);
	await ev(t).click();
	await expect(peek().getByTestId('event-files').locator('li')).toHaveCount(n + 1);
	await expect(peek().getByRole('link', { name: 'Budget 2027.xlsx' })).toHaveAttribute('href', 'https://files.test/a/Budget%202027.xlsx');
	await shot('files-peek');
	await page.getByTestId('peek-edit').click();
	await dialog().getByRole('button', { name: 'Remove file: Budget 2027.xlsx' }).click();
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(dialog()).toHaveCount(0);
	await ev(t).click();
	await expect(peek().getByTestId('event-files').locator('li')).toHaveCount(n);
	await page.keyboard.press('Escape');

	// One inside the event, as Outlook sends it.
	const cal = await page.evaluate(async () => (await (await fetch('/api/cal/calendars')).json())[0].id as string);
	const put = await page.request.post(`/api/cal/import?calendar=${encodeURIComponent(cal)}`, { headers: { 'content-type': 'text/calendar', origin: new URL(page.url()).origin }, data: `BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:in-${tag}\r\nDTSTAMP:20270501T000000Z\r\nDTSTART:20270515T140000Z\r\nDTEND:20270515T150000Z\r\nSUMMARY:Inside ${tag}\r\nATTACH;FMTTYPE=text/html;ENCODING=BASE64;VALUE=BINARY;X-FILENAME=page.html:PGI+SGk8L2I+\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n` });
	expect(put.ok()).toBe(true);
	await page.reload();
	await ev(`Inside ${tag}`).click();
	const inside = peek().getByRole('link', { name: 'page.html' });
	const got = await page.request.get((await inside.getAttribute('href'))!);
	expect(await got.text()).toBe('<b>Hi</b>');
	expect(got.headers()['content-disposition']).toContain('attachment');
	expect(got.headers()['content-type']).toBe('application/octet-stream');
	await page.keyboard.press('Escape');
	expect((await page.request.get('/api/cal/file?event=1~/x&file=abc')).status()).toBeGreaterThanOrEqual(400);
});

test('an event has a colour of its own, and a cancelled one says so', async () => {
	const t = `Paint ${tag}`;
	await page.goto('/mail?view=calendar&cal=week&date=2027-06-05');
	const cal = await page.evaluate(async () => (await (await fetch('/api/cal/calendars')).json())[0].id as string);
	const put = await page.request.post(`/api/cal/import?calendar=${encodeURIComponent(cal)}`, { headers: { 'content-type': 'text/calendar', origin: new URL(page.url()).origin }, data: `BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:off-${tag}\r\nDTSTAMP:20270501T000000Z\r\nDTSTART:20270605T140000Z\r\nDTEND:20270605T150000Z\r\nSUMMARY:Off ${tag}\r\nSTATUS:CANCELLED\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n` });
	expect(put.ok()).toBe(true);
	await page.reload();
	await expect(ev(`Off ${tag}`).locator('b')).toHaveCSS('text-decoration-line', 'line-through');
	await ev(`Off ${tag}`).click();
	await expect(peek()).toContainText('Cancelled');
	await page.keyboard.press('Escape');

	const colour = () => ev(t).evaluate((e) => getComputedStyle(e).borderInlineStartColor);
	await draw(6, 9, 10);
	await dialog().getByPlaceholder('Title').fill(t);
	await dialog().getByRole('radio', { name: 'Green' }).click();
	await expect(dialog().getByRole('radio', { name: 'Green' })).toHaveAttribute('aria-checked', 'true');
	await shot('color-edit');
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(dialog()).toHaveCount(0);
	await expect.poll(colour).toBe('rgb(46, 139, 87)');
	// Another one with a right-click, and back.
	await ev(t).click({ button: 'right' });
	await shot('color-menu');
	await page.getByTestId('event-menu').getByRole('radio', { name: 'Red' }).click();
	await expect.poll(colour).toBe('rgb(220, 20, 60)');
	await page.locator('.toast.show:not(.news)').getByRole('button', { name: 'Undo' }).click();
	await expect.poll(colour).toBe('rgb(46, 139, 87)');
	await ev(t).click({ button: 'right' });
	await page.getByTestId('event-menu').getByRole('radio', { name: 'Color of the calendar' }).click();
	await expect.poll(colour).not.toBe('rgb(46, 139, 87)');
	await page.reload();
	await expect(ev(t)).toBeVisible();
	expect(await colour()).not.toBe('rgb(46, 139, 87)');
});

test('public holidays are worked out right', () => {
	const names = (r: HolidayRegion, day: string) => holidaysOn(r, new Date(day + 'T12:00')).map((h) => h.name + (h.part ? '?' : '') + (h.instead ? '+' : '')).join();
	for (const [r, day, want] of [
		['de', '2026-04-03', 'goodFriday'], ['de', '2026-04-06', 'easterMonday'], ['de', '2027-03-29', 'easterMonday'], ['de', '2027-05-06', 'ascension'],
		['de', '2026-05-25', 'whitMonday'], ['de', '2026-10-03', 'unity'], ['de', '2026-10-31', ''], ['de', '2026-06-04', ''],
		['de-by', '2026-06-04', 'corpusChristi'], ['de-by', '2026-08-15', 'assumption?'], ['de-sl', '2026-08-15', 'assumption'], ['de-by', '2026-01-06', 'epiphany'],
		['de-sn', '2026-11-18', 'repentance'], ['de-sn', '2027-11-17', 'repentance'], ['de-sn', '2023-11-22', 'repentance'], ['de-hh', '2026-10-31', 'reformation'],
		['de-be', '2026-03-08', 'women'], ['de-be', '2026-05-08', ''], ['de-th', '2026-09-20', 'children'], ['de-bb', '2026-04-05', 'easter'], ['de-nw', '2026-11-01', 'allSaints'],
		['at', '2026-04-03', ''], ['at', '2026-10-26', 'atNational'], ['at', '2026-12-08', 'immaculate'], ['ch', '2026-08-01', 'swiss'], ['ch', '2026-05-14', 'ascension'],
		['us', '2026-11-26', 'thanksgiving'], ['us', '2027-05-31', 'memorial'], ['us', '2027-07-04', 'independence'], ['us', '2027-07-05', 'independence+'], ['us', '2027-12-31', 'newYear+'], ['us', '2027-01-18', 'king'],
		['gb', '2027-12-27', 'christmas+'], ['gb', '2027-12-28', 'boxing+'], ['gb', '2026-12-28', 'boxing+'], ['gb', '2026-08-31', 'summer'], ['gb', '2028-01-03', 'newYear+']
	] as [HolidayRegion, string, string][])
		expect(names(r, day), `${r} ${day}`).toBe(want);
	expect(dayOff('de-by', new Date(2026, 7, 15))).toBe(false); // in some towns only
	expect(dayOff(undefined, new Date(2026, 11, 25))).toBe(false);
});

test('the calendar shows the public holidays of the place chosen', async () => {
	const holiday = (name: string) => page.getByTestId('cal-holiday').filter({ hasText: name });
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail?view=calendar&date=2027-05-27');
	const view = (v: string) => page.locator('.view-pick').selectOption(v);
	await view('week');
	await expect(cols().first()).toBeVisible();
	await expect(page.getByTestId('cal-holiday')).toHaveCount(0);
	// Found by the + beside the calendars.
	await page.getByRole('button', { name: 'Subscribe to a calendar' }).or(page.locator('.sec-add[aria-expanded]')).last().click();
	await page.getByRole('menuitem', { name: 'Show public holidays' }).click();
	const settings = page.getByRole('dialog', { name: 'Settings' });
	const saved = page.waitForResponse((r) => r.url().includes('/api/mail/prefs') && r.request().method() !== 'GET');
	await settings.getByTestId('holidays').selectOption('de-by');
	await saved;
	await settings.getByTestId('holidays').scrollIntoViewIfNeeded();
	await shot('holidays-set');
	await page.keyboard.press('Escape');
	await expect(settings).toHaveCount(0);
	// Thursday, shaded like a day off.
	await expect(holiday('Corpus Christi')).toBeVisible();
	await expect(cols().nth(4)).toHaveAttribute('style', /--ws: ?24/);
	await expect(cols().nth(3)).toHaveAttribute('style', /--ws: ?9/);
	await shot('holidays-week');
	await view('month');
	await expect(holiday('Whit Monday')).toBeVisible();
	await expect(holiday('Ascension Day')).toBeVisible();
	const mini = page.getByTestId('mini-month');
	await expect(mini.getByRole('button', { name: /May 12, 2027, \d+ events$/ })).toHaveClass(/busy/);
	await expect(mini.getByRole('button', { name: 'Monday, May 17, 2027, Whit Monday' })).toHaveClass(/off/);
	await expect(mini.getByRole('button', { name: 'Thursday, May 20, 2027', exact: true })).not.toHaveClass(/busy|off/);
	await shot('holidays-month');
	await page.emulateMedia({ media: 'print' });
	await page.evaluate(() => dispatchEvent(new Event('beforeprint')));
	await expect(page.locator('.cal-print')).toContainText('Whit Monday');
	await page.evaluate(() => dispatchEvent(new Event('afterprint')));
	await page.emulateMedia({ media: 'screen' });
	await view('agenda');
	await expect(holiday('Corpus Christi')).toBeVisible();
	await view('year');
	await expect(page.getByTestId('cal-year').getByRole('button', { name: /Corpus Christi/ })).toBeVisible();
	// Hidden like a calendar, and shown again.
	await view('month');
	const box = page.getByTestId('cal-holidays');
	await box.click();
	await expect(page.getByTestId('cal-holiday')).toHaveCount(0);
	await box.click();
	await expect(holiday('Whit Monday')).toBeVisible();
	await view('week');
	// No free times are offered on one: here it's the day before.
	const later = await page.context().newPage();
	await later.clock.setFixedTime(new Date(2027, 4, 26, 8));
	await later.goto('/mail');
	await later.getByRole('button', { name: 'Compose' }).first().click();
	await later.getByTestId('availability').click();
	await expect(later.locator('.av-day').first()).toContainText('Wed');
	await expect(later.locator('.av-day').nth(1)).toContainText('Fri');
	await later.close();
	await page.request.fetch('/api/mail/prefs', { method: 'PATCH', headers: { origin: new URL(page.url()).origin }, data: { holidays: null } });
	await page.goto('/mail?view=calendar');
});

test('where I work stands under the day, once or every week', async () => {
	await page.goto('/mail?view=calendar&date=2027-11-08');
	await expect(page.locator('.cal-head h2')).toHaveText('Nov 7 – 13, 2027');
	const menu = page.getByTestId('workplace');
	const day = (name: string) => menu.getByRole('button', { name });
	const at = (name: string) => page.getByRole('button', { name: `Where I work, ${name}` });
	const wps = page.locator('.wp');
	const height = () => page.locator('.tgrid-head').evaluate((e) => e.clientHeight);
	const plain = await height();
	// Three days at once, every week.
	await page.getByTestId('workplace-set').click();
	await expect(day('Sunday')).toHaveAttribute('aria-pressed', 'true');
	for (const d of ['Monday', 'Tuesday', 'Wednesday', 'Sunday']) await day(d).click();
	await expect(day('Sunday')).toHaveAttribute('aria-pressed', 'false');
	await menu.getByLabel('Every week').check();
	await shot('workplace-menu');
	await menu.getByRole('button', { name: 'Home' }).click();
	await expect(page.locator('.toast.show')).toContainText('Place of work saved');
	await expect(wps).toHaveText(['Home', 'Home', 'Home']);
	// It isn't one of the day's events, and takes no time.
	await expect(page.locator('.allday .chip-ev', { hasText: 'Home' })).toHaveCount(0);
	const { events } = { events: (await (await page.request.get(`/api/cal/events?from=${new Date(2027, 10, 8).toISOString()}&to=${new Date(2027, 10, 9).toISOString()}`)).json()) as { place?: string; show?: string; allDay: boolean; reminder?: number }[] };
	expect(events.filter((e) => e.place).map((e) => [e.place, e.show, e.allDay, e.reminder ?? -1])).toEqual([['home', 'free', true, -1]]);
	// One day of one week is another place, and Undo takes that back.
	await press('j');
	await expect(page.locator('.cal-head h2')).toHaveText('Nov 14 – 20, 2027');
	await expect(wps).toHaveText(['Home', 'Home', 'Home']);
	await at('Tuesday').click();
	await expect(menu.getByRole('button', { name: 'Home' })).toHaveAttribute('aria-pressed', 'true');
	await menu.getByLabel('Another place').fill('Customer in Lisbon');
	await page.keyboard.press('Enter');
	await expect(at('Tuesday')).toHaveText('Customer in Lisbon');
	await expect(wps).toHaveText(['Home', 'Customer in Lisbon', 'Home']);
	await shot('workplace');
	await page.locator('.toast.show').getByRole('button', { name: 'Undo' }).click();
	await expect(wps).toHaveText(['Home', 'Home', 'Home']);
	// From here on the office on Mondays; the week before stays.
	await at('Monday').click();
	await menu.getByLabel('Every Monday').check();
	await menu.getByRole('button', { name: 'Office' }).click();
	await expect(wps).toHaveText(['Office', 'Home', 'Home']);
	await press('j');
	await expect(page.locator('.cal-head h2')).toHaveText('Nov 21 – 27, 2027');
	await expect(wps).toHaveText(['Office', 'Home', 'Home']);
	await press('k');
	await press('k');
	await expect(page.locator('.cal-head h2')).toHaveText('Nov 7 – 13, 2027');
	await expect(wps).toHaveText(['Home', 'Home', 'Home']);
	await press('m');
	await expect(page.locator('.wp-m')).not.toHaveCount(0);
	await shot('workplace-month');
	await press('w');
	// Escape closes it, a phone shows the symbols.
	await page.getByTestId('workplace-set').click();
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await page.setViewportSize({ width: 390, height: 780 });
	await page.locator('.view-pick').selectOption('week');
	await expect(wps).toHaveCount(3);
	await wps.first().click();
	await expect(menu).toBeInViewport({ ratio: 1 });
	await shot('workplace-phone');
	await page.keyboard.press('Escape');
	await page.setViewportSize({ width: 1280, height: 860 });
	// Taken away for good.
	await page.goto('/mail?view=calendar&date=2027-11-08');
	await at('Monday').click();
	for (const d of ['Tuesday', 'Wednesday']) await day(d).click();
	await menu.getByLabel('Every week').check();
	await menu.getByRole('button', { name: 'Remove' }).click();
	await expect(wps).toHaveCount(0);
	expect(await height()).toBe(plain);
	await press('j');
	await expect(page.locator('.cal-head h2')).toHaveText('Nov 14 – 20, 2027');
	await expect(at('Tuesday')).toHaveCount(0);
	// The office is a series of its own by now.
	await at('Monday').click();
	await menu.getByLabel('Every Monday').check();
	await menu.getByRole('button', { name: 'Remove' }).click();
	await expect(wps).toHaveCount(0);
	const left = async () => ((await (await page.request.get(`/api/cal/events?from=${new Date(2027, 10, 1).toISOString()}&to=${new Date(2027, 11, 31).toISOString()}`)).json()) as { place?: string }[]).filter((e) => e.place).length;
	await expect.poll(left, { timeout: 12_000 }).toBe(0);
});

test('a new event stands in the calendar at once, and is not lost if it cannot be saved', async () => {
	await page.goto('/mail?view=calendar&date=2027-06-09');
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	const t = `At once ${tag}`;
	let waiting: ((ok: boolean) => void) | undefined;
	/** Answers the request once it is there. */
	const answer = async (ok: boolean) => {
		await expect.poll(() => !!waiting).toBe(true);
		waiting!(ok);
		waiting = undefined;
	};
	await page.route('**/api/cal/event', async (r) => ((await new Promise<boolean>((done) => (waiting = done))) ? r.continue() : r.abort()));
	await draw(3, 9, 10);
	await dialog().locator('.ev-title').fill(t);
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(dialog()).toBeHidden();
	await expect(ev(t)).toHaveCount(1);
	// Clicked before it is saved, it opens once it is.
	await ev(t).click();
	await expect(peek()).toBeHidden();
	await answer(true);
	await expect(peek()).toContainText(t);
	await expect(ev(t)).toHaveCount(1);
	await page.keyboard.press('Escape');
	// The same for a change, but this one fails.
	await ev(t).click();
	await page.getByTestId('peek-edit').click();
	await dialog().locator('.ev-title').fill(`${t} moved`);
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(ev(`${t} moved`)).toHaveCount(1);
	await expect(ev(t)).toHaveCount(1);
	await answer(false);
	await expect(dialog().locator('.ev-title')).toHaveValue(`${t} moved`);
	await expect(ev(`${t} moved`)).toHaveCount(0);
	await page.unroute('**/api/cal/event');
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect(dialog()).toBeHidden();
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	await page.reload();
	await expect(ev(`${t} moved`)).toHaveCount(1);
});

test('a series changes on every day at once, and is as before if it cannot be saved', async () => {
	await page.goto('/mail?view=calendar&date=2027-07-07');
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	const t = `Stand-up ${tag}`;
	await draw(1, 9, 10);
	await dialog().locator('.ev-title').fill(t);
	await dialog().getByLabel('Repeat').selectOption('daily');
	await dialog().getByRole('button', { name: 'Save' }).click();
	await expect.poll(() => where(t)).toBe('1,2,3,4,5,6');
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	const on = (day: number, title = t) => cols().nth(day).locator('.ev', { hasText: title });
	let waiting: ((ok: boolean) => void) | undefined;
	const answer = async (ok: boolean) => {
		await expect.poll(() => !!waiting).toBe(true);
		waiting!(ok);
		waiting = undefined;
	};
	await page.route('**/api/cal/event', async (r) => ((await new Promise<boolean>((done) => (waiting = done))) ? r.continue() : r.abort()));
	const change = async (day: number, title: string, which: string) => {
		await on(day).click();
		await page.keyboard.press('e');
		await dialog().locator('.ev-title').fill(title);
		await dialog().getByRole('button', { name: 'Save' }).click();
		await scope(which).click();
	};
	// All of them, which fails: the form is back, and so are the days.
	await change(3, `Sync ${tag}`, 'All events');
	await expect(dialog()).toBeHidden();
	expect(await where(`Sync ${tag}`)).toBe('1,2,3,4,5,6');
	expect(await where(t)).toBe('');
	await answer(false);
	await expect(dialog().locator('.ev-title')).toHaveValue(`Sync ${tag}`);
	await expect.poll(() => where(t)).toBe('1,2,3,4,5,6');
	await page.keyboard.press('Escape');
	await page.getByRole('button', { name: 'Discard' }).click();
	await expect(dialog()).toBeHidden();
	// One, then the ones after another.
	await change(2, `Once ${tag}`, 'Only this event');
	await expect.poll(() => where(t)).toBe('1,3,4,5,6');
	expect(await where(`Once ${tag}`)).toBe('2');
	await answer(true);
	await expect(page.locator('.soon')).toHaveCount(0);
	await change(4, `Later ${tag}`, 'This and all following');
	await expect.poll(() => where(`Later ${tag}`)).toBe('4,5,6');
	expect(await where(t)).toBe('1,3');
	// Clicked meanwhile, that day opens once it is saved, beside it.
	const spot = (await on(5, `Later ${tag}`).boundingBox())!;
	await on(5, `Later ${tag}`).click();
	await expect(peek()).toBeHidden();
	await answer(true);
	await expect(peek()).toContainText('July 9');
	const card = (await peek().boundingBox())!;
	expect(card.x + card.width <= spot.x + 2 || card.x >= spot.x + spot.width - 2).toBe(true);
	await page.keyboard.press('Escape');
	await expect(page.locator('.soon')).toHaveCount(0);
	expect([await where(t), await where(`Once ${tag}`), await where(`Later ${tag}`)]).toEqual(['1,3', '2', '4,5,6']);
	// Dragged, the others go along; not the one changed on its own.
	const from = (await on(1).boundingBox())!;
	await page.mouse.move(from.x + 15, from.y + 12);
	await page.mouse.down();
	await page.mouse.move(from.x + 15, from.y + 12 + 2 * HOUR, { steps: 5 });
	await page.mouse.up();
	await scope('All events').click();
	await expect(on(3)).toContainText('11:00 AM');
	await expect(on(1)).toContainText('11:00 AM');
	await expect(on(2, `Once ${tag}`)).toContainText('9:00 AM');
	await answer(false);
	await expect(on(3)).toContainText('9:00 AM');
	await expect(on(1)).toContainText('9:00 AM');
	await page.unroute('**/api/cal/event');
});

test('two events moved one after the other both stay where they were put', async () => {
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const [a, b] = [`First ${tag}`, `Second ${tag}`];
	for (const [title, day] of [[a, 3], [b, 5]] as const) expect((await page.request.post('/api/cal/event', { data: { id: '', calendar: calendars[0].id, title, start: new Date(2027, 7, day, 9), end: new Date(2027, 7, day, 10), allDay: false, location: '', description: '', repeat: '' } })).ok()).toBe(true);
	await page.goto('/mail?view=calendar&date=2027-08-04');
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	const held: (() => void)[] = [];
	await page.route('**/api/cal/event', async (r) => (await new Promise<void>((go) => held.push(go)), r.continue()));
	const down = async (title: string) => {
		const x = (await ev(title).boundingBox())!;
		await page.mouse.move(x.x + 15, x.y + 12);
		await page.mouse.down();
		await page.mouse.move(x.x + 15, x.y + 12 + 2 * HOUR, { steps: 5 });
		await page.mouse.up();
		await expect(ev(title)).toContainText('11:00 AM');
	};
	await down(a);
	await down(b);
	await expect.poll(() => held.length).toBe(2);
	// The first is saved, and the calendar read again: without the second.
	const list = page.waitForResponse((x) => x.url().includes('/api/cal/events?'));
	held[0]();
	await (await list).finished();
	await expect(page.locator('.cal-head .spinner')).toBeHidden();
	await page.waitForTimeout(150);
	expect(await ev(b).innerText()).toContain('11:00 AM');
	await expect(ev(a)).toContainText('11:00 AM');
	const last = page.waitForResponse('**/api/cal/event');
	held[1]();
	expect((await last).ok()).toBe(true);
	await page.unrouteAll({ behavior: 'wait' });
	await page.reload();
	for (const x of [a, b]) await expect(ev(x)).toContainText('11:00 AM');
});

test('a click on a time lists the times, the end with how long it makes the event', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail?view=calendar');
	await page.getByRole('button', { name: 'New event' }).first().click();
	const form = page.getByRole('dialog', { name: 'New event' });
	const start = form.locator('input[type=time]').first();
	const end = form.locator('input[type=time]').last();
	const list = page.locator('.time-list');
	await form.getByLabel('Starts').fill('2027-07-05');
	await start.fill('10:00');
	await end.fill('11:00');
	await start.click();
	await expect(list.getByRole('option')).toHaveCount(48);
	await expect(list.getByRole('option', { selected: true })).toHaveText('10:00 AM');
	await expect(list.getByRole('option', { selected: true })).toBeInViewport({ ratio: 1 });
	await list.getByRole('option', { name: '1:30 PM', exact: true }).click();
	await expect(list).toHaveCount(0);
	await expect(start).toHaveValue('13:30');
	await expect(end).toHaveValue('14:30');
	await end.click();
	await expect(list.getByRole('option').first()).toHaveText('1:45 PM 15 min');
	await expect(list.getByRole('option', { selected: true })).toHaveText('2:30 PM 1 hr');
	await expect(list.getByRole('option').last()).toHaveText('11:30 PM 10 hr');
	await shot('time-list');
	// Escape closes the list, not the form.
	await page.keyboard.press('Escape');
	await expect(list).toHaveCount(0);
	await expect(form).toBeVisible();
	await end.click();
	await list.getByRole('option', { name: /^3:00 PM/ }).click();
	await expect(end).toHaveValue('15:00');
	await expect(start).toHaveValue('13:30');
	// It ends on another day: any time.
	await form.getByLabel('Ends').fill('2027-07-06');
	await end.click();
	await expect(list.getByRole('option')).toHaveCount(48);
	await page.keyboard.press('Tab');
	await page.keyboard.press('Escape');
	await page.keyboard.press('Escape');
	await page.goto('/mail');
});

test('a double click on an event still being saved edits it', async () => {
	const t = `Swift ${tag}`;
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail?view=calendar');
	await press('w');
	for (let i = 0; i < 6; i++) await press('j');
	await page.route('**/api/cal/**', async (route) => {
		if (route.request().method() === 'POST') await new Promise((r) => setTimeout(r, 900));
		await route.continue();
	});
	await draw(2, 13, 14);
	await page.keyboard.type(t);
	await page.keyboard.press('Enter');
	await expect(ev(t)).toHaveCount(1);
	await ev(t).dblclick();
	await expect(dialog().locator('.ev-title')).toHaveValue(t);
	await page.unrouteAll({ behavior: 'wait' });
	await page.keyboard.press('Escape');
	await expect(dialog()).toHaveCount(0);
	await page.goto('/mail');
});

test('an event is moved and deleted while it is still being saved', async () => {
	const errors: string[] = [];
	const note = (e: Error) => errors.push(e.message);
	page.on('pageerror', note);
	await page.goto('/mail?view=calendar');
	await expect(cols()).toHaveCount(7);
	await page.route('**/api/cal/event', async (r) => {
		await new Promise((done) => setTimeout(done, 1500));
		await r.continue();
	});
	await draw(1, 12, 13);
	await page.keyboard.type('Hasty one');
	await page.keyboard.press('Enter');
	await expect(page.locator('.ev.soon', { hasText: 'Hasty one' })).toBeVisible();
	await drag('Hasty one', 1, 1);
	await drag('Hasty one', 1, 1);
	expect(await where('Hasty one')).toBe('3');
	const stored = page.waitForResponse((r) => r.url().endsWith('/api/cal/event') && JSON.parse(r.request().postData() ?? '{}').id);
	await stored;
	await draw(5, 12, 13);
	await page.keyboard.type('Hasty two');
	await page.keyboard.press('Enter');
	await expect(page.locator('.ev.soon', { hasText: 'Hasty two' })).toBeVisible();
	const gone = page.waitForResponse((r) => r.url().endsWith('/api/cal/delete'), { timeout: 20_000 });
	await ev('Hasty two').first().focus();
	await page.keyboard.press('Delete');
	await expect(ev('Hasty two')).toHaveCount(0);
	expect((await gone).status()).toBeLessThan(300);
	await page.unrouteAll({ behavior: 'wait' });
	await page.reload();
	await expect(ev('Hasty one').first()).toBeVisible();
	expect(await where('Hasty one')).toBe('3');
	await expect(ev('Hasty one').first()).toContainText('2:00');
	await expect(ev('Hasty two')).toHaveCount(0);
	page.off('pageerror', note);
	expect(errors).toEqual([]);
});

test('the calendar has keys of its own, which can be changed', async () => {
	await page.goto('/mail?view=calendar');
	await expect(cols()).toHaveCount(7);
	const help = page.locator('.help');
	const key = (id: string) => help.locator(`[data-key="${id}"]`);
	await press('?');
	// All of it can be reached.
	await help.locator('.help-ops .hk').last().scrollIntoViewIfNeeded();
	await expect(help.locator('.help-ops .hk').last()).toBeInViewport({ ratio: 1 });
	await key('calDay').click();
	await page.keyboard.press('w');
	await expect(key('calDay')).toHaveText('W');
	await expect(key('calWeek')).toHaveText('D');
	await expect(help).toContainText('“Week” is now D.');
	// The same key may do something else in mail.
	await key('calNew').click();
	await page.keyboard.press('r');
	await expect(key('calNew')).toHaveText('R');
	await expect(key('reply')).toHaveText('R');
	await shot('own-keys');
	// The window closes while they are on their way: they're kept.
	// (What a closing page sends goes past this route, to the server.)
	await page.route('**/api/mail/prefs', (r) => (r.request().method() === 'PATCH' ? new Promise<void>(() => {}) : r.continue()));
	await page.waitForRequest((r) => r.url().endsWith('/api/mail/prefs') && r.method() === 'PATCH');
	await page.reload();
	await page.unroute('**/api/mail/prefs');
	await expect(async () => {
		await page.context().clearCookies({ name: 'petrel_prefs' }); // what the server has
		await page.reload();
		await expect(cols()).toHaveCount(7);
		await press('?');
		await expect(key('calNew')).toHaveText('R', { timeout: 500 });
	}).toPass({ timeout: 6000 });
	await page.keyboard.press('Escape');
	await expect(help).toHaveCount(0);
	await press('w');
	await expect(cols()).toHaveCount(1);
	await press('d');
	await expect(cols()).toHaveCount(7);
	await press('c');
	await expect(dialog()).toHaveCount(0);
	await press('r');
	await expect(dialog()).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(dialog()).toHaveCount(0);
	await press('?');
	await page.getByTestId('keys-reset').click();
	await expect(key('calDay')).toHaveText('D');
	await page.waitForResponse('**/api/mail/prefs');
	await page.keyboard.press('Escape');
	await press('w');
	await expect(cols()).toHaveCount(7);
});
