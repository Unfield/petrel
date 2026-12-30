import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';

// Needs `go run ./cmd/devmail`: PETREL_DEVMAIL=1 npm run test:e2e
test.skip(!process.env.PETREL_DEVMAIL, 'needs cmd/devmail');
test.describe.configure({ mode: 'default' });
let page: Page;
const tag = randomUUID().slice(0, 4);

test.beforeAll(async ({ browser }) => {
	test.setTimeout(30_000);
	page = await (await browser.newContext({ locale: 'de-DE', colorScheme: 'dark', viewport: { width: 1440, height: 860 } })).newPage();
	page.setDefaultTimeout(6000);
	await page.goto('/signup');
	await page.locator('input[type=email]').fill(`${randomUUID()}@petrel.test`);
	const name = page.locator('form input:visible').first();
	if ((await name.getAttribute('type')) !== 'email') await name.fill('Sam Taylor');
	for (const x of await page.locator('input[type=password]').all()) await x.fill(randomUUID());
	await page.locator('form button[type=submit]').first().click();
	await page.waitForURL('**/mail');
	await page.goto('/settings/mailboxes');
	await page.getByRole('button', { name: /Test-Mailserver|Entwicklungs|Dev|dev/ }).click();
	for (const f of await page.locator('input:visible').all()) if ((await f.inputValue()) === 'sam@petrel.test') await f.fill('sam@petrel.test');
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Verbinden', exact: true }).click();
	await expect(page.getByRole('button', { name: /trennen|entfernen/i }).first()).toBeVisible();
	await page.goto('/mail');
	await expect(rows().first()).toBeVisible();
});
// Every view in German, light and dark, in each design: nothing hard to read.
const rows = () => page.locator('.list .row:not(.skeleton)');
// Text that's hard to read on what's behind it, or cut off without a title.
const audit = (where: string) => page.evaluate((where) => {
	const cv = document.createElement('canvas'); cv.width = cv.height = 1;
	const g = cv.getContext('2d', { willReadFrequently: true })!;
	const rgba = (c: string) => { g.clearRect(0, 0, 1, 1); g.fillStyle = c; g.fillRect(0, 0, 1, 1); const d = g.getImageData(0, 0, 1, 1).data; return [d[0], d[1], d[2], d[3] / 255]; };
	const over = (a: number[], b: number[]) => [0, 1, 2].map((i) => a[i] * a[3] + b[i] * (1 - a[3])).concat(1);
	const lum = (c: number[]) => { const f = c.slice(0, 3).map((v) => (v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4); return 0.2126 * f[0] + 0.7152 * f[1] + 0.0722 * f[2]; };
	const out = new Map<string, string>();
	const moving = document.getAnimations().filter((a) => a.playState === 'running').map((a) => (a.effect as KeyframeEffect).target).filter((e) => !!e);
	const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
	for (let n = w.nextNode(); n; n = w.nextNode()) {
		const s = n.textContent!.trim(); const el = n.parentElement!;
		if (!s || !el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
		if (el.clientWidth === 1 && el.clientHeight === 1) continue; // for screen readers only
		const r = document.createRange(); r.selectNodeContents(n); const b = r.getBoundingClientRect();
		if (!b.width || b.bottom < 0 || b.top > innerHeight || b.right < 0 || b.left > innerWidth) continue;
		if (moving.some((m) => m.contains(el))) continue; // still fading in
		const cs = getComputedStyle(el); const stack: number[][] = []; let op = 1;
		for (let e: Element | null = el; e; e = e.parentElement) { const c = getComputedStyle(e); op *= +c.opacity; stack.push(rgba(c.backgroundColor)); if (stack.at(-1)![3] === 1) break; }
		let bg = [255, 255, 255, 1]; for (const c of stack.reverse()) bg = over(c, bg);
		const fg = rgba(cs.color); fg[3] *= op; const f = over(fg, bg);
		const [x, y] = [lum(f), lum(bg)].sort((a, b) => b - a); const ratio = (x + 0.05) / (y + 0.05);
		const big = parseFloat(cs.fontSize) >= 18.66;
		const key = `${el.tagName.toLowerCase()}.${el.className?.toString().replace(/svelte-\w+/g, '').trim()}`;
		if (ratio < (big ? 3 : 4.5) && !el.closest('[disabled], [aria-hidden=true]')) out.set('K ' + key, `${ratio.toFixed(2)} ${cs.color} "${s.slice(0, 40)}"`);
		if (el.scrollWidth > el.clientWidth + 1 && ['hidden', 'clip'].includes(cs.overflowX) && el.clientWidth && !el.closest('.list, [title]')) out.set('C ' + key, `${el.clientWidth}<${el.scrollWidth} "${s.slice(0, 50)}"`);
	}
	return [...out].map(([k, v]) => `${where} ${k}: ${v}`);
}, where);

for (const dark of [true, false])
	test(`everything can be read, ${dark ? 'dark' : 'light'}`, async () => {
		test.setTimeout(60_000);
		await page.emulateMedia({ colorScheme: dark ? 'dark' : 'light' });
		const m = dark ? 'd' : 'l';
		const bad: string[] = [];
		const look = async (n: string) => {
			await page.waitForTimeout(400);
			if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/look-${m}-${n}.png` });
			for (const p of ['paper', 'fjord', 'contrast', 'slate']) {
				await page.evaluate((p) => document.querySelector('.pm')?.setAttribute('data-preset', p), p);
				await page.waitForTimeout(250);
				bad.push(...(await audit(`${m} ${n} ${p}`)));
			}
		};
		const inbox = async () => {
			await page.goto('/mail');
			await expect(rows().first()).toBeVisible();
		};
		await page.setViewportSize({ width: 1440, height: 860 });
		await inbox();
		await rows().filter({ hasText: 'Skyline' }).first().click();
		await look('mail');
		// As set by the user: white on a light one gets a darker button.
		const prefs = await (await page.request.get('/api/mail/prefs')).json();
		const paint = (accent: string) => page.request.post('/api/mail/prefs', { data: { ...prefs, accent }, headers: { origin: new URL(page.url()).origin } });
		for (const accent of ['#e8590c', '#2f9e44', '#e64980', '#0f9d8f', '#facc15', '#475569']) {
			expect((await paint(accent)).ok()).toBe(true);
			await inbox();
			expect(await page.evaluate(() => document.querySelector<HTMLElement>('.pm')!.style.getPropertyValue('--accent').trim())).toBe(accent);
			await rows().filter({ hasText: 'Skyline' }).first().click();
			await page.waitForTimeout(400);
			if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/look-${m}-accent-${accent.slice(1)}.png` });
			bad.push(...(await audit(`${m} mail ${accent}`)));
		}
		await paint(prefs.accent ?? '#3b6cf6');
		await inbox();
		await page.locator('.compose-btn').click();
		await look('compose');
		await page.locator('.compose .c-head .tb').last().click();
		await rows().first().click({ button: 'right' });
		await look('menu');
		await page.keyboard.press('Escape');
		await page.keyboard.press('?');
		await look('help');
		await page.keyboard.press('Escape');
		await page.keyboard.press('ControlOrMeta+k');
		await look('palette');
		await page.keyboard.press('Escape');
		// One that's over, and one still to come.
		const cal = ((await (await page.request.get('/api/cal/calendars')).json()) as { id: string }[])[0].id;
		for (const [title, from] of [['Vorbei', -70], ['Kommt noch', 70]] as const) {
			const start = new Date(Date.now() + from * 60e3);
			expect((await page.request.post('/api/cal/event', { data: { id: '', calendar: cal, title: `${title} ${m}`, start, end: new Date(+start + 60 * 60e3), allDay: false, location: '', description: '', repeat: '' }, headers: { origin: new URL(page.url()).origin } })).ok()).toBe(true);
		}
		for (const v of ['calendar', 'contacts', 'files']) {
			await page.goto('/mail?view=' + v);
			await page.waitForTimeout(500);
			await look(v);
		}
		await inbox();
		await page.getByRole('button', { name: 'Einstellungen', exact: true }).first().click();
		await look('settings');
		await page.setViewportSize({ width: 390, height: 780 });
		await inbox();
		await look('phone');
		expect(bad).toEqual([]);
	});

test('a wide message is made smaller until it fits', async () => {
	for (const width of [1440, 390]) {
		await page.setViewportSize({ width, height: 860 });
		await page.goto('/mail');
		await rows().filter({ hasText: 'Skyline' }).first().click();
		const body = page.frameLocator('iframe.mbody').locator('body');
		await expect(body).toContainText('Your trip is confirmed');
		const over = () => body.evaluate((b) => b.ownerDocument.documentElement.scrollWidth - b.ownerDocument.documentElement.clientWidth);
		await expect.poll(over).toBeLessThanOrEqual(1);
		// With the same room on either side.
		await expect.poll(() => body.evaluate((b) => { const r = b.querySelector('table')!.getBoundingClientRect(); return Math.round(Math.abs(b.ownerDocument.documentElement.clientWidth - r.right - r.left)); })).toBeLessThanOrEqual(2);
		await expect(page.locator('.fab')).toBeHidden();
		// All of it shows: the frame is as high as its text.
		await expect.poll(() => body.evaluate((b) => b.ownerDocument.documentElement.scrollHeight - b.ownerDocument.documentElement.clientHeight)).toBeLessThanOrEqual(1);
		if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/look-wide-${width}.png` });
	}
});
