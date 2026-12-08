import { describe, expect, it } from 'vitest';
import { beautifyJsonBody, validateJsonBody } from './json-body';

describe('validateJsonBody', () => {
	it('accepts valid JSON, the empty body and placeholders anywhere a value or string goes', () => {
		for (const text of ['', '  ', '{"a":1}', '{"id": {{ID}}}', '{"name": "x-{{NAME}}"}', '[{{A}}, {{ B }}]', '{{WHOLE}}']) {
			expect(validateJsonBody(text), text).toBeNull();
		}
	});

	it('reports real mistakes at the right place even after a placeholder', () => {
		const text = '{"id": {{ID}},\n  "name": ,\n}';
		expect(validateJsonBody(text)).toMatchObject({ line: 2, column: 11 });
		expect(validateJsonBody('{"a": {{X}} "b": 1}')).toMatchObject({ line: 1, message: "Expected ',' or a closing bracket", column: 13 });
	});

	it('does not accept a placeholder where a name is needed', () => {
		expect(validateJsonBody('{{{K}}: 1}')).not.toBeNull();
	});
});

describe('beautifyJsonBody', () => {
	it('indents with two spaces and keeps tokens exactly', () => {
		const r = beautifyJsonBody('{"id":12345678901234567890,"p":1.0,"a":[1,2]}');
		expect(r).toEqual({ ok: true, text: '{\n  "id": 12345678901234567890,\n  "p": 1.0,\n  "a": [\n    1,\n    2\n  ]\n}' });
	});

	it('keeps placeholders in values and strings', () => {
		const r = beautifyJsonBody('{"id":{{ID}},"url":"{{BASE}}/x","list":[{{ A }}]}');
		expect(r).toEqual({ ok: true, text: '{\n  "id": {{ID}},\n  "url": "{{BASE}}/x",\n  "list": [\n    {{ A }}\n  ]\n}' });
	});

	it('refuses invalid JSON with the error, and leaves an empty body alone', () => {
		expect(beautifyJsonBody('{"a":}')).toMatchObject({ ok: false, error: { line: 1 } });
		expect(beautifyJsonBody('')).toEqual({ ok: true, text: '' });
	});

	it('is idempotent', () => {
		const once = beautifyJsonBody('{"a":{{X}},"b":[1,{"c":null}]}');
		expect(once.ok).toBe(true);
		if (once.ok) expect(beautifyJsonBody(once.text)).toEqual(once);
	});
});
