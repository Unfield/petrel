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
	for (const f of await page.locator('input:visible').all()) if ((await f.inputValue()) === 'sam@petrel.test') await f.fill('sam.taylor@northwind.test');
	await page.locator('input[type=password]').last().fill('petrel');
	await page.getByRole('button', { name: 'Connect', exact: true }).click();
	await expect(page.getByRole('button', { name: /disconnect|remove/i }).first()).toBeVisible();
});

const shot = async (n: string) => process.env.SHOTS && (await page.waitForTimeout(300), page.screenshot({ path: `${process.env.SHOTS}/read-${n}.png` }));
const inline = () => page.getByTestId('inline-reply');
const body = () => page.locator('.compose:not(.min) .c-body');
async function roadmap() {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await expect(page.locator('.reader-inner h1')).toContainText('Q4 roadmap');
}

test('a conversation starts at what is new, with details on demand', async () => {
	await roadmap();
	await expect(page.locator('.msg')).toHaveCount(3);
	await expect(page.locator('.msg:not(.collapsed)')).toHaveCount(1);
	await expect(page.locator('.msg').last().locator('.mh-who')).toContainText('Jonas');
	await page.getByTestId('details').click();
	const d = page.locator('.mh-details');
	await expect(d).toContainText('anna');
	await expect(d).toContainText('@northwind.test');
	await shot('details');
	await page.getByTestId('details').click();
	await expect(d).toHaveCount(0);
});

test('an answer is written under the conversation', async () => {
	await roadmap();
	await page.keyboard.press('a');
	await expect(inline()).toBeVisible();
	await expect(inline().locator('.c-body')).toBeFocused();
	await expect(page.locator('.reply-bar')).toHaveCount(0);
	await expect(inline().locator('.rcpt .who')).toHaveCount(3);
	await page.keyboard.type('Sounds good to me');
	await shot('inline');
	// The quote is folded, but there.
	await expect(page.getByTestId('unfold')).toBeVisible();
	await expect(inline().locator('.c-body > blockquote')).toHaveCount(1);
	// Another conversation: it waits as a window; back again: under it.
	await page.locator('.row', { hasText: 'API rate limits' }).click();
	await expect(inline()).toHaveCount(0);
	await expect(page.locator('.compose.min')).toBeVisible();
	await shot('waiting');
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await expect(inline().locator('.c-body')).toContainText('Sounds good to me');
	// The same key goes on with it.
	await page.locator('.reader-inner h1').click();
	await page.keyboard.press('a');
	await expect(page.locator('.compose')).toHaveCount(1);
	await expect(inline().locator('.c-body')).toBeFocused();
	await page.keyboard.type('!');
	await page.getByTestId('pop-out').click();
	await expect(inline()).toHaveCount(0);
	await expect(page.locator('.composes .c-body')).toContainText('Sounds good to me!');
	await shot('popped');
	const [sent] = await Promise.all([page.waitForRequest((r) => r.url().endsWith('/api/mail/send'), { timeout: 20000 }), page.locator('.compose').getByRole('button', { name: 'Send', exact: true }).click()]);
	const b = sent.postDataJSON();
	expect(b.html).toContain('<blockquote');
	expect(b.text).toContain('pilot group'); // the folded quote goes along as text too
	expect(b.to).toContain('jonas');
	await expect(page.locator('.compose')).toHaveCount(0);
	// It joins the conversation, though it's in Sent.
	await expect(page.locator('.msg').last().locator('.mh-who')).toContainText('sam.taylor', { timeout: 20000 });
	await expect(page.locator('.msg:not(.collapsed)')).toHaveCount(2);
	await shot('answered');
});

test('an unfinished answer is kept as one draft, and never twice', async () => {
	await roadmap();
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).click();
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/mail/draft'));
	await page.keyboard.type('Half a thought');
	await page.locator('.row', { hasText: 'API rate limits' }).click(); // before it was saved
	expect((await saved).status()).toBeLessThan(300);
	await page.locator('.nav-item', { hasText: 'Drafts' }).click();
	const row = page.locator('.row', { hasText: 'Half a thought' });
	await expect(row).toHaveCount(1);
	await row.click();
	await expect(page.locator('.compose')).toHaveCount(1);
	await expect(body()).toContainText('Half a thought');
	await body().click();
	await page.locator('.compose').getByTitle('Discard draft').or(page.locator('.c-foot > .tb').last()).first().click();
	await expect(row).toHaveCount(0);
});

test('one message can be deleted, or left unread from', async () => {
	await roadmap();
	await page.locator('.msg.collapsed', { hasText: 'Thanks Anna' }).click();
	await expect(page.locator('.msg').nth(1)).not.toHaveClass(/collapsed/);
	await page.locator('.msg').nth(1).getByTestId('message-menu').click();
	const menu = page.locator('.msg-menu');
	await expect(menu).toBeVisible();
	await shot('menu');
	const box = (await menu.boundingBox())!;
	expect(box.y).toBeGreaterThanOrEqual(0);
	expect(box.y + box.height).toBeLessThanOrEqual(800);
	const n = await page.locator('.msg').count();
	await page.getByTestId('trash-message').click();
	await expect(page.locator('.msg')).toHaveCount(n - 1);
	await expect(page.locator('.msg', { hasText: 'Thanks Anna' })).toHaveCount(0);
	await page.locator('.toast').getByRole('button', { name: 'Undo' }).click();
	await expect(page.locator('.msg', { hasText: 'Thanks Anna' })).toHaveCount(1);
	await page.waitForTimeout(1200); // the move back is done
	await page.locator('.msg').last().getByTestId('message-menu').click();
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await page.locator('.msg:not(.collapsed)', { hasText: 'Jonas Weber' }).first().getByTestId('message-menu').click();
	await page.getByTestId('unread-from').click();
	await expect(page.locator('.row.unread', { hasText: 'Q4 roadmap' })).toHaveCount(1);
});

test('on a phone an answer fills the screen', async () => {
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/mail');
	await page.locator('.row', { hasText: 'Q4 roadmap' }).click();
	await shot('phone');
	await page.locator('.reply-bar').getByRole('button', { name: 'Reply', exact: true }).click();
	await expect(inline()).toHaveCount(0);
	await expect(page.locator('.compose:not(.min)')).toBeVisible();
	await shot('phone-reply');
});
