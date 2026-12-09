// eBMD certificate copy (https://online.ebmd.rgd.gov.lk/), Registrar General's Department.
// The person types the texted PIN and confirms; this script never reads the PIN
// from anywhere else. Labels are matched by text because the portal's Angular
// bundle changes its generated names on every deploy. These labels have not been
// checked against the live portal yet (see docs/agencies.md).
// Errors that are not safe() are replaced by the worker, because a Playwright
// error can echo the value it was typing.
import { safe } from '../worker.js';

export const TARGET = 'https://online.ebmd.rgd.gov.lk/';

const L = {
  name: 'Name', phone: 'Mobile Number', nic: 'NIC', sendPin: 'Send PIN', pin: 'PIN', verify: 'Verify',
  certificateType: 'Certificate Type', deliveryType: 'Delivery Type', district: 'Registered District',
  ds: 'Registered DS Division', date: 'Date', child: 'Name of Child', deceased: 'Name of Deceased',
  gender: 'Gender', mother: "Mother's Name", male: "Groom's Name", female: "Bride's Name",
  collectDistrict: 'Collection District', collectDs: 'Collection DS Division',
  addr1: 'Address Line 1', city: 'City', delDistrict: 'Delivery District', delDs: 'Delivery DS Division',
  next: 'Next', confirm: 'Confirm', summary: 'Confirmation summary',
  invalidPin: /invalid.*(pin|code)|(pin|code).*(invalid|incorrect|expired)/i,
  requestId: /Request ID\s*:\s*([A-Z0-9-]{4,40})/,
};

const T = 10_000;
const MAX_PIN_TRIES = 3;
const text = (max = 200) => v => typeof v === 'string' && v.length > 0 && v.length <= max;
const rules = {
  certificate_type: v => ['Birth', 'Marriage', 'Death'].includes(v),
  delivery_type: v => ['Collect', 'Speed Post'].includes(v),
  requester_name: text(100), nic: v => /^((19|20)\d{10}|\d{9}[xXvV])$/.test(v), phone_number: v => /^0\d{9}$/.test(v),
  registered_district: text(), registered_ds: text(), event_date: v => /^\d{4}-\d{2}-\d{2}$/.test(v),
  person_name: text(), gender: v => ['Male', 'Female'].includes(v), mother_name: text(), male_name: text(), female_name: text(),
  collection_district: text(), collection_ds: text(), address_line1: text(), city: text(), delivery_district: text(), delivery_ds: text(),
};
const required = ['certificate_type', 'delivery_type', 'requester_name', 'nic', 'phone_number', 'registered_district', 'event_date'];

/** Validates the request the Go connector sends. Errors name the field, never the value. */
export function parse(input) {
  if (!input || typeof input !== 'object' || Array.isArray(input)) throw safe('input must be an object', 400);
  for (const [key, value] of Object.entries(input)) {
    if (!Object.hasOwn(rules, key) || !rules[key](value)) throw safe(`${key} is not accepted`, 400);
  }
  for (const key of required) if (!Object.hasOwn(input, key)) throw safe(`${key} is required`, 400);
  return { ...input };
}

const maskTail = value => 'X'.repeat(Math.max(0, value.length - 4)) + value.slice(-4);

/** What the person confirms. It is stored with the job, so no names and only the last four characters of the NIC and phone. */
export function readBack(req) {
  return [
    `Certificate: ${req.certificate_type}`, `Registered in: ${req.registered_district}`, `Date: ${req.event_date}`,
    `Delivery: ${req.delivery_type}`, `NIC: ${maskTail(req.nic)}`, `Phone: ${maskTail(req.phone_number)}`,
  ].join('\n');
}

export function createEbmd({ targetUrl = TARGET } = {}) {
  const origin = new URL(targetUrl).origin;

  function session(page) {
    let reviewed = false;
    let submitted = false;
    const field = label => page.getByLabel(label, { exact: true });
    const drift = what => safe(`The portal page no longer matches what GOVAI expects (${what}). Use the official portal instead.`);
    const onSite = () => { if (new URL(page.url()).origin !== origin) throw safe('The page left the official eBMD portal.'); };
    const need = async (locator, what) => {
      onSite();
      try { await locator.waitFor({ state: 'visible', timeout: T }); } catch { throw drift(what); }
      return locator;
    };
    const fill = async (label, value) => { if (value) await (await need(field(label), label)).fill(value); };
    const pick = async (label, value) => { if (value) await (await need(field(label), label)).selectOption({ label: value }); };
    const button = name => page.getByRole('button', { name, exact: true });

    return {
      async open() {
        await page.goto(targetUrl, { waitUntil: 'domcontentloaded', timeout: 25_000 });
        onSite();
      },
      async sendPin(req) {
        await fill(L.name, req.requester_name);
        await fill(L.phone, req.phone_number);
        await fill(L.nic, req.nic);
        await (await need(button(L.sendPin), L.sendPin)).click();
        await need(field(L.pin), L.pin);
      },
      // False when the portal rejects the PIN. The PIN is typed and dropped.
      async verifyPin(pin) {
        const bad = page.getByText(L.invalidPin).first();
        await field(L.pin).fill(pin);
        // An error left from the last attempt must not be read as this attempt's result.
        const stale = await bad.isVisible();
        let cleared = false;
        await button(L.verify).click();
        const next = field(L.certificateType);
        for (const deadline = Date.now() + T; Date.now() < deadline; await page.waitForTimeout(100)) {
          if (await next.isVisible()) return true;
          const shown = await bad.isVisible();
          if (!shown) cleared = true;
          if (shown && (!stale || cleared)) return false;
        }
        throw drift('PIN result');
      },
      // Fills the forms up to the portal's confirmation screen. It does not click Confirm.
      async review(req) {
        await pick(L.certificateType, req.certificate_type);
        await pick(L.district, req.registered_district);
        await pick(L.ds, req.registered_ds);
        await fill(L.date, req.event_date);
        if (req.certificate_type === 'Marriage') {
          await fill(L.male, req.male_name);
          await fill(L.female, req.female_name);
        } else {
          await fill(req.certificate_type === 'Death' ? L.deceased : L.child, req.person_name);
          await pick(L.gender, req.gender);
          await fill(L.mother, req.mother_name);
        }
        await pick(L.deliveryType, req.delivery_type);
        if (req.delivery_type === 'Collect') {
          await pick(L.collectDistrict, req.collection_district);
          await pick(L.collectDs, req.collection_ds);
        } else {
          await fill(L.addr1, req.address_line1);
          await fill(L.city, req.city);
          await pick(L.delDistrict, req.delivery_district);
          await pick(L.delDs, req.delivery_ds);
        }
        await (await need(button(L.next), L.next)).click();
        await need(page.getByRole('region', { name: L.summary }), L.summary);
        reviewed = true;
      },
      // Clicks the portal's final Confirm, once, and only after review().
      async submit() {
        if (!reviewed) throw safe('Refusing to submit: the request was not reviewed and confirmed.');
        if (submitted) throw safe('Refusing to submit twice.');
        submitted = true;
        await (await need(button(L.confirm), L.confirm)).click();
        try { await page.getByText(L.requestId).first().waitFor({ state: 'visible', timeout: 20_000 }); }
        catch { throw safe('The portal did not confirm the submission. Check the official portal before trying again.'); }
        const match = (await page.locator('body').innerText()).match(L.requestId);
        if (!match) throw safe('The portal did not confirm the submission. Check the official portal before trying again.');
        return match[1];
      },
    };
  }

  return {
    id: 'ebmd',
    origin,
    parse,
    async run({ page, progress, ask }, req) {
      const portal = session(page);
      progress('Opening the official eBMD portal.');
      await portal.open();
      await portal.sendPin(req);
      const phone = maskTail(req.phone_number);
      progress(`The portal sent a PIN to ${phone}.`);
      let verified = false;
      for (let tries = 1; !verified && tries <= MAX_PIN_TRIES; tries++) {
        const answer = await ask({ kind: 'otp', prompt: `Type the PIN the portal texted to ${phone}.` });
        verified = await portal.verifyPin(answer.text);
        if (!verified) progress(`The PIN was not accepted (${tries} of ${MAX_PIN_TRIES}).`);
      }
      if (!verified) throw safe('The PIN was rejected three times. Start again to get a new one. Nothing was submitted.');
      progress('Phone verified. Entering the request details.');
      await portal.review(req);
      progress('Waiting for your confirmation.');
      const { confirm } = await ask({ kind: 'confirm', prompt: readBack(req) });
      if (!confirm) throw safe('The request was cancelled. Nothing was submitted.');
      const requestId = await portal.submit();
      progress('Request submitted.');
      return { requestId };
    },
  };
}

export default createEbmd();
