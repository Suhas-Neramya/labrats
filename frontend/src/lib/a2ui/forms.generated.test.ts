import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import test from 'node:test';
import { parseA2UI } from './parser.ts';

// Written by `UPDATE_FIXTURES=1 go test ./internal/connectors` in backend/: the
// form step of every registered tool with a schema, exactly as the builder emits it.
const dir = new URL('./fixtures/generated/', import.meta.url);
const files = readdirSync(dir).filter(name => name.endsWith('.json')).sort();

test('generated form fixtures exist', () => {
  assert.ok(files.length > 0);
  assert.ok(files.some(name => name.startsWith('ebmd_request_certificate_step')));
});

for (const name of files) {
  test(`the policy layer accepts ${name}`, () => {
    const messages = JSON.parse(readFileSync(new URL(name, dir), 'utf8'));
    const surface = parseA2UI(messages);
    assert.ok(surface, `${name} was dropped by the parser`);
    assert.equal(surface.profile, 'form');
  });
}

test('a reply that carries several createSurface messages is dropped whole, so get_service_form returns one step', () => {
  const steps = files.filter(name => name.startsWith('ebmd_request_certificate_step')).map(name => JSON.parse(readFileSync(new URL(name, dir), 'utf8'))[0]);
  assert.ok(steps.length > 1);
  assert.equal(parseA2UI(steps), null);
});

// Written by the same `UPDATE_FIXTURES=1 go test ./internal/a2ui`: the reveal surface exactly as the Go builder emits it.
test('the policy layer accepts the sensitive_value surface the Go builder emits', () => {
  const messages = JSON.parse(readFileSync(new URL('./fixtures/sensitive_value.json', import.meta.url), 'utf8'));
  const surface = parseA2UI(messages);
  assert.ok(surface, 'sensitive_value was dropped by the parser');
  assert.equal(surface.profile, 'sensitive');
  assert.match(String(surface.model.handle), /^⟦pii:[a-z_]+:[0-9a-f]{32}⟧$/);
});
