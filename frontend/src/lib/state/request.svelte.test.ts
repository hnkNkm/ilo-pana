import { describe, expect, it } from 'vitest';
import { RequestState } from './request.svelte';
import { DRAFT_VERSION, emptyDraft, serializeDraft, type RequestDraft } from '../request-draft';

function draft(over: Partial<RequestDraft> = {}): RequestDraft {
	return { ...emptyDraft(), url: 'https://api.example.com/x', ...over };
}

describe('RequestState defaults', () => {
	it('starts as a JSON GET with a Content-Type header', () => {
		const r = new RequestState();
		expect(r.method).toBe('GET');
		expect(r.headers.map((h) => [h.key, h.value])).toEqual([['Content-Type', 'application/json']]);
		expect(r.snapshot().version).toBe(DRAFT_VERSION);
	});
});

describe('dirty tracking and working draft', () => {
	it('starts empty and clean; edits make it dirty; markClean resets', () => {
		const r = new RequestState();
		expect(r.url).toBe('');
		expect(r.isDirty).toBe(false);
		r.setUrl('https://e.com');
		expect(r.isDirty).toBe(true);
		r.markClean();
		expect(r.isDirty).toBe(false);
		r.body = 'x';
		expect(r.isDirty).toBe(true);
		r.body = '';
		expect(r.isDirty).toBe(false);
	});

	it('applying a draft then marking clean ignores normalisation differences', () => {
		const r = new RequestState();
		r.apply(draft({ headers: [{ key: '', value: 'blank row' }] }));
		r.markClean();
		expect(r.isDirty).toBe(false);
	});

	it('restores unsaved work as dirty and saved work as clean', () => {
		const a = new RequestState();
		a.restoreWorking({ draft: draft({ url: 'https://e.com/wip' }), dirty: true });
		expect(a.url).toBe('https://e.com/wip');
		expect(a.isDirty).toBe(true);

		const b = new RequestState();
		b.restoreWorking({ draft: draft({ url: 'https://e.com/saved' }), dirty: false });
		expect(b.isDirty).toBe(false);
	});
});

describe('snapshot / apply', () => {
	it('round-trips the persistent editor state', () => {
		const a = new RequestState();
		a.method = 'POST';
		a.url = 'https://api.example.com/p?x=1';
		a.body = '{"a":1}';
		a.bodyFormat = 'urlencoded';
		a.headers = [{ id: '1', key: 'X-A', value: '1' }];
		a.variables = [{ id: '2', key: 'T', value: 'v' }];
		a.timeoutSec = 12;
		a.sessionName = 's';
		a.environment = 'dev';
		a.authType = 'basic';
		a.authUsername = 'al';
		a.formFields = [
			{ id: '3', key: 'f', value: 'v', type: 'text', fileName: '', fileContent: '', fileReady: false, contentType: '' },
		];
		a.assertionRules = [{ id: '4', name: 'ok', kind: 'status_equals', target: '200' }];

		const snap = a.snapshot();
		const b = new RequestState();
		b.apply(snap);
		expect(b.snapshot()).toEqual(snap);
		expect(b.queryParams.map((p) => [p.key, p.value])).toEqual([['x', '1']]);
	});

	it('does not keep the previous request credentials when a draft is applied', () => {
		const r = new RequestState();
		r.authType = 'bearer';
		r.authToken = 'secret-token';
		r.authPassword = 'secret-pw';
		r.apply(draft());
		expect(r.authType).toBe('none');
		expect(r.authToken).toBe('');
		expect(r.authPassword).toBe('');
		expect(r.requestHeaders).not.toHaveProperty('Authorization');
	});

	it('restores auth type and username but asks for the secret again', () => {
		const r = new RequestState();
		r.apply(draft({ auth: { type: 'basic', username: 'al' } }));
		expect(r.authUsername).toBe('al');
		expect(r.authPassword).toBe('');
		expect(r.authNeedsReentry).toBe(true);
		r.authPassword = 'pw';
		expect(r.authNeedsReentry).toBe(false);
	});

	it('never serializes secrets', () => {
		const r = new RequestState();
		r.authType = 'basic';
		r.authUsername = 'al';
		r.authPassword = 'hunter2';
		r.authToken = 'tok-123';
		const json = serializeDraft(r.snapshot());
		expect(json).not.toContain('hunter2');
		expect(json).not.toContain('tok-123');
	});

	it('resets sessionNew and does not inject a Content-Type default', () => {
		const r = new RequestState();
		r.sessionNew = true;
		r.apply(draft());
		expect(r.sessionNew).toBe(false);
		expect(r.headers).toEqual([]);
	});

	it('restored file fields have no content and block Send until re-attached', async () => {
		const r = new RequestState();
		r.method = 'POST';
		r.apply(
			draft({
				method: 'POST',
				bodyFormat: 'form-data',
				formFields: [{ key: 'avatar', value: '', type: 'file', fileName: 'a.png', contentType: 'image/png', hasFile: true }],
			})
		);
		expect(r.formFields[0]).toMatchObject({ fileContent: '', fileReady: false });
		expect(r.blockedReason).toMatch(/"avatar"/);

		await r.attachFile(r.formFields[0].id, new File([new Uint8Array([1, 2, 3])], 'b.bin'));
		expect(r.formFields[0]).toMatchObject({ fileName: 'b.bin', fileContent: 'AQID', fileReady: true, contentType: 'application/octet-stream' });
		expect(r.blockedReason).toBe('');
	});
});

describe('query parameters and URL', () => {
	it('a hand-edited URL keeps disabled parameter rows', () => {
		const r = new RequestState();
		r.setUrl('https://e.com/p?a=1');
		r.queryParams.push({ id: 'off', key: 'old', value: 'x', enabled: false });
		r.setUrl('https://e.com/p?a=2&b=3');
		expect(r.queryParams.map((p) => [p.key, p.value, p.enabled])).toEqual([
			['a', '2', true],
			['old', 'x', false],
			['b', '3', true],
		]);
	});

	it('editing a parameter row rewrites the URL query and keeps the fragment', () => {
		const r = new RequestState();
		r.setUrl('https://e.com/p?a=1#top');
		r.queryParams[0].value = '{{ID}}';
		r.rebuildUrlFromParams();
		expect(r.url).toBe('https://e.com/p?a={{ID}}#top');
		r.queryParams[0].enabled = false;
		r.rebuildUrlFromParams();
		expect(r.url).toBe('https://e.com/p#top');
	});
});

describe('toRequestInput', () => {
	it('maps the editor state to the backend input', () => {
		const r = new RequestState();
		r.method = 'POST';
		r.url = 'https://e.com/p';
		r.body = '{}';
		r.headers = [
			{ id: '1', key: ' X-A ', value: '1' },
			{ id: '2', key: '', value: 'skipped' },
		];
		r.variables = [
			{ id: '3', key: ' T ', value: 'v' },
			{ id: '4', key: ' ', value: 'skipped' },
		];
		r.timeoutSec = 45;
		r.sessionName = 's';
		r.sessionNew = true;
		r.environment = 'dev';
		r.assertionRules = [{ id: 'a', name: 'ok', kind: 'status_equals', target: '200' }];
		expect(r.toRequestInput()).toEqual({
			method: 'POST',
			url: 'https://e.com/p',
			body: '{}',
			bodyFormat: 'raw',
			formFields: [],
			headers: { 'X-A': '1' },
			timeoutSec: 45,
			sessionName: 's',
			sessionNew: true,
			variables: { T: 'v' },
			environment: 'dev',
			insecure: false,
			noFollow: false,
			maxRedirects: 10,
			assertions: [{ name: 'ok', kind: 'status_equals', target: '200', expected: undefined }],
		});
	});

	it('sends the transport options and keeps them in drafts', () => {
		const r = new RequestState();
		r.insecure = true;
		r.followRedirects = false;
		r.maxRedirects = 5;
		expect(r.toRequestInput()).toMatchObject({ insecure: true, noFollow: true, maxRedirects: 5 });
		expect(r.snapshot().transport).toEqual({ insecure: true, followRedirects: false, maxRedirects: 5 });

		r.maxRedirects = null; // an empty number field
		expect(r.toRequestInput().maxRedirects).toBe(10);
		r.maxRedirects = 999;
		expect(r.toRequestInput().maxRedirects).toBe(50);

		const other = new RequestState();
		other.apply(r.snapshot());
		expect(other).toMatchObject({ insecure: true, followRedirects: false, maxRedirects: 50 });
		other.apply(emptyDraft());
		expect(other).toMatchObject({ insecure: false, followRedirects: true, maxRedirects: 10 });
	});

	it('changing a transport option makes the request dirty', () => {
		const r = new RequestState();
		expect(r.isDirty).toBe(false);
		r.insecure = true;
		expect(r.isDirty).toBe(true);
	});

	it('clamps the timeout and never sends a body for HEAD', () => {
		const r = new RequestState();
		r.method = 'HEAD';
		r.body = 'ignored';
		r.timeoutSec = null;
		expect(r.toRequestInput()).toMatchObject({ body: '', bodyFormat: 'raw', formFields: [], timeoutSec: 30 });
		r.timeoutSec = 9999;
		expect(r.toRequestInput().timeoutSec).toBe(300);
		expect(r.snapshot().timeoutSec).toBe(300);
	});

	it('keeps a GET body, and auth takes precedence over a manual Authorization header', () => {
		const r = new RequestState();
		r.body = '{"q":1}';
		r.headers = [{ id: '1', key: 'Authorization', value: 'manual' }];
		r.authType = 'bearer';
		r.authToken = 'tok';
		expect(r.bodyWarn).toMatch(/GET with body/);
		const input = r.toRequestInput();
		expect(input.body).toBe('{"q":1}');
		expect(input.headers).toEqual({ Authorization: 'Bearer tok' });
	});
});
