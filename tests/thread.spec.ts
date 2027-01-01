import { deflateRawSync } from 'node:zlib';
import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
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

const shot = async (n: string) => { if (process.env.SHOTS) { await page.waitForTimeout(500); await page.screenshot({ path: `${process.env.SHOTS}/thread-${n}.png` }); } };
const rows = () => page.locator('.list .row:not(.skeleton)');
const row = () => rows().filter({ hasText: `Office move ${tag}` });

/** Hands a message to the dev server as another mail server would. */
function deliver(head: Record<string, string>, body: string) {
	return new Promise<void>((done, fail) => {
		const steps = ['EHLO test', 'MAIL FROM:<x@example.test>', 'RCPT TO:<sam@petrel.test>', 'DATA', Object.entries(head).map(([k, v]) => `${k}: ${v}\r\n`).join('') + '\r\n' + body.replace(/\r?\n/g, '\r\n').replace(/^\./gm, '..') + '\r\n.', 'QUIT'];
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
const PEOPLE = ['Mira Vogel <mira@office.test>', 'Tom Becker <tom@office.test>', 'Aylin Kaya <aylin@office.test>', 'Sam Porter <sam@petrel.test>'];
const id = (n: number) => `<move-${tag}-${n}@office.test>`;
const start = Date.now() - 6 * 864e5;
/** Message n of the conversation, quoting the one before as Outlook does. */
async function say(n: number, text: string, html = true) {
	const quoted = n > 1 ? `<div id="divRplyFwdMsg"><hr><b>From:</b> ${PEOPLE[(n - 2) % 4].replace('<', '&lt;')}<br><b>Subject:</b> Office move</div><div>Earlier text ${n - 1}. ${'Lorem ipsum dolor sit amet. '.repeat(12)}</div>` : '';
	await deliver(
		{
			From: PEOPLE[(n - 1) % 4], To: 'team@office.test, sam@petrel.test', Subject: `${n > 1 ? 'Re: ' : ''}Office move ${tag}`, 'Message-ID': id(n),
			Date: new Date(start + n * 9 * 36e5).toUTCString().replace('GMT', '+0000'),
			...(n > 1 ? { 'In-Reply-To': id(n - 1), References: Array.from({ length: n - 1 }, (_, i) => id(i + 1)).join('\r\n ') } : {}),
			'MIME-Version': '1.0', 'Content-Type': `text/${html ? 'html' : 'plain'}; charset=utf-8`
		},
		html ? `<html><body><p>${text}</p>${quoted}</body></html>` : text
	);
}

const scroller = () => page.locator('.reader-scroll');
// By place, once all are shown: an open one's text is in a frame of its own.
const msg = (place: number) => page.locator('.msg').nth(place - 1);
const unread = async () => (await (await page.request.get('/api/mail/messages?account=all&mailbox=inbox&limit=100')).json()).messages.filter((m: { subject: string; seen: boolean }) => m.subject.includes(tag) && !m.seen).length;

test('a long conversation opens at the newest, named without Re:', async () => {
	for (let n = 1; n <= 10; n++) await say(n, `Point ${n}: the movers come on ${n} March. ${'Please pack your desk and label each box. '.repeat(4)}`, n % 5 !== 0);
	await page.goto('/mail');
	await expect(row()).toContainText('10');
	// The list shows what was written, not what was quoted.
	await expect(row().locator('.r-snip')).not.toContainText('From:');
	await row().click();
	await expect(page.locator('.reader-inner h1')).toHaveText(`Office move ${tag}`);
	await expect(page.locator('.msg')).toHaveCount(10);
	// Once per sender is enough.
	await expect(page.getByTestId('first-contact')).toHaveCount(3);
	await expect.poll(unread).toBe(0);
	await page.goto('/mail');
	await row().click();
	await expect(page.locator('.msg')).toHaveCount(2);
	await expect(page.locator('.msg:not(.collapsed)')).toHaveCount(1);
});

test('N and P go through its messages, a click on the head folds one', async () => {
	await page.keyboard.press('p');
	await expect(page.locator('.msg')).toHaveCount(10);
	await expect(msg(9)).toHaveClass(/now/);
	await expect(msg(9)).not.toHaveClass(/collapsed/);
	await page.keyboard.press('p');
	await expect(msg(8)).toHaveClass(/now/);
	// At the top, or as far up as the conversation goes.
	const off = () => msg(8).evaluate((e) => {
		const box = e.closest('.reader-scroll')!;
		const max = box.scrollHeight - box.clientHeight - box.scrollTop;
		return Math.min(Math.abs(Math.round(e.getBoundingClientRect().top - box.getBoundingClientRect().top - 12)), Math.round(max));
	});
	await expect.poll(off).toBeLessThanOrEqual(1);
	await page.keyboard.press('n');
	await expect(msg(9)).toHaveClass(/now/);
	await shot('step');
	await msg(8).locator('.msg-head').click({ position: { x: 300, y: 8 } });
	await expect(msg(8)).toHaveClass(/collapsed/);
});

test('a message that comes while reading says so, and is read once seen', async () => {
	await scroller().evaluate((e) => e.scrollTo(0, 0));
	await say(11, 'Point 11: just in.');
	await expect(page.getByTestId('arrived')).toHaveText('Aylin Kaya just wrote');
	expect(await scroller().evaluate((e) => e.scrollTop)).toBe(0);
	await expect(msg(10)).not.toHaveClass(/collapsed/);
	expect(await unread()).toBe(1);
	await shot('arrived');
	await say(13, 'Point 13: me again.');
	await expect(page.getByTestId('arrived')).toHaveText('2 new messages');
	await page.getByTestId('arrived').click();
	await expect(msg(11)).toBeInViewport();
	await scroller().evaluate((e) => e.scrollTo(0, 1e6));
	await expect(page.getByTestId('arrived')).toHaveCount(0);
	await expect.poll(unread).toBe(0);
	await expect(msg(11)).not.toHaveClass(/collapsed/);
	await expect(msg(12)).not.toHaveClass(/collapsed/);
});

test('also while replying: what is written stays in place', async () => {
	await page.locator('.reply-bar button').first().click();
	await expect(page.getByTestId('inline-reply')).toBeVisible();
	await page.keyboard.type('Fine with me.');
	await say(14, `Point 14: while you write. ${'More of it.\n'.repeat(150)}`);
	await expect(page.locator('.msg')).toHaveCount(13);
	await page.keyboard.type(' See you.');
	await expect(page.getByTestId('inline-reply').locator('.c-body')).toContainText('Fine with me. See you.');
	await expect(page.getByTestId('inline-reply').locator('.c-body')).toBeInViewport();
	await shot('replying');
});

test('what a search found is open and marked, in its whole conversation', async () => {
	await page.goto('/mail?q=' + encodeURIComponent(`"on 3 March" ${tag}`));
	await expect(rows()).toHaveCount(1);
	// It doesn't know the answers that didn't match, so it asks for none.
	await expect(page.getByTestId('row-nudge')).toHaveCount(0);
	await rows().first().click();
	const found = page.locator('.msg:not(.collapsed)', { hasText: 'Aylin' });
	await expect(found.first()).toBeInViewport();
	// The rest of the conversation is there too, folded.
	await expect(page.locator('.msg.collapsed').first()).toBeVisible();
	await expect(page.locator('.reader-inner h1 mark.hit')).toHaveText(tag);
	const marks = () => page.locator('iframe.mbody').evaluateAll((all) =>
		(all as HTMLIFrameElement[]).flatMap((f) => [...((f.contentWindow as unknown as { CSS: { highlights: Map<string, Iterable<Range>> } }).CSS.highlights.get('petrel-found') ?? [])].map(String))
	);
	await expect.poll(marks).toContain('on 3 March');
	await shot('found');
	// Leaving the search takes the marks away.
	await page.goto('/mail');
	await row().click();
	await expect(page.locator('.reader-inner h1 mark.hit')).toHaveCount(0);
	expect(await marks()).toEqual([]);
});

test('archiving what a search found takes the whole conversation along', async () => {
	await page.goto('/mail');
	const count = await row().locator('.r-count').textContent();
	await page.goto('/mail?q=' + encodeURIComponent(`"on 3 March" ${tag}`));
	await expect(rows()).toHaveCount(1);
	await rows().first().click();
	await expect(page.locator('.msg.collapsed').first()).toBeVisible();
	const sent = page.waitForRequest((r) => r.url().endsWith('/api/mail/actions') && r.postDataJSON().action === 'archive');
	await page.keyboard.press('e');
	expect((await sent).postDataJSON().ids.length).toBeGreaterThan(5);
	await page.locator('.toast button', { hasText: 'Undo' }).click();
	// Back where it was, all of it.
	await page.waitForTimeout(500);
	await page.goto('/mail');
	await expect(row().locator('.r-count')).toHaveText(count!);
});

test('the reply buttons answer everyone, if set so', async () => {
	await expect(row()).toBeVisible();
	await row().click();
	await expect(page.locator('.reply-bar button').first()).toHaveText('Reply');
	const set = async (who: string) => {
		await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
		await page.getByRole('dialog', { name: 'Settings' }).getByRole('button', { name: 'Writing', exact: true }).click();
		await page.getByTestId('reply-all').getByText(who).click();
		await page.keyboard.press('Escape');
	};
	await set('Everyone');
	await expect(page.locator('.reply-bar button').first()).toHaveText('Reply all');
	await expect(page.locator('.msg:not(.collapsed) .msg-head').last().getByTitle('Reply all')).toBeVisible();
	await shot('replyall');
	await set('Sender');
	await expect(page.locator('.reply-bar button').first()).toHaveText('Reply');
});

test('ticked in search results, a conversation is archived whole too', async () => {
	await page.goto('/mail');
	const count = await row().locator('.r-count').textContent();
	await page.goto('/mail?q=' + encodeURIComponent(`"on 3 March" ${tag}`));
	await expect(rows()).toHaveCount(1);
	await rows().first().locator('.av-btn').click();
	const sent = page.waitForRequest((r) => r.url().endsWith('/api/mail/actions') && r.postDataJSON().action === 'archive');
	await page.keyboard.press('e');
	expect((await sent).postDataJSON().ids.length).toBeGreaterThan(5);
	await page.locator('.toast button', { hasText: 'Undo' }).click();
	await page.waitForTimeout(500);
	await page.goto('/mail');
	await expect(row().locator('.r-count')).toHaveText(count!);
});

test('words found only in the quoted part open it', async () => {
	const mail = (n: number, text: string) => deliver({ From: 'Mira Vogel <mira@office.test>', To: 'sam@petrel.test', Subject: `Quoted ${n} ${tag}`, 'Message-ID': `<q-${tag}-${n}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/html; charset=utf-8' }, text);
	await mail(1, `<p>Agreed.</p><div id="divRplyFwdMsg"><hr><b>From:</b> Tom</div><div>The heron${tag} is nesting.</div>`);
	await mail(2, `<p>So the otter${tag} it is.</p><div id="divRplyFwdMsg"><hr><b>From:</b> Tom</div><div>An otter${tag}?</div>`);
	const dots = page.frameLocator('iframe.mbody').locator('.petrel-dots');
	for (const [word, open] of [['heron', 'true'], ['otter', 'false']]) {
		await expect.poll(async () => {
			await page.goto('/mail?q=' + word + tag);
			await page.waitForTimeout(400);
			return rows().count();
		}).toBe(1);
		await rows().first().click();
		await expect(dots).toHaveAttribute('aria-expanded', open);
	}
});

test('the tabs show where unread mail is', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/mail');
	const tab = page.getByTestId('tab-notifications');
	const count = async () => +((await tab.locator('.tab-n').textContent({ timeout: 100 }).catch(() => '')) || 0);
	await expect(page.getByTestId('tab-primary')).toBeVisible();
	const before = await count();
	const subject = `Verify your address ${Math.random().toString(36).slice(2, 8)}`;
	await deliver({ From: 'Google <noreply@google.test>', To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<${Math.random()}@google.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/plain; charset=utf-8' }, 'Your code is 400738.');
	await page.reload();
	await expect.poll(count, { timeout: 10000 }).toBeGreaterThan(before);
	const unread = await count();
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/tabs-unread.png` });
	await page.setViewportSize({ width: 390, height: 800 });
	const box = (await tab.boundingBox())!;
	expect(box.x + box.width).toBeLessThanOrEqual(391);
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/tabs-unread-phone.png` });
	await page.setViewportSize({ width: 1440, height: 900 });
	await tab.click();
	await page.locator('.list .row', { hasText: subject }).click();
	await expect.poll(count, { timeout: 8000 }).toBeLessThan(unread);
});

test('a message dragged to another tab takes its sender along', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	const who = `deals-${tag}@shop.test`;
	const send = (subject: string) => deliver({ From: `Deals <${who}>`, To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<${Math.random()}@shop.test>`, 'List-Unsubscribe': '<https://shop.test/u>', Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/plain; charset=utf-8' }, 'Ten percent off.');
	const row = (s: string) => page.locator('.list .row', { hasText: s });
	const go = (c: string) => page.getByTestId(`tab-${c}`).click();
	await send(`Deal one ${tag}`);
	await page.goto('/mail');
	await go('newsletters');
	await row(`Deal one ${tag}`).dragTo(page.getByTestId('tab-primary'));
	await expect(page.locator('.toast.show:not(.news)')).toContainText(`Mail from ${who} now goes to Primary`);
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/tabs-sorted.png` });
	await expect(row(`Deal one ${tag}`)).toHaveCount(0);
	await go('primary');
	await expect(row(`Deal one ${tag}`)).toBeVisible();
	// The next one goes there by itself.
	await send(`Deal two ${tag}`);
	await page.reload();
	await expect(row(`Deal two ${tag}`)).toBeVisible();
	await go('newsletters');
	await expect(page.locator('.list .row:not(.skeleton)').first()).toBeVisible();
	await expect(row(`Deal two ${tag}`)).toHaveCount(0);
	// From the menu, to another, and undone.
	await go('primary');
	await row(`Deal two ${tag}`).locator('.av-btn').click();
	await page.keyboard.press('v');
	const menu = page.getByTestId('move-menu');
	await expect(menu.getByText('Always, for this sender')).toBeVisible();
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/tabs-menu.png` });
	await page.keyboard.type('notif');
	await page.keyboard.press('Enter');
	await expect(row(`Deal two ${tag}`)).toHaveCount(0);
	await page.locator('.toast.show:not(.news)').getByRole('button', { name: 'Undo' }).click();
	await expect(row(`Deal two ${tag}`)).toBeVisible();
	// Back to how Petrel sorts it, in the settings.
	await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
	await page.getByRole('button', { name: 'Reading' }).or(page.getByRole('tab', { name: 'Reading' })).first().click();
	const mine = page.getByTestId('sorted-senders');
	await mine.getByText('1 sender sorted by you').click();
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/tabs-settings.png` });
	await mine.getByRole('combobox', { name: who }).selectOption('');
	await expect(mine).toHaveCount(0);
	await page.goto('/mail');
	await go('newsletters');
	await expect(row(`Deal two ${tag}`)).toBeVisible();
});

test('what is changed while the list is refreshed stays changed', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	const send = (n: string) => deliver({ From: 'Mia Chen <mia@northwind.test>', To: 'sam@petrel.test', Subject: `Late list ${n} ${tag}`, 'Message-ID': `<late-${n}-${tag}@northwind.test>`, Date: new Date().toUTCString(), 'Content-Type': 'text/plain; charset=utf-8' }, 'Hi');
	await send('star');
	await send('gone');
	await page.goto('/mail');
	const row = (n: string) => page.locator('.list .row', { hasText: `Late list ${n} ${tag}` });
	await expect(row('gone')).toBeVisible();
	await expect(row('star')).toBeVisible();
	await page.waitForTimeout(500);
	// The server has answered, but the answer takes a while to arrive.
	let let_go = () => {}, there = () => {};
	const held = new Promise<void>((r) => (let_go = r)), answered = new Promise<void>((r) => (there = r));
	await page.route('**/api/mail/messages?*', async (r) => {
		const res = await r.fetch();
		there();
		await held;
		await r.fulfill({ response: res });
	}, { times: 1 });
	const landed = page.waitForResponse((r) => r.url().includes('/api/mail/messages?'));
	await page.getByRole('button', { name: 'Refresh' }).click();
	await answered;
	const saved = () => page.waitForResponse((r) => r.url().includes('/api/mail/actions'));
	let done = saved();
	await row('star').getByRole('button', { name: 'Star' }).click();
	await done;
	done = saved();
	await row('gone').hover();
	await row('gone').getByRole('button', { name: /^Delete/ }).click();
	await done;
	await expect(row('gone')).toHaveCount(0);
	// No later list puts it right: only this one arrives.
	await page.route('**/api/mail/messages?*', () => {});
	let_go();
	await landed;
	await page.waitForTimeout(300);
	await expect(row('star').getByRole('button', { name: 'Star' })).toHaveClass(/on/);
	await expect(row('gone')).toHaveCount(0);
	await page.unrouteAll({ behavior: 'ignoreErrors' });
	await page.reload();
	await expect(row('star')).toBeVisible();
	await expect(row('gone')).toHaveCount(0);
});

test('links in an image map ask as well, on paper too', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	const subject = `Click the map ${tag}`;
	const to = 'http://127.0.0.1:1180/matches.ics';
	await page.route('**/api/mail/attachment?*map*', (r) => r.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="300" height="120"><rect width="300" height="120" fill="#38f"/></svg>' }));
	await page.context().route('**/matches.ics', (r) => r.fulfill({ contentType: 'text/html', body: 'opened' }));
	await deliver({ From: 'Bank <info@bank.test>', To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<${Math.random()}@bank.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/html; charset=utf-8' },
		`<p><img src="cid:map@bank.test" width="300" height="120" usemap="#m"></p><map name="m"><area shape="rect" coords="0,0,150,120" href="${to}" alt="www.paypal.com"><area shape="rect" coords="150,0,300,120" href="${to}" alt="More"></map><p><a href="${to}" style="pointer-events:auto!important">Read more</a></p>`);
	await page.goto('/mail');
	const row = page.locator('.list .row', { hasText: subject });
	for (const tab of ['primary', 'notifications']) {
		await page.getByTestId(`tab-${tab}`).click();
		if (await row.first().waitFor({ timeout: 3000 }).then(() => true, () => false)) break;
	}
	await row.click();
	const body = page.frameLocator('iframe.mbody'), box = page.getByTestId('ask');
	const asks = async (what: string) => {
		await expect(box).toContainText(what);
		await page.keyboard.press('Escape');
		await expect(box).toHaveCount(0);
		expect(page.context().pages()).toHaveLength(1);
	};
	await body.locator('img').click({ position: { x: 60, y: 60 } });
	await asks('This link goes somewhere else');
	// Nothing in it can be used, by mouse or keys, before it is guarded.
	expect(await page.locator('iframe.mbody').getAttribute('srcdoc')).toContain('<body inert>');
	await page.locator('.subject-line h1').click();
	await page.keyboard.press('!');
	await page.locator('.sidebar .nav-item', { hasText: 'Spam' }).click();
	await row.click();
	await body.locator('img').click({ position: { x: 240, y: 60 } });
	await asks('Open a link from spam?');
	await body.locator('area').last().focus();
	await page.keyboard.press('Enter');
	await asks('Open a link from spam?');
	// Laid out for paper, the same holds.
	const paper = (await page.getByRole('region', { name: 'Reading pane' }).getByRole('button', { name: 'More', exact: true }).click(), await page.getByRole('menuitem', { name: 'Print' }).first().getAttribute('href'))!;
	await page.addInitScript(() => (window.print = () => {}));
	await page.goto(paper);
	await body.getByText('Read more').click();
	await expect(box).toBeVisible();
	await shot('print-ask');
	await asks('Open a link from spam?');
	await page.context().unrouteAll({ behavior: 'wait' });
	await page.unrouteAll({ behavior: 'wait' });
	await page.goto('/mail');
});

test('a link asks before the pictures are there', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	const subject = `Slow pictures ${tag}`;
	// A picture that takes its time, as a sender may well arrange.
	let let_go = () => {};
	const held = new Promise<void>((r) => (let_go = r));
	await page.route('**/api/mail/attachment?*slow*', async (r) => (await held, r.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="300" height="80"><rect width="300" height="80" fill="#38f"/></svg>' })));
	await deliver({ From: 'Bank <info@bank.test>', To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<${Math.random()}@bank.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/html; charset=utf-8' }, '<p><a href="http://127.0.0.1:1180/fake?next=signin">www.paypal.com</a></p><p><img src="cid:slow@bank.test"></p><p>On Monday Sam wrote:</p><blockquote type="cite">What was said before</blockquote>');
	await page.goto('/mail');
	const row = page.locator('.list .row', { hasText: subject });
	for (const tab of ['primary', 'notifications']) {
		await page.getByTestId(`tab-${tab}`).click();
		if (await row.first().waitFor({ timeout: 3000 }).then(() => true, () => false)) break;
	}
	await row.click();
	const body = page.frameLocator('iframe.mbody');
	await body.getByText('www.paypal.com').click();
	const box = page.getByTestId('ask');
	await expect(box).toContainText('This link goes somewhere else');
	await page.keyboard.press('Escape');
	expect(page.context().pages()).toHaveLength(1);
	// The quote is folded by then, and once.
	await expect(body.getByText('What was said before')).toBeHidden();
	const small = (await page.locator('iframe.mbody').boundingBox())!.height;
	let_go();
	await expect.poll(async () => (await page.locator('iframe.mbody').boundingBox())!.height).toBeGreaterThan(small + 40);
	await expect(body.locator('.petrel-dots')).toHaveCount(1);
	await expect(body.locator('img.petrel-large')).toHaveCount(1);
	await body.getByText('www.paypal.com').click();
	await expect(box).toHaveCount(1);
	await page.keyboard.press('Escape');
	await expect(box).toHaveCount(0);
	await page.unrouteAll({ behavior: 'wait' });
});

test('a code is copied with a click, and hidden pictures look tidy', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	const send = (subject: string, html: string) =>
		deliver({ From: 'Google <noreply@google.test>', To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<${Math.random()}@google.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/html; charset=utf-8' }, html);
	const pics = '<img src="https://img.example/logo.png" alt="Google" width="90" height="30"><img src="https://img.example/x.png" width="40" height="40">';
	const cases: [string, string, string][] = [
		[`Verify your email address ${tag}`, `<table><tr><td>${pics}</td></tr><tr><td><h1>Verify this email is yours</h1><p>You can use this code to verify that this email belongs to you.</p><p><b>400738</b></p><p>© 2026 Google Inc., Mountain View, CA 94043, USA</p></td></tr></table>`, '400738'],
		[`Dein Anmeldecode ${tag}`, '<p>Hallo Sam,</p><p>dein Bestätigungscode lautet: 482 913</p><p>Er gilt 10 Minuten.</p>', '482913'],
		[`Your invoice ${tag}`, '<p>Invoice 20481234 of 2026 is attached.</p><p>Total</p><p>1249</p>', '']
	];
	for (const [s, h] of cases) await send(s, h);
	await page.goto('/mail');
	await page.getByTestId('tab-notifications').click();
	await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
	for (const [subject, , code] of cases) {
		await page.locator('.list .row', { hasText: subject }).click();
		await expect(page.locator('.subject-line h1')).toHaveText(subject);
		const line = page.getByTestId('code');
		await expect(page.locator('iframe.mbody')).toBeVisible();
		if (!code) {
			await expect(line).toHaveCount(0);
			continue;
		}
		await expect(line.locator('b')).toHaveText(code);
		await line.getByRole('button', { name: 'Copy' }).click();
		expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(code);
		if (code === '400738') {
			const body = page.frameLocator('iframe.mbody');
			await expect(body.locator('.petrel-alt')).toHaveText('Google');
			await expect(body.locator('img')).toHaveCount(1);
			expect((await body.locator('img').boundingBox())!.width).toBeCloseTo(40, 0);
			await shot('code');
		}
	}
});

test('a link that goes elsewhere shows where, and links in spam ask', async () => {
	await page.setViewportSize({ width: 1440, height: 900 });
	const subject = `Your account ${tag}`;
	await deliver({ From: 'Bank <info@bank.test>', To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<${Math.random()}@bank.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/html; charset=utf-8' }, '<p><a href="http://127.0.0.1:1180/fake?next=signin">www.paypal.com</a></p><p><a href="http://127.0.0.1:1180/matches.ics">Read more</a></p>');
	await page.goto('/mail');
	const row = page.locator('.list .row', { hasText: subject });
	for (const tab of ['primary', 'notifications']) {
		await page.getByTestId(`tab-${tab}`).click();
		if (await row.first().waitFor({ timeout: 3000 }).then(() => true, () => false)) break;
	}
	await row.click();
	const body = page.frameLocator('iframe.mbody');
	const box = page.getByTestId('ask');
	await body.getByText('www.paypal.com').click();
	await expect(box).toContainText('This link goes somewhere else');
	await expect(box.locator('.link')).toHaveText('http://127.0.0.1:1180/fake?next=signin');
	await expect(box.getByRole('button', { name: 'Cancel' })).toBeFocused();
	await shot('link');
	// Keys stay in the dialog: this would delete the message.
	await page.keyboard.press('#');
	await page.keyboard.press('Enter');
	await expect(box).toHaveCount(0);
	await expect(page.locator('.subject-line h1')).toHaveText(subject);
	expect(page.context().pages()).toHaveLength(1);
	await body.getByText('www.paypal.com').click();
	const [pop] = await Promise.all([page.waitForEvent('popup'), box.getByRole('button', { name: 'Open anyway' }).click()]);
	await pop.close();
	// An honest link asks only once the message is in spam.
	await page.locator('.subject-line h1').click();
	await page.keyboard.press('!');
	// Also while the folder's list and the message are still on their way.
	await page.route(/\/api\/mail\/(messages|thread|actions)/, async (r) => (await new Promise((d) => setTimeout(d, 1500)), r.continue().catch(() => {})));
	await page.locator('.sidebar .nav-item', { hasText: 'Spam' }).click();
	await row.click();
	await body.getByText('Read more').click();
	await expect(box).toContainText('Open a link from spam?');
	await page.unrouteAll({ behavior: 'ignoreErrors' });
	await page.keyboard.press('Escape');
	await expect(box).toHaveCount(0);
});

/** A mail server's report about one of my messages, as Postfix writes it. */
const report = (subject: string, original: string, block: string) =>
	deliver(
		{ From: 'Mail Delivery System <MAILER-DAEMON@mail.petrel.test>', To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<${randomUUID()}@mail.petrel.test>`, Date: new Date().toUTCString(), 'Auto-Submitted': 'auto-replied', 'MIME-Version': '1.0', 'Content-Type': 'multipart/report; report-type=delivery-status; boundary=b' },
		`--b\nContent-Type: text/plain\n\nThis is the mail system at host mail.petrel.test.\n\nI'm sorry to have to inform you that your message could not be delivered.\n--b\nContent-Type: message/delivery-status\n\nReporting-MTA: dns; mail.petrel.test\n\n${block}\n--b\nContent-Type: message/rfc822\n\nMessage-ID: <${original}>\nSubject: Plan\n\nHello\n--b--\n`
	);
const card = () => page.getByTestId('bounce');

test('a message that came back says why, and goes out again to those it missed', async () => {
	const subject = `Plan ${tag}`;
	const [me] = (await (await page.request.get('/api/mail/accounts')).json()) as { id: number }[];
	const sent = await page.request.post('/api/mail/send', { data: { accountId: me.id, to: 'Mia Chen <mia.chne@northwind.test>, tom@office.test', subject, text: 'The plan', html: '<p>The plan</p>' } });
	expect(sent.ok(), await sent.text()).toBe(true);
	await page.goto('/mail?folder=sent');
	await rows().filter({ hasText: subject }).first().click();
	const id = await page.locator('article.msg[data-mid]').last().getAttribute('data-mid');
	const raw = await (await page.request.get('/api/mail/raw?id=' + encodeURIComponent(id!))).text();
	const original = /^message-id:\s*<([^>]+)>/im.exec(raw)![1];
	await report(`Undelivered ${tag}`, original, 'Final-Recipient: rfc822; mia.chne@northwind.test\nAction: failed\nStatus: 5.1.1\nDiagnostic-Code: smtp; 550 5.1.1 <mia.chne@northwind.test>:\n    Recipient address rejected: User unknown\n');

	// It stands where answers do, not among what machines send.
	await page.goto('/mail');
	await page.getByRole('tab', { name: /Primary/ }).click();
	await rows().filter({ hasText: `Undelivered ${tag}` }).click();
	await expect(card()).toContainText("Your message wasn't delivered");
	await expect(card()).toContainText('mia.chne@northwind.test');
	await expect(card()).toContainText("This address doesn't exist");
	await expect(card().locator('code')).toBeHidden();
	await card().getByText("The server's answer").click();
	await expect(card().locator('code')).toContainText('550 5.1.1 <mia.chne@northwind.test>: Recipient address rejected: User unknown');
	await expect(page.getByTestId('first-contact')).toHaveCount(0);
	await shot('bounce-failed');
	await page.emulateMedia({ colorScheme: 'dark' });
	// The text turns with the rest, also when the message is open already.
	const ink = () => page.frameLocator('iframe.mbody').last().locator('body').evaluate((b) => Math.min(...getComputedStyle(b).color.match(/\d+/g)!.slice(0, 3).map(Number)));
	await expect.poll(ink).toBeGreaterThan(150);
	await shot('bounce-dark');
	await page.emulateMedia({ colorScheme: 'light' });
	await expect.poll(ink).toBeLessThan(100);

	await card().getByRole('button', { name: 'Check address and send again' }).click();
	const compose = page.locator('.compose');
	await expect(compose.locator('.rcpt')).toHaveCount(1);
	// The address itself, not the name: that's what is wrong.
	await expect(compose.locator('.rcpt')).toContainText('mia.chne@northwind.test');
	await expect(compose.getByRole('textbox', { name: 'Subject' })).toHaveValue(subject);
	await expect(compose.locator('.c-body')).toContainText('The plan');
	await shot('bounce-again');
	await compose.getByRole('button', { name: /discard|delete/i }).first().click();
});

test('a report about a message I never sent opens nothing, and a delay only informs', async () => {
	await report(`Forged ${tag}`, `nobody-${tag}@elsewhere.test`, 'Final-Recipient: rfc822; a@b.test\nAction: failed\nStatus: 5.2.2\n');
	await report(`Late ${tag}`, `late-${tag}@petrel.test`, 'Final-Recipient: rfc822; tom@office.test\nAction: delayed\nStatus: 4.4.1\nDiagnostic-Code: smtp; connect to office.test[192.0.2.4]:25: Operation timed out\n');
	await page.goto('/mail');
	await rows().filter({ hasText: `Forged ${tag}` }).click();
	await expect(card()).toContainText('The mailbox is full');
	await card().getByRole('button', { name: 'Send again' }).click();
	await expect(page.getByText('The original message is no longer in Sent.')).toBeVisible();
	await expect(page.locator('.compose')).toHaveCount(0);
	await page.goto('/mail');
	await rows().filter({ hasText: `Late ${tag}` }).click();
	await expect(card()).toContainText("Your message hasn't arrived yet");
	await expect(card()).toContainText("office.test couldn't be reached");
	await expect(card().getByRole('button')).toHaveCount(0);
	await shot('bounce-delayed');
	await page.setViewportSize({ width: 390, height: 800 });
	await shot('bounce-phone');
	await page.setViewportSize({ width: 1440, height: 860 });
});

test('pictures in the text open large, and a file dropped beside does not lead away', async () => {
	const png = (w: number, h: number, c: string) => page.evaluate(([w, h, c]) => { const x = document.createElement('canvas'); x.width = +w; x.height = +h; const g = x.getContext('2d')!; g.fillStyle = String(c); g.fillRect(0, 0, +w, +h); return x.toDataURL('image/png').split(',')[1].replace(/.{76}/g, '$&\n'); }, [w, h, c] as const);
	const part = (cid: string, name: string, data: string) => `--p\nContent-Type: image/png; name="${name}"\nContent-Disposition: inline; filename="${name}"\nContent-ID: <${cid}>\nContent-Transfer-Encoding: base64\n\n${data}\n`;
	const html = '<p>Two views</p><p><img src="cid:one@x" width="300"></p><p><img src="cid:two@x" width="300"></p><p><a href="https://office.test"><img src="cid:logo@x" width="240"></a> <img src="cid:tiny@x" width="24"></p>';
	await deliver(
		{ From: 'Mira Vogel <mira@office.test>', To: 'sam@petrel.test', Subject: `Views ${tag}`, 'Message-ID': `<views-${tag}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'multipart/related; boundary=p' },
		`--p\nContent-Type: text/html; charset=utf-8\n\n${html}\n${part('one@x', 'harbor.png', await png(900, 500, 'teal'))}${part('two@x', 'river.png', await png(900, 500, 'orange'))}${part('logo@x', 'logo.png', await png(240, 60, 'gray'))}${part('tiny@x', 'dot.png', await png(24, 24, 'red'))}--p--\n`
	);
	await page.goto('/mail');
	await rows().filter({ hasText: `Views ${tag}` }).click();
	const text = page.frameLocator('iframe.mbody').last();
	await expect(text.locator('img.petrel-large')).toHaveCount(2);
	await text.locator('img').nth(1).click();
	const box = page.getByTestId('lightbox');
	await expect(box).toContainText('river.png');
	await expect(box).toContainText('2/2');
	await expect.poll(() => box.locator('img').evaluate((i) => (i as HTMLImageElement).naturalWidth)).toBe(900);
	await shot('picture');
	await page.keyboard.press('ArrowLeft');
	await expect(box).toContainText('harbor.png');
	await page.keyboard.press('Escape');
	await expect(box).toHaveCount(0);
	await expect(page.locator('.reader-inner h1')).toContainText(`Views ${tag}`);

	// Whether the browser may do with a dropped file what it likes.
	const freedgo = (where: 'list' | 'text') => page.evaluate((where) => {
		const f = [...document.querySelectorAll<HTMLIFrameElement>('iframe.mbody')].at(-1)!;
		const [w, at] = where === 'text' ? [f.contentWindow as unknown as typeof globalThis, f.contentDocument!.body] : [globalThis, document.querySelector('.list')!];
		const files = new w.DataTransfer();
		files.items.add(new w.File(['x'], 'x.txt'));
		return ['dragover', 'drop'].map((type) => at.dispatchEvent(new w.DragEvent(type, { bubbles: true, cancelable: true, dataTransfer: files })));
	}, where);
	expect(await freedgo('list')).toEqual([false, false]);
	expect(await freedgo('text')).toEqual([false, false]);
});

test('one message is reported as suspicious, not its conversation', async () => {
	const subject = `Invoice ${tag}`;
	const mail = (n: number, from: string, text: string) => deliver({ From: from, To: 'sam@petrel.test', Subject: n > 1 ? `Re: ${subject}` : subject, 'Message-ID': `<inv-${tag}-${n}@office.test>`, ...(n > 1 ? { 'In-Reply-To': `<inv-${tag}-1@office.test>`, References: `<inv-${tag}-1@office.test>` } : {}), Date: new Date(Date.now() - (9 - n) * 6e4).toUTCString().replace('GMT', '+0000'), 'Content-Type': 'text/plain; charset=utf-8' }, text);
	await mail(1, 'Mira Vogel <mira@office.test>', 'The real invoice.');
	await mail(2, 'Mira Vogel <mira@0ffice.test>', 'New bank details, pay today.');
	const inBox = async (box: string) => (await (await page.request.get(`/api/mail/messages?account=all&mailbox=${box}&limit=100`)).json()).messages.filter((m: { subject: string }) => m.subject.includes(subject)).length;
	await page.goto('/mail');
	await rows().filter({ hasText: subject }).click();
	await expect(page.locator('.msg')).toHaveCount(2);
	const report = async () => {
		await page.getByTestId('message-menu').last().click();
		await shot('report-menu');
		await page.getByTestId('report-message').click();
	};
	const question = page.getByRole('alertdialog').or(page.getByRole('dialog')).filter({ hasText: 'suspicious' });
	await report();
	await expect(question).toContainText('marked as attempted fraud');
	await shot('report-ask');
	await question.getByRole('button', { name: 'Cancel' }).click();
	expect(await inBox('junk')).toBe(0);
	await report();
	await question.getByRole('button', { name: 'Report', exact: true }).click();
	await expect(page.locator('.toast')).toContainText('marked as suspicious');
	await expect(page.locator('.msg')).toHaveCount(1);
	await expect(page.locator('.msg')).not.toContainText('0ffice');
	expect([await inBox('inbox'), await inBox('junk')]).toEqual([1, 1]);
	await shot('reported');
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(page.locator('.msg')).toHaveCount(2);
	await expect.poll(async () => [await inBox('inbox'), await inBox('junk')]).toEqual([2, 0]);
	// On its own it leaves the list, and comes back the same way.
	await deliver({ From: 'Bank <bank@fraud.test>', To: 'sam@petrel.test', Subject: `Lone ${subject}`, 'Message-ID': `<lone-${tag}@fraud.test>`, 'Content-Type': 'text/plain' }, 'Pay.');
	const lone = rows().filter({ hasText: `Lone ${subject}` });
	await page.goto('/mail');
	await lone.click();
	await expect(page.locator('.msg')).toHaveCount(1);
	await report();
	await question.getByRole('button', { name: 'Report', exact: true }).click();
	await expect(page.locator('.toast')).toContainText('marked as suspicious');
	await expect(lone).toHaveCount(0);
	expect([await inBox('inbox'), await inBox('junk')]).toEqual([2, 1]);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(lone).toHaveCount(1);
	await expect.poll(async () => [await inBox('inbox'), await inBox('junk')]).toEqual([3, 0]);
});

test('in focus time new mail makes no notification until it is over', async () => {
	const ctx = await page.context().browser()!.newContext({ locale: 'en-US', viewport: { width: 1280, height: 860 }, storageState: await page.context().storageState() });
	await ctx.addInitScript(() => {
		const w = window as unknown as { shown: string[]; Notification: unknown };
		w.shown = [];
		w.Notification = class { static permission = 'granted'; static requestPermission = async () => 'granted'; constructor(title: string, o?: { tag?: string }) { if (o?.tag === 'petrel-new-mail') w.shown.push(title); } close() {} };
	});
	const p = await ctx.newPage();
	const mail = (n: number, ago = 0) => deliver({ From: `Mira ${n} <mira${n}@office.test>`, To: 'sam@petrel.test', Subject: `Focus ${n} ${tag}`, 'Message-ID': `<focus-${tag}-${n}@office.test>`, Date: new Date(Date.now() - ago).toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/plain; charset=utf-8' }, 'Hello');
	const shown = () => p.evaluate(() => (window as unknown as { shown: string[] }).shown);
	const hide = () => p.evaluate(() => Object.defineProperty(document, 'hidden', { get: () => true, configurable: true }));
	const desktop = async (on: boolean) => {
		await p.getByRole('button', { name: 'Settings', exact: true }).first().click();
		await p.getByRole('dialog').getByRole('button', { name: 'Notifications' }).click();
		await p.getByRole('switch', { name: 'Desktop notifications' }).setChecked(on);
		await p.keyboard.press('Escape');
		await expect(p.getByRole('switch', { name: 'Desktop notifications' })).toHaveCount(0);
	};
	const row = (n: number) => p.locator('.row', { hasText: `Focus ${n} ${tag}` });
	await p.goto('/mail?view=calendar');
	await desktop(true);
	await p.locator('.new-ev').click();
	const form = p.locator('.ev-dialog');
	const show = form.getByTestId('ev-show');
	// A whole day has no hours to hold mail back for.
	await form.getByRole('checkbox', { name: 'All day' }).check();
	await expect(show.locator('option[value=focus]')).toHaveCount(0);
	await form.getByRole('checkbox', { name: 'All day' }).uncheck();
	await show.selectOption('focus');
	await expect(form.locator('.ev-title')).toHaveValue('Focus time');
	await expect(form.locator('.ev-note')).toContainText('wait until the event is over');
	const at = (min: number) => new Date(Date.now() + min * 60e3);
	const two = (n: number) => String(n).padStart(2, '0');
	const day = (d: Date) => `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
	const hour = (d: Date) => `${two(d.getHours())}:${two(d.getMinutes())}`;
	await form.getByLabel('Starts').fill(day(at(-5)));
	await form.getByLabel('Start time').fill(hour(at(-5)));
	await form.getByLabel('Ends').fill(day(at(60)));
	await form.getByLabel('End time').fill(hour(at(60)));
	if (process.env.SHOTS) await p.screenshot({ path: `${process.env.SHOTS}/focus-form.png` });
	await form.getByRole('button', { name: 'Save' }).click();
	const mine = p.locator('.cal button', { hasText: 'Focus time' }).first();
	await expect(mine).toBeVisible();
	await p.locator('.sidebar').getByText('Inbox', { exact: true }).first().click();
	const line = p.getByTestId('focus-line');
	await expect(line).toContainText('Focus time until');
	if (process.env.SHOTS) await p.screenshot({ path: `${process.env.SHOTS}/focus-line.png` });
	await hide();
	await mail(1);
	await expect(row(1)).toBeVisible({ timeout: 10_000 });
	await p.waitForTimeout(600);
	expect(await shown()).toEqual([]);
	// It is called off: what came meanwhile is told of.
	await p.locator('.sidebar').getByText('Calendar', { exact: true }).first().click();
	await mine.click();
	await expect(p.getByTestId('event-peek')).toContainText('Focus time');
	if (process.env.SHOTS) await (await p.waitForTimeout(300), p.screenshot({ path: `${process.env.SHOTS}/focus-peek.png` }));
	await p.getByTestId('peek-delete').click();
	await p.locator('.sidebar').getByText('Inbox', { exact: true }).first().click();
	await expect(line).toBeHidden({ timeout: 15_000 });
	// The newest unread one is told of: another test's may have come since.
	await expect.poll(async () => (await shown()).length).toBeGreaterThan(0);
	await mail(2);
	await expect.poll(shown, { timeout: 10_000 }).toContain('Mira 2');
	// One read elsewhere as another comes: as many unread as before, and yet new.
	const old = ((await (await page.request.get('/api/mail/messages?account=all&mailbox=inbox&unread=true&limit=50')).json()).messages as { id: string; subject: string }[]).filter((m) => m.subject === `Focus 1 ${tag}`).map((m) => m.id);
	expect(old).toHaveLength(1);
	await Promise.all([page.request.post('/api/mail/actions', { data: { action: 'read', ids: old }, headers: { origin: new URL(page.url()).origin } }), mail(3)]);
	await expect.poll(shown, { timeout: 10_000 }).toContain('Mira 3');
	// Also one that was on its way since before Petrel was opened.
	const read = ((await (await page.request.get('/api/mail/messages?account=all&mailbox=inbox&unread=true&limit=50')).json()).messages as { id: string; subject: string }[]).filter((m) => m.subject === `Focus 2 ${tag}`).map((m) => m.id);
	expect(read).toHaveLength(1);
	await Promise.all([page.request.post('/api/mail/actions', { data: { action: 'read', ids: read }, headers: { origin: new URL(page.url()).origin } }), mail(4, 90e3)]);
	await expect.poll(shown, { timeout: 10_000 }).toContain('Mira 4');
	await desktop(false);
	await ctx.close();
});

test('tracking pixels are gone, and the message says so', async () => {
	const asked: string[] = [];
	page.on('request', (r) => r.url().includes('track.example.com') && asked.push(r.url()));
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'Skyline Travel' }).first().click();
	await expect(page.getByTestId('trackers')).toHaveText('1 tracker removed');
	await shot('trackers');
	await page.getByRole('button', { name: 'Show images' }).first().click(); // another test may have answered it
	const body = page.frameLocator('.msg-body iframe, iframe.msg-body').first();
	await expect(body.locator('img[alt="Skyline Travel"]')).toHaveCount(1);
	await expect(body.locator('img')).toHaveCount(1);
	expect(asked).toEqual([]);
});

test('a dark newsletter stays dark in dark mode, and a long subject wraps', async () => {
	const word = 'Donaudampfschifffahrtsgesellschaftskapitaensmuetzenabzeichenverordnung';
	const box = (bg: string, fg: string, id: string, inner = '') => `<div id="${id}" style="background:${bg};color:${fg};padding:30px">${id}${inner}</div>`;
	await deliver({ From: 'Night <night@news.test>', To: 'sam@petrel.test', Subject: `Night ${tag} ${word}${word}`, 'Message-ID': `<night-${tag}@news.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/html; charset=utf-8' },
		box('#111', '#eee', 'dark', box('#fff', '#222', 'inner')) + box('#fafafa', '#222', 'light') + '<div style="height:100vh">tall</div>');
	const ctx = await page.context().browser()!.newContext({ locale: 'en-US', colorScheme: 'dark', viewport: { width: 1280, height: 860 }, storageState: await page.context().storageState() });
	const p = await ctx.newPage();
	await p.goto('/mail');
	await p.locator('.row', { hasText: `Night ${tag}` }).click();
	const body = p.frameLocator('.msg-body iframe').first();
	await expect(body.locator('#dark')).toHaveClass(/petrel-flip/);
	await expect(body.locator('#inner')).toHaveClass(/petrel-flip/); // light in the dark: turned
	await expect(body.locator('#light')).not.toHaveClass(/petrel-flip/); // the page turns it
	const h1 = p.locator('.subject-line h1');
	expect(await h1.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
	await p.waitForTimeout(400);
	expect((await p.locator('.msg-body iframe').first().boundingBox())!.height).toBeLessThan(1100);
	if (process.env.SHOTS) await p.screenshot({ path: `${process.env.SHOTS}/thread-night.png` });
	await ctx.close();
});

test('a quoted message loads nothing and stays in its box', async () => {
	const at = 'https://spy.test';
	await deliver({ From: 'Spy <spy@spy.test>', To: 'sam@petrel.test', Subject: `Spy ${tag}`, 'Message-ID': `<spy-${tag}@spy.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/html; charset=utf-8' },
		`<p>Quoted words</p><img src="${at}/a.png" width="200" height="50"><table background="${at}/b.png"><tr><td style="color:red;background-image:url(${at}/c.png)">cell</td></tr></table>` +
		`<table width="1400"><tr><td width="1400">wide</td></tr></table><div class="compose" id="over" style="position:fixed;inset:0;z-index:9999;background:red"><a href="${at}/">Sign in again</a></div>`);
	const asked: string[] = [];
	await page.route(`${at}/**`, (r) => (asked.push(r.request().url()), r.abort()));
	await page.goto('/mail');
	await page.locator('.row', { hasText: `Spy ${tag}` }).click();
	await expect(page.locator('.msg-body iframe').first()).toBeVisible();
	for (const key of ['r', 'f']) {
		await page.locator('.subject-line h1').click();
		await page.keyboard.press(key);
		const body = page.locator('.compose .c-body');
		await expect(body).toBeVisible();
		if (key === 'r') await page.getByTestId('unfold').click();
		const over = body.getByText('Sign in again');
		await expect(over).toBeVisible();
		await expect(body.locator('.compose, #over')).toHaveCount(0);
		// Petrel's own buttons stay on top, and the page doesn't get wider.
		const mine = page.locator('.compose .c-foot button').first();
		await mine.click({ trial: true });
		await page.getByTestId('refresh').or(page.locator('.app-bar button, header button')).first().click({ trial: true });
		const [b, o] = [(await body.boundingBox())!, (await page.locator('.compose').boundingBox())!];
		expect(b.x + b.width).toBeLessThanOrEqual(o.x + o.width + 1);
		await page.waitForTimeout(300);
		expect(asked).toEqual([]);
		await expect(page.getByTestId('held')).toBeVisible();
		if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/thread-held-${key}.png` });
		if (key === 'r') {
			// What is saved has the pictures' own addresses.
			const saved = page.waitForRequest((r) => r.method() === 'POST' && (r.postData() ?? '').includes('Quoted words'));
			await body.click({ position: { x: 30, y: 20 } });
			await page.keyboard.type('My answer');
			const sent = (await saved).postData()!;
			for (const x of ['a', 'b', 'c']) expect(sent).toContain(`${at}/${x}.png`);
			expect(sent).not.toContain('data-held');
			expect(asked).toEqual([]);
		} else {
			// Copied within the message, they are still held.
			const n = await body.locator('img[data-held-src]').count();
			expect(n).toBe(1);
			await body.focus();
			await page.keyboard.press('ControlOrMeta+a');
			await page.keyboard.press('ControlOrMeta+c');
			await page.keyboard.press('ArrowRight');
			await page.keyboard.press('ControlOrMeta+v');
			await expect(body.locator('img[data-held-src]')).toHaveCount(2);
			expect(asked).toEqual([]);
			await page.getByTestId('held').getByRole('button').click();
			await expect.poll(() => new Set(asked).size).toBe(3);
			await expect(page.getByTestId('held')).toHaveCount(0);
		}
		await page.locator('.compose .c-foot button').last().click();
		await expect(page.locator('.compose')).toHaveCount(0);
	}
	await page.unroute(`${at}/**`);
});

test('a VIP’s mail stands out, and is one click away', async () => {
	await page.goto('/mail');
	const row = page.locator('.row', { hasText: 'Skyline Travel' }).first();
	await expect(row.locator('.vip')).toHaveCount(0);
	await row.click();
	await page.locator('.pc-trigger').first().hover();
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/mail/prefs') && r.request().method() === 'PATCH');
	await page.getByTestId('card-vip').click();
	await expect(row.locator('.vip')).toBeVisible();
	const vip = page.getByTestId('vip');
	await expect(vip).toHaveText('Skyline Travel');
	await page.mouse.move(5, 500);
	await expect(page.getByTestId('person-card')).toBeHidden();
	await saved;
	await page.reload(); // kept
	await expect(row.locator('.vip')).toBeVisible();
	await vip.click();
	await expect(vip).toHaveClass(/active/);
	await expect(rows().first()).toContainText('Skyline Travel');
	await expect(rows().filter({ hasNotText: 'Skyline Travel' })).toHaveCount(0);
	await shot('vip');
	await page.goto('/mail?settings=notify');
	const only = page.getByTestId('vip-only');
	if (!(await only.isVisible().catch(() => false))) {
		await page.keyboard.press('Escape');
		await page.getByRole('button', { name: 'Settings', exact: true }).first().click();
		await page.getByRole('button', { name: 'Notifications', exact: true }).first().click();
	}
	await expect(only).toBeEnabled();
	await only.click();
	await expect(only).toHaveAttribute('aria-checked', 'true');
	await shot('vip-settings');
	await only.click();
	await page.keyboard.press('Escape');
});

test('the card over a sender’s name fits what it holds', async () => {
	for (const [scheme, locale] of [['light', 'en-US'], ['dark', 'de-DE']] as const) {
		const ctx = await page.context().browser()!.newContext({ locale, colorScheme: scheme, viewport: { width: 1280, height: 860 }, storageState: await page.context().storageState() });
		const p = await ctx.newPage();
		await p.goto('/mail');
		await p.locator('.row', { hasText: 'Skyline Travel' }).first().click();
		await p.locator('.pc-trigger').first().hover();
		const card = p.getByTestId('person-card');
		await expect(card).toBeVisible();
		await expect(card.getByTestId('card-add')).toBeEnabled();
		await expect(card).toContainText('bookings@skyline-travel.test');
		if (process.env.SHOTS) await (await p.waitForTimeout(300), p.screenshot({ path: `${process.env.SHOTS}/person-${scheme}.png`, clip: { x: 640, y: 60, width: 640, height: 460 } }));
		expect(await card.evaluate((e) => { const b = e.parentElement!; return [b.scrollWidth - b.clientWidth, b.scrollHeight - b.clientHeight]; })).toEqual([0, 0]);
		// A colleague with a long name and title, as a company's directory has them.
		await p.route('**/api/people', (r) => r.fulfill({ json: { found: true, name: 'Alexandra Mustermann-Hohenstein-Langenfeld', email: 'alexandra.mustermann-hohenstein@skyline-travel.test', job_title: 'Leiterin Kundenbetreuung', department: 'Vertrieb und Marketing', company: 'Skyline Travel Deutschland GmbH', phone: '+49 40 1234567-890', office: 'Hamburg, Speicherstadt 12, 3. Stock', direct_reports: 4 } }));
		await p.reload();
		await p.locator('.pc-trigger').first().hover();
		await expect(card).toContainText('Langenfeld');
		expect(await card.evaluate((e) => { const r = e.getBoundingClientRect(); return [...e.querySelectorAll('*')].filter((x) => x.getBoundingClientRect().right > r.right + 1).length; })).toBe(0);
		await card.getByTestId('card-from').click();
		await expect(p.locator('input[type=search]').first()).toHaveValue(/skyline-travel/);
		await ctx.close();
	}
	const ctx = await page.context().browser()!.newContext({ locale: 'de-DE', hasTouch: true, isMobile: true, viewport: { width: 390, height: 780 }, storageState: await page.context().storageState() });
	const p = await ctx.newPage();
	await p.goto('/mail');
	await p.locator('.row', { hasText: 'Skyline Travel' }).first().tap();
	await p.locator('.pc-trigger').first().tap();
	const card = p.getByTestId('person-card');
	await expect(card).toBeVisible();
	if (process.env.SHOTS) await (await p.waitForTimeout(500), p.screenshot({ path: `${process.env.SHOTS}/person-phone.png` }));
	const b = (await card.boundingBox())!;
	expect(b.x).toBeGreaterThanOrEqual(0);
	expect(b.x + b.width).toBeLessThanOrEqual(390);
	await ctx.close();
});

test('a forwarded message says when it was sent and to whom', async () => {
	// One of its own: other tests answer the sample messages.
	await deliver({ From: 'Skyline Travel <bookings@skyline-travel.test>', To: 'sam@petrel.test', Subject: `Boarding times ${tag}`, Date: new Date().toUTCString(), 'Message-ID': `<boarding-${tag}@example.test>`, 'Content-Type': 'text/plain' }, 'Row 12, by the window.');
	await page.goto(`/mail?q=${encodeURIComponent(`subject:"Boarding times ${tag}"`)}`);
	await page.locator('.list .row', { hasText: 'Boarding times' }).first().click();
	await expect(page.locator('.reader-head')).toBeVisible();
	await page.keyboard.press('f');
	const body = page.locator('.compose .c-body, .c-body').last();
	await expect(body).toContainText('Forwarded message');
	await expect(body).toContainText(/From: Skyline Travel <bookings@skyline-travel\.test>/);
	await expect(body).toContainText(/Date: \w+day, \w+ \d+, \d{4} at/);
	await expect(body).toContainText(/To: .*sam@petrel\.test/);
	await page.keyboard.press('Escape');
});

test('labels are found and made from the field in their menu', async () => {
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'Omar Haddad' }).first().click();
	const menu = page.getByTestId('label-menu');
	const chips = page.locator('.subject-line .lchips');
	await page.keyboard.press('l');
	await expect(menu.getByPlaceholder('Find or create a label')).toBeFocused();
	await page.keyboard.type('Bücher');
	await expect(menu.getByRole('menuitemcheckbox')).toHaveCount(0);
	await expect(menu.getByTestId('label-create')).toHaveText('Create “Bücher”');
	await page.keyboard.press('Enter');
	await expect(menu).toBeHidden();
	await expect(chips).toContainText('Bücher');
	// A few letters are enough to take it off again.
	await page.locator('.reader-scroll').click({ position: { x: 5, y: 5 } });
	await page.keyboard.press('l');
	await expect(menu.getByPlaceholder('Find or create a label')).toBeFocused();
	await page.keyboard.type('büc');
	await expect(menu.getByRole('menuitemcheckbox')).toHaveCount(1);
	await expect(menu.getByRole('menuitemcheckbox')).toHaveAttribute('aria-checked', 'true');
	await page.keyboard.press('Enter');
	await expect(page.locator('.subject-line')).not.toContainText('Bücher');
});

test('files open in Petrel: tables, text, PDFs and sound', async () => {
	const b64 = (s: string | Buffer) => Buffer.from(s as string).toString('base64').replace(/.{76}/g, '$&\n');
	const part = (name: string, type: string, data: string | Buffer) => `--p\nContent-Type: ${type}; name="${name}"\nContent-Disposition: attachment; filename="${name}"\nContent-Transfer-Encoding: base64\n\n${b64(data)}\n`;
	const wav = Buffer.alloc(44 + 8000, 128);
	wav.write('RIFF', 0); wav.writeUInt32LE(8036, 4); wav.write('WAVEfmt ', 8); wav.writeUInt32LE(16, 16); wav.writeUInt16LE(1, 20); wav.writeUInt16LE(1, 22); wav.writeUInt32LE(8000, 24); wav.writeUInt32LE(8000, 28); wav.writeUInt16LE(1, 32); wav.writeUInt16LE(8, 34); wav.write('data', 36); wav.writeUInt32LE(8000, 40);
	const table = Buffer.from('Monat;Umsatz;Notiz\nM\xe4rz;1.200,50;"gut; sehr ""gut"""\nApril;900;\n', 'latin1');
	await deliver(
		{ From: 'Mira Vogel <mira@office.test>', To: 'sam@petrel.test', Subject: `Files ${tag}`, 'Message-ID': `<files-${tag}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'multipart/mixed; boundary=p' },
		`--p\nContent-Type: text/plain; charset=utf-8\n\nHere they are.\n${part('Umsatz.csv', 'application/octet-stream', table)}${part('notes.md', 'text/markdown', '# Notes\n<b>not bold</b>\n')}${part('plan.pdf', 'application/pdf', '%PDF-1.4\n%%EOF')}${part('memo.wav', 'audio/wav', wav)}${part('page.html', 'text/html', '<script>top.ran=1</script>')}--p--\n`
	);
	// The tests' browser has no PDF viewer; people's have.
	await page.addInitScript(() => Object.defineProperty(Navigator.prototype, 'pdfViewerEnabled', { get: () => true }));
	await page.goto('/mail');
	await rows().filter({ hasText: `Files ${tag}` }).click();
	// What the page's own rules keep from being shown.
	await page.evaluate(() => {
		const w = window as unknown as { refused: string[] };
		w.refused = [];
		document.addEventListener('securitypolicyviolation', (e) => w.refused.push(e.violatedDirective));
	});
	const refused = () => page.evaluate(() => (window as unknown as { refused: string[] }).refused);
	await page.locator('.att', { hasText: 'Umsatz.csv' }).click();
	const box = page.getByTestId('lightbox');
	await expect(box.locator('th')).toHaveText(['Monat', 'Umsatz', 'Notiz']);
	await expect(box.locator('tbody tr').first().locator('td')).toHaveText(['März', '1.200,50', 'gut; sehr "gut"']);
	await expect(box).toContainText('1/4'); // the page isn't among them
	await shot('table');
	await page.keyboard.press('ArrowRight');
	await expect(box.locator('pre')).toHaveText('# Notes\n<b>not bold</b>\n');
	await page.keyboard.press('e'); // not Archive
	await shot('text');
	await page.keyboard.press('ArrowRight');
	await expect(box.locator('iframe')).toHaveAttribute('src', /^blob:/);
	expect(await refused()).toEqual([]);
	await box.getByRole('button', { name: 'Next' }).click();
	await expect.poll(() => box.locator('audio').evaluate((a) => (a as HTMLAudioElement).duration)).toBeCloseTo(1, 1);
	expect(await refused()).toEqual([]);
	await page.keyboard.press('Escape');
	await expect(box).toHaveCount(0);
	await expect(page.locator('.reader-inner h1')).toContainText(`Files ${tag}`);
	// A page is only ever downloaded.
	const saved = page.waitForEvent('download');
	await page.locator('.att', { hasText: 'page.html' }).click();
	expect((await saved).suggestedFilename()).toBe('page.html');
});

// A ZIP archive, which Word and Excel files are.
function zip(files: Record<string, string | Buffer>): Buffer {
	const parts: Buffer[] = [];
	const index: Buffer[] = [];
	let at = 0;
	for (const [name, data] of Object.entries(files)) {
		const raw = Buffer.from(data as string);
		const packed = deflateRawSync(raw);
		const head = Buffer.alloc(46);
		head.writeUInt32LE(0x02014b50, 0); head.writeUInt16LE(20, 4); head.writeUInt16LE(20, 6); head.writeUInt16LE(8, 10); head.writeUInt32LE(packed.length, 20); head.writeUInt32LE(raw.length, 24); head.writeUInt16LE(name.length, 28); head.writeUInt32LE(at, 42);
		const local = Buffer.concat([Buffer.from([0x50, 0x4b, 3, 4]), head.subarray(6, 32), Buffer.from(name), packed]);
		parts.push(local);
		index.push(head, Buffer.from(name));
		at += local.length;
	}
	const dir = Buffer.concat(index);
	const end = Buffer.alloc(22);
	end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(parts.length, 8); end.writeUInt16LE(parts.length, 10); end.writeUInt32LE(dir.length, 12); end.writeUInt32LE(at, 16);
	return Buffer.concat([...parts, dir, end]);
}

/** A chart as Office writes it, with the numbers it last showed. */
function plot(kind: string, values: (string | number)[], more = '') {
	const cache = (list: (string | number)[]) => `<c:ptCount val="${list.length}"/>${list.map((v, i) => `<c:pt idx="${i}"><c:v>${v}</c:v></c:pt>`).join('')}`;
	return `<c:chartSpace xmlns:c="c" xmlns:a="a"><c:chart><c:title><c:tx><c:rich><a:p><a:r><a:t>Umsatz</a:t></a:r></a:p></c:rich></c:tx></c:title><c:plotArea><c:${kind}><c:barDir val="col"/><c:ser><c:idx val="0"/><c:tx><c:v>2026</c:v></c:tx><c:cat><c:strRef><c:strCache>${cache(values.map((_, i) => `Q${i + 1}`))}</c:strCache></c:strRef></c:cat><c:val><c:numRef><c:numCache>${cache(values)}</c:numCache></c:numRef></c:val></c:ser></c:${kind}>${more}</c:plotArea><c:legend><c:legendPos val="b"/></c:legend></c:chart></c:chartSpace>`;
}

test('Word and Excel files open in Petrel', async () => {
	const w = (inner: string) => `<?xml version="1.0"?><w:document xmlns:w="w" xmlns:r="r" xmlns:a="a">${inner}</w:document>`;
	const p = (text: string, props = '', run = '') => `<w:p><w:pPr>${props}</w:pPr><w:r><w:rPr>${run}</w:rPr><w:t>${text}</w:t></w:r></w:p>`;
	const item = (text: string, id: number, depth = 0) => p(text, `<w:numPr><w:ilvl w:val="${depth}"/><w:numId w:val="${id}"/></w:numPr>`);
	const pixel = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
	const docx = zip({
		'word/document.xml': w(`<w:body>${p('Angebot', '<w:pStyle w:val="berschrift1"/>')}${p('Wichtig', '', '<w:b/>')}${item('Erstens', 1)}${item('Unterpunkt', 1, 1)}${item('Zweitens', 1)}${item('Punkt', 2)}${item('Riesig', 3)}${item('Negativ', 4)}<w:p><w:hyperlink r:id="ok"><w:r><w:t>Seite</w:t></w:r></w:hyperlink><w:hyperlink r:id="bad"><w:r><w:t>Falle</w:t></w:r></w:hyperlink><w:r><w:footnoteReference w:id="2"/></w:r><w:del><w:r><w:delText>weg</w:delText></w:r></w:del></w:p><w:p><w:r><w:drawing><a:extent cx="381000"/><a:blip r:embed="pic"/></w:drawing></w:r></w:p><w:p><w:r><w:drawing><a:extent cx="2540000" cy="1270000"/><c:chart xmlns:c="c" r:id="plot"/></w:drawing></w:r></w:p><w:tbl><w:tr><w:tc>${p('Preis')}</w:tc><w:tc>${p('900 &lt;b&gt;')}</w:tc></w:tr></w:tbl></w:body>`),
		'word/styles.xml': w('<w:style w:styleId="berschrift1"><w:name w:val="heading 1"/></w:style>'),
		'word/numbering.xml': w('<w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl><w:lvl w:ilvl="1"><w:numFmt w:val="lowerLetter"/><w:lvlText w:val="%1%2)"/></w:lvl></w:abstractNum><w:abstractNum w:abstractNumId="1"><w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/></w:lvl></w:abstractNum><w:abstractNum w:abstractNumId="2"><w:lvl w:ilvl="0"><w:start w:val="1000000000"/><w:numFmt w:val="lowerRoman"/></w:lvl></w:abstractNum><w:abstractNum w:abstractNumId="3"><w:lvl w:ilvl="0"><w:start w:val="-9"/><w:numFmt w:val="lowerLetter"/></w:lvl></w:abstractNum><w:num w:numId="3"><w:abstractNumId w:val="2"/></w:num><w:num w:numId="4"><w:abstractNumId w:val="3"/></w:num><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num><w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num>'),
		'word/_rels/document.xml.rels': '<Relationships><Relationship Id="ok" TargetMode="External" Target="https://office.test/x"/><Relationship Id="bad" TargetMode="External" Target="javascript:alert(1)"/><Relationship Id="pic" Target="media/a.png"/><Relationship Id="plot" Target="charts/chart1.xml"/></Relationships>',
		'word/charts/chart1.xml': plot('lineChart', [3, 5, 4]),
		'word/footnotes.xml': w(`<w:footnote w:id="0"/><w:footnote w:id="2">${p('Zzgl. MwSt.')}</w:footnote>`),
		'word/media/a.png': pixel
	});
	const cell = (ref: string, v: string | number, s = 0, t = '') => `<c r="${ref}" s="${s}"${t ? ` t="${t}"` : ''}><v>${v}</v></c>`;
	const sheet = (rows: string) => `<worksheet><sheetData>${rows}</sheetData></worksheet>`;
	const xlsx = zip({
		'xl/workbook.xml': '<workbook xmlns:r="r"><sheets><sheet name="Umsatz" r:id="a"/><sheet name="Geheim" state="hidden" r:id="b"/><sheet name="Leer" r:id="c"/><sheet name="Grafik" r:id="d"/></sheets></workbook>',
		'xl/_rels/workbook.xml.rels': '<Relationships><Relationship Id="a" Target="worksheets/sheet1.xml"/><Relationship Id="b" Target="worksheets/sheet2.xml"/><Relationship Id="c" Target="worksheets/sheet3.xml"/><Relationship Id="d" Target="chartsheets/sheet1.xml"/></Relationships>',
		'xl/sharedStrings.xml': '<sst><si><t>Datum</t></si><si><r><t>Be</t></r><r><t>trag</t></r></si></sst>',
		'xl/styles.xml': `<styleSheet><numFmts><numFmt numFmtId="164" formatCode="#,##0.00\\ [$€-407]"/><numFmt numFmtId="165" formatCode="dd/mm/yyyy"/><numFmt numFmtId="166" formatCode="0.${'0'.repeat(200)}"/></numFmts><fonts><font/><font><b/></font></fonts><cellXfs><xf numFmtId="0" fontId="0"/><xf numFmtId="0" fontId="1"/><xf numFmtId="165" fontId="0"/><xf numFmtId="164" fontId="0"/><xf numFmtId="9" fontId="0"/><xf numFmtId="46" fontId="0"/><xf numFmtId="166" fontId="0"/></cellXfs></styleSheet>`,
		'xl/worksheets/sheet1.xml': sheet(`<row r="1">${cell('A1', 0, 1, 's')}${cell('C1', 1, 1, 's')}</row><row r="3">${cell('A3', 46385, 2)}${cell('B3', 0.19, 4)}${cell('C3', -1234.5, 3)}${cell('D3', 1.5, 5)}${cell('E3', 0.1 + 0.2)}</row><row r="4">${cell('A4', 0.5, 6)}</row>`).replace('</worksheet>', '<drawing r:id="d" xmlns:r="r"/></worksheet>'),
		'xl/worksheets/_rels/sheet1.xml.rels': '<Relationships><Relationship Id="d" Target="../drawings/drawing1.xml"/></Relationships>',
		'xl/drawings/drawing1.xml': '<d:wsDr xmlns:d="d" xmlns:a="a" xmlns:r="r" xmlns:c="c"><d:twoCellAnchor><d:from><d:col>1</d:col><d:row>5</d:row></d:from><d:to><d:col>6</d:col><d:row>13</d:row></d:to><d:graphicFrame><c:chart r:id="c"/></d:graphicFrame></d:twoCellAnchor><d:oneCellAnchor><d:from/><d:ext cx="381000" cy="381000"/><d:pic><d:nvPicPr><d:cNvPr id="1" descr="Logo"/></d:nvPicPr><d:blipFill><a:blip r:embed="p"/></d:blipFill></d:pic></d:oneCellAnchor></d:wsDr>',
		'xl/drawings/_rels/drawing1.xml.rels': '<Relationships><Relationship Id="c" Target="../charts/chart1.xml"/><Relationship Id="p" Target="../media/a.png"/></Relationships>',
		'xl/media/a.png': pixel,
		// Numbers only named, as programs other than Excel leave them.
		'xl/charts/chart1.xml': '<c:chartSpace xmlns:c="c"><c:chart><c:plotArea><c:barChart><c:ser><c:tx><c:strRef><c:f>\'Geheim\'!$B$1</c:f></c:strRef></c:tx><c:cat><c:numRef><c:f>Geheim!$A$2:$A$3</c:f></c:numRef></c:cat><c:val><c:numRef><c:f>\'Geheim\'!$B$2:$B$3</c:f></c:numRef></c:val></c:ser></c:barChart></c:plotArea></c:chart></c:chartSpace>',
		'xl/chartsheets/sheet1.xml': '<chartsheet xmlns:r="r"><drawing r:id="d"/></chartsheet>',
		'xl/chartsheets/_rels/sheet1.xml.rels': '<Relationships><Relationship Id="d" Target="../drawings/drawing2.xml"/></Relationships>',
		'xl/drawings/drawing2.xml': '<d:wsDr xmlns:d="d" xmlns:r="r" xmlns:c="c"><d:absoluteAnchor><d:ext cx="7620000" cy="3810000"/><d:graphicFrame><c:chart r:id="c"/></d:graphicFrame></d:absoluteAnchor></d:wsDr>',
		'xl/drawings/_rels/drawing2.xml.rels': '<Relationships><Relationship Id="c" Target="../charts/chart2.xml"/></Relationships>',
		'xl/charts/chart2.xml': plot('pieChart', [3, 1]),
		'xl/worksheets/sheet2.xml': sheet(`<row r="1">${cell('B1', 'Kosten', 0, 'str')}</row><row r="2">${cell('A2', 'Nord', 0, 'str')}${cell('B2', 12.5, 3)}</row><row r="3">${cell('A3', 'Süd', 0, 'str')}${cell('B3', 25, 3)}</row>`),
		'xl/worksheets/sheet3.xml': sheet('')
	});
	const part = (name: string, data: Buffer) => `--p\nContent-Type: application/octet-stream; name="${name}"\nContent-Disposition: attachment; filename="${name}"\nContent-Transfer-Encoding: base64\n\n${data.toString('base64').replace(/.{76}/g, '$&\n')}\n`;
	await deliver(
		{ From: 'Mira Vogel <mira@office.test>', To: 'sam@petrel.test', Subject: `Office ${tag}`, 'Message-ID': `<office-${tag}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'multipart/mixed; boundary=p' },
		`--p\nContent-Type: text/plain\n\nBoth files.\n${part('Angebot.docx', docx)}${part('Umsatz.xlsx', xlsx)}${part('kaputt.docx', Buffer.from('PK not a file'))}--p--\n`
	);
	await page.goto('/mail');
	await rows().filter({ hasText: `Office ${tag}` }).click();
	await page.locator('.att', { hasText: 'Angebot.docx' }).click();
	const paper = page.getByTestId('lightbox-word');
	await expect(paper.locator('h1')).toHaveText('Angebot');
	await expect(paper.locator('p.lb-item')).toHaveText([/1\.\s*Erstens/, /1a\)\s*Unterpunkt/, /2\.\s*Zweitens/, /•\s*Punkt/, /^m{32}dcclxvii\.\s*Riesig/, /^\.\s*Negativ/]);
	await expect(paper.locator('a')).toHaveCount(1);
	await expect(paper.locator('a')).toHaveAttribute('href', 'https://office.test/x');
	await expect(paper).toContainText('Falle');
	await expect(paper).not.toContainText('weg');
	await expect(paper.locator('td')).toHaveText(['Preis', '900 <b>']);
	await expect.poll(() => paper.locator('img').evaluate((i) => (i as HTMLImageElement).naturalWidth)).toBe(1);
	expect(await paper.locator('img').evaluate((i) => i.clientWidth)).toBe(40);
	await expect(paper.locator('sup')).toHaveText('1');
	await expect(paper.locator('.lb-notes')).toHaveText(/1\s*Zzgl\. MwSt\./);
	const drawn = paper.getByRole('img', { name: 'Umsatz' });
	await expect(drawn).toContainText('Q3');
	expect(await drawn.evaluate((e) => Math.round((e.clientWidth / e.clientHeight) * 10))).toBe(20);
	await shot('word');

	await page.keyboard.press('ArrowRight');
	const book = page.getByTestId('lightbox-excel');
	await expect(book.locator('thead th')).toHaveText(['', 'A', 'B', 'C', 'D', 'E']);
	await expect(book.locator('tbody tr').first().locator('td')).toHaveText(['Datum', '', 'Betrag', '', '']);
	await expect(book.locator('tbody tr').nth(2).locator('td')).toHaveText(['12/29/2026', '19%', '-1,234.50 €', '36:00:00', '0.3']);
	await expect(book.locator('tbody tr').nth(3).locator('td').first()).toHaveText('0.5' + '0'.repeat(19));
	await expect(book.getByRole('button')).toHaveText(['Umsatz', 'Leer', 'Grafik', '1 chart']);
	const graph = book.getByTestId('chart');
	await expect(graph.locator('path title')).toHaveText(['Nord, Kosten: 12.50 €', 'Süd, Kosten: 25.00 €']);
	expect(await graph.evaluate((e) => [e.clientWidth, e.clientHeight])).toEqual([320, 160]);
	await expect(book.getByRole('img', { name: 'Logo' })).toHaveCSS('width', '40px');
	await book.getByRole('button', { name: '1 chart' }).click();
	await expect(graph).toBeInViewport({ ratio: 1 });
	await shot('excel');
	await book.getByRole('button', { name: 'Leer' }).click();
	await expect(book).toContainText('This sheet is empty.');
	await book.getByRole('button', { name: 'Grafik' }).click();
	await expect(book.getByRole('img', { name: 'Umsatz' })).toContainText('Q2');
	await expect(book).not.toContainText('empty');
	await page.keyboard.press('ArrowRight');
	await expect(page.getByTestId('lightbox').getByRole('alert')).toContainText('can’t be shown');
	await page.keyboard.press('Escape');
});

test('answers of the same second are in order, and one to many people says so', async () => {
	const date = new Date().toUTCString();
	const many = Array.from({ length: 25 }, (_, i) => `Person ${i} <p${i}@office.test>`).join(',\r\n ');
	for (let i = 1; i <= 3; i++) {
		const first = `<same-${tag}@office.test>`;
		await deliver({ From: PEOPLE[0], To: 'sam@petrel.test', Cc: many, Subject: `${i > 1 ? 'Re: ' : ''}Same second ${tag}`, 'Message-ID': i > 1 ? `<same${i}-${tag}@office.test>` : first, Date: date, ...(i > 1 ? { 'In-Reply-To': first, References: first } : {}) }, `Said as number ${i}.`);
	}
	await page.goto('/mail');
	const it = rows().filter({ hasText: `Same second ${tag}` });
	await expect(it.locator('.r-snip')).toContainText('number 3');
	await it.click();
	await expect(page.locator('.msg')).toHaveCount(3);
	for (let i = 1; i <= 3; i++) await expect(msg(i).frameLocator('iframe').locator('body')).toContainText(`number ${i}`);
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply all' }).click();
	const note = page.getByTestId('crowd');
	await expect(note).toContainText('Your answer goes to 26 people.');
	await shot('crowd');
	await note.getByRole('button', { name: 'Only to Mira Vogel' }).click();
	await expect(note).toHaveCount(0);
	await expect(page.locator('.rcpt .who')).toHaveText(['Mira Vogel']);
});

test('a blind copy warns before an answer to all', async () => {
	const at = new Date().toUTCString();
	await deliver({ From: PEOPLE[0], To: 'Board <board@office.test>, Jo <jo@office.test>', Subject: `Hidden ${tag}`, 'Message-ID': `<hidden-${tag}@office.test>`, Date: at }, 'Between us.');
	await deliver({ From: PEOPLE[0], To: 'Board <board@office.test>, Jo <jo@office.test>', Subject: `Listed ${tag}`, 'Message-ID': `<listed-${tag}@office.test>`, 'List-Unsubscribe': '<mailto:leave@office.test>', Date: at }, 'To the list.');
	await page.goto('/mail?folder=all');
	const note = page.getByTestId('hidden-copy');
	await rows().filter({ hasText: `Hidden ${tag}` }).click();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply all' }).click();
	await expect(note).toContainText('Your address isn’t on this message.');
	await shot('hidden-copy');
	await note.getByRole('button', { name: 'Only to Mira Vogel' }).click();
	await expect(note).toHaveCount(0);
	await expect(page.locator('.rcpt .who')).toHaveText(['Mira Vogel']);
	await rows().filter({ hasText: `Listed ${tag}` }).click();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply all' }).click();
	await expect(page.locator('.rcpt .who').first()).toBeVisible();
	await expect(note).toHaveCount(0);
});

test('an answer comes from the address that was written to', async () => {
	const alias = `sales-${tag}@petrel.test`;
	const accounts = await (await page.request.get('/api/mail/accounts')).json();
	const own = accounts.find((a: { email: string }) => a.email === 'sam@petrel.test');
	await page.goto(`/settings/mailboxes/${own.id}`);
	await page.getByRole('button', { name: 'Add an address to send as' }).click();
	const form = page.locator('form[action="?/identity"]').last();
	await form.locator('input[name=email]').fill(alias);
	await form.locator('button[type=submit]').click();
	await expect(page.getByRole('button', { name: 'Add an address to send as' })).toBeVisible(); // saved: the form is gone
	await deliver({ From: PEOPLE[0], To: `Jo <jo@office.test>, ${alias}`, Subject: `Offer ${tag}`, 'Message-ID': `<offer-${tag}@office.test>`, Date: new Date().toUTCString() }, 'How much?');
	await page.goto('/mail');
	await rows().filter({ hasText: `Offer ${tag}` }).click();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply all' }).click();
	await expect(page.locator('select.from option:checked')).toContainText(alias);
	// Written to me, by that address: no blind copy, and I'm not on Cc.
	await expect(page.getByTestId('hidden-copy')).toHaveCount(0);
	await expect(page.locator('.rcpt .who')).toHaveText(['Mira Vogel', 'Jo']);
	await shot('alias');
	await rows().filter({ hasText: `Same second ${tag}` }).click();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).click();
	await expect(page.getByTestId('inline-reply').locator('select.from option:checked')).toContainText('sam@petrel.test');
});

test('All mail has every folder, and keeps what is archived', async () => {
	await deliver({ From: PEOPLE[0], To: 'sam@petrel.test', Subject: `Everywhere ${tag}`, 'Message-ID': `<every-${tag}@office.test>`, Date: new Date().toUTCString() }, 'Find me again.');
	await page.goto('/mail');
	const it = rows().filter({ hasText: `Everywhere ${tag}` });
	await expect(it).toBeVisible();
	await page.locator('.sidebar').getByRole('button', { name: 'All mail', exact: true }).click();
	await expect(page.locator('.list-title')).toHaveText('All mail');
	await expect(it).toBeVisible();
	await expect(it.locator('.lchip.box')).toHaveCount(0);
	const act = () => page.waitForResponse((r) => r.url().endsWith('/api/mail/actions') && r.request().method() === 'POST');
	let done = act();
	await it.click({ button: 'right' });
	await page.getByTestId('rm-archive').click();
	await done;
	await expect(it.locator('.lchip.box')).toHaveText('Archive');
	await shot('all-mail');
	// Undone, it's in the inbox again; the ID it has now is the one used.
	done = act();
	await page.locator('.toast.show:not(.news) button').first().click();
	await done;
	await expect(it.locator('.lchip.box')).toHaveCount(0);
	done = act();
	await it.click({ button: 'right' });
	await page.getByRole('menuitem', { name: 'Delete' }).click();
	expect((await done).ok()).toBe(true);
	await expect(it).toHaveCount(0);
});

test('PowerPoint files open in Petrel, slide by slide', async () => {
	const pixel = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
	const root = (tag: string, inner: string) => `<?xml version="1.0"?><p:${tag} xmlns:p="p" xmlns:a="a" xmlns:r="r">${inner}</p:${tag}>`;
	const xfrm = (x: number, y: number, w: number, h: number) => `<a:xfrm><a:off x="${x}" y="${y}"/><a:ext cx="${w}" cy="${h}"/></a:xfrm>`;
	const sp = (ph: string, props: string, paras: string) => `<p:sp><p:nvSpPr><p:cNvPr id="1"/><p:nvPr>${ph}</p:nvPr></p:nvSpPr><p:spPr>${props}</p:spPr><p:txBody><a:bodyPr/>${paras}</p:txBody></p:sp>`;
	const say = (text: string, run = '', props = '') => `<a:p>${props}<a:r><a:rPr ${run.startsWith('<') ? '>' + run : run + '>'}</a:rPr><a:t>${text}</a:t></a:r></a:p>`;
	const tree = (inner: string) => `<p:cSld><p:spTree>${inner}</p:spTree></p:cSld>`;
	const link = (list: Record<string, string>) => `<Relationships>${Object.entries(list).map(([id, to]) => `<Relationship Id="${id}" ${/^\w+:/.test(to) ? 'TargetMode="External" ' : ''}Target="${to}"/>`).join('')}</Relationships>`;
	const title = '<p:ph type="title"/>';
	const parts: Record<string, string | Buffer> = {
		'ppt/presentation.xml': root('presentation', '<p:sldIdLst><p:sldId id="1" r:id="a"/><p:sldId id="2" r:id="b"/><p:sldId id="3" r:id="c"/></p:sldIdLst><p:sldSz cx="1000" cy="500"/>'),
		'ppt/_rels/presentation.xml.rels': link({ a: 'slides/slide1.xml', b: 'slides/slide2.xml', c: 'slides/slide3.xml' }),
		'ppt/slides/slide1.xml': root('sld', tree(sp(title, '', say('Quartal') + say('Punkt', '', '<a:pPr><a:buChar char="§"/></a:pPr>') + say('Eins', '', '<a:pPr><a:buAutoNum type="arabicPeriod" startAt="999999999"/></a:pPr>')) + sp('', `${xfrm(500, 250, 100, 50)}<a:prstGeom prst="ellipse"/><a:solidFill><a:srgbClr val="ff0000"/></a:solidFill>`, say('Falle', '<a:hlinkClick r:id="bad"/>') + say('Seite', '<a:hlinkClick r:id="ok"/>')) + `<p:pic><p:nvPicPr><p:cNvPr id="2" descr="Ein Punkt"/></p:nvPicPr><p:blipFill><a:blip r:embed="pic"/></p:blipFill><p:spPr>${xfrm(0, 0, 100, 100)}</p:spPr></p:pic><p:pic><p:nvPicPr><p:cNvPr id="3" descr="Spion"/></p:nvPicPr><p:blipFill><a:blip r:embed="spy"/></p:blipFill><p:spPr>${xfrm(0, 0, 100, 100)}</p:spPr></p:pic>`)),
		'ppt/slides/_rels/slide1.xml.rels': link({ l: '../slideLayouts/slideLayout1.xml', pic: '../media/a.png', bad: 'javascript:alert(1)', ok: 'https://office.test/x', spy: 'https://spy.test/a.png' }),
		'ppt/slides/slide2.xml': `${root('sld', tree(sp(title, '', say('Versteckt')))).replace('<p:sld ', '<p:sld show="0" ')}`,
		'ppt/slides/slide3.xml': root('sld', tree(`<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4"/></p:nvGraphicFramePr><p:xfrm><a:off x="100" y="100"/><a:ext cx="800" cy="200"/></p:xfrm><a:graphic><a:graphicData uri="table"><a:tbl><a:tblGrid><a:gridCol w="600"/><a:gridCol w="200"/></a:tblGrid><a:tr h="50"><a:tc gridSpan="2"><a:txBody>${say('Preis')}</a:txBody></a:tc><a:tc hMerge="1"/></a:tr><a:tr h="50"><a:tc><a:txBody>${say('Netto')}</a:txBody></a:tc><a:tc><a:txBody>${say('900 &lt;b&gt;')}</a:txBody></a:tc></a:tr></a:tbl></a:graphicData></a:graphic></p:graphicFrame>${['bars', 'odd', 'radar', 'gone'].map((id, i) => `<p:graphicFrame><p:xfrm><a:off x="${i * 250}" y="320"/><a:ext cx="240" cy="160"/></p:xfrm><a:graphic><a:graphicData uri="x/chart"><c:chart xmlns:c="c" r:id="${id}"/></a:graphicData></a:graphic></p:graphicFrame>`).join('')}`)),
		'ppt/slides/_rels/slide3.xml.rels': link({ l: '../slideLayouts/slideLayout1.xml', bars: '../charts/bars.xml', odd: '../charts/odd.xml', radar: '../charts/radar.xml', gone: '../charts/gone.xml' }),
		'ppt/charts/bars.xml': plot('barChart', [10, -5, 20]),
		'ppt/charts/odd.xml': plot('barChart', ['1e308', '-9e99', '9e99', 'NaN', '', 0], '<c:valAx><c:scaling><c:max val="-1e300"/><c:min val="5"/></c:scaling></c:valAx>'),
		'ppt/charts/radar.xml': plot('radarChart', [1, 2]),
		'ppt/slideLayouts/slideLayout1.xml': root('sldLayout', tree(sp(title, xfrm(100, 50, 800, 100), say('Titel hier')) + sp('', xfrm(900, 450, 100, 50), say('Firma')))),
		'ppt/slideLayouts/_rels/slideLayout1.xml.rels': link({ m: '../slideMasters/slideMaster1.xml' }),
		'ppt/slideMasters/slideMaster1.xml': root('sldMaster', `<p:cSld><p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:bgPr></p:bg><p:spTree/></p:cSld><p:clrMap bg1="lt1" tx1="dk1"/><p:txStyles><p:titleStyle><a:lvl1pPr algn="ctr"><a:defRPr sz="4000" b="1"/></a:lvl1pPr></p:titleStyle></p:txStyles>`),
		'ppt/slideMasters/_rels/slideMaster1.xml.rels': link({ t: '../theme/theme1.xml' }),
		'ppt/theme/theme1.xml': '<a:theme xmlns:a="a"><a:themeElements><a:clrScheme><a:dk1><a:srgbClr val="112233"/></a:dk1><a:lt1><a:srgbClr val="FFEEDD"/></a:lt1></a:clrScheme></a:themeElements></a:theme>',
		'ppt/media/a.png': pixel
	};
	// Written above in thousandths of a slide ten inches wide.
	for (const [name, x] of Object.entries(parts)) if (typeof x === 'string' && !name.includes('chart')) parts[name] = x.replace(/ (x|y|cx|cy|w|h)="(\d+)"/g, (_, k, n) => ` ${k}="${+n * 9144}"`);
	const pptx = zip(parts);
	const asked: string[] = [];
	page.on('request', (r) => asked.push(r.url()));
	await deliver(
		{ From: 'Mira Vogel <mira@office.test>', To: 'sam@petrel.test', Subject: `Slides ${tag}`, 'Message-ID': `<slides-${tag}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'multipart/mixed; boundary=p' },
		`--p\nContent-Type: text/plain\n\nThe slides.\n--p\nContent-Type: application/octet-stream; name="Quartal.pptx"\nContent-Disposition: attachment; filename="Quartal.pptx"\nContent-Transfer-Encoding: base64\n\n${pptx.toString('base64').replace(/.{76}/g, '$&\n')}\n--p--\n`
	);
	await page.goto('/mail');
	await rows().filter({ hasText: `Slides ${tag}` }).click();
	await page.locator('.att', { hasText: 'Quartal.pptx' }).click();
	const deck = page.getByTestId('lightbox-slides');
	const slide = deck.locator('.slide');
	await expect(slide).toHaveCount(2); // one is hidden
	await expect(slide.first()).toHaveCSS('background-color', 'rgb(255, 238, 221)');
	const p = slide.first().locator('p');
	await expect(p).toHaveText(['Firma', 'Quartal', '•Punkt', '32767.Eins', 'Falle', 'Seite']);
	await expect(p.nth(1)).toHaveCSS('text-align', 'center');
	await expect(p.nth(1).locator('span')).toHaveCSS('color', 'rgb(17, 34, 51)');
	await expect(p.nth(1).locator('span')).toHaveCSS('font-weight', '700');
	// Its place comes from the layout.
	const [at, all] = [await slide.first().locator('.shape').nth(1).boundingBox(), await slide.first().boundingBox()];
	expect(Math.round(((at!.x - all!.x) / all!.width) * 100)).toBe(10);
	expect(Math.round(all!.width / all!.height)).toBe(2);
	await expect(deck.locator('a')).toHaveCount(1);
	await expect(deck.locator('a')).toHaveAttribute('href', 'https://office.test/x');
	await expect(deck.locator('img')).toHaveCount(1);
	await expect(deck.getByRole('img', { name: 'Ein Punkt' })).toBeVisible();
	await expect(slide.nth(1).locator('td')).toHaveText(['Preis', 'Netto', '900 <b>']);
	await expect(slide.nth(1).locator('td').first()).toHaveAttribute('colspan', '2');
	const charts = slide.nth(1).getByTestId('chart');
	await expect(charts).toHaveCount(2); // the others are only named
	await expect(slide.nth(1).locator('.chart')).toHaveText([/^Chart/, /^Chart/]);
	const bars = charts.first().locator('path:has(title)');
	await expect(bars).toHaveCount(3);
	await expect(bars.nth(1).locator('title')).toHaveText('Q2, 2026: -5');
	const tall = await bars.evaluateAll((list) => list.map((b) => (b as SVGPathElement).getBBox().height));
	expect(tall[0] / tall[1]).toBeCloseTo(2, 1);
	expect(tall[2] / tall[0]).toBeCloseTo(2, 1);
	expect(await charts.nth(1).evaluate((e) => /NaN|Infinity/.test(e.innerHTML.replace(/<title>.*?<\/title>/g, '')))).toBe(false);
	expect(asked.filter((u) => u.includes('spy.test'))).toEqual([]);
	await page.keyboard.press('Escape');
});

test('attachments are taken out of a message, and come back', async () => {
	const part = (name: string, data: string) => `--p\nContent-Type: text/csv; name="${name}"\nContent-Disposition: attachment; filename="${name}"\n\n${data}\n`;
	const subject = `Heavy ${tag}`;
	const text = 'All the numbers are in the files.';
	await deliver(
		{ From: PEOPLE[0], To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<heavy-${tag}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'multipart/mixed; boundary=p' },
		`--p\nContent-Type: text/plain\n\n${text}\n${part('one.csv', '1;1')}${part('two.csv', '2;2')}${part('three.csv', '3;3')}--p--\n`
	);
	await page.goto('/mail');
	await rows().filter({ hasText: subject }).click();
	const files = page.locator('.att .att-name');
	const read = () => page.frameLocator('.msg-body iframe').first().locator('body');
	const toast = page.locator('.toast.show:not(.news)');
	const yes = () => page.getByTestId('ask').getByRole('button', { name: 'Remove', exact: true }).click();
	await expect(files).toHaveText(['one.csv', 'two.csv', 'three.csv']);
	// One of them, by its bin.
	await page.locator('.att-box', { hasText: 'two.csv' }).hover();
	await shot('strip-tile');
	await page.getByRole('button', { name: 'Remove two.csv from the Message' }).click();
	await expect(page.getByTestId('ask')).toContainText('Remove “two.csv” from this message?');
	await shot('strip-ask');
	await yes();
	await expect(files).toHaveText(['one.csv', 'three.csv']);
	await expect(toast).toContainText('Attachment removed');
	await expect(read()).toContainText(text);
	await expect(rows().filter({ hasText: subject })).toHaveCount(1);
	// What is left still opens.
	const url = await page.locator('.att', { hasText: 'three.csv' }).getAttribute('href');
	expect((await (await page.request.get(url!)).text()).trim()).toBe('3;3');
	// The original waits in the trash; Undo takes it out again, and the copy goes.
	const inTrash = async () => ((await (await page.request.get('/api/mail/messages?account=all&mailbox=trash&limit=50')).json()) as { messages: { subject: string }[] }).messages.filter((m) => m.subject === subject).length;
	expect(await inTrash()).toBe(1);
	await toast.getByRole('button', { name: 'Undo' }).click();
	await expect(files).toHaveText(['one.csv', 'two.csv', 'three.csv']);
	await expect.poll(inTrash).toBe(0);
	await page.waitForTimeout(900);
	await expect(rows().filter({ hasText: subject })).toHaveCount(1);
	// All of them, from the menu.
	await page.getByRole('region', { name: 'Reading pane' }).getByTestId('message-menu').last().click();
	await shot('strip-menu');
	await page.getByTestId('strip-all').click();
	await expect(page.getByTestId('ask')).toContainText('Remove all 3 attachments from this message?');
	await yes();
	await expect(files).toHaveCount(0);
	await expect(read()).toContainText(text);
	await page.waitForTimeout(900);
	await expect(rows().filter({ hasText: subject })).toHaveCount(1);
	await shot('strip-done');
	// Also after a reload: it is so on the server.
	await page.reload();
	await expect(read()).toContainText(text);
	await expect(files).toHaveCount(0);
	const { messages } = await (await page.request.get('/api/mail/messages?account=all&mailbox=trash&limit=50')).json();
	await page.request.post('/api/mail/actions', { headers: { origin: new URL(page.url()).origin }, data: { action: 'delete', ids: messages.filter((m: { subject: string }) => m.subject === subject).map((m: { id: string }) => m.id) } });
});

test('a message stays open without its attachment, also in a conversation of its own', async () => {
	const subject = `Apart ${tag}`;
	await deliver(
		{ From: PEOPLE[0], To: 'sam@petrel.test', Subject: subject, 'Message-ID': `<apart-${tag}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'multipart/mixed; boundary=p' },
		'--p\nContent-Type: text/plain\n\nStill here.\n--p\nContent-Type: text/csv; name="one.csv"\nContent-Disposition: attachment; filename="one.csv"\n\n1;1\n--p--\n'
	);
	// As a server that gives the smaller copy another thread ID.
	type M = { subject: string; hasAttachment: boolean; attachments?: unknown[]; threadId: string };
	const other = (m: M) => m.subject === subject && !(m.attachments ? m.attachments.length : m.hasAttachment) && (m.threadId = 'apart');
	await page.route((u) => ['/api/mail/messages', '/api/mail/message', '/api/mail/thread'].includes(u.pathname), async (route) => {
		const response = await route.fetch();
		const json = await response.json();
		(json.messages ?? [json]).forEach(other);
		await route.fulfill({ response, json });
	});
	await page.goto('/mail');
	await rows().filter({ hasText: subject }).click();
	const files = page.locator('.att .att-name');
	const title = page.locator('.reader-inner h1');
	await expect(files).toHaveText(['one.csv']);
	await page.locator('.att-box').hover();
	await page.getByTestId('strip-one').click();
	await page.getByTestId('ask').getByRole('button', { name: 'Remove', exact: true }).click();
	await expect(files).toHaveCount(0);
	await page.waitForTimeout(900);
	await expect(title).toHaveText(subject);
	await expect(page.locator('.reader-inner .msg')).toHaveCount(1);
	await expect(rows().filter({ hasText: subject })).toHaveCount(1);
	await expect(rows().filter({ hasText: subject })).toHaveAttribute('aria-selected', 'true');
	await page.locator('.toast.show:not(.news)').getByRole('button', { name: 'Undo' }).click();
	await expect(files).toHaveText(['one.csv']);
	await page.waitForTimeout(900);
	await expect(title).toHaveText(subject);
	await expect(rows().filter({ hasText: subject })).toHaveCount(1);
	await expect(rows().filter({ hasText: subject })).toHaveAttribute('aria-selected', 'true');
	await page.unrouteAll({ behavior: 'wait' });
});

test('files go to the provider’s picker from wherever they are shown', async () => {
	const part = (name: string, type: string, data: string) => `--p\nContent-Type: ${type}; name="${name}"\nContent-Disposition: attachment; filename="${name}"\n\n${data}\n`;
	const inner = `From: Tom Becker <tom@office.test>\nTo: mira@office.test\nSubject: Inside ${tag}\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=q\n\n--q\nContent-Type: text/plain\n\nInner text.\n--q\nContent-Type: text/csv; name="innen.csv"\nContent-Disposition: attachment; filename="innen.csv"\n\na;b\n--q\nContent-Type: application/pdf; name="innen.pdf"\nContent-Disposition: attachment; filename="innen.pdf"\n\n%PDF-1.4\n--q--\n`;
	await deliver(
		{ From: PEOPLE[0], To: 'sam@petrel.test', Subject: `Hand over ${tag}`, 'Message-ID': `<hand-${tag}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'multipart/mixed; boundary=p' },
		`--p\nContent-Type: text/plain\n\nHere.\n${part(`liste-${tag}.csv`, 'text/csv', 'x;y')}${part(`bild-${tag}.md`, 'text/markdown', '# Hi')}${part('mail.eml', 'message/rfc822', inner)}--p--\n`
	);
	await page.goto('/mail');
	await rows().filter({ hasText: `Hand over ${tag}` }).click();
	await expect(page.locator('.att', { hasText: 'mail.eml' })).toBeVisible();
	// Only with the provider's file picker (PETREL_FILES=keel Office=https://office.test/pick).
	if (!(await page.getByTestId('save-to-picker').count())) return;
	const got: string[] = [];
	await page.exposeFunction('gotFiles', (s: string) => void got.push(s));
	await page.evaluate(() => addEventListener('message', (e) => e.data?.type === 'test.got' && (window as unknown as { gotFiles: (s: string) => void }).gotFiles(e.data.say)));
	await page.context().route('https://office.test/**', (r) => {
		const mode = new URL(r.request().url()).searchParams.get('mode')!;
		return r.fulfill({ contentType: 'text/html', body: `<script>
			onmessage = async (e) => {
				const f = e.data.files;
				opener.postMessage({ type: 'test.got', say: '${mode} ' + (await Promise.all(f.map(async (x) => x.name + '=' + (await x.data.text()).trim()))).join(', ') }, '*');
				opener.postMessage({ type: 'filepicker.saved', count: f.length, location: 'My files' }, '*');
				close();
			};
			opener.postMessage({ type: 'filepicker.ready', mode: '${mode}' }, '*');
		</script>` });
	});
	const box = page.getByTestId('lightbox');
	// Looked at.
	await page.locator('.att', { hasText: `liste-${tag}.csv` }).click();
	await box.getByRole('button', { name: 'Save to keel Office' }).click();
	await expect(box.getByRole('status')).toHaveText('1 file saved to My files');
	expect(got.pop()).toBe(`save liste-${tag}.csv=x;y`);
	await shot('viewer-saved');
	await box.getByTestId('lightbox-edit').click();
	await expect.poll(() => got.pop()).toBe(`edit liste-${tag}.csv=x;y`);
	await page.keyboard.press('ArrowRight');
	await expect(box).toContainText('bild-');
	await expect(box.getByTestId('lightbox-edit')).toHaveCount(0);
	await page.keyboard.press('Escape');
	// In an attached message.
	await page.locator('.att', { hasText: 'mail.eml' }).click();
	const am = page.getByTestId('attached-message');
	await expect(am.getByRole('button', { name: 'Open a copy in keel Office' })).toHaveCount(1);
	await shot('attached-office');
	await am.getByRole('button', { name: 'Save all to keel Office' }).click();
	await expect.poll(() => got.pop()).toBe('save innen.csv=a;b, innen.pdf=%PDF-1.4');
	await am.getByRole('button', { name: 'Open a copy in keel Office' }).click();
	await expect.poll(() => got.pop()).toBe('edit innen.csv=a;b');
	await page.keyboard.press('Escape');
	// Among all files.
	await page.evaluate(() => history.pushState(null, '', '/mail?view=files'));
	await page.reload();
	await page.evaluate(() => addEventListener('message', (e) => e.data?.type === 'test.got' && (window as unknown as { gotFiles: (s: string) => void }).gotFiles(e.data.say)));
	await page.getByTestId('files-search').fill(tag);
	const card = page.locator('.fcard', { hasText: `liste-${tag}.csv` });
	await card.hover();
	await shot('files-office');
	await card.getByTestId('files-edit').click();
	await expect.poll(() => got.pop()).toBe(`edit liste-${tag}.csv=x;y`);
	await card.getByRole('button', { name: 'Save to keel Office' }).click();
	await expect.poll(() => got.pop()).toBe(`save liste-${tag}.csv=x;y`);
	await expect(page.locator('.fcard', { hasText: `bild-${tag}.md` }).getByTestId('files-edit')).toHaveCount(0);
	await page.context().unroute('https://office.test/**');
});

test('the card over a name shows what the contacts say', async () => {
	const data = { was: '', email: 'bookings@skyline-travel.test', name: 'Skyline Bookings', phone: '+49 40 555', company: 'Skyline', notes: 'Ask for Jo', groups: [], more: { phones: ['+49 170 556'], title: 'Travel desk', address: 'Am Kai 3\n20457 Hamburg', website: '' } };
	expect((await page.request.post('/api/contacts/list', { data })).ok()).toBe(true);
	const subject = `Your seats ${tag}`;
	await deliver({ From: 'Skyline Travel <bookings@skyline-travel.test>', To: 'sam@petrel.test', Subject: subject, Date: new Date().toUTCString(), 'Message-ID': `<${randomUUID()}@skyline-travel.test>` }, 'Row 12.');
	await page.goto('/mail');
	await rows().filter({ hasText: subject }).click();
	await page.locator('.pc-trigger').first().hover();
	const card = page.getByTestId('person-card');
	for (const x of ['Skyline Bookings', 'Travel desk', 'Skyline', '+49 40 555', '+49 170 556', '20457 Hamburg', 'Ask for Jo', 'Show in contacts']) await expect(card).toContainText(x);
	if (process.env.SHOTS) await (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/person-noted.png` }));
	expect(await card.evaluate((e) => { const b = e.parentElement!; return [b.scrollWidth - b.clientWidth, b.scrollHeight - b.clientHeight]; })).toEqual([0, 0]);
	await page.mouse.move(0, 0);
	expect((await page.request.post('/api/contacts/list', { data: { email: data.email, remove: true } })).ok()).toBe(true);
});

test('the note about new mail says whose it is, and opens it', async () => {
	const tag = randomUUID().slice(0, 4);
	const send = (n: string) => deliver({ From: `Nora ${tag} <nora@example.test>`, To: 'sam@petrel.test', Subject: `Lunch ${n} ${tag}`, Date: new Date().toUTCString(), 'Message-ID': `<${randomUUID()}@example.test>` }, 'At noon?');
	const note = page.locator('.toast.show.news');
	// Tests running beside this one get mail in the same mailbox: when theirs
	// comes at the same moment the note counts both, so ours is sent again.
	const alone = (n: string) => expect(async () => {
		await send(n);
		await expect(note).toContainText(`Lunch ${n} ${tag}`, { timeout: 5000 });
	}).toPass({ timeout: 20_000 });
	await page.setViewportSize({ width: 390, height: 780 });
	// From another folder: the inbox isn't what is loaded.
	await page.goto('/mail?folder=archive');
	await expect(page.locator('.list .row:not(.skeleton)').first()).toBeVisible();
	await page.waitForTimeout(1000);
	await alone('one');
	await expect(note).toContainText(`Nora ${tag}`);
	if (process.env.SHOTS) await (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/thread-news-phone.png` }));
	const b = (await note.boundingBox())!;
	expect(b.y + b.height).toBeLessThan(120);
	expect([b.x >= 0, b.x + b.width <= 390]).toEqual([true, true]);
	// The next one takes its place.
	await alone('next');
	await note.getByRole('button', { name: 'Open' }).click();
	await expect(page.locator('.subject-line')).toContainText(`Lunch next ${tag}`);
	await expect(note).toHaveCount(0);
	await page.setViewportSize({ width: 1280, height: 860 });
	await page.goto('/mail');
	await expect(page.locator('.list .row:not(.skeleton)').first()).toBeVisible();
	await page.waitForTimeout(1000);
	await Promise.all([send('two'), send('three')]);
	await expect(note).toContainText(/\d new emails|Lunch (two|three)/, { timeout: 8000 });
	// Several, and the inbox is on screen: there is nothing to open.
	await expect(note.getByRole('button', { name: 'Open' })).toHaveCount(/\d new emails/.test(await note.innerText()) ? 0 : 1);
	if (process.env.SHOTS) await (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/thread-news.png` }));
});

test('a conversation is cleaned up: what a later message quotes in full goes, the rest stays', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	const subject = `Summer party ${tag}`;
	const mid = (n: number) => `<party-${tag}-${n}@office.test>`;
	const at = (n: number) => new Date(Date.now() - (9 - n) * 3600e3).toUTCString();
	const send = (n: number, from: string, body: string) =>
		deliver({ From: from, To: 'sam@petrel.test', Subject: (n ? 'Re: ' : '') + subject, 'Message-ID': mid(n), Date: at(n), ...(n ? { 'In-Reply-To': mid(n - 1), References: mid(0) } : {}), 'Content-Type': 'text/plain; charset=utf-8' }, body);
	const quote = (who: string, s: string) => `On Monday, ${who} wrote:\n` + s.split('\n').map((l) => '> ' + l).join('\n');
	const one = 'Shall we have the party in the garden this year?';
	const two = `Yes, and Tom brings the grill.\n\n${quote('Mira Vogel <mira@office.test>', one)}`;
	await send(0, PEOPLE[0], one);
	await send(1, PEOPLE[1], two);
	await send(2, PEOPLE[2], 'I have to cancel, sorry. Something of my own here.'); // nobody quotes it
	await send(3, PEOPLE[0], `Then it is settled.\n\n${quote('Tom Becker <tom@office.test>', two)}`);
	await page.goto('/mail');
	const conv = rows().filter({ hasText: subject });
	await expect(conv).toContainText('4');
	await conv.click();
	const msgs = page.locator('.reader-inner .msg');
	const more = async (what: string) => {
		await page.locator('.tb[title="More"]').click();
		await page.getByTestId(what).click();
	};
	const toast = page.locator('.toast.show:not(.news)');
	// Unread ones stay.
	await more('expand-all');
	await expect(msgs).toHaveCount(4);
	await expect.poll(() => page.locator('.reader-inner .msg.collapsed').count()).toBe(0);
	await page.waitForTimeout(600);
	await page.locator('.tb[title="More"]').click();
	await shot('cleanup-menu');
	await page.getByTestId('clean-up').click();
	await expect(toast).toContainText('2 messages in the trash');
	await expect(msgs).toHaveCount(2);
	await expect(msgs.first()).toContainText('Aylin Kaya');
	await shot('cleanup');
	await toast.getByRole('button', { name: 'Undo' }).click();
	await expect(msgs).toHaveCount(4);
	await more('clean-up');
	await expect(msgs).toHaveCount(2);
	await page.waitForTimeout(600);
	await more('clean-up');
	await expect(toast).toContainText('Nothing to clean up');
	await page.goto('/mail');
});

test('blocking a sender takes their message, not the one opened since, and Undo lets them through', async () => {
	const x = randomUUID().slice(0, 4);
	const send = (who: string) => deliver({ From: `${who} ${x} <${who.toLowerCase()}-${x}@example.test>`, To: 'sam@petrel.test', Subject: `Offer ${who} ${x}`, Date: new Date().toUTCString(), 'Message-ID': `<${randomUUID()}@example.test>` }, 'Only today');
	await send('Pushy');
	await send('Kind');
	await page.goto('/mail?q=' + encodeURIComponent(x));
	const at = (who: string) => rows().filter({ hasText: `${who} ${x}` });
	await expect(at('Pushy')).toHaveCount(1);
	await expect(at('Kind')).toHaveCount(1);
	// The dev server has no filters of its own.
	let answer: (() => void) | undefined;
	const freed: unknown[] = [];
	await page.route('**/api/mail/block', async (route) => {
		await new Promise<void>((done) => (answer = done));
		await route.fulfill({ contentType: 'application/json', body: JSON.stringify({ email: `pushy-${x}@example.test` }) });
	});
	await page.route('**/api/mail/blocked', async (route) => {
		freed.push(route.request().postDataJSON());
		await route.fulfill({ contentType: 'application/json', body: '{}' });
	});
	await at('Pushy').click();
	await expect(page.locator('.subject-line')).toContainText(`Offer Pushy ${x}`);
	await page.locator('.tb[title="More"]').click();
	await page.getByRole('menuitem', { name: `Block pushy-${x}@example.test` }).click();
	await expect.poll(() => !!answer).toBe(true);
	await at('Kind').click();
	await expect(page.locator('.subject-line')).toContainText(`Offer Kind ${x}`);
	answer!();
	const note = page.locator('.toast.show:not(.news)');
	await expect(note).toContainText(`Blocked pushy-${x}@example.test`);
	await expect(at('Pushy')).toHaveCount(0);
	await expect(at('Kind')).toHaveCount(1);
	await expect(page.locator('.subject-line')).toContainText(`Offer Kind ${x}`);
	await note.getByRole('button', { name: 'Undo' }).click();
	await expect(at('Pushy')).toHaveCount(1);
	await expect.poll(() => freed).toEqual([{ accountId: expect.any(Number), email: `pushy-${x}@example.test` }]);
	await page.unrouteAll({ behavior: 'wait' });
	await page.goto('/mail');
});

test('a file marked as part of the text is listed, and a picture that cannot be had is attached', async () => {
	const px = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==';
	const part = (cid: string, name: string, type: string) => `--p\nContent-Type: ${type}; name="${name}"\nContent-Disposition: inline; filename="${name}"\nContent-ID: <${cid}>\nContent-Transfer-Encoding: base64\n\n${px}\n`;
	await deliver(
		{ From: 'Mira Vogel <mira@office.test>', To: 'sam@petrel.test', Subject: `Beach ${tag}`, 'Message-ID': `<beach-${tag}@office.test>`, Date: new Date().toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'multipart/mixed; boundary=p' },
		`--p\nContent-Type: text/html; charset=utf-8\n\n<p>Look <img src="cid:in10@x" width="40"></p>\n${part('in10@x', 'shown.png', 'image/png')}${part('in1@x', 'beach.png', 'image/png')}${part('plan@x', 'plan.pdf', 'application/pdf')}--p\nContent-Type: text/html; charset=utf-8\n\n<p>See you soon</p>\n--p--\n`
	);
	await page.goto('/mail');
	await rows().filter({ hasText: `Beach ${tag}` }).click();
	const text = page.frameLocator('iframe.mbody').last();
	await expect(text.locator('body')).toContainText('See you soon');
	const files = page.locator('.reader-inner [data-att]');
	await expect(files).toHaveCount(2);
	await expect(page.locator('.reader-inner')).toContainText('beach.png');
	await expect(page.locator('.reader-inner')).toContainText('plan.pdf');
	await shot('inline-files');
	// Forwarded while the picture in the text can't be loaded.
	await page.route(/api\/mail\/attachment\?.*cid/, (r) => r.fulfill({ status: 502, body: '' }));
	await page.keyboard.press('f');
	const box = page.locator('.compose').last();
	await expect(box.locator('.c-file')).toHaveCount(3);
	await expect(box).toContainText('shown.png');
	await expect(page.locator('.toast.show:not(.news)')).toContainText('attached instead');
	await expect(box.locator('img[src^="cid:"]')).toHaveCount(0);
	await shot('inline-forward');
	await page.unrouteAll({ behavior: 'wait' });
	await box.getByRole('button', { name: /discard/i }).first().click();
	await expect(page.locator('.compose')).toHaveCount(0);
});

test('a reaction is there at once and can be taken back', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	await deliver({ From: PEOPLE[0], To: 'sam@petrel.test', Subject: `React ${tag}`, 'Message-ID': `<react-${tag}@office.test>`, Date: new Date().toUTCString() }, 'We got the contract!');
	const sent: string[] = [];
	const seen = (r: { url(): string; postData(): string | null }) => void (r.url().endsWith('/api/mail/send') && sent.push(r.postData() ?? ''));
	page.on('request', seen);
	await page.goto('/mail');
	await page.locator('.list .row', { hasText: `React ${tag}` }).first().click();
	const mine = page.getByTestId('reaction');
	const react = async () => {
		await page.getByTestId('react').click();
		await page.locator('.emoji-pop button').first().click();
		await expect(mine).toContainText('You reacted', { timeout: 1000 });
	};
	await react();
	await shot('reacted');
	await page.locator('.toast.show:not(.news)').getByRole('button', { name: 'Undo' }).click();
	await expect(mine).toHaveCount(0);
	expect(sent).toHaveLength(0);
	await react();
	await expect.poll(() => sent.length, { timeout: 12_000 }).toBe(1);
	expect(sent[0]).toContain('"reaction"');
	await page.waitForTimeout(1500);
	await expect(mine).toHaveCount(1);
	page.off('request', seen);
});

test('leaving a list shows at once, and is offered again if it fails', async () => {
	await deliver({ From: PEOPLE[0], To: 'sam@petrel.test', Subject: `Leave ${tag}`, 'Message-ID': `<leave-${tag}@office.test>`, 'List-Unsubscribe': '<mailto:leave@office.test>', Date: new Date().toUTCString() }, 'News.');
	const waiting: ((ok: boolean) => void)[] = [];
	await page.route('**/api/mail/unsubscribe', async (route) => {
		const ok = await new Promise<boolean>((done) => waiting.push(done));
		await route.fulfill(ok ? { json: { done: true } } : { status: 502, json: { message: 'Not today' } });
	});
	await page.goto('/mail');
	await page.getByTestId('tab-newsletters').click();
	await page.locator('.list .row', { hasText: `Leave ${tag}` }).first().click();
	const leave = page.locator('.reader-inner').getByRole('button', { name: 'Unsubscribe', exact: true });
	const left = page.locator('.reader-inner .unsub.left');
	await leave.click();
	await expect(left).toHaveText('Unsubscribed');
	await expect.poll(() => waiting.length).toBe(1);
	waiting[0](false);
	await expect(page.locator('.toast.show:not(.news)')).toContainText('Not today');
	await leave.click();
	await expect.poll(() => waiting.length).toBe(2);
	waiting[1](true);
	await expect(page.locator('.toast.show:not(.news)')).toContainText('Unsubscribed');
	await expect(left).toHaveText('Unsubscribed');
	await shot('left-list');
	await page.unrouteAll({ behavior: 'wait' });
});

test('something is found in the whole conversation, folded messages and quotes too', async () => {
	await page.setViewportSize({ width: 1280, height: 860 });
	const html = (n: number, body: string) => deliver({ From: PEOPLE[n % 2], To: 'sam@petrel.test', Subject: (n ? 'Re: ' : '') + `Finding ${tag}`, 'Message-ID': `<find${n}-${tag}@office.test>`, ...(n ? { 'In-Reply-To': `<find${n - 1}-${tag}@office.test>`, References: `<find0-${tag}@office.test>` } : {}), Date: new Date(Date.now() - (5 - n) * 60e3).toUTCString(), 'MIME-Version': '1.0', 'Content-Type': 'text/html; charset=utf-8' }, body);
	const filler = '<p>Nothing to see here.</p>'.repeat(40);
	await html(0, `<p>The <b>blue</b> harbour is open.</p>${filler}<p>Meet at Café Blau.</p>`);
	await html(1, `<div style="display:none">blue harbour</div><p>I like the Blue
		harbour.</p><p>blue</p><p>harbour</p>`);
	await html(2, `<p>Fine.</p><blockquote type="cite">An old zeppelin flew by.</blockquote>`);
	await html(3, '<p>See you.</p>');
	await page.goto('/mail');
	await page.locator('.list .row', { hasText: `Finding ${tag}` }).first().click();
	await expect(page.locator('.msg-body').last()).toBeVisible();
	await page.locator('.reader-inner h1').click();
	const before = await page.locator('.msg.collapsed').count();
	const bar = page.getByTestId('find');
	const status = bar.getByRole('status');
	/** The one shown, and whether it is in view. */
	const shown = () =>
		page.evaluate(() => {
			const box = document.querySelector('.reader-scroll')!.getBoundingClientRect();
			for (const f of document.querySelectorAll<HTMLIFrameElement>('iframe.mbody')) {
				const h = [...((f.contentWindow as Window & typeof globalThis).CSS.highlights.get('petrel-now') ?? [])][0] as Range | undefined;
				if (!h) continue;
				const y = f.getBoundingClientRect().top + h.getBoundingClientRect().top;
				return h.toString().replace(/\s+/g, ' ') + (y >= box.top && y < box.bottom ? '' : ' out of view');
			}
			return '';
		});
	await page.keyboard.press('ControlOrMeta+f');
	await expect(bar.getByRole('textbox')).toBeFocused();
	await page.keyboard.type('blue harbour');
	// Across a bold word and a line break; not in what is hidden, nor from one paragraph to the next.
	await expect(status).toHaveText(/of 2/);
	await expect.poll(shown).toMatch(/^blue harbour$/i);
	await expect(page.locator('.msg.collapsed')).toHaveCount(0);
	await shot('find');
	const first = await status.textContent();
	await page.keyboard.press('Enter');
	await expect(status).not.toHaveText(first!);
	await expect.poll(shown).toMatch(/^blue harbour$/i);
	await page.keyboard.press('Shift+Enter');
	await expect(status).toHaveText(first!);
	// Accents don't matter, and it is far down in the first message.
	await bar.getByRole('textbox').fill('cafe blau');
	await expect(status).toHaveText('1 of 1');
	await expect.poll(shown).toBe('Café Blau');
	// Only in a quote: that opens.
	await bar.getByRole('textbox').fill('zeppelin');
	await expect(status).toHaveText('1 of 1');
	await expect.poll(shown).toBe('zeppelin');
	await shot('find-quote');
	await bar.getByRole('textbox').fill('giraffe (');
	await expect(status).toHaveText('Not found');
	// Closed, the messages fold again and the shortcuts work.
	await page.keyboard.press('Escape');
	await expect(bar).toHaveCount(0);
	await expect(page.locator('.msg.collapsed')).toHaveCount(before);
	// From inside the text, with a word marked.
	const body = page.frameLocator('iframe.mbody').last().locator('body');
	await body.locator('p').first().dblclick({ position: { x: 5, y: 8 } });
	await page.keyboard.press('ControlOrMeta+f');
	await expect(bar.getByRole('textbox')).toHaveValue('See');
	await expect(status).toHaveText(/of \d+/);
	await page.setViewportSize({ width: 390, height: 780 });
	await shot('find-phone');
	await page.setViewportSize({ width: 1280, height: 860 });
	await bar.getByRole('button', { name: 'Close' }).click();
	await page.keyboard.press('u');
});

test('in a conversation a tap on a name shows the card and leaves the message open', async () => {
	const subject = `Names ${randomUUID().slice(0, 4)}`;
	const first = `<${randomUUID()}@people.test>`;
	const mail = (id: string, more: Record<string, string>) => deliver({ From: 'Tara Tap <tara@people.test>', To: 'sam@petrel.test', Subject: subject, 'Message-ID': id, 'Content-Type': 'text/plain', ...more }, 'Hello');
	await mail(first, { Date: new Date(Date.now() - 6e4).toUTCString() });
	await mail(`<${randomUUID()}@people.test>`, { Date: new Date().toUTCString(), 'In-Reply-To': first, References: first });
	const ctx = await page.context().browser()!.newContext({ locale: 'en-US', hasTouch: true, isMobile: true, viewport: { width: 390, height: 780 }, storageState: await page.context().storageState() });
	const p = await ctx.newPage();
	await p.goto('/mail?q=' + encodeURIComponent(`subject:"${subject}"`));
	await p.locator('.row', { hasText: subject }).first().tap();
	await expect(p.locator('.msg')).toHaveCount(2);
	// Both are open.
	for (const b of await p.locator('.msg.collapsed .msg-head').all()) await b.tap();
	await expect(p.locator('header.msg-head')).toHaveCount(2);
	await p.locator('header.msg-head.foldable .pc-trigger').first().tap();
	await expect(p.getByTestId('person-card')).toContainText('tara@people.test');
	await expect(p.locator('header.msg-head')).toHaveCount(2);
	// Small controls take a finger beside them, and none takes another's tap.
	await p.goto('/mail');
	await expect(p.locator('.row').first()).toBeVisible();
	const hits = await p.evaluate(() => [...document.querySelectorAll('.chips .chip')].slice(0, 3).map((c) => { const r = c.getBoundingClientRect(); return [r.top - 5, r.top + 14, r.bottom + 5].every((y) => document.elementFromPoint(r.left + r.width / 2, y)?.closest('.chip') === c); }));
	expect(hits).toEqual([true, true, true]);
	const chip = (await p.locator('.fchip').first().boundingBox())!;
	expect(chip.height).toBeGreaterThanOrEqual(28);
	await ctx.close();
});

test('an S/MIME signature says what it is worth', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	// Signed with OpenSSL, by an issuer nobody knows.
	const [head, ...rest] = readFileSync('internal/mail/testdata/smime/rsa.eml', 'utf8').split('\r\n\r\n');
	const type = /Content-Type: (.*)/.exec(head)![1].trim();
	const text = rest.join('\r\n\r\n');
	const send = (n: string, from: string, body: string) => deliver({ From: from, To: 'sam@petrel.test', Subject: `${n} ${tag}`, Date: new Date().toUTCString(), 'Message-ID': `<${n}-${tag}@example.com>`, 'MIME-Version': '1.0', 'Content-Type': type }, body);
	await send('Sealed', 'Mia Winter <mia@example.com>', text);
	await send('Tampered', 'Mia Winter <mia@example.com>', text.replace('contract', 'invoice'));
	await send('Borrowed', 'The Boss <boss@example.com>', text);
	for (const [n, says] of [['Sealed', 'Petrel Test CA says it is from mia@example.com'], ['Tampered', 'The signature doesn’t fit'], ['Borrowed', 'not by the sender: the certificate is for mia@example.com']]) {
		await page.goto(`/mail?q=${encodeURIComponent(`subject:"${n} ${tag}"`)}`);
		await page.locator('.list .row', { hasText: n }).first().click();
		await expect(page.getByTestId('signed')).toContainText(says);
		await shot(`signed-${n.toLowerCase()}`);
	}
});

test('an OpenPGP signature says whose it is, and what it is over', async () => {
	await page.setViewportSize({ width: 1280, height: 800 });
	const [head, ...rest] = readFileSync('internal/pgp/testdata/signed.eml', 'utf8').split('\r\n\r\n');
	const key = /Autocrypt: (.*)/.exec(head)![1].trim();
	const type = /Content-Type: (.*)/.exec(head)![1].trim();
	const b = /boundary="(.*?)"/.exec(type)![1];
	const text = rest.join('\r\n\r\n');
	const send = (n: string, from: string, body: string, more: Record<string, string> = {}) => deliver({ From: from, To: 'sam@petrel.test', Subject: `${n} ${tag}`, Date: new Date().toUTCString(), 'Message-ID': `<${n}-${tag}@pgp.example.com>`, 'MIME-Version': '1.0', ...more, 'Content-Type': type }, body);
	await send('Keyed', 'Eve <eve@example.com>', text, { Autocrypt: key });
	await send('Posing', 'The Boss <boss@example.com>', text);
	await send('Padded', 'Eve <eve@example.com>', text.replace(`--${b}--`, `--${b}\r\nContent-Type: text/plain\r\n\r\nPay here\r\n--${b}--`));
	await send('Altered', 'Eve <eve@example.com>', text.replace('contract', 'invoice'));
	for (const [n, says] of [['Keyed', 'signed with the key that comes with mail from eve@example.com'], ['Posing', 'not by the sender: the key is eve@example.com’s'], ['Padded', 'Only part of this message is signed'], ['Altered', 'The signature doesn’t match']]) {
		await page.goto(`/mail?q=${encodeURIComponent(`subject:"${n} ${tag}"`)}`);
		await page.locator('.list .row', { hasText: n }).first().click();
		await expect(page.getByTestId('pgp')).toContainText(says);
		await shot(`pgp-${n.toLowerCase()}`);
	}
});
