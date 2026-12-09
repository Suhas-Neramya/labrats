// Department of Examinations results (https://www.doenets.lk/examresults).
// The person completes the official hCaptcha; this script never solves it.
import { safe } from '../worker.js';

export const TARGET = 'https://www.doenets.lk/examresults';
const RESULT_API = 'https://result.doenets.lk';
const PAGE_TIMEOUT = 25_000;
const RESULT_TIMEOUT = 18_000;
const resultNames = { al: 'G.C.E. (A/L)', ol: 'G.C.E. (O/L)', scholarship: 'Grade 5 Scholarship' };
const captcha = 'iframe[title*="hCaptcha"]';

export function parseResult(text, exam, year) {
  const clean = text.replace(/ /g, ' ').trim();
  if (!clean || /no result|invalid index|not found|error occurred|failed/i.test(clean)) return null;
  const subjects = [];
  const lines = clean.split(/\n+/).map(s => s.trim()).filter(Boolean);
  for (const line of lines) {
    const match = line.match(/^(.+?)\s{2,}([A-FSOW-]{1,3})$/i) || line.match(/^(.+?)\s*[|:]\s*([A-FSOW-]{1,3})$/i);
    if (match && !/subject|grade|result/i.test(match[1])) subjects.push({ subject: match[1].trim(), grade: match[2].toUpperCase() });
  }
  const candidateName = lines.find(s => /^(name|student name)\s*:/i.test(s))?.replace(/^[^:]+:\s*/, '');
  return { exam: resultNames[exam], year, subjects, ...(candidateName ? { candidateName } : {}), details: clean.slice(0, 4000) };
}

export function parseOfficialResponse(data, exam, year, indexNumber) {
  if (!data || typeof data !== 'object' || data.errMsge) return null;
  if (String(data.year).trim() !== year || String(data.indexNo).trim() !== indexNumber) {
    throw safe('The official response does not match the requested year and candidate. No result will be displayed.');
  }
  const subjects = Array.isArray(data.subjectResults) ? data.subjectResults.map(item => {
    if (typeof item.subjectName !== 'string' || !item.subjectName.trim() || !['string', 'number'].includes(typeof item.subjectResult)) throw safe('The official subject result format has changed.');
    return { subject: item.subjectName.trim().slice(0, 150), grade: String(item.subjectResult).slice(0, 20) };
  }) : [];
  if (exam === 'scholarship' && data.marks != null) subjects.push({ subject: 'Total marks', grade: String(data.marks).slice(0, 20) });
  if (!subjects.length) throw safe('The official response did not include recognized result fields.');
  const details = ['districtRank', 'islandRank', 'zScore', 'stream', 'status'].filter(key => data[key] != null && data[key] !== '').map(key => `${key}: ${String(data[key]).slice(0, 150)}`).join('\n');
  return { exam: resultNames[exam], year, subjects, ...(typeof data.name === 'string' ? { candidateName: data.name.slice(0, 200) } : {}), ...(details ? { details } : {}) };
}

function failureMessage(pageText) {
  const candidates = pageText.split(/\n+/).map(s => s.trim()).filter(Boolean);
  return candidates.find(s => /invalid|not found|no result|incorrect|error|unable/i.test(s))?.slice(0, 300) || 'The official site did not show a result. Check the details and try again.';
}

function parse(input) {
  const { exam, year, indexNumber } = input && typeof input === 'object' ? input : {};
  if (!Object.hasOwn(resultNames, exam)) throw safe('exam must be al, ol, or scholarship', 400);
  if (typeof year !== 'string' || !/^\d{4}$/.test(year)) throw safe('year must be a four digit year', 400);
  const length = exam === 'ol' ? 8 : 7;
  if (typeof indexNumber !== 'string' || !new RegExp(`^\\d{${length}}$`).test(indexNumber)) throw safe(`indexNumber must be ${length} digits for this exam`, 400);
  return { exam, year, indexNumber };
}

// targetUrl and detailsApiUrl are overridden only by tests, to point at a local fixture.
export function createDoenets({ targetUrl = TARGET, detailsApiUrl = `${RESULT_API}/result/service/examDetails` } = {}) {
  const official = new URL(targetUrl).origin === new URL(TARGET).origin;

  async function prepare(page, { exam, year, indexNumber }) {
    const detailsResponse = detailsApiUrl ? page.waitForResponse(response => response.url() === detailsApiUrl && response.ok(), { timeout: 12_000 }).catch(e => e) : Promise.resolve();
    await page.goto(targetUrl, { waitUntil: 'domcontentloaded', timeout: PAGE_TIMEOUT });
    await page.locator('select').nth(0).waitFor({ state: 'visible', timeout: 15_000 });
    const details = await detailsResponse;
    if (details instanceof Error) throw details;
    await page.locator('select').nth(0).selectOption(exam === 'scholarship' ? 'sc' : exam);
    await page.waitForFunction(() => {
      const s = document.querySelectorAll('select')[1];
      return !!s && !s.disabled && [...s.options].some(o => o.value !== 'default' && o.textContent.trim());
    }, null, { timeout: 12_000 });
    const yearSelect = page.locator('select').nth(1);
    const years = await yearSelect.locator('option').evaluateAll(options => options.map(o => o.textContent.trim()).filter(Boolean));
    const selectedYear = years.find(label => label === year || label.startsWith(`${year}(`) || label.endsWith(`(${year})`));
    if (!selectedYear) throw safe(`The official site offers ${years.join(', ') || 'no years'} for this exam, not ${year}.`);
    await yearSelect.selectOption({ label: selectedYear });
    const indexSelect = page.locator('select').nth(2);
    if (await indexSelect.isEnabled()) await indexSelect.selectOption('index');
    await page.locator('input[name="examIndexNo"]').fill(indexNumber);
    await page.locator(captcha).first().waitFor({ state: 'attached', timeout: 12_000 });
  }

  async function submit(page, { exam, year, indexNumber }) {
    const endpoint = { al: 'AlResult', ol: 'OlResult', scholarship: 'GvResult' }[exam];
    const responsePromise = official ? page.waitForResponse(response => {
      const url = new URL(response.url());
      return url.origin === RESULT_API && url.pathname === `/result/service/${endpoint}`;
    }, { timeout: RESULT_TIMEOUT }).catch(() => null) : Promise.resolve(null);
    await page.locator('button.search-submit-btn').filter({ hasText: 'Submit' }).click({ timeout: 3000 });
    const response = await responsePromise;
    if (official && (!response || !response.ok())) throw safe('The official site did not return a successful results response. Start a fresh lookup and verify again.');
    const data = response ? await response.json() : null;
    if (data?.errMsge) throw safe(String(data.errMsge).slice(0, 250));
    await page.waitForFunction(() => !!document.querySelector('.result-close, #official-result') || /invalid|no result|not found|error/i.test(document.body.innerText), null, { timeout: RESULT_TIMEOUT }).catch(() => {});
    const resultElement = page.locator('#official-result, .card.watermark').filter({ has: page.locator('.result-close') }).first();
    if (await resultElement.count() === 0 || !await resultElement.isVisible()) throw safe('The official page did not display a result. Check the lookup details and try again.');
    const text = await resultElement.innerText();
    const parsed = official ? parseOfficialResponse(data, exam, year, indexNumber) : parseResult(text, exam, year);
    if (!parsed) throw safe(failureMessage(text));
    if (!official) {
      const subjects = await resultElement.locator('table tr').evaluateAll(rows => rows.map(row => [...row.querySelectorAll('td')].map(cell => cell.innerText.trim())).filter(cells => cells.length >= 2).map(cells => ({ subject: cells[0], grade: cells.at(-1) })).filter(r => r.subject && /^[A-FSOW-]{1,3}$/i.test(r.grade)));
      if (subjects.length) parsed.subjects = subjects;
    }
    return parsed;
  }

  return {
    id: 'doenets',
    origin: new URL(targetUrl).origin,
    parse,
    async run({ page, progress, ask }, input) {
      progress('Opening the official exam results page.');
      await prepare(page, input);
      progress('Complete the CAPTCHA in the chat to continue. The official result will be shown here after submission.');
      await ask({
        kind: 'captcha_click',
        frame: page.locator(captcha),
        solved: async () => !!await page.locator('textarea[name="h-captcha-response"]').first().inputValue({ timeout: 700 }),
      });
      progress('Verification completed. Waiting for the official result.');
      const result = await submit(page, input);
      progress('Result retrieved from the official Department of Examinations site.');
      return result;
    },
  };
}

export default createDoenets();
