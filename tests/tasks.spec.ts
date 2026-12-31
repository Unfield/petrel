import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { typedWhen } from '../src/lib/mail/when';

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

const shot = async (n: string) => process.env.SHOTS && (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/tasks-${n}.png` }));
const rows = () => page.locator('.list .row:not(.skeleton)');
const panel = () => page.getByTestId('tasks');
const task = (title: string) => panel().locator('li', { hasText: title });
const group = (name: string) => panel().locator(`h3:text-is("${name}") + ul`);

test('a day typed with a task is when it is due', async () => {
	await page.getByTestId('tasks-nav').click();
	const field = panel().getByRole('textbox', { name: /^New task/ });
	await field.fill(`Send report ${tag} by tomorrow`);
	await expect(panel().getByRole('button', { name: 'No date' })).toContainText('Tomorrow');
	await field.press('Enter');
	await expect(group('Tomorrow').locator('li', { hasText: `Send report ${tag}` })).toBeVisible();
	await expect(task('by tomorrow')).toHaveCount(0);
	// Taken off again, the words stay in the title.
	await field.fill(`Plan tomorrow ${tag}`);
	await panel().getByRole('button', { name: 'No date' }).click();
	await field.press('Enter');
	await expect(group('No date').locator('li', { hasText: `Plan tomorrow ${tag}` })).toBeVisible();
});

test('a task opens to its note and dates', async () => {
	const t = `Send report ${tag}`;
	await task(t).getByRole('button', { name: t }).click();
	const li = panel().locator('li.active');
	await li.getByRole('textbox', { name: 'Note' }).fill('With the numbers of Q4');
	await li.getByRole('button', { name: 'Today' }).click();
	await expect(group('Today').locator('li.active')).toBeVisible();
	await shot('open');
	await page.keyboard.press('Escape');
	await expect(task(t)).toContainText('With the numbers of Q4');
	await page.reload();
	await expect(group('Today').locator('li', { hasText: t })).toContainText('With the numbers of Q4');
});

test('messages become tasks by dragging and with Shift+T', async () => {
	await rows().nth(1).dragTo(panel());
	await expect(panel().getByRole('button', { name: 'Email' })).toHaveCount(1);
	await rows().nth(2).click();
	await expect(page.locator('.reader-head')).toBeVisible();
	await page.keyboard.press('Shift+T');
	await expect(panel().getByRole('button', { name: 'Email' })).toHaveCount(2);
	await shot('mail');
	// Reading goes on beside the list of tasks.
	await panel().getByRole('button', { name: 'Email' }).last().click();
	await expect(page.locator('.subject-line h1')).toBeVisible();
	await expect(panel()).toBeVisible();
});

test('a message is a task at once, and Undo takes it away again', async () => {
	const mails = panel().getByRole('button', { name: 'Email' });
	await expect(mails).toHaveCount(2);
	await rows().nth(3).click();
	await expect(page.locator('.reader-head')).toBeVisible();
	const toast = page.locator('.toast.show:not(.news)');
	const held: ((ok: boolean) => void)[] = [];
	const answer = async (ok: boolean) => {
		await expect.poll(() => held.length).toBeGreaterThan(0);
		held.shift()!(ok);
	};
	await page.route('**/api/cal/tasks', async (r) => (r.request().method() !== 'POST' || (await new Promise<boolean>((done) => held.push(done))) ? r.continue() : r.abort()));
	// It fails: gone again, and said.
	await page.keyboard.press('Shift+T');
	await expect(mails).toHaveCount(3);
	await expect(toast).toContainText('Added to Tasks');
	await answer(false);
	await expect(mails).toHaveCount(2);
	await expect(page.locator('.toast.show.error')).toHaveCount(1);
	// Undone before the server has it, and after.
	for (const early of [true, false]) {
		await page.keyboard.press('Shift+T');
		await expect(mails).toHaveCount(3);
		if (!early) {
			await answer(true);
			await expect(panel().locator('li[inert]')).toHaveCount(0);
		}
		const gone = page.waitForResponse('**/api/cal/delete');
		await toast.getByRole('button', { name: 'Undo' }).click();
		await expect(mails).toHaveCount(2);
		if (early) await answer(true);
		expect((await gone).ok()).toBe(true);
	}
	await page.unroute('**/api/cal/tasks');
	await page.reload();
	await expect(mails).toHaveCount(2);
});

test('ticking off and deleting can be undone', async () => {
	const t = `Plan tomorrow ${tag}`;
	await task(t).getByRole('checkbox').click();
	await expect(task(t)).toHaveCount(0);
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(task(t)).toBeVisible();
	await task(t).getByRole('button', { name: t }).click();
	await panel().getByRole('button', { name: 'Delete task' }).click();
	await expect(task(t)).toHaveCount(0);
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(task(t)).toBeVisible();
});

test('a list on its way does not undo what was ticked off meanwhile', async () => {
	const t = `Meanwhile ${tag}`;
	await panel().getByRole('textbox', { name: /New task/ }).fill(t);
	await page.keyboard.press('Enter');
	await expect(task(t)).toBeVisible();
	// The server's answer from before the click comes after it.
	let slow = 1, held = () => {};
	const asked = new Promise<void>((r) => (held = r));
	await page.route('**/api/cal/tasks', async (r) => {
		if (r.request().method() !== 'GET' || slow-- <= 0) return r.continue();
		const answer = await r.fetch();
		held();
		await new Promise((f) => setTimeout(f, 700));
		await r.fulfill({ response: answer });
	});
	await page.getByTestId('tasks-nav').click();
	await page.getByTestId('tasks-nav').click();
	await asked;
	await task(t).getByRole('checkbox').click();
	await expect(task(t)).toHaveCount(0);
	await page.waitForTimeout(1200);
	await expect(task(t)).toHaveCount(0);
	await page.unroute('**/api/cal/tasks');
});

test('tasks stand in the calendar, and move there', async () => {
	const t = `Send report ${tag}`;
	await page.goto('/mail?view=calendar');
	await page.locator('.cal-head .spinner').waitFor({ state: 'hidden' });
	// Not before the page listens.
	await expect(async () => (await page.keyboard.press('m'), await expect(page.locator('.mday').first()).toBeVisible({ timeout: 700 }))).toPass();
	const chip = page.locator('.chip-task', { hasText: t });
	await expect(page.locator('.mday.today', { has: chip })).toBeVisible();
	const cells = page.locator('.mday');
	const i = await cells.evaluateAll((l) => l.findIndex((x) => x.classList.contains('today')));
	const to = cells.nth(i > 34 ? i - 7 : i + 7);
	await chip.locator('.tname').hover();
	await page.mouse.down();
	const b = (await to.boundingBox())!;
	await page.mouse.move(b.x + 40, b.y + 40, { steps: 6 });
	await page.mouse.up();
	await expect(to.locator('.chip-task', { hasText: t })).toBeVisible();
	await shot('month');
	await chip.getByRole('checkbox').click();
	await expect(page.locator('.chip-task.done', { hasText: t })).toBeVisible();
	await page.getByTestId('cal-tasks').click();
	await expect(chip).toHaveCount(0);
	await page.getByTestId('cal-tasks').click();
	await chip.locator('.tname').click();
	await expect(panel()).toBeVisible();
	await page.keyboard.press('w');
	await shot('week');
});

test('the list keeps its place at every width', async () => {
	for (const width of [1280, 1000, 390]) {
		await page.setViewportSize({ width, height: 800 });
		await page.goto('/mail');
		await expect(rows().first()).toBeVisible();
		if (!(await panel().isVisible())) await page.keyboard.press('g').then(() => page.keyboard.press('k'));
		await expect(panel()).toBeVisible();
		expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
		await shot(String(width));
		await panel().getByRole('button', { name: 'Close' }).click();
		await expect(panel()).toBeHidden();
	}
});

test('a repeating task comes back for its next day', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/mail');
	await page.getByTestId('tasks-nav').click();
	const name = `Water plants ${Math.random().toString(36).slice(2, 6)}`;
	const field = panel().getByRole('textbox', { name: /^New task/ });
	await field.fill(name);
	await field.press('Enter');
	await task(name).getByRole('button', { name }).click();
	const saved = page.waitForResponse('**/api/cal/tasks');
	await panel().getByTestId('task-repeat').selectOption('daily');
	expect((await saved).ok()).toBe(true);
	await shot('repeat-open');
	await page.keyboard.press('Escape');
	await expect(task(name)).toContainText('Today');
	await expect(task(name)).toContainText('Daily');
	await task(name).getByRole('checkbox').click();
	await expect(page.locator('.toast')).toContainText('Next time');
	await expect(task(name)).toContainText('Tomorrow');
	await shot('repeat');
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(task(name)).toContainText('Today');
	await expect(task(name)).toContainText('Daily');
});

test('a task has steps, and starts over with them', async () => {
	await page.setViewportSize({ width: 1440, height: 860 });
	await page.goto('/mail');
	if (!(await panel().isVisible())) await page.getByTestId('tasks-nav').click();
	const t = `Move house ${tag}`;
	const field = panel().getByRole('textbox', { name: /^New task/ });
	await field.fill(`${t} today`);
	await field.press('Enter');
	await task(t).getByRole('button', { name: t }).click();
	const open = panel().locator('li.active');
	const more = open.getByRole('textbox', { name: 'Add step' });
	for (const s of ['Boxes', 'Van', 'Keys']) {
		await more.fill(s);
		await more.press('Enter');
		await page.waitForTimeout(1100); // the order goes by the second
	}
	const steps = open.locator('.step:not(.add)');
	const names = () => steps.locator('input').evaluateAll((l) => l.map((x) => (x as HTMLInputElement).value));
	await expect.poll(names).toEqual(['Boxes', 'Van', 'Keys']);
	await expect(more).toBeFocused();
	await steps.nth(0).getByRole('checkbox').click();
	await expect(steps.nth(0)).toHaveClass(/done/);
	await steps.nth(1).hover();
	await steps.nth(1).getByRole('button', { name: 'Delete step' }).click();
	await expect.poll(names).toEqual(['Boxes', 'Keys']);
	await shot('steps');
	await page.keyboard.press('Escape');
	await expect(task(t)).toContainText('1 of 2');
	await expect(panel().locator('li', { hasText: /^Keys/ })).toHaveCount(0);
	await page.reload();
	await expect(task(t)).toContainText('1 of 2');
	// Repeating, it comes back with every step open.
	await task(t).getByRole('button', { name: t }).click();
	await open.getByTestId('task-repeat').selectOption('daily');
	await page.keyboard.press('Escape');
	await task(t).getByRole('checkbox').click();
	await expect(group('Tomorrow').locator('li', { hasText: t })).toContainText('0 of 2');
	await shot('steps-again');
	// Deleted with its steps.
	await task(t).getByRole('button', { name: t }).click();
	await open.getByRole('button', { name: 'Delete task' }).click();
	await expect(task(t)).toHaveCount(0);
	await page.reload();
	await expect(field).toBeVisible();
	const left = async () => ((await (await page.request.get('/api/cal/tasks')).json()) as { title: string }[]).filter((x) => [t, 'Boxes', 'Van', 'Keys'].includes(x.title));
	await expect.poll(async () => (await left()).length).toBe(0);
});

test('tasks made in the same second keep their order', async () => {
	const [calendar] = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const add = (title: string) => page.request.post('/api/cal/tasks', { data: { calendar: calendar.id, title } });
	const made = await Promise.all(Array.from({ length: 8 }, (_, i) => add(`Tie ${tag} ${i}`)));
	for (const r of made) expect(r.ok(), await r.text()).toBe(true);
	const order = async () => ((await (await page.request.get('/api/cal/tasks')).json()) as { title: string }[]).filter((x) => x.title.startsWith(`Tie ${tag}`)).map((x) => x.title).join();
	const seen = new Set<string>();
	for (let i = 0; i < 12; i++) seen.add(await order());
	// Else a row changes places while you type in it, and the cursor is gone.
	expect(seen.size).toBe(1);
});

test('a task is dragged from the list to the day it is due', async () => {
	const t = `Drag me ${tag}`;
	await page.setViewportSize({ width: 1440, height: 860 });
	await page.goto('/mail?view=calendar');
	await page.locator('.cal-head .spinner').waitFor({ state: 'hidden' });
	await page.keyboard.press('m');
	if (!(await panel().isVisible())) await page.locator('.nav-item', { hasText: 'Tasks' }).first().click();
	await panel().getByRole('textbox', { name: /New task/ }).fill(t);
	await page.keyboard.press('Enter');
	await expect(group('No date').locator('li', { hasText: t })).toBeVisible();
	const drag = async (to: import('@playwright/test').Locator, n = '') => {
		await task(t).locator('.tk-open').hover();
		await page.mouse.down();
		const b = (await to.boundingBox())!;
		await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2, { steps: 8 });
		await expect(page.locator('.task-over')).toHaveCount(1);
		// In the theme's colours.
		expect(await page.locator('.drag-badge').evaluate((e) => getComputedStyle(e).backgroundColor)).not.toBe('rgba(0, 0, 0, 0)');
		if (n) await shot(n);
	};
	const cells = page.locator('.mday');
	const i = await cells.evaluateAll((l) => l.findIndex((x) => x.classList.contains('today')));
	const day = cells.nth(i > 34 ? i - 7 : i + 7);
	await drag(day, 'drag');
	await page.mouse.up();
	await expect(day.locator('.chip-task', { hasText: t })).toBeVisible();
	await expect(page.locator('.drag-badge')).toHaveCount(0);
	// The drag didn't open it.
	await expect(panel().locator('li.active')).toHaveCount(0);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(group('No date').locator('li', { hasText: t })).toBeVisible();
	await expect(page.locator('.chip-task', { hasText: t })).toHaveCount(0);
	// Escape lets go of it.
	await drag(day);
	await page.keyboard.press('Escape');
	await page.mouse.up();
	await expect(page.locator('.drag-badge')).toHaveCount(0);
	await expect(group('No date').locator('li', { hasText: t })).toBeVisible();
	// The small month takes it too, and what was dropped is saved.
	await drag(page.locator('.mini-grid .today'));
	await page.mouse.up();
	await expect(group('Today').locator('li', { hasText: t })).toBeVisible();
	await page.waitForTimeout(400);
	await page.reload();
	await expect(group('Today').locator('li', { hasText: t })).toBeVisible();
	// A click still opens it.
	await task(t).locator('.tk-open').click();
	await expect(panel().locator('li.active')).toHaveCount(1);
	await page.keyboard.press('Escape');
});

test('the command palette starts, goes and searches', async () => {
	const pal = page.locator('.palette');
	const type = async (q: string) => {
		await page.goto('/mail');
		await expect(rows().first()).toBeVisible();
		await page.keyboard.press('ControlOrMeta+k');
		await pal.locator('input').fill(q);
	};
	await type('new event');
	await page.keyboard.press('Enter');
	await expect(page.locator('.ev-dialog')).toBeVisible();
	await type('new task');
	await page.keyboard.press('Enter');
	await expect(panel().getByRole('textbox', { name: /New task/ })).toBeFocused();
	await type('go to work');
	await page.keyboard.press('Enter');
	await expect(page).toHaveURL(/folder=label/);
	await type('mia');
	await expect(pal.locator('.p-item', { hasText: 'Write to Mia' })).toBeVisible();
	await shot('palette');
	await pal.locator('.p-item', { hasText: 'Write to Mia' }).click();
	await expect(page.locator('.compose .rcpt', { hasText: 'Mia' })).toBeVisible();
	await type('roadmap');
	await pal.locator('.p-item', { hasText: 'Search mail for' }).click();
	await expect(page.locator('.list-head')).toContainText('Search results');
	await expect(rows().filter({ hasText: 'roadmap' }).first()).toBeVisible();
});

test('a pasted list, the keyboard and the menu of a right-click', async () => {
	const undo = page.locator('.toast').getByRole('button', { name: 'Undo' });
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
	if (!(await panel().isVisible())) await page.getByTestId('tasks-nav').click();
	const field = panel().getByRole('textbox', { name: /New task/ });
	const paste = () => field.evaluate((el, text) => { const d = new DataTransfer(); d.setData('text/plain', text); el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true })); }, `- Oak ${tag}\n2. Birch ${tag} tomorrow\n\n[ ] Cedar ${tag}\n`);
	await paste();
	for (const x of ['Oak', 'Birch', 'Cedar']) await expect(task(`${x} ${tag}`)).toHaveCount(1);
	await expect(group('Tomorrow')).toContainText(`Birch ${tag}`);
	await expect(panel().locator('.tk-open', { hasText: `Oak ${tag}` })).toHaveText(`Oak ${tag}`);
	// In the order they were in.
	expect((await panel().locator('.tk-open').allTextContents()).map((x) => x.trim()).filter((x) => /^(Oak|Cedar)/.test(x))).toEqual([`Oak ${tag}`, `Cedar ${tag}`]);
	await undo.click();
	for (const x of ['Oak', 'Birch', 'Cedar']) await expect(task(`${x} ${tag}`)).toHaveCount(0);
	await paste();
	await expect(task(`Cedar ${tag}`)).toHaveCount(1);
	// Through the list from the field, into one and back.
	const on = () => page.evaluate(() => document.activeElement?.closest('[data-task]')?.textContent?.trim() ?? '');
	await field.focus();
	await page.keyboard.press('ArrowDown');
	const first = await on();
	expect(first).not.toBe('');
	await page.keyboard.press('ArrowDown');
	expect(await on()).not.toBe(first);
	await page.keyboard.press('ArrowUp');
	await page.keyboard.press('ArrowUp');
	await expect(field).toBeFocused();
	const oak = task(`Oak ${tag}`).locator('.tk-open');
	await expect(panel().locator('li[inert]')).toHaveCount(0); // saved
	await oak.focus();
	await page.keyboard.press('Enter');
	await expect(panel().getByRole('textbox', { name: 'Title' })).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(oak).toBeFocused();
	// Done, and the next one is on.
	// Its Undo is there before the server has answered, not the one of the paste.
	let answer: (() => void) | undefined;
	await page.route('**/api/cal/tasks', async (route) => {
		if (route.request().method() === 'POST' && !answer) await new Promise<void>((ok) => (answer = ok));
		await route.continue();
	});
	await page.keyboard.press('x');
	await expect(oak).toHaveCount(0);
	expect(await on()).not.toBe('');
	await expect.poll(() => !!answer).toBe(true);
	await undo.click();
	answer!();
	await page.unrouteAll({ behavior: 'wait' });
	await expect(oak).toHaveCount(1);
	// Back in its place.
	await expect.poll(async () => (await panel().locator('.tk-open').allTextContents()).map((x) => x.trim()).filter((x) => /^(Oak|Cedar)/.test(x))).toEqual([`Oak ${tag}`, `Cedar ${tag}`]);
	await oak.focus();
	await page.keyboard.press('Delete');
	await expect(oak).toHaveCount(0);
	await undo.click();
	await expect(oak).toHaveCount(1);
	const menu = page.getByTestId('task-menu');
	await oak.click({ button: 'right' });
	await expect(menu.getByRole('menuitem')).toHaveText(['Mark as done', 'Today', 'Tomorrow', 'Next week', 'Delete task']);
	await shot('menu');
	await menu.getByRole('menuitem', { name: 'Tomorrow' }).click();
	await expect(menu).toHaveCount(0);
	await expect(group('Tomorrow')).toContainText(`Oak ${tag}`);
	await oak.click({ button: 'right' });
	await menu.getByRole('menuitem', { name: 'Mark as done' }).click();
	await expect(oak).toHaveCount(0);
});

test('a new task is there at once, and its words come back if it fails', async () => {
	if (!(await panel().isVisible())) await page.getByTestId('tasks-nav').click();
	const field = panel().getByRole('textbox', { name: /^New task/ });
	const t = `Quick one ${tag}`;
	let waiting: ((ok: boolean) => void) | undefined;
	/** Answers the request once it is there. */
	const answer = async (ok: boolean) => {
		await expect.poll(() => !!waiting).toBe(true);
		waiting!(ok);
		waiting = undefined;
	};
	await page.route('**/api/cal/tasks', async (r) => (r.request().method() !== 'POST' || (await new Promise<boolean>((done) => (waiting = done))) ? r.continue() : r.abort()));
	await field.fill(t);
	await field.press('Enter');
	await expect(task(t)).toHaveCount(1);
	await expect(field).toHaveValue('');
	await answer(false);
	await expect(task(t)).toHaveCount(0);
	await expect(field).toHaveValue(t);
	await field.press('Enter');
	await expect(task(t)).toHaveCount(1);
	await answer(true);
	await expect(task(t).getByRole('checkbox')).toBeEnabled();
	await page.unroute('**/api/cal/tasks');
	await expect(panel().locator('li[inert]')).toHaveCount(0);
	await expect(task(t)).toHaveCount(1);
});

test('a time in words is understood in both languages', () => {
	const now = new Date(2026, 11, 30, 16, 20); // a Wednesday
	const at = (x: string) => {
		const d = typedWhen(x, now);
		return d && [d.getMonth() + 1, d.getDate(), d.getHours(), d.getMinutes()].join(' ');
	};
	for (const [x, want] of [
		['Fri 9 am', '1 1 9 0'], ['Fr 9 Uhr', '1 1 9 0'], ['fr 9', '1 1 9 0'], ['Friday', '1 1 8 0'], ['next monday 14:30', '1 4 14 30'], ['Mo. 10 Uhr', '1 4 10 0'], ['mi', '1 6 8 0'],
		['in 2 hours', '12 30 18 20'], ['2h', '12 30 18 20'], ['30 min', '12 30 16 50'], ['eine Stunde', '12 30 17 20'], ['3 days', '1 2 8 0'], ['3 Tage', '1 2 8 0'], ['2 Wochen', '1 13 8 0'], ['1 month', '1 30 8 0'], ['2 months', '2 28 8 0'],
		['tomorrow', '12 31 8 0'], ['morgen früh', '12 31 8 0'], ['morgen Nachmittag', '12 31 14 0'], ['tomorrow evening', '12 31 18 0'], ['heute Abend', '12 30 18 0'], ['tonight', '12 30 18 0'],
		['17:30', '12 30 17 30'], ['9:00', '12 31 9 0'], ['5pm', '12 30 17 0'], ['um 9', '12 31 9 0'], ['7.1. 15 Uhr', '1 7 15 0'], ['Jan 7 at 3pm', '1 7 15 0'], ['nächste Woche', '1 4 8 0'], ['weekend', '1 2 9 0'],
		['today 3pm', null], ['heute', null], ['hello', null], ['12', null], ['friday lunch', null], ['0 min', null], ['', null]
	] as [string, string | null][]) expect(at(x), x).toBe(want);
});
