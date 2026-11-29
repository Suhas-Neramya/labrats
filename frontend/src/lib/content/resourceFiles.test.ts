import { test } from 'node:test';
import assert from 'node:assert/strict';
import { extractResourceFiles } from './extractResourceFiles.ts';
import { getTrustedResourceFile, resourceFileEndpoint } from './resourceFiles.ts';

test('extracts trusted file links and uses decoded linked title safely', () => {
  const files = extractResourceFiles('See [2025 Exam Calendar.pdf](https://www.doenets.lk/images/resources/2025%20Exam%20Calendar.pdf?download=0#page=2).');
  assert.deepEqual(files, [{
    url: 'https://www.doenets.lk/images/resources/2025%20Exam%20Calendar.pdf',
    title: '2025 Exam Calendar.pdf', filename: '2025 Exam Calendar.pdf', extension: 'pdf',
  }]);
  assert.equal(new URLSearchParams(resourceFileEndpoint(files[0]).split('?')[1]).get('url'), files[0].url);
  assert.match(resourceFileEndpoint(files[0]), /^\/api\/doenets\/file\?url=/);
  assert.match(resourceFileEndpoint(files[0], true), /download=1/);
});

test('decodes filename and strips view parameters for the static resource relay', () => {
  assert.equal(getTrustedResourceFile('https://doenets.lk/images/resources/Annual%20&amp;%20Calendar.PDF?view=1#top')?.filename, 'Annual &amp; Calendar.PDF');
  assert.equal(getTrustedResourceFile('https://doenets.lk/images/resources/report.pdf?download=1#page=2')?.extension, 'pdf');
  assert.equal(getTrustedResourceFile('https://doenets.lk/images/resources/%E0%A4%A.pdf'), undefined);
});

test('rejects external, malformed and traversal URLs', () => {
  for (const url of [
    'http://doenets.lk/images/resources/a.pdf',
    'https://doenets.lk.evil.example/images/resources/a.pdf',
    'https://user@doenets.lk/images/resources/a.pdf',
    'https://doenets.lk:443/images/resources/a.pdf',
    'https://doenets.lk/images/resources/../secret.pdf',
    'https://doenets.lk/images/resources/%2e%2e/secret.pdf',
    'https://doenets.lk\\@evil.example/images/resources/a.pdf',
    'https://doenets.lk/images/resources/a.exe',
    'https://doenets.lk/other/a.pdf',
  ]) assert.equal(getTrustedResourceFile(url), undefined, url);
  assert.equal(getTrustedResourceFile(`https://doenets.lk/images/resources/${'a'.repeat(2100)}.pdf`), undefined);
});

test('collects markdown links recursively, deduplicates and respects the eight file limit', () => {
  const links = Array.from({ length: 10 }, (_, index) => `[File ${index}.pdf](https://doenets.lk/images/resources/file-${index}.pdf)`).join('\n\n');
  const files = extractResourceFiles(`${links}\n\n[duplicate](https://doenets.lk/images/resources/file-0.pdf)`);
  assert.equal(files.length, 8);
  assert.equal(extractResourceFiles('[same](https://doenets.lk/images/resources/a.pdf) and [same](https://doenets.lk/images/resources/a.pdf)').length, 1);
  assert.equal(extractResourceFiles('`[not a link](https://doenets.lk/images/resources/a.pdf)`').length, 0);
});

test('does not treat raw HTML or image URLs as file links', () => {
  assert.deepEqual(extractResourceFiles('<a href="https://doenets.lk/images/resources/a.pdf">PDF</a>\n\n![x](https://doenets.lk/images/resources/a.pdf)'), []);
});
