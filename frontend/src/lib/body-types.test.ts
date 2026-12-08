import { describe, expect, it } from 'vitest';
import {
	contentTypeFor,
	formatToKind,
	inferRawType,
	kindToFormat,
	mediaTypeOf,
	setContentType,
	syncContentType,
	syncNotice,
	type HeaderLike,
} from './body-types';

const row = (key: string, value: string): HeaderLike => ({ key, value, enabled: true });
const ct = (value: string): HeaderLike[] => [row('Accept', '*/*'), row('Content-Type', value)];

describe('kinds and formats', () => {
	it('round-trips between kinds and the stored format', () => {
		expect(formatToKind('raw', 'xml')).toBe('xml');
		expect(formatToKind('form-data', 'xml')).toBe('multipart');
		expect(formatToKind('urlencoded', 'json')).toBe('urlencoded');
		expect(kindToFormat('html', 'json')).toEqual({ bodyFormat: 'raw', rawType: 'html' });
		// switching to a form keeps the raw type, so switching back finds the raw text again
		expect(kindToFormat('multipart', 'xml')).toEqual({ bodyFormat: 'form-data', rawType: 'xml' });
		expect(kindToFormat('urlencoded', 'text')).toEqual({ bodyFormat: 'urlencoded', rawType: 'text' });
	});

	it('manages a Content-Type for raw kinds and urlencoded, not for multipart or none', () => {
		expect(contentTypeFor('json')).toBe('application/json');
		expect(contentTypeFor('urlencoded')).toBe('application/x-www-form-urlencoded');
		expect(contentTypeFor('multipart')).toBe('');
		expect(contentTypeFor('none')).toBe('');
	});

	it('mediaTypeOf drops parameters and case', () => {
		expect(mediaTypeOf('Application/JSON; charset=UTF-8')).toBe('application/json');
		expect(mediaTypeOf('')).toBe('');
	});
});

describe('inferRawType', () => {
	it('reads the Content-Type of a saved request', () => {
		expect(inferRawType(ct('application/json; charset=utf-8'), '{}')).toBe('json');
		expect(inferRawType(ct('application/vnd.api+json'), '{}')).toBe('json');
		expect(inferRawType(ct('application/soap+xml'), '<a/>')).toBe('xml');
		expect(inferRawType(ct('text/xml'), '<a/>')).toBe('xml');
		expect(inferRawType(ct('text/html'), '<p>')).toBe('html');
		expect(inferRawType(ct('text/csv'), 'a,b')).toBe('text');
	});

	it('guesses from the body when there is no usable Content-Type', () => {
		expect(inferRawType([], '')).toBe('none');
		expect(inferRawType([], '{"a":1}')).toBe('json');
		expect(inferRawType([], 'hello')).toBe('text');
		expect(inferRawType(ct('application/octet-stream'), 'abc')).toBe('text');
		expect(inferRawType(ct('application/json'), '')).toBe('json');
	});

	it('ignores a disabled Content-Type', () => {
		expect(inferRawType([{ key: 'Content-Type', value: 'text/html', enabled: false }], '')).toBe('none');
	});
});

describe('syncContentType', () => {
	it('adds the header when there is none', () => {
		const r = syncContentType([row('Accept', '*/*')], 'none', 'json', row);
		expect(r.outcome).toBe('added');
		expect(r.headers.map((h) => `${h.key}=${h.value}`)).toEqual(['Accept=*/*', 'Content-Type=application/json']);
	});

	it('replaces a header the editor set for the previous kind, whatever its parameters', () => {
		const r = syncContentType(ct('application/json; charset=utf-8'), 'json', 'xml', row);
		expect(r.outcome).toBe('replaced');
		expect(r.headers[1].value).toBe('application/xml');
		expect(syncContentType(ct(''), 'json', 'html', row).headers[1].value).toBe('text/html');
	});

	it('finds the header whatever its case and keeps its row', () => {
		const rows = [{ ...row('content-TYPE', 'application/json'), id: 'x' }];
		const r = syncContentType(rows, 'json', 'text', (k, v) => ({ ...row(k, v), id: 'new' }));
		expect(r.headers).toEqual([{ key: 'content-TYPE', value: 'text/plain', enabled: true, id: 'x' }]);
	});

	it('never overwrites a Content-Type the user set to something else', () => {
		const r = syncContentType(ct('application/vnd.api+json'), 'json', 'xml', row);
		expect(r).toMatchObject({ outcome: 'kept-custom', current: 'application/vnd.api+json', wanted: 'application/xml' });
		expect(r.headers[1].value).toBe('application/vnd.api+json');
	});

	it('removes a managed header for kinds that set their own (multipart) or have no body', () => {
		expect(syncContentType(ct('application/json'), 'json', 'multipart', row)).toMatchObject({ outcome: 'removed' });
		expect(syncContentType(ct('application/json'), 'json', 'none', row).headers.map((h) => h.key)).toEqual(['Accept']);
	});

	it('keeps a custom header silently when the body goes away, and warns for forms', () => {
		expect(syncContentType(ct('application/vnd.api+json'), 'json', 'none', row).outcome).toBe('unchanged');
		expect(syncContentType(ct('application/vnd.api+json'), 'json', 'multipart', row).outcome).toBe('kept-custom');
	});

	it('does nothing when the kind does not change or the header already fits', () => {
		expect(syncContentType(ct('text/plain'), 'json', 'json', row).outcome).toBe('unchanged');
		expect(syncContentType(ct('application/xml; charset=x'), 'text', 'xml', row)).toMatchObject({ outcome: 'kept-custom' });
		expect(syncContentType([row('Accept', '*/*')], 'json', 'none', row).outcome).toBe('unchanged');
	});

	it('ignores a disabled Content-Type row and adds a fresh one', () => {
		const rows = [{ key: 'Content-Type', value: 'application/json', enabled: false }];
		const r = syncContentType(rows, 'json', 'xml', row);
		expect(r.outcome).toBe('added');
		expect(r.headers).toHaveLength(2);
	});

	it('does not mutate its input', () => {
		const rows = ct('application/json');
		syncContentType(rows, 'json', 'xml', row);
		expect(rows[1].value).toBe('application/json');
	});
});

describe('setContentType and syncNotice', () => {
	it('sets the existing header or adds one', () => {
		expect(setContentType(ct('a/b'), 'application/xml', row)[1].value).toBe('application/xml');
		expect(setContentType([], 'text/plain', row)).toEqual([row('Content-Type', 'text/plain')]);
	});

	it('explains a kept custom header, differently for forms', () => {
		const custom = syncContentType(ct('application/vnd.api+json'), 'json', 'xml', row);
		expect(syncNotice(custom, 'xml')).toContain('application/vnd.api+json');
		expect(syncNotice(custom, 'xml')).toContain('application/xml');
		const form = syncContentType(ct('application/vnd.api+json'), 'json', 'multipart', row);
		expect(syncNotice(form, 'multipart')).toContain('always sent with their own Content-Type');
		expect(syncNotice(syncContentType(ct('application/json'), 'json', 'xml', row), 'xml')).toBe('');
	});
});
