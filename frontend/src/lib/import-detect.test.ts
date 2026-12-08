import { describe, expect, it } from 'vitest';
import { detectImportKind, dragHasFiles } from './import-detect';

describe('detectImportKind', () => {
	it('YAML is an OpenAPI spec', () => {
		expect(detectImportKind('api.yaml', 'openapi: 3.0.0')).toBe('openapi');
		expect(detectImportKind('API.YML', '')).toBe('openapi');
	});

	it('JSON is told apart by its top-level keys', () => {
		expect(detectImportKind('spec.json', '{"openapi":"3.0.0","paths":{}}')).toBe('openapi');
		expect(detectImportKind('spec.json', '{"swagger":"2.0"}')).toBe('openapi');
		expect(detectImportKind('c.json', '{"name":"x","requests":[]}')).toBe('collection');
		expect(detectImportKind('other.json', '{"a":1}')).toBeNull();
		expect(detectImportKind('arr.json', '[1,2]')).toBeNull();
		expect(detectImportKind('bad.json', '{not json')).toBeNull();
		expect(detectImportKind('null.json', 'null')).toBeNull();
	});

	it('shell and curl files are curl commands; txt only when it starts with curl', () => {
		expect(detectImportKind('req.sh', 'whatever')).toBe('curl');
		expect(detectImportKind('req.curl', '')).toBe('curl');
		expect(detectImportKind('req.txt', "  curl -X POST 'https://e.com'")).toBe('curl');
		expect(detectImportKind('req.txt', '$ curl https://e.com')).toBe('curl');
		expect(detectImportKind('notes.txt', 'curly hair')).toBeNull();
		expect(detectImportKind('notes.txt', 'hello')).toBeNull();
	});

	it('unknown extensions are not importable', () => {
		expect(detectImportKind('photo.png', '')).toBeNull();
		expect(detectImportKind('noext', 'curl x')).toBeNull();
	});
});

describe('dragHasFiles', () => {
	it('is true only for file drags', () => {
		expect(dragHasFiles(['Files'])).toBe(true);
		expect(dragHasFiles(['text/plain', 'Files'])).toBe(true);
		expect(dragHasFiles(['text/plain', 'text/uri-list'])).toBe(false);
		expect(dragHasFiles(undefined)).toBe(false);
	});
});
