import { describe, expect, it } from 'vitest';
import {
	DRAFT_VERSION,
	deserializeDraft,
	emptyDraft,
	fromCurlRequest,
	fromSavedRequest,
	authSecretMissing,
	maskSensitiveHeaders,
	serializeDraft,
	toSavedRequest,
	type RequestDraft,
} from './request-draft';

function fullDraft(): RequestDraft {
	return {
		version: DRAFT_VERSION,
		method: 'POST',
		url: 'https://api.example.com/v1/pets?verbose=yes',
		headers: [
			{ key: 'Content-Type', value: 'application/json', enabled: true },
			{ key: 'X-Trace', value: 'abc', enabled: true },
		],
		body: '{"name":"rex"}',
		bodyFormat: 'form-data',
		rawType: 'xml',
		formFields: [
			{ key: 'name', value: 'rex', type: 'text', fileName: '', contentType: '', hasFile: false },
			{ key: 'avatar', value: '', type: 'file', fileName: 'avatar.png', contentType: 'image/png', hasFile: true },
		],
		variables: [{ key: 'TOKEN', value: 'secret', enabled: true }],
		timeoutSec: 15,
		sessionName: 'dev',
		auth: { type: 'basic', username: 'alice' },
		environment: 'staging',
		assertions: [{ name: '', kind: 'status_equals', target: '200', expected: '' }],
		captures: [{ variable: 'USER_ID', source: 'json_path', expression: 'data.id' }],
		transport: { insecure: true, followRedirects: false, maxRedirects: 3 },
	};
}

describe('request-draft round-trip', () => {
	it('serialize -> deserialize preserves the full editor state', () => {
		const draft = fullDraft();
		const restored = deserializeDraft(serializeDraft(draft));
		expect(restored).toEqual(draft);
	});

	it('deserialize fills defaults for legacy entries', () => {
		// Pre-versioning history entry: only method/url/headers/body.
		const legacy = JSON.stringify({
			method: 'GET',
			url: 'https://api.example.com/x',
			headers: [{ key: 'Accept', value: 'application/json' }],
			body: 'hello',
		});
		const restored = deserializeDraft(legacy);
		expect(restored).not.toBeNull();
		expect(restored!.method).toBe('GET');
		expect(restored!.url).toBe('https://api.example.com/x');
		expect(restored!.headers).toEqual([{ key: 'Accept', value: 'application/json', enabled: true }]);
		expect(restored!.body).toBe('hello');
		expect(restored!.bodyFormat).toBe('raw');
		expect(restored!.formFields).toEqual([]);
		expect(restored!.timeoutSec).toBe(30);
		expect(restored!.auth).toEqual({ type: 'none', username: '' });
		expect(restored!.transport).toEqual({ insecure: false, followRedirects: true, maxRedirects: 10 });
		expect(restored!.version).toBe(DRAFT_VERSION);
	});

	it('older drafts get enabled rows and a raw type inferred from Content-Type and body', () => {
		const v3 = deserializeDraft(
			JSON.stringify({ version: 3, method: 'POST', url: 'u', headers: [{ key: 'Content-Type', value: 'text/html' }], variables: [{ key: 'A', value: '1' }], body: '<p>' })
		)!;
		expect(v3.headers[0].enabled).toBe(true);
		expect(v3.variables[0].enabled).toBe(true);
		expect(v3.rawType).toBe('html');
		const off = deserializeDraft(JSON.stringify({ headers: [{ key: 'A', value: 'b', enabled: false }] }))!;
		expect(off.headers[0].enabled).toBe(false);
	});

	it('a draft without transport options verifies TLS and follows redirects; bad values are sanitised', () => {
		const v2 = deserializeDraft(JSON.stringify({ version: 2, method: 'GET', url: 'https://a.example' }))!;
		expect(v2.transport).toEqual({ insecure: false, followRedirects: true, maxRedirects: 10 });
		const odd = deserializeDraft(JSON.stringify({ transport: { insecure: 'yes', followRedirects: 0, maxRedirects: 9999 } }))!;
		// only an explicit `true` turns verification off; only an explicit `false` stops following
		expect(odd.transport).toEqual({ insecure: false, followRedirects: true, maxRedirects: 50 });
	});

	it('loads v1 drafts (no auth) as auth = none and never restores sessionNew', () => {
		const v1 = JSON.stringify({ version: 1, method: 'GET', url: 'https://a.example', sessionNew: true });
		const restored = deserializeDraft(v1)!;
		expect(restored.auth).toEqual({ type: 'none', username: '' });
		expect(restored).not.toHaveProperty('sessionNew');
	});

	it('ignores unknown auth types and drops username for bearer', () => {
		expect(deserializeDraft(JSON.stringify({ auth: { type: 'digest', username: 'x' } }))!.auth).toEqual({ type: 'none', username: '' });
		expect(deserializeDraft(JSON.stringify({ auth: { type: 'bearer', username: 'x' } }))!.auth).toEqual({ type: 'bearer', username: '' });
	});

	it('clamps a stored out-of-range timeout', () => {
		expect(deserializeDraft(JSON.stringify({ timeoutSec: 99999 }))!.timeoutSec).toBe(300);
		expect(deserializeDraft(JSON.stringify({ timeoutSec: -1 }))!.timeoutSec).toBe(1);
	});

	it('returns null for invalid input', () => {
		expect(deserializeDraft('not json')).toBeNull();
		expect(deserializeDraft('null')).toBeNull();
		expect(deserializeDraft('42')).toBeNull();
	});

	it('emptyDraft matches editor defaults', () => {
		const draft = emptyDraft();
		expect(draft.method).toBe('GET');
		expect(draft.bodyFormat).toBe('raw');
		expect(draft.timeoutSec).toBe(30);
	});
});

describe('secrets policy', () => {
	it('a serialized draft contains no password or token', () => {
		const json = serializeDraft({ ...fullDraft(), auth: { type: 'bearer', username: '' } });
		expect(Object.keys(JSON.parse(json).auth).sort()).toEqual(['type', 'username']);
		expect(authSecretMissing('basic', '', '')).toBe(true);
		expect(authSecretMissing('basic', 'pw', '')).toBe(false);
		expect(authSecretMissing('bearer', '', '')).toBe(true);
		expect(authSecretMissing('bearer', '', 'tok')).toBe(false);
		expect(authSecretMissing('none', '', '')).toBe(false);
	});

	it('maskSensitiveHeaders blanks Authorization and friends', () => {
		const masked = maskSensitiveHeaders([
			{ key: 'Authorization', value: 'Bearer abc', enabled: true },
			{ key: 'X-API-Key', value: 'k', enabled: true },
			{ key: 'Proxy-Authorization', value: 'p', enabled: true },
			{ key: 'X-Refresh-Token', value: 't', enabled: true },
			{ key: 'X-Trace', value: 'keep', enabled: true },
		]);
		expect(masked).toEqual([
			{ key: 'Authorization', value: '', enabled: true },
			{ key: 'X-API-Key', value: '', enabled: true },
			{ key: 'Proxy-Authorization', value: '', enabled: true },
			{ key: 'X-Refresh-Token', value: '', enabled: true },
			{ key: 'X-Trace', value: 'keep', enabled: true },
		]);
	});

	it('file contents are never part of a draft', () => {
		const draft = fullDraft();
		expect(draft.formFields.every((f) => !('fileContent' in f))).toBe(true);
	});
});

describe('collection conversion', () => {
	it('toSavedRequest keeps only the persistent subset', () => {
		const saved = toSavedRequest('createPet', fullDraft());
		expect(saved.name).toBe('createPet');
		expect(saved.method).toBe('POST');
		expect(saved.url).toBe('https://api.example.com/v1/pets?verbose=yes');
		expect(saved.headers).toEqual({
			'Content-Type': 'application/json',
			'X-Trace': 'abc',
		});
		expect(saved.variables).toEqual({ TOKEN: 'secret' });
		expect(saved.body).toBe('{"name":"rex"}');
	});

	it('saves transport options only when they differ from the defaults', () => {
		const saved = toSavedRequest('x', fullDraft());
		expect(saved).toMatchObject({ insecure: true, noFollow: true, maxRedirects: 3 });
		const plain = toSavedRequest('x', { ...fullDraft(), transport: { insecure: false, followRedirects: true, maxRedirects: 10 } });
		expect('insecure' in plain || 'noFollow' in plain || 'maxRedirects' in plain).toBe(false);
		expect(fromSavedRequest(saved).transport).toEqual({ insecure: true, followRedirects: false, maxRedirects: 3 });
		// older entries and entries without the options verify TLS and follow redirects
		expect(fromSavedRequest({ method: 'GET', url: 'u' }).transport).toEqual({ insecure: false, followRedirects: true, maxRedirects: 10 });
		expect(fromSavedRequest({ method: 'GET', url: 'u', maxRedirects: 500 }).transport.maxRedirects).toBe(50);
	});

	it('fromSavedRequest fills gaps with defaults', () => {
		const draft = fromSavedRequest({
			method: 'DELETE',
			url: 'https://api.example.com/pets/1',
		});
		expect(draft.method).toBe('DELETE');
		expect(draft.body).toBe('');
		expect(draft.headers).toEqual([]);
		expect(draft.bodyFormat).toBe('raw');
	});

	it('collection round-trip preserves what the subset can hold', () => {
		const saved = toSavedRequest('x', fullDraft());
		const restored = fromSavedRequest(saved);
		expect(restored.method).toBe('POST');
		expect(restored.url).toBe('https://api.example.com/v1/pets?verbose=yes');
		expect(restored.headers).toEqual([
			{ key: 'Content-Type', value: 'application/json', enabled: true },
			{ key: 'X-Trace', value: 'abc', enabled: true },
		]);
		expect(restored.variables).toEqual([{ key: 'TOKEN', value: 'secret', enabled: true }]);
		expect(restored.body).toBe('{"name":"rex"}');
	});
});

describe('collection entries keep the full editor state', () => {
	it('round-trips body format, form fields, timeout, session, environment, assertions and auth', () => {
		const draft = fullDraft();
		draft.bodyFormat = 'form-data';
		const saved = toSavedRequest('upload', draft);
		expect(saved).toMatchObject({
			bodyFormat: 'multipart',
			timeoutSec: 15,
			sessionName: 'dev',
			environment: 'staging',
			auth: { type: 'basic', username: 'alice' },
		});
		expect(saved.assertions).toEqual(draft.assertions);

		const restored = fromSavedRequest(saved);
		// the raw type is not stored in collections: it is read back from Content-Type
		expect(restored).toEqual({ ...draft, rawType: 'json', headers: restored.headers, variables: restored.variables });
		expect(restored.bodyFormat).toBe('form-data');
		expect(restored.timeoutSec).toBe(15);
		expect(restored.environment).toBe('staging');
		expect(restored.sessionName).toBe('dev');
		expect(restored.auth).toEqual({ type: 'basic', username: 'alice' });
		expect(restored.assertions).toEqual(draft.assertions);
		expect(restored.formFields).toEqual(draft.formFields);
	});

	it('disabled headers and variables are saved apart and come back disabled', () => {
		const draft = {
			...fullDraft(),
			headers: [
				{ key: 'Accept', value: 'a', enabled: true },
				{ key: 'X-Off', value: 'b', enabled: false },
			],
			variables: [
				{ key: 'ON', value: '1', enabled: true },
				{ key: 'OFF', value: '2', enabled: false },
			],
		};
		const saved = toSavedRequest('x', draft);
		expect(saved.headers).toEqual({ Accept: 'a' });
		expect(saved.disabledHeaders).toEqual({ 'X-Off': 'b' });
		expect(saved.variables).toEqual({ ON: '1' });
		expect(saved.disabledVariables).toEqual({ OFF: '2' });
		const back = fromSavedRequest(saved);
		expect(back.headers).toEqual(draft.headers);
		expect(back.variables).toEqual(draft.variables);
		// nothing disabled: the fields are left out
		const plain = toSavedRequest('x', { ...draft, headers: [draft.headers[0]], variables: [] });
		expect('disabledHeaders' in plain || 'disabledVariables' in plain).toBe(false);
	});

	it('capture rules are saved with the request and come back', () => {
		const saved = toSavedRequest('x', fullDraft());
		expect(saved.captures).toEqual([{ variable: 'USER_ID', source: 'json_path', expression: 'data.id' }]);
		expect(fromSavedRequest(saved).captures).toEqual(fullDraft().captures);
		expect('captures' in toSavedRequest('x', { ...fullDraft(), captures: [] })).toBe(false);
		expect(fromSavedRequest({ method: 'GET', url: 'u' }).captures).toEqual([]);
		// a status rule has no expression
		expect(fromSavedRequest({ method: 'GET', url: 'u', captures: [{ variable: 'S', source: 'status' }] }).captures).toEqual([{ variable: 'S', source: 'status', expression: '' }]);
	});

	it('older drafts have no captures and bad stored ones are sanitised', () => {
		expect(deserializeDraft(JSON.stringify({ version: 4, method: 'GET', url: 'u' }))!.captures).toEqual([]);
		const odd = deserializeDraft(JSON.stringify({ captures: [{ variable: 5 }, null, { variable: 'A', source: 'header', expression: 'ETag' }] }))!;
		expect(odd.captures).toEqual([
			{ variable: '', source: 'json_path', expression: '' },
			{ variable: 'A', source: 'header', expression: 'ETag' },
		]);
	});

	it('None saves no body, and the raw type is read back from the Content-Type', () => {
		const none = toSavedRequest('x', { ...fullDraft(), bodyFormat: 'raw', rawType: 'none', body: 'leftover' });
		expect(none.body).toBe('');
		expect(fromSavedRequest({ method: 'GET', url: 'u' }).rawType).toBe('none');
		expect(fromSavedRequest({ method: 'POST', url: 'u', headers: { 'content-type': 'application/xml' }, body: '<a/>' }).rawType).toBe('xml');
		expect(fromSavedRequest({ method: 'POST', url: 'u', body: 'plain words' }).rawType).toBe('text');
	});

	it('file parts keep name and type but never content, and need re-attaching', () => {
		const draft = { ...fullDraft(), bodyFormat: 'form-data' as const };
		const saved = toSavedRequest('x', draft);
		expect(saved.formFields).toEqual([
			{ key: 'name', value: 'rex' },
			{ key: 'avatar', type: 'file', fileName: 'avatar.png', contentType: 'image/png' },
		]);
		expect(JSON.stringify(saved)).not.toMatch(/fileContent/);
		const restored = fromSavedRequest(saved);
		expect(restored.formFields[1]).toMatchObject({ type: 'file', hasFile: true, fileName: 'avatar.png' });
	});

	it('only the Auth type and username are saved, never a secret', () => {
		const saved = toSavedRequest('x', { ...fullDraft(), auth: { type: 'bearer', username: 'ignored' } });
		expect(saved.auth).toEqual({ type: 'bearer', username: '' });
		expect(Object.keys(saved.auth ?? {}).sort()).toEqual(['type', 'username']);
		expect(toSavedRequest('x', { ...fullDraft(), auth: { type: 'none', username: '' } }).auth).toBeUndefined();
	});

	it('a raw request saves no form data, and an empty draft saves no assertions', () => {
		const saved = toSavedRequest('x', { ...fullDraft(), bodyFormat: 'raw', assertions: [] });
		expect(saved.bodyFormat).toBeUndefined();
		expect(saved.formFields).toBeUndefined();
		expect(saved.assertions).toBeUndefined();
	});

	it('entries saved before these fields existed load with defaults', () => {
		const draft = fromSavedRequest({ method: 'POST', url: 'https://e.com', body: 'x', headers: { A: '1' } });
		expect(draft).toMatchObject({
			bodyFormat: 'raw',
			formFields: [],
			timeoutSec: 30,
			sessionName: '',
			environment: '',
			assertions: [],
			auth: { type: 'none', username: '' },
		});
	});

	it('ignores unusable stored values', () => {
		const draft = fromSavedRequest({
			method: 'GET',
			url: 'u',
			bodyFormat: 'weird',
			timeoutSec: 99999,
			auth: { type: 'digest', username: 'x' },
		});
		expect(draft.bodyFormat).toBe('raw');
		expect(draft.timeoutSec).toBe(300);
		expect(draft.auth.type).toBe('none');
		expect(fromSavedRequest({ method: 'GET', url: 'u', timeoutSec: 0 }).timeoutSec).toBe(30);
	});
});

describe('fromCurlRequest', () => {
	it('keeps a raw request as-is', () => {
		const d = fromCurlRequest({ method: 'POST', url: 'https://e.com', headers: { A: '1' }, body: 'x' });
		expect(d).toMatchObject({ method: 'POST', body: 'x', bodyFormat: 'raw', formFields: [] });
	});

	it('maps multipart parts to form fields; file parts have no content and need re-attaching', () => {
		const d = fromCurlRequest({
			method: 'POST',
			url: 'https://e.com',
			bodyFormat: 'multipart',
			formFields: [
				{ key: 'name', value: 'alice' },
				{ key: 'avatar', isFile: true, fileName: 'a.png', contentType: 'image/png' },
			],
		});
		expect(d.bodyFormat).toBe('form-data');
		expect(d.formFields).toEqual([
			{ key: 'name', value: 'alice', type: 'text', fileName: '', contentType: '', hasFile: false },
			{ key: 'avatar', value: '', type: 'file', fileName: 'a.png', contentType: 'image/png', hasFile: true },
		]);
	});

	it('maps urlencoded data', () => {
		const d = fromCurlRequest({ method: 'POST', url: 'u', bodyFormat: 'urlencoded', formFields: [{ key: 'a', value: 'b' }] });
		expect(d.bodyFormat).toBe('urlencoded');
		expect(d.formFields[0]).toMatchObject({ key: 'a', value: 'b', type: 'text' });
	});
});
