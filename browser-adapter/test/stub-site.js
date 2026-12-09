import { safe } from '../worker.js';

export function createStubSite(url) {
  return {
    id: 'stub',
    origin: new URL(url).origin,
    parse(input) {
      if (typeof input?.name !== 'string' || !input.name) throw safe('name is required', 400);
      return { name: input.name };
    },
    async run({ page, progress, ask }, { name }) {
      progress('Opening the stub portal.');
      await page.goto(url);
      await page.locator('#name').fill(name);
      const otp = await ask({ kind: 'otp', prompt: 'Enter the code' });
      await page.locator('#code').fill(otp.text);
      const cap = await ask({ kind: 'captcha_image', frame: page.locator('#cap') });
      await page.locator('#cap-answer').fill(cap.text);
      const { confirm } = await ask({ kind: 'confirm' });
      if (!confirm) throw safe('Cancelled by the user.');
      await page.locator('#go').click();
      return { echo: await page.locator('#out').innerText() };
    },
  };
}

export const boomSite = {
  id: 'boom',
  origin: 'http://127.0.0.1',
  parse: input => input,
  async run() { throw new Error('secret value 1234567 leaked by a library error'); },
};
