import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';

// Events that come by mail or as a file, against cmd/devmail (see
// calendar.spec.ts for how it is run).
test.skip(!process.env.PETREL_DEVMAIL, 'needs cmd/devmail');
test.describe.configure({ mode: 'serial' });

let page: Page;
const tag = randomUUID().slice(0, 4);
const shot = (name: string) => (process.env.SHOTS ? page.screenshot({ path: `${process.env.SHOTS}/invite-${name}.png`, animations: 'disabled' }) : undefined);
const pad = (n: number) => String(n).padStart(2, '0');
/** Tomorrow, or later, at an hour. */
const day = (plus: number, hour: number) => {
	const d = new Date();
	return new Date(d.getFullYear(), d.getMonth(), d.getDate() + plus, hour);
};
const utc = (d: Date) => d.toISOString().replace(/[-:]|\.\d+/g, '');
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
const ics = (method: string, lines: string[]) => ['BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//Test//EN', ...(method ? [`METHOD:${method}`] : []), 'BEGIN:VEVENT', 'DTSTAMP:20261201T000000Z', ...lines, 'END:VEVENT', 'END:VCALENDAR', ''].join('\r\n');
type Ev = { title: string; start: string; end: string; uid: string };
const events = async (from: Date, to: Date) => (await (await page.request.get(`/api/cal/events?from=${from.toISOString()}&to=${to.toISOString()}`)).json()) as Ev[];

/** Puts a message with a calendar file into the inbox. */
const PASS = 'Authentication-Results: mx.petrel.test; dmarc=pass header.from=example.com';
async function arrive(subject: string, method: string, cal: string, checks = PASS) {
	const raw = [...(checks ? [checks] : []), `From: Mia Winter <mia@example.com>`, 'To: empty@petrel.test', `Subject: ${subject}`, `Date: ${new Date().toUTCString()}`, `Message-ID: <${subject.replace(/\W/g, '')}@example.com>`, 'MIME-Version: 1.0', 'Content-Type: multipart/mixed; boundary=b', '', '--b', 'Content-Type: text/plain', '', 'See the event.', '--b', `Content-Type: text/calendar; charset=utf-8${method ? `; method=${method}` : ''}`, 'Content-Disposition: attachment; filename=event.ics', '', cal + '--b--', ''].join('\r\n');
	const [acc] = (await (await page.request.get('/api/mail/accounts')).json()) as { id: number; mailboxes: { id: string; role: string }[] }[];
	const res = await page.request.post(`/api/mail/import?account=${acc.id}&mailbox=${encodeURIComponent(acc.mailboxes.find((b) => b.role === 'inbox')!.id)}`, { multipart: { file: { name: 'm.eml', mimeType: 'message/rfc822', buffer: Buffer.from(raw) } } });
	expect(res.ok(), await res.text()).toBe(true);
	await page.goto('/mail');
	await page.locator('.list .row', { hasText: subject }).first().click();
	await expect(card()).toBeVisible();
}
const card = () => page.getByTestId('invite');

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
	for (const f of await page.locator('input:visible').all()) if ((await f.inputValue()) === 'sam@petrel.test') await f.fill('empty@petrel.test');
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Connect', exact: true }).click();
	await expect(page.getByRole('button', { name: /disconnect|remove/i }).first()).toBeVisible();
});

test('another time is proposed for an invitation', async () => {
	const at = day(3, 10);
	await arrive(`Plans ${tag}`, 'REQUEST', ics('REQUEST', [`UID:plans-${tag}`, `DTSTART:${utc(at)}`, `DTEND:${utc(day(3, 11))}`, `SUMMARY:Plans ${tag}`, 'ORGANIZER;CN=Mia Winter:mailto:mia@example.com', 'ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:empty@petrel.test']));
	await card().getByTestId('invite-propose').click();
	const form = card().getByTestId('propose-form');
	const send = form.getByRole('button', { name: 'Send proposal' });
	await expect(send).toBeDisabled(); // the same time
	await expect(form.getByLabel('Starts')).toHaveValue(ymd(at));
	await form.getByLabel('Start time').fill('14:30');
	await form.getByLabel('Start time').blur();
	await expect(form.getByLabel('End time')).toHaveValue('15:30');
	await expect(form.getByTestId('propose-free').or(form.getByTestId('propose-conflict'))).toBeVisible();
	await form.getByLabel('Message (optional)').fill('Mornings are full.');
	for (const x of [form.getByLabel('Starts'), send]) expect((await x.boundingBox())!.width).toBeGreaterThan(100);
	await shot('propose');
	const sent = page.waitForRequest('**/api/cal/respond');
	await send.click();
	expect((await sent).postDataJSON().other).toMatchObject({ start: new Date(+at + 4.5 * 3600e3).toISOString(), note: 'Mornings are full.' });
	await expect(form).toHaveCount(0);
	await expect(card().getByRole('button', { name: 'Maybe' })).toHaveAttribute('aria-pressed', 'true');
	// It stands where it was until Mia decides.
	await expect.poll(async () => (await events(day(3, 0), day(4, 0))).find((e) => e.uid === `plans-${tag}`)?.start).toMatch(at.toISOString().slice(0, 16));
});

test('a proposed time is taken with one click', async () => {
	const at = day(4, 9), next = day(5, 13);
	const calendars = (await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[];
	const made = await page.request.post('/api/cal/event', { data: { id: '', uid: `kick-${tag}`, calendar: calendars[0].id, title: `Kickoff ${tag}`, start: at, end: day(4, 10), allDay: false, location: '', description: '', repeat: '' } });
	expect(made.ok(), await made.text()).toBe(true);
	await arrive(`Kickoff proposal ${tag}`, 'COUNTER', ics('COUNTER', [`UID:kick-${tag}`, `DTSTART:${utc(next)}`, `DTEND:${utc(day(5, 15))}`, `SUMMARY:Kickoff ${tag}`, 'ORGANIZER:mailto:empty@petrel.test', 'ATTENDEE;CN=Mia Winter;PARTSTAT=TENTATIVE:mailto:mia@example.com']));
	await expect(card()).toContainText('Mia Winter proposes another time');
	await shot('proposed');
	await card().getByRole('button', { name: 'Use this time' }).click();
	await expect(card()).toContainText('In use');
	// It says so at once, and the calendar follows.
	const list = async () => (await events(day(3, 0), day(7, 0))).filter((e) => e.uid === `kick-${tag}`);
	await expect.poll(async () => (await list()).map((e) => [new Date(e.start).toISOString(), new Date(e.end).toISOString()])).toEqual([[next.toISOString(), day(5, 15).toISOString()]]);
	await page.reload();
	await expect(card()).toContainText('In use');
});

test('answers say who accepted, and an event in a message goes to the calendar', async () => {
	await arrive(`Answer ${tag}`, 'REPLY', ics('REPLY', [`UID:x-${tag}`, `DTSTART:${utc(day(4, 9))}`, `SUMMARY:Lunch ${tag}`, 'ORGANIZER:mailto:empty@petrel.test', 'ATTENDEE;CN=Mia Winter;PARTSTAT=ACCEPTED:mailto:mia@example.com']));
	await expect(card()).toContainText('Mia Winter accepted');
	await expect(card().getByRole('button')).toHaveCount(0);
	await arrive(`Ticket ${tag}`, '', ics('', [`UID:train-${tag}`, `DTSTART:${utc(day(6, 8))}`, `DTEND:${utc(day(6, 12))}`, `SUMMARY:Train ${tag}`]));
	await card().getByRole('button', { name: 'Add to calendar' }).click();
	await expect(page.locator('.toast')).toContainText('1 event imported');
	await shot('added');
	await card().getByRole('button', { name: 'Add to calendar' }).click();
	await expect(page.locator('.toast')).toContainText('No new events, 1 was there already');
});

test('a calendar file is dropped on the calendar', async () => {
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal .col').or(page.locator('.cal .mday')).first()).toBeVisible();
	const file = ics('', [`UID:drop-${tag}`, `DTSTART:${utc(day(0, 12))}`, `DTEND:${utc(day(0, 13))}`, `SUMMARY:Dropped ${tag}`, 'ATTENDEE:mailto:mia@example.com']);
	const over = (name: string, text: string) => page.evaluateHandle(([n, x]) => { const d = new DataTransfer(); d.items.add(new File([x], n)); return d; }, [name, text] as const);
	const data = await over('trip.ics', file);
	await page.locator('.cal').dispatchEvent('dragover', { dataTransfer: data });
	await expect(page.getByText('Drop to import the events')).toBeVisible();
	await shot('drop');
	await page.locator('.cal').dispatchEvent('drop', { dataTransfer: data });
	await expect(page.locator('.toast')).toContainText('1 event imported');
	await expect(page.locator('.cal').getByText(`Dropped ${tag}`).first()).toBeVisible();
	await page.locator('.cal').dispatchEvent('drop', { dataTransfer: await over('notes.txt', 'hi') });
	await expect(page.locator('.toast')).toContainText('no events Petrel can read');
	await page.locator('.cal').dispatchEvent('drop', { dataTransfer: await over('bad.ics', 'hi') });
	await expect(page.locator('.toast')).toContainText('no events Petrel can read');
	// From the calendar's menu.
	const row = page.locator('.sidebar .folder-row:has(.cal-item)', { hasText: 'Personal' });
	await row.hover();
	await row.getByRole('button', { name: 'More' }).click();
	const pick = page.waitForEvent('filechooser');
	await page.getByRole('menuitem', { name: 'Import events…' }).click();
	await (await pick).setFiles({ name: 'more.ics', mimeType: 'text/calendar', buffer: Buffer.from(file.replaceAll('drop-', 'pick-').replace('Dropped', 'Picked')) });
	await expect(page.locator('.cal').getByText(`Picked ${tag}`).first()).toBeVisible();
});

test('another time is proposed from the calendar', async () => {
	const at = day(4, 10);
	await arrive(`Review ${tag}`, 'REQUEST', ics('REQUEST', [`UID:review-${tag}`, `DTSTART:${utc(at)}`, `DTEND:${utc(day(4, 11))}`, `SUMMARY:Review ${tag}`, 'ORGANIZER;CN=Mia Winter:mailto:mia@example.com', 'ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:empty@petrel.test']));
	await card().getByRole('button', { name: 'Yes', exact: true }).or(card().getByRole('button', { name: 'Yes' })).first().click();
	await expect.poll(async () => (await events(day(4, 0), day(5, 0))).some((e) => e.title === `Review ${tag}`)).toBe(true);
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await page.keyboard.press('a');
	await page.locator('.aev', { hasText: `Review ${tag}` }).click();
	await page.getByTestId('peek-propose').click();
	const form = page.getByTestId('propose-form');
	await form.getByLabel('Start time').fill('16:00');
	await form.getByLabel('Start time').blur();
	await expect(form.getByTestId('propose-free').or(form.getByTestId('propose-conflict'))).toBeVisible();
	await shot('propose-peek');
	const sent = page.waitForResponse('**/api/cal/answer');
	await form.getByRole('button', { name: 'Send proposal' }).click();
	const res = await sent;
	expect(res.ok(), await res.text()).toBe(true);
	expect(res.request().postDataJSON().other.start).toBe(day(4, 16).toISOString());
	await expect(form).toHaveCount(0);
	// It stays where it was until Mia decides.
	expect((await events(day(4, 0), day(5, 0))).find((e) => e.title === `Review ${tag}`)!.start).toContain(at.toISOString().slice(0, 16));
});

test('a note goes to the organizer with the answer', async () => {
	const at = day(4, 18);
	await page.goto('/mail');
	await arrive(`Dinner ${tag}`, 'REQUEST', ics('REQUEST', [`UID:dinner-${tag}`, `DTSTART:${utc(at)}`, `DTEND:${utc(day(4, 19))}`, `SUMMARY:Dinner ${tag}`, 'ORGANIZER;CN=Mia Winter:mailto:mia@example.com', 'ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:empty@petrel.test']));
	const add = card().getByTestId('invite-note'), field = card().getByLabel('Note to the organizer');
	// Escape closes it, and keeps what was written.
	await add.click();
	await field.fill('Ten minutes late.');
	await page.keyboard.press('Escape');
	await expect(field).toHaveCount(0);
	await add.click();
	await expect(field).toHaveValue('Ten minutes late.');
	await shot('answer-note');
	let sent = page.waitForRequest('**/api/cal/respond');
	await card().getByRole('button', { name: 'Yes' }).click();
	expect((await sent).postDataJSON()).toMatchObject({ status: 'accepted', note: 'Ten minutes late.' });
	await expect(page.getByText('Answer sent with your note')).toBeVisible();
	await expect(field).toHaveCount(0);
	// Later, a note alone: the answer stays.
	await add.click();
	await expect(card().getByRole('button', { name: 'Send note' })).toBeDisabled();
	await field.fill('On time after all.');
	await shot('answer-note-later');
	sent = page.waitForRequest('**/api/cal/respond');
	await page.keyboard.press('ControlOrMeta+Enter');
	expect((await sent).postDataJSON()).toMatchObject({ status: 'accepted', note: 'On time after all.' });
	await expect(card().getByRole('button', { name: 'Yes' })).toHaveAttribute('aria-pressed', 'true');
	// And from the calendar.
	await expect.poll(async () => (await events(day(4, 0), day(5, 0))).some((e) => e.title === `Dinner ${tag}`)).toBe(true);
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await page.keyboard.press('a');
	await page.locator('.aev', { hasText: `Dinner ${tag}` }).click();
	await page.getByTestId('peek-note').click();
	await page.getByLabel('Note to the organizer').fill('Something came up.');
	await shot('answer-note-peek');
	const done = page.waitForResponse('**/api/cal/answer');
	await page.getByTestId('ev-answer').getByRole('button', { name: 'No', exact: true }).click();
	const res = await done;
	expect(res.ok(), await res.text()).toBe(true);
	expect(res.request().postDataJSON()).toMatchObject({ status: 'declined', note: 'Something came up.' });
	await expect(page.getByTestId('answer-note')).toHaveCount(0);
});

test('the calendar on paper has everything, and only the calendar', async () => {
	const made = await page.request.get('/api/cal/calendars');
	const [cal] = (await made.json()) as { id: string }[];
	const lines = Array.from({ length: 7 }, (_, i) => ics('', [`UID:busy-${i}-${tag}`, `DTSTART:${utc(day(4, 9 + i))}`, `DTEND:${utc(day(4, 10 + i))}`, `SUMMARY:Busy ${i} ${tag}`]).replace(/BEGIN:VCALENDAR[^]*?(?=BEGIN:VEVENT)|END:VCALENDAR\r\n/g, '')).join('');
	const put = await page.request.post(`/api/cal/import?calendar=${encodeURIComponent(cal.id)}`, { headers: { 'content-type': 'text/calendar' }, data: `BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\n${lines}END:VCALENDAR\r\n` });
	expect(put.ok(), await put.text()).toBe(true);
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	for (const key of ['m', 'w', 'd', 'a']) {
		await page.keyboard.press(key);
		if (key === 'd') for (let i = 0; i < 4; i++) await page.keyboard.press('j');
		await page.waitForTimeout(400);
		await page.evaluate(() => dispatchEvent(new Event('beforeprint')));
		await page.emulateMedia({ media: 'print' });
		const paper = page.locator('.cal-print');
		await expect(paper).toBeVisible();
		await expect(page.locator('.cal-head')).toBeHidden();
		if (key === 'm' || key === 'd' || key === 'a') if (key !== 'm' || day(4, 0).getMonth() === new Date().getMonth() || (await paper.getByText(`Busy 0 ${tag}`).count())) for (let i = 0; i < 7; i++) await expect(paper.getByText(`Busy ${i} ${tag}`)).toHaveCount(1);
		// Weeks of the next month alone aren't printed.
		if (key === 'm') expect(await paper.locator('tbody tr').evaluateAll((l) => l.every((r) => r.querySelector('td:not(.other)')))).toBe(true);
		if (process.env.SHOTS) await page.pdf({ path: `${process.env.SHOTS}/invite-print-${key}.pdf`, preferCSSPageSize: true });
		await page.emulateMedia({ media: null });
		await page.evaluate(() => dispatchEvent(new Event('afterprint')));
		await expect(paper).toHaveCount(0);
		await expect(page.locator('.cal-head')).toBeVisible();
	}
});

test('the calendar shows how an invitation was answered', async () => {
	const states = ['NEEDS-ACTION', 'TENTATIVE', 'DECLINED', 'ACCEPTED'];
	const at = day(1, 9);
	const headers = { 'Content-Type': 'text/calendar', Authorization: 'Basic ' + Buffer.from('empty@petrel.test:petrel').toString('base64') };
	for (const [i, s] of states.entries()) {
		const start = new Date(+at + i * 2 * 3600e3);
		const data = ics('', [`UID:st-${i}-${tag}`, `DTSTART:${utc(start)}`, `DTEND:${utc(new Date(+start + 3600e3))}`, `SUMMARY:${s} ${tag}`, 'ORGANIZER:mailto:mia@example.com', `ATTENDEE;PARTSTAT=${s}:mailto:empty@petrel.test`]);
		const res = await page.request.put(`http://127.0.0.1:1180/dav/me/calendars/personal/st-${i}-${tag}.ics`, { data, headers });
		expect(res.ok(), `${s}: ${res.status()}`).toBe(true);
	}
	await page.goto('/mail?view=calendar');
	await expect(page.locator('.cal-item').first()).toBeVisible();
	await page.keyboard.press('w');
	await page.locator('.cal-head .spinner').waitFor({ state: 'hidden' });
	if (at.getDay() === 0) await page.keyboard.press('j'); // tomorrow is next week
	const ev = (s: string) => page.locator('.ev', { hasText: `${s} ${tag}` });
	await expect(ev('NEEDS-ACTION')).toHaveClass(/open/);
	await expect(ev('TENTATIVE')).toHaveClass(/maybe/);
	await expect(ev('DECLINED')).toHaveClass(/declined/);
	await expect(ev('DECLINED')).toHaveAttribute('title', /Declined/);
	await expect(ev('ACCEPTED')).not.toHaveClass(/open|maybe|declined/);
	await shot('answers');
	await page.emulateMedia({ colorScheme: 'dark' });
	await shot('answers-dark');
	await page.emulateMedia({ colorScheme: 'light' });
	// Answered from the menu of a right-click.
	await ev('NEEDS-ACTION').click({ button: 'right' });
	const menu = page.getByTestId('event-menu');
	await expect(menu.getByRole('menuitem', { name: 'Delete' })).toBeVisible();
	await shot('answer-menu');
	const sent = page.waitForResponse((r) => r.url().includes('/api/cal/answer'));
	await menu.getByRole('menuitem').first().click();
	expect((await sent).ok()).toBe(true);
	await expect(ev('NEEDS-ACTION')).not.toHaveClass(/open|maybe|declined/);
	// Answered on its card, and another opened before that is through.
	let go: (() => void) | undefined;
	await page.route('**/api/cal/answer', async (route) => {
		await new Promise<void>((done) => (go = done));
		await route.continue();
	});
	const peek = page.getByTestId('event-peek');
	const button = (name: string) => peek.getByRole('button', { name, exact: true });
	await ev('TENTATIVE').click();
	await button('Yes').click();
	await expect(button('Yes')).toHaveClass(/primary/);
	await expect.poll(() => !!go).toBe(true);
	await page.keyboard.press('Escape');
	await ev('DECLINED').click();
	await expect(peek).toContainText('DECLINED');
	go!();
	await expect(ev('TENTATIVE')).not.toHaveClass(/maybe/);
	await expect(button('No')).toHaveClass(/primary/);
	await expect(button('Yes')).not.toHaveClass(/primary/);
	await page.unrouteAll({ behavior: 'wait' });
	await page.keyboard.press('Escape');
});

test('an invitation says all about the event, and leads to its day', async () => {
	const at = day(8, 10);
	await arrive(`Jour fixe ${tag}`, 'REQUEST', ics('REQUEST', [`UID:jf-${tag}`, `DTSTART:${utc(at)}`, `DTEND:${utc(day(8, 11))}`, 'RRULE:FREQ=WEEKLY;INTERVAL=2;COUNT=5', `SUMMARY:Jour fixe ${tag}`, 'LOCATION:Room 4\\, https://maps.test/room4', 'X-GOOGLE-CONFERENCE:https://meet.google.com/abc-defg', 'ATTACH;FILENAME=Agenda.docx:https://files.test/agenda', 'ORGANIZER;CN=Mia Winter:mailto:mia@example.com', 'ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:empty@petrel.test', ...['Tom Becker', 'Aylin Kaya', 'Jo Lind', 'Kim Roth', 'Ed Voss', 'Una Sand'].map((n) => `ATTENDEE;CN=${n}:mailto:${n.split(' ')[0].toLowerCase()}@example.com`)]));
	await expect(card()).toContainText('Every 2 weeks, 5 times');
	await expect(card().getByRole('link', { name: 'https://maps.test/room4' })).toBeVisible();
	await expect(card().getByRole('link', { name: 'Join' })).toHaveAttribute('href', 'https://meet.google.com/abc-defg');
	await expect(card().getByRole('link', { name: 'Agenda.docx' })).toHaveAttribute('href', 'https://files.test/agenda');
	const guests = card().getByTestId('invite-guests');
	await expect(guests).toHaveText('Guests: You, Tom Becker, Aylin Kaya, Jo Lind 3 more');
	await expect(page.locator('.row.open').getByTestId('file-chip')).toHaveText('Event'); // not its file's name
	await shot('all');
	await guests.getByRole('button').click();
	await expect(guests).toHaveText('Guests: You, Tom Becker, Aylin Kaya, Jo Lind, Kim Roth, Ed Voss, Una Sand');
	const said = page.waitForResponse('**/api/cal/respond');
	await card().getByRole('button', { name: 'Yes' }).click();
	expect((await said).ok()).toBe(true);
	await card().getByTestId('invite-day').click();
	await expect(page).toHaveURL(new RegExp(`view=calendar&date=${ymd(at)}$`));
	await expect(page.getByRole('button', { name: new RegExp(`Jour fixe ${tag}`) }).first()).toBeVisible();
	// Days as they are: the last one is the day before the end.
	await arrive(`Fair ${tag}`, 'REQUEST', ics('REQUEST', [`UID:fair-${tag}`, 'DTSTART;VALUE=DATE:20270510', 'DTEND;VALUE=DATE:20270513', `SUMMARY:Fair ${tag}`, 'ORGANIZER:mailto:mia@example.com', 'ATTENDEE:mailto:empty@petrel.test']));
	await expect(card()).toContainText('Monday, May 10, 2027 – Wednesday, May 12, 2027');
});

test('one date of a series moves and is called off, then all of it', async () => {
	const second = day(22, 10), moved = day(23, 15);
	const dates = async () => (await events(day(7, 0), day(80, 0))).filter((e) => e.uid === `jf-${tag}`).map((e) => new Date(e.start).toISOString()).sort();
	const all = await dates();
	expect(all).toHaveLength(5);
	const who = [`SUMMARY:Jour fixe ${tag}`, 'ORGANIZER;CN=Mia Winter:mailto:mia@example.com', 'ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:empty@petrel.test'];
	const one = [`UID:jf-${tag}`, `RECURRENCE-ID:${all[1].replace(/[-:]|\.\d+/g, '')}`, 'SEQUENCE:1', `DTSTART:${utc(moved)}`, `DTEND:${utc(day(23, 16))}`, ...who];
	expect(Math.abs(+new Date(all[1]) - +second)).toBeLessThanOrEqual(3600e3); // the clocks may change
	await arrive(`Moved date ${tag}`, 'REQUEST', ics('REQUEST', one));
	await expect(card()).toContainText('Part of a series');
	const said = page.waitForResponse('**/api/cal/respond');
	await card().getByRole('button', { name: 'Yes' }).click();
	expect((await said).ok()).toBe(true);
	expect(await dates()).toEqual([all[0], moved.toISOString(), ...all.slice(2)].sort());
	await arrive(`Off date ${tag}`, 'CANCEL', ics('CANCEL', one));
	const drop = card().getByTestId('invite-drop');
	await shot('cancelled');
	await drop.click();
	await expect(page.locator('.toast')).toContainText('Removed from your calendar');
	await expect(drop).toHaveCount(0);
	expect(await dates()).toEqual([all[0], ...all.slice(2)]);
	await page.reload();
	await expect(card()).toContainText('Cancelled');
	await expect(drop).toHaveCount(0);
	await arrive(`Off all ${tag}`, 'CANCEL', ics('CANCEL', [`UID:jf-${tag}`, 'SEQUENCE:2', `DTSTART:${utc(day(8, 10))}`, ...who]));
	await drop.click();
	await expect(drop).toHaveCount(0);
	expect(await dates()).toEqual([]);
});

test('a changed invitation says what changed, and the calendar follows', async () => {
	const from = day(9, 9), to = day(9, 14);
	const lines = (seq: number, at: Date, more: string[] = [], by = 'mia@example.com') => [`UID:up-${tag}`, `SEQUENCE:${seq}`, `DTSTART:${utc(at)}`, `DTEND:${utc(new Date(+at + 3600e3))}`, `SUMMARY:Kickoff ${tag}`, `ORGANIZER;CN=Mia Winter:mailto:${by}`, 'ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:empty@petrel.test', ...more];
	const mine = async (uid = `up-${tag}`) => (await events(day(8, 0), day(11, 0))).filter((e) => e.uid === uid) as (Ev & { location?: string; attendees?: { email: string; status?: string }[] })[];
	const answer = async () => (await mine())[0].attendees!.find((a) => a.email === 'empty@petrel.test')!.status;
	const yes = async () => {
		const said = page.waitForResponse('**/api/cal/respond');
		await card().getByRole('button', { name: 'Yes' }).click();
		expect((await said).ok()).toBe(true);
	};
	await arrive(`Kick one ${tag}`, 'REQUEST', ics('REQUEST', lines(0, from)));
	await expect(card()).toContainText('Invitation');
	await yes();
	expect(new Date((await mine())[0].start)).toEqual(from);

	// Another time: the calendar has it by itself, and asks for an answer.
	await arrive(`Kick two ${tag}`, 'REQUEST', ics('REQUEST', lines(1, to, ['LOCATION:Room 4'])));
	await expect(card()).toContainText('Updated invitation');
	await expect(card().locator('s')).toContainText('9:00');
	await expect(card().getByTestId('invite-taken')).toBeVisible();
	await shot('changed');
	await page.emulateMedia({ colorScheme: 'dark' });
	await shot('changed-dark');
	await page.emulateMedia({ colorScheme: 'light' });
	const [e] = await mine();
	expect([new Date(e.start), e.location]).toEqual([to, 'Room 4']);
	expect(await answer()).toBe('NEEDS-ACTION');
	await yes();
	expect(await answer()).toBe('ACCEPTED');
	await page.reload();
	await expect(card()).toContainText('Updated invitation');
	await expect(card().locator('s')).toHaveCount(0);

	// The first one is out of date.
	await page.goto('/mail');
	await page.locator('.list .row', { hasText: `Kick one ${tag}` }).first().click();
	await expect(card().getByTestId('invite-old')).toContainText('2:00');
	await shot('old');

	// Only the place: the answer stands.
	await arrive(`Kick three ${tag}`, 'REQUEST', ics('REQUEST', lines(2, to, ['LOCATION:Room 7'])));
	await expect(card().locator('s')).toHaveText('Room 4');
	await expect(card().getByTestId('invite-taken')).toBeVisible();
	expect(await answer()).toBe('ACCEPTED');
	expect((await mine())[0].location).toBe('Room 7');

	// Nothing proves who sent it: only when asked to.
	for (const [i, checks] of ['', 'Authentication-Results: mx.petrel.test; dkim=pass header.d=eve.test; dmarc=none', `Received: from eve by mx.petrel.test\r\n${PASS}`].entries()) {
		await arrive(`Kick forged ${i} ${tag}`, 'REQUEST', ics('REQUEST', lines(3 + i, to, ['LOCATION:Room 9'])), checks);
		await expect(card().getByTestId('invite-new')).toBeVisible();
		await expect(card().getByTestId('invite-taken')).toHaveCount(0);
		expect((await mine())[0].location).toBe('Room 7');
	}

	// Sent by someone else than the organizer: only when asked to.
	const other = (seq: number, at: Date) => lines(seq, at, [], 'eve@example.com').map((l) => l.replace(`UID:up-`, 'UID:eve-'));
	await arrive(`Eve one ${tag}`, 'REQUEST', ics('REQUEST', other(0, from)));
	await yes();
	await arrive(`Eve two ${tag}`, 'REQUEST', ics('REQUEST', other(1, to)));
	const behind = card().getByTestId('invite-new');
	await expect(behind).toBeVisible();
	await shot('behind');
	expect(new Date((await mine(`eve-${tag}`))[0].start)).toEqual(from);
	await behind.getByRole('button', { name: 'Update calendar' }).click();
	await expect(card().getByTestId('invite-taken')).toBeVisible();
	expect(new Date((await mine(`eve-${tag}`))[0].start)).toEqual(to);
});

test('nobody changes an event that is someone else’s', async () => {
	const at = day(12, 9), late = day(12, 15);
	const lines = (by: string, when: Date, more: string[] = []) => [`UID:boss-${tag}`, `DTSTART:${utc(when)}`, `DTEND:${utc(new Date(+when + 3600e3))}`, `SUMMARY:Review ${tag}`, `ORGANIZER;CN=The Boss:mailto:${by}`, 'ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:empty@petrel.test', ...more];
	const mine = async () => (await events(day(11, 0), day(14, 0))).filter((e) => e.uid === `boss-${tag}`).map((e) => new Date(e.start).toISOString());
	const PLAIN = '';
	await arrive(`Boss ${tag}`, 'REQUEST', ics('REQUEST', lines('boss@example.com', at)), PLAIN);
	await expect(card()).toContainText('Organizer: The Boss (boss@example.com)');
	const said = page.waitForResponse('**/api/cal/respond');
	await card().getByRole('button', { name: 'Yes' }).click();
	expect((await said).ok()).toBe(true);
	expect(await mine()).toEqual([at.toISOString()]);
	// Two events in one file: Mia's own, which she may change, and one that
	// passes for the boss's.
	const both = ics('REQUEST', [...lines('boss@example.com', at), `RECURRENCE-ID:${utc(at)}`, 'SEQUENCE:5', 'END:VEVENT', 'BEGIN:VEVENT', 'DTSTAMP:20261201T000000Z', ...lines('mia@example.com', late), 'SEQUENCE:5']);
	await arrive(`Both ${tag}`, 'REQUEST', both);
	await page.waitForTimeout(700); // it would be taken over by itself
	expect(await mine()).toEqual([at.toISOString()]);
	await expect(card().getByRole('button', { name: 'Yes' })).toHaveCount(0);
	// An invitation of hers that has the ID of the boss's.
	await arrive(`Same ${tag}`, 'REQUEST', ics('REQUEST', lines('mia@example.com', late, ['SEQUENCE:6'])));
	await card().getByRole('button', { name: 'Yes' }).click();
	await expect(page.locator('.toast.show:not(.news)')).toContainText('from boss@example.com');
	await shot('others');
	expect(await mine()).toEqual([at.toISOString()]);
	const no = page.waitForResponse('**/api/cal/respond');
	await card().getByRole('button', { name: 'No', exact: true }).click();
	expect((await no).ok()).toBe(true);
	const [e] = (await events(day(11, 0), day(14, 0))).filter((x) => x.uid === `boss-${tag}`) as (Ev & { attendees: { email: string; status: string }[] })[];
	expect(e.attendees.find((x) => x.email === 'empty@petrel.test')!.status).toBe('ACCEPTED');
	// Another time for it isn't mine to take.
	await arrive(`Counter ${tag}`, 'COUNTER', ics('COUNTER', lines('empty@petrel.test', late)));
	const took = page.waitForResponse('**/api/cal/proposal');
	await card().getByRole('button', { name: 'Use this time' }).click();
	expect((await took).status()).toBe(400);
	expect(await mine()).toEqual([at.toISOString()]);
});

test('an answer shows how everyone answered, and the others are reminded', async () => {
	const at = day(10, 9);
	const headers = { 'Content-Type': 'text/calendar', Authorization: 'Basic ' + Buffer.from('empty@petrel.test:petrel').toString('base64') };
	const guest = (name: string, status: string) => `ATTENDEE;CN=${name};PARTSTAT=${status}:mailto:${name.split(' ')[0].toLowerCase()}@example.com`;
	const event = [`UID:own-${tag}`, `DTSTART:${utc(at)}`, `DTEND:${utc(day(10, 10))}`, `SUMMARY:Offsite ${tag}`, 'ORGANIZER;CN=Sam Taylor:mailto:empty@petrel.test'];
	const res = await page.request.put(`http://127.0.0.1:1180/dav/me/calendars/personal/own-${tag}.ics`, { headers, data: ics('', [...event, 'ATTENDEE;PARTSTAT=ACCEPTED:mailto:empty@petrel.test', guest('Mia Winter', 'NEEDS-ACTION'), guest('Tom Becker', 'DECLINED'), guest('Jo Lind', 'NEEDS-ACTION'), guest('Kim Roth', 'NEEDS-ACTION')]) });
	expect(res.ok()).toBe(true);
	await arrive(`Own ${tag}`, 'REPLY', ics('REPLY', [...event, guest('Mia Winter', 'ACCEPTED')]));
	await expect(card()).toContainText('Mia Winter accepted');
	const answers = card().getByTestId('guest-answers');
	await expect(answers).toContainText('2 accepted, 1 declined, 2 haven’t answered');
	await expect(card().getByTestId('invite-taken')).toBeVisible();
	await shot('answers-so-far');
	await answers.getByRole('button', { name: 'Remind the 2 who haven’t answered' }).click();
	const write = page.locator('.compose');
	await expect(write.locator('.rcpt .who')).toHaveText(['Jo Lind', 'Kim Roth']);
	await expect(write.getByRole('textbox', { name: 'Subject' })).toHaveValue(`Reminder: Offsite ${tag}`);
	await expect(write.locator('[contenteditable=true]').first()).toContainText(`“Offsite ${tag}” yet: `);
	await shot('remind');
	await page.keyboard.press('Escape');
	// From the calendar too.
	await page.goto(`/mail?view=calendar&date=${ymd(at)}`);
	await page.getByRole('button', { name: new RegExp(`Offsite ${tag}`) }).first().click();
	const peek = page.getByTestId('event-peek');
	await expect(peek.getByTestId('remind-guests')).toBeVisible();
	await shot('remind-peek');
	await peek.getByTestId('remind-guests').click();
	await expect(peek).toBeHidden();
	await expect(page.locator('.compose').last().locator('.rcpt .who')).toHaveText(['Jo Lind', 'Kim Roth']); // Mia's is in the calendar
	// An older answer opened again changes nothing.
	await arrive(`Older ${tag}`, 'REPLY', ics('REPLY', [...event, guest('Mia Winter', 'DECLINED')]));
	await expect(card().getByTestId('guest-answers')).toContainText('2 accepted, 1 declined, 2 haven’t answered');
});

test('an answer shows at once, and goes back if it cannot be sent', async () => {
	await arrive(`Quick ${tag}`, 'REQUEST', ics('REQUEST', [`UID:quick-${tag}`, `DTSTART:${utc(day(9, 7))}`, `DTEND:${utc(day(9, 8))}`, `SUMMARY:Quick ${tag}`, 'ORGANIZER;CN=Mia Winter:mailto:mia@example.com', 'ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:empty@petrel.test']));
	const answer = (name: string) => card().getByRole('button', { name, exact: true });
	const asked: string[] = [];
	const waiting: ((ok: boolean) => void)[] = [];
	await page.route('**/api/cal/respond', async (route) => {
		asked.push(route.request().postDataJSON().status);
		if (await new Promise<boolean>((done) => waiting.push(done))) await route.continue();
		else await route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ message: 'Not today' }) });
	});
	await answer('Yes').click();
	await expect(answer('Yes')).toHaveAttribute('aria-pressed', 'true');
	await expect.poll(() => waiting.length).toBe(1);
	await answer('Yes').click(); // once is enough
	// Thought better of it: that goes after the first.
	await answer('No').click();
	await expect(answer('No')).toHaveAttribute('aria-pressed', 'true');
	await page.waitForTimeout(200);
	expect(asked).toEqual(['accepted']);
	waiting[0](true);
	await expect.poll(() => waiting.length).toBe(2);
	await expect(answer('No')).toHaveAttribute('aria-pressed', 'true');
	waiting[1](false);
	// The first one stands.
	await expect(answer('Yes')).toHaveAttribute('aria-pressed', 'true');
	await expect(answer('No')).toHaveAttribute('aria-pressed', 'false');
	expect(asked).toEqual(['accepted', 'declined']);
	await page.unrouteAll({ behavior: 'wait' });
});

test('a message that breaks the rules is read all the same', async () => {
	const [acc] = (await (await page.request.get('/api/mail/accounts')).json()) as { id: number; mailboxes: { id: string; role: string }[] }[];
	const subject = `Loose ${tag}`;
	const raw = [`From: Mia Winter <mia@example.com>`, 'To: empty@petrel.test', `Subject: ${subject}`, `Date: ${new Date().toUTCString()}`, `Message-ID: <loose-${tag}@example.com>`, 'MIME-Version: 1.0', 'Content-Type: multipart/mixed; boundary=b', '', '--b', 'Content-Type: text/plain; format=flowed; name=text.txt', 'Content-Disposition: inline; filename=text.txt', '', 'Sch\xf6ne Gr\xfc\xdfe aus K\xf6ln, wo der Rhein seit gestern wieder so viel \r\nWasser hat, dass man am Ufer steht.', '--b', 'Content-Type: application/pdf', 'Content-Disposition: attachment; filename="Meine Rechnung.pdf"', '', '%PDF-1.4', '--b--', ''].join('\r\n');
	const res = await page.request.post(`/api/mail/import?account=${acc.id}&mailbox=${encodeURIComponent(acc.mailboxes.find((b) => b.role === 'inbox')!.id)}`, { multipart: { file: { name: 'm.eml', mimeType: 'message/rfc822', buffer: Buffer.from(raw, 'latin1') } } });
	expect(res.ok(), await res.text()).toBe(true);
	await page.goto('/mail');
	await page.locator('.list .row', { hasText: subject }).first().click();
	const text = page.frameLocator('iframe.mbody').last().locator('body');
	await expect(text).toContainText('Schöne Grüße aus Köln, wo der Rhein seit gestern wieder so viel Wasser hat');
	await expect(page.locator('.reader-inner [data-att]')).toHaveCount(1);
	await expect(page.locator('.reader-inner')).toContainText('Meine Rechnung.pdf');
	await shot('loose');
});

test('a signed message packed in one file is opened, an encrypted one says so', async () => {
	const [acc] = (await (await page.request.get('/api/mail/accounts')).json()) as { id: number; mailboxes: { id: string; role: string }[] }[];
	const inbox = encodeURIComponent(acc.mailboxes.find((b) => b.role === 'inbox')!.id);
	for (const [subject, file] of [[`Signed ${tag}`, 'signed'], [`Sealed ${tag}`, 'encrypted']]) {
		const raw = ['From: Mia Winter <mia@example.com>', 'To: empty@petrel.test', `Subject: ${subject}`, `Date: ${new Date().toUTCString()}`, `Message-ID: <${file}-${tag}@example.com>`, 'MIME-Version: 1.0', 'Content-Type: application/pkcs7-mime; name=smime.p7m', 'Content-Disposition: attachment; filename=smime.p7m', 'Content-Transfer-Encoding: base64', '', readFileSync(`internal/mail/testdata/${file}.p7m`).toString('base64').replace(/.{76}/g, '$&\r\n'), ''].join('\r\n');
		const res = await page.request.post(`/api/mail/import?account=${acc.id}&mailbox=${inbox}`, { multipart: { file: { name: 'm.eml', mimeType: 'message/rfc822', buffer: Buffer.from(raw) } } });
		expect(res.ok(), await res.text()).toBe(true);
	}
	await page.goto('/mail');
	await page.locator('.list .row', { hasText: `Signed ${tag}` }).first().click();
	const text = page.frameLocator('iframe.mbody').last();
	await expect(text.locator('body')).toContainText('Signierte Grüße');
	await expect.poll(() => text.locator('img').evaluate((i) => (i as HTMLImageElement).naturalWidth)).toBe(1);
	const file = page.locator('.reader-inner [data-att]');
	await expect(file).toHaveCount(1);
	await expect(file).toContainText('Vertrag.pdf');
	expect(await (await page.request.get((await file.getAttribute('href'))!)).text()).toBe('%PDF-1.4 signed');
	await shot('signed');
	// Sent on, its files go along.
	await page.keyboard.press('f');
	const box = page.locator('.compose').last();
	await expect(box.locator('.c-file')).toHaveCount(1);
	await expect(box.locator('.c-body img[src^="data:image/png"]')).toHaveCount(1);
	await box.getByRole('button', { name: /discard/i }).first().click();
	await expect(page.locator('.compose')).toHaveCount(0);
	await page.locator('.list .row', { hasText: `Sealed ${tag}` }).first().click();
	await expect(page.getByTestId('smime')).toContainText('encrypted with S/MIME');
	await expect(file).toContainText('smime.p7m');
	await shot('sealed');
});

test('an answer in the calendar shows at once, and is put back if it fails', async () => {
	const at = day(1, 15);
	await arrive(`Grid ${tag}`, 'REQUEST', ics('REQUEST', [`UID:grid-${tag}@example.com`, `SUMMARY:Grid ${tag}`, `DTSTART:${utc(at)}`, `DTEND:${utc(day(1, 16))}`, 'ORGANIZER;CN=Mia Winter:mailto:mia@example.com', 'ATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:mailto:empty@petrel.test']));
	await card().getByRole('button', { name: 'Yes', exact: true }).click();
	await expect.poll(async () => (await events(day(1, 0), day(2, 0))).some((e) => e.title === `Grid ${tag}`)).toBe(true);
	let go = () => {};
	await page.route('**/api/cal/answer', async (route) => {
		await new Promise<void>((done) => (go = done));
		await route.fulfill({ status: 502, json: { message: 'Not today' } });
	});
	await page.goto(`/mail?view=calendar&date=${ymd(at)}`);
	const ev = page.locator('.ev, .chip-ev', { hasText: `Grid ${tag}` }).first();
	await expect(ev).toBeVisible();
	await expect(ev).not.toHaveClass(/declined/);
	await ev.click({ button: 'right' });
	await page.getByTestId('event-menu').getByRole('menuitem', { name: 'No', exact: true }).click();
	await expect(ev).toHaveClass(/declined/);
	await shot('grid-declined');
	go();
	await expect(page.locator('.toast.show:not(.news)')).toContainText('Not today');
	await expect(ev).not.toHaveClass(/declined/);
	await page.unrouteAll({ behavior: 'wait' });
});
