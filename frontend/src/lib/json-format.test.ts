import { describe, expect, it } from 'vitest';
import { formatJsonText, hasLossyNumbers, jsonError, looksLikeJson, scanJson } from './json-format';

const text = (raw: string) => formatJsonText(raw);

describe('formatJsonText keeps every token exactly as written', () => {
	it('does not round big integers or normalize numbers', () => {
		expect(text('{"id":12345678901234567890}')).toBe('{\n  "id": 12345678901234567890\n}');
		expect(text('[1.0,1e5,-0,0.10,9007199254740993]')).toBe('[\n  1.0,\n  1e5,\n  -0,\n  0.10,\n  9007199254740993\n]');
	});

	it('keeps key order, duplicate keys and string escapes', () => {
		expect(text('{"b":1,"a":2,"b":3,"e":"\\u00e9\\n\\/"}')).toBe('{\n  "b": 1,\n  "a": 2,\n  "b": 3,\n  "e": "\\u00e9\\n\\/"\n}');
	});

	it('re-indents nested structures and renders empty containers compactly', () => {
		expect(text('{"a":[],"b":{},"c":[1,{"d":null}],"t":true}')).toBe(
			'{\n  "a": [],\n  "b": {},\n  "c": [\n    1,\n    {\n      "d": null\n    }\n  ],\n  "t": true\n}'
		);
		expect(text('[]')).toBe('[]');
		expect(text(' {\n\t"a" :\r\n1 } ')).toBe('{\n  "a": 1\n}');
	});

	it('handles scalar documents', () => {
		expect(text('123')).toBe('123');
		expect(text('"x"')).toBe('"x"');
		expect(text('null')).toBe('null');
	});

	it('uses a custom indent', () => {
		expect(formatJsonText('{"a":[1]}', { indent: '\t' })).toBe('{\n\t"a": [\n\t\t1\n\t]\n}');
	});

	it('is idempotent', () => {
		const once = text('{"a":[1,2,{"b":"c"}],"d":{}}')!;
		expect(text(once)).toBe(once);
	});
});

describe('formatJsonText rejects invalid JSON', () => {
	const invalid = [
		'',
		'   ',
		'{a:1}',
		"{'a':1}",
		'{"a":1,}',
		'[1,]',
		'[,1]',
		'{"a" 1}',
		'{"a":}',
		'{"a":1 "b":2}',
		'[1 2]',
		'{"a":1}}',
		'{} x',
		'[1,2',
		'{"a":1',
		'01',
		'1.',
		'.5',
		'1e',
		'+1',
		'-',
		'"unterminated',
		'"bad \\x escape"',
		'"bad \\u12G4"',
		'"raw\nnewline"',
		'tru',
		'nulll',
		'truex',
		'{"a":NaN}',
		'{"a":1}{"b":2}',
	];
	for (const raw of invalid) {
		it(`null for ${JSON.stringify(raw)}`, () => {
			expect(formatJsonText(raw)).toBeNull();
		});
	}

	it('refuses absurdly deep documents instead of building huge indents', () => {
		expect(formatJsonText('['.repeat(600) + ']'.repeat(600))).toBeNull();
		expect(formatJsonText('['.repeat(100) + ']'.repeat(100))).not.toBeNull();
	});
});

describe('formatJsonText in html mode is safe for {@html}', () => {
	// The only markup allowed is the highlight spans.
	const withoutSpans = (html: string) => html.replace(/<span class="text-[a-z]+">/g, '').replace(/<\/span>/g, '');

	const hostile = [
		'{"a":"<img src=x onerror=alert(1)>"}',
		'{"<script>alert(1)</script>":1}',
		'{"k":"</span><img src=x onerror=alert(1)>"}',
		'["<svg/onload=alert(1)>",{"b":"x\\": <b>y</b>"}]',
		'{"amp":"&lt;b&gt;&<>"}',
	];

	it('escapes every token so no raw angle bracket survives', () => {
		for (const raw of hostile) {
			const out = formatJsonText(raw, { mode: 'html' });
			expect(out, raw).not.toBeNull();
			const stripped = withoutSpans(out!);
			expect(stripped, raw).not.toContain('<');
			expect(stripped, raw).not.toContain('>');
		}
	});

	it('shows markup in values as text and entities literally', () => {
		const out = formatJsonText('{"a":"<img src=x onerror=alert(1)>","e":"&lt;"}', { mode: 'html' })!;
		expect(out).toContain('&lt;img src=x onerror=alert(1)&gt;');
		expect(out).toContain('&amp;lt;');
		expect(out).not.toContain('<img');
	});

	it('highlights keys, strings, numbers and literals with semantic classes', () => {
		const out = formatJsonText('{"a":"s","n":1,"t":true,"z":null}', { mode: 'html' })!;
		expect(out).toContain('<span class="text-info">"a"</span>: <span class="text-success">"s"</span>');
		expect(out).toContain('<span class="text-warning">1</span>');
		expect(out).toContain('<span class="text-violet">true</span>');
		expect(out).toContain('<span class="text-destructive">null</span>');
	});

	it('text mode of the same input equals the html mode without markup', () => {
		const raw = '{"a":[1,"x&y",null],"b":{"c":true}}';
		const html = formatJsonText(raw, { mode: 'html' })!;
		const plain = formatJsonText(raw)!;
		expect(withoutSpans(html).replace(/&amp;/g, '&')).toBe(plain);
	});
});

describe('scanJson', () => {
	it('reports tokens in order with offsets', () => {
		const seen: string[] = [];
		const raw = '{"a":[1,"b"]}';
		expect(scanJson(raw, (kind, s, e) => seen.push(`${kind}:${raw.slice(s, e)}`))).toBe(true);
		expect(seen).toEqual(['open:{', 'key:"a"', 'colon::', 'open:[', 'number:1', 'comma:,', 'string:"b"', 'close:]', 'close:}']);
	});

	it('handles a large document in one pass', () => {
		const raw = '[' + Array.from({ length: 200_000 }, (_, i) => `{"i":${i},"s":"v${i}"}`).join(',') + ']';
		expect(formatJsonText(raw)).not.toBeNull();
	});
});

describe('hasLossyNumbers', () => {
	it('flags integers a JS number cannot hold, only in numbers', () => {
		expect(hasLossyNumbers('{"id":12345678901234567890}')).toBe(true);
		expect(hasLossyNumbers('[9007199254740993]')).toBe(true);
		expect(hasLossyNumbers('[-9007199254740993]')).toBe(true);
		expect(hasLossyNumbers('[9007199254740991, 42, 0, -7]')).toBe(false);
		expect(hasLossyNumbers('{"s":"12345678901234567890"}')).toBe(false);
		expect(hasLossyNumbers('[1.5e300, 0.1]')).toBe(false);
		expect(hasLossyNumbers('not json 12345678901234567890')).toBe(false);
	});
});

describe('looksLikeJson', () => {
	it('uses the content type or the first significant character', () => {
		expect(looksLikeJson('application/json; charset=utf-8', 'x')).toBe(true);
		expect(looksLikeJson('application/problem+json', '')).toBe(true);
		expect(looksLikeJson('text/plain', '  \n{"a":1}')).toBe(true);
		expect(looksLikeJson('text/plain', '[1]')).toBe(true);
		expect(looksLikeJson('text/html', '<html>')).toBe(false);
		expect(looksLikeJson('', '')).toBe(false);
		expect(looksLikeJson('', '"just a string"')).toBe(false);
	});
});

describe('jsonError', () => {
	it('is null for valid JSON of any shape', () => {
		for (const text of ['{}', '[1, 2]', '"x"', ' 1 ', 'null', '{"a":{"b":[true,false,null]}}']) {
			expect(jsonError(text), text).toBeNull();
		}
	});

	it('reports the line and column of the first problem', () => {
		const text = '{\n  "a": 1,\n  "b": ,\n  "c": 3\n}';
		expect(jsonError(text)).toMatchObject({ line: 3, column: 8, message: 'Unexpected ","' });
	});

	it('names the common mistakes', () => {
		expect(jsonError('{"a":1,}')).toMatchObject({ message: 'Expected a property name in double quotes', column: 8 });
		expect(jsonError("{'a':1}")).toMatchObject({ message: 'Expected a property name in double quotes', column: 2 });
		expect(jsonError('{"a" 1}')).toMatchObject({ message: "Expected ':' after the property name" });
		expect(jsonError('[1 2]')).toMatchObject({ message: "Expected ',' or a closing bracket", column: 4 });
		expect(jsonError('{"a":1} x')).toMatchObject({ message: 'Unexpected content after the end of the JSON value', column: 9 });
		expect(jsonError('[01]')).toMatchObject({ message: 'Invalid number' });
		expect(jsonError('["a\nb"]')).toMatchObject({ message: 'Invalid string' });
	});

	it('reports truncation at the end of the text', () => {
		expect(jsonError('{"a":')).toMatchObject({ message: 'Unexpected end of input', line: 1, column: 6 });
		expect(jsonError('')).toMatchObject({ message: 'Nothing to parse: the text is empty' });
		expect(jsonError('  \n ')).toMatchObject({ message: 'Nothing to parse: the text is empty' });
	});

	it('agrees with formatJsonText about validity', () => {
		for (const text of ['{"a":1}', '{"a":}', '[', '[1,]', 'tru', 'true']) {
			expect(jsonError(text) === null, text).toBe(formatJsonText(text) !== null);
		}
	});
});
