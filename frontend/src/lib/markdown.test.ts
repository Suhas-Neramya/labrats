import { test } from 'node:test';
import assert from 'node:assert/strict';
import { renderMarkdown } from './markdown.ts';

test('renders assistant emphasis, lists, links, tables and code', () => {
  const html = renderMarkdown('Please provide **exam**, *year*, and `index`.\n\n1. A/L\n2. O/L\n\n[Official portal](https://www.doenets.lk/examresults)\n\n```go\nfmt.Println("hello")\n```\n\n| Subject | Grade |\n| --- | --- |\n| Physics | A |');
  for (const expected of ['<strong>exam</strong>', '<em>year</em>', '<code>index</code>', '<ol>', '<li>A/L</li>', '<a href="https://www.doenets.lk/examresults">', '<pre><code class="language-go">', '<table>']) assert.ok(html.includes(expected), expected);
});

test('escapes HTML and blocks executable links and remote images', () => {
  const html = renderMarkdown('<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n[click](javascript:alert(1))\n\n[encoded](jav&#x61;script:alert(1))\n\n![tracker](https://attacker.example/pixel.png)');
  assert.equal(/<script|<img|href="javascript:/i.test(html), false);
  assert.ok(html.includes('&lt;script&gt;'));
});
