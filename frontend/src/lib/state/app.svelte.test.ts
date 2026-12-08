import { beforeEach, describe, expect, it, vi } from 'vitest';
import { emptyDraft } from '../request-draft';

vi.mock('../notify', () => ({ notify: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() } }));
vi.mock('./confirm.svelte', () => ({ confirm: { ask: vi.fn() } }));

vi.mock('../app-client', () => ({
	sendRequest: vi.fn(),
	cancelRequest: vi.fn(),
	evaluateAssertions: vi.fn(),
	generateCurl: vi.fn(),
	newAssertionRule: (p: object) => ({ ...p }),
	listCollections: vi.fn(),
	getCollection: vi.fn(),
	listEnvironments: vi.fn(),
	deleteCollection: vi.fn(),
	deleteRequest: vi.fn(),
	exportCollection: vi.fn(),
	importCollection: vi.fn(),
	importCurl: vi.fn(),
	importOpenAPI: vi.fn(),
	newSavedRequest: (p: unknown) => p,
	saveRequest: vi.fn(),
}));

import * as client from '../app-client';
import { notify } from '../notify';
import { confirm } from './confirm.svelte';
import { AppState } from './app.svelte';
import { RequestState } from './request.svelte';

const sendRequest = vi.mocked(client.sendRequest);
const ask = vi.mocked(confirm.ask);

function response(statusCode = 200, body = '{}') {
	return { statusCode, elapsedMs: 7, body, headers: { A: 'b' } } as unknown as Awaited<ReturnType<typeof client.sendRequest>>;
}

let req: RequestState;
let app: AppState;

beforeEach(() => {
	vi.resetAllMocks();
	ask.mockResolvedValue(true);
	req = new RequestState();
	req.url = 'https://e.com/start';
	req.markClean();
	app = new AppState(req);
});

describe('AppState.send', () => {
	it('records the request as it was when Send was pressed, even if edited meanwhile', async () => {
		req.url = 'https://e.com/original';
		let release!: () => void;
		sendRequest.mockImplementation(() => new Promise((res) => (release = () => res(response()))));
		const sending = app.send();
		req.url = 'https://e.com/edited';
		release();
		await sending;
		expect(app.history[0].url).toBe('https://e.com/original');
		expect(app.history[0].outcome).toEqual({ status: 200, elapsedMs: 7 });
		expect(app.lastResult).toMatchObject({ kind: 'response', statusCode: 200 });
	});

	it('records failures, shows the error and clears the old response', async () => {
		sendRequest.mockResolvedValueOnce(response());
		await app.send();
		expect(app.lastResult.kind).toBe('response');

		sendRequest.mockRejectedValueOnce(new Error('connection refused'));
		await app.send();
		expect(app.lastResult).toEqual({ kind: 'error', message: 'connection refused' });
		expect(app.history[0].outcome?.status).toBe('error');
		expect(app.isLoading).toBe(false);
	});

	it('"new session" applies to one send only, success or failure', async () => {
		req.sessionNew = true;
		sendRequest.mockResolvedValueOnce(response());
		await app.send();
		expect(sendRequest.mock.calls[0][0].sessionNew).toBe(true);
		expect(req.sessionNew).toBe(false);

		req.sessionNew = true;
		sendRequest.mockRejectedValueOnce(new Error('x'));
		await app.send();
		expect(req.sessionNew).toBe(false);
	});

	it('does not send while loading, with an empty URL, or with a blocked form', async () => {
		req.url = '  ';
		await app.send();
		expect(sendRequest).not.toHaveBeenCalled();

		req.url = 'https://e.com';
		req.method = 'POST';
		req.bodyFormat = 'form-data';
		req.formFields = [{ id: '1', key: 'f', value: '', type: 'file', fileName: '', fileContent: [], fileReady: false, contentType: '' }];
		await app.send();
		expect(sendRequest).not.toHaveBeenCalled();
	});

	it('reports assertion evaluation failures without losing the response', async () => {
		req.assertionRules = [{ id: '1', name: '', kind: 'status_equals', target: '200' }];
		sendRequest.mockResolvedValueOnce(response());
		vi.mocked(client.evaluateAssertions).mockRejectedValueOnce(new Error('bad rule'));
		await app.send();
		expect(req.assertionError).toBe('bad rule');
		expect(app.lastResult).toMatchObject({ kind: 'response', assertionResults: [] });
	});
});

function collection(name: string, ...requests: string[]) {
	return { name, requests: requests.map((r) => ({ name: r, method: 'GET', url: 'u' })) } as unknown as client.Collection;
}

describe('draft protection', () => {
	it('asks before replacing an edited request and keeps it when declined', async () => {
		req.url = 'https://e.com/mine';
		ask.mockResolvedValueOnce(false);
		await app.restoreHistory({ ...emptyDraft(), url: 'https://e.com/other', timestamp: 1 });
		expect(ask).toHaveBeenCalledTimes(1);
		expect(req.url).toBe('https://e.com/mine');

		await app.restoreHistory({ ...emptyDraft(), url: 'https://e.com/other', timestamp: 1 });
		expect(req.url).toBe('https://e.com/other');
		expect(req.isDirty).toBe(false);
	});

	it('does not ask while the editor is clean, and a sent request counts as safe', async () => {
		await app.restoreHistory({ ...emptyDraft(), url: 'https://e.com/a', timestamp: 1 });
		expect(ask).not.toHaveBeenCalled();

		req.url = 'https://e.com/typed';
		expect(req.isDirty).toBe(true);
		sendRequest.mockResolvedValueOnce(response());
		await app.send();
		expect(req.isDirty).toBe(false);
		await app.restoreHistory({ ...emptyDraft(), url: 'https://e.com/b', timestamp: 2 });
		expect(ask).not.toHaveBeenCalled();
	});

	it('edits made while a request is in flight stay unsaved', async () => {
		req.url = 'https://e.com/sent';
		let release!: () => void;
		sendRequest.mockImplementation(() => new Promise((res) => (release = () => res(response()))));
		const sending = app.send();
		req.url = 'https://e.com/edited-meanwhile';
		release();
		await sending;
		expect(req.isDirty).toBe(true);
	});

	it('importing a cURL command into a dirty editor asks first', async () => {
		vi.mocked(client.importCurl).mockResolvedValue({ method: 'POST', url: 'https://e.com/c', headers: {}, body: '' } as unknown as client.CurlRequest);
		Object.defineProperty(globalThis, 'navigator', { value: { clipboard: { readText: async () => 'curl x', writeText: vi.fn() } }, configurable: true });
		req.url = 'https://e.com/mine';
		ask.mockResolvedValueOnce(false);
		await app.importCurlFromClipboard();
		expect(req.url).toBe('https://e.com/mine');
		await app.importCurlFromClipboard();
		expect(req.url).toBe('https://e.com/c');
	});
});

describe('cURL import and export', () => {
	it('imports a multipart command: file parts must be re-attached, warnings become a toast', async () => {
		vi.mocked(client.importCurl).mockResolvedValue({
			method: 'POST',
			url: 'https://e.com/up',
			headers: {},
			bodyFormat: 'multipart',
			formFields: [
				{ key: 'name', value: 'alice', isFile: false },
				{ key: 'avatar', isFile: true, fileName: 'a.png', contentType: 'image/png' },
			],
			warnings: ['form field "avatar": choose "a.png" again'],
		} as unknown as client.CurlRequest);
		Object.defineProperty(globalThis, 'navigator', { value: { clipboard: { readText: async () => 'curl -F ...', writeText: vi.fn() } }, configurable: true });
		await app.importCurlFromClipboard();
		expect(req.bodyFormat).toBe('form-data');
		expect(req.formFields.map((f) => [f.key, f.type, f.fileReady])).toEqual([['name', 'text', false], ['avatar', 'file', false]]);
		expect(req.blockedReason).toMatch(/"avatar"/);
		expect(notify.warning).toHaveBeenCalledWith(expect.stringContaining('choose "a.png" again'));
		expect(notify.success).toHaveBeenCalled();
	});

	it('Copy as cURL sends the full request input so the backend can resolve variables', async () => {
		Object.defineProperty(globalThis, 'navigator', { value: { clipboard: { readText: async () => '', writeText: vi.fn().mockResolvedValue(undefined) } }, configurable: true });
		vi.mocked(client.generateCurl).mockResolvedValueOnce('curl x');
		req.url = 'https://{{HOST}}/a';
		req.environment = 'dev';
		req.variables = [{ id: '1', key: 'HOST', value: 'h' }];
		await app.copyAsCurl();
		expect(vi.mocked(client.generateCurl).mock.calls[0][0]).toMatchObject({ url: 'https://{{HOST}}/a', environment: 'dev', variables: { HOST: 'h' } });
	});
});

describe('destructive actions', () => {
	it('clearing history needs confirmation', async () => {
		sendRequest.mockResolvedValueOnce(response());
		req.url = 'https://e.com';
		await app.send();
		ask.mockResolvedValueOnce(false);
		await app.clearHistory();
		expect(app.history).toHaveLength(1);
		await app.clearHistory();
		expect(app.history).toHaveLength(0);
	});

	it('deleting a collection or request is skipped when declined', async () => {
		const c = collection('pokemon', 'a', 'b');
		ask.mockResolvedValue(false);
		expect(await app.removeCollection(c)).toBe(false);
		expect(await app.removeSavedRequest(c, c.requests[0])).toBe(false);
		expect(client.deleteCollection).not.toHaveBeenCalled();
		expect(client.deleteRequest).not.toHaveBeenCalled();

		ask.mockResolvedValue(true);
		vi.mocked(client.listCollections).mockResolvedValue([]);
		expect(await app.removeCollection(c)).toBe(true);
		expect(client.deleteCollection).toHaveBeenCalledWith('pokemon');
		expect(notify.success).toHaveBeenCalled();
	});

	it('saving over an existing request asks; a new name does not', async () => {
		app.collections = [collection('pokemon', 'get-pikachu')];
		req.url = 'https://e.com';
		ask.mockResolvedValueOnce(false);
		expect(await app.saveCurrentRequest('pokemon', 'get-pikachu')).toBe(false);
		expect(client.saveRequest).not.toHaveBeenCalled();

		expect(await app.saveCurrentRequest('pokemon', 'get-pikachu')).toBe(true);
		expect(client.saveRequest).toHaveBeenCalledTimes(1);

		ask.mockClear();
		expect(await app.saveCurrentRequest('pokemon', 'brand-new')).toBe(true);
		expect(ask).not.toHaveBeenCalled();
		expect(req.isDirty).toBe(false);
	});

	it('importing a collection over an existing name asks; failures become toasts', async () => {
		app.collections = [collection('pokemon')];
		Object.defineProperty(globalThis, 'navigator', { value: { clipboard: { readText: async () => '{"name":"pokemon","requests":[]}', writeText: vi.fn() } }, configurable: true });
		ask.mockResolvedValueOnce(false);
		expect(await app.importCollectionFromClipboard()).toBe(false);
		expect(client.importCollection).not.toHaveBeenCalled();

		vi.mocked(client.importCollection).mockRejectedValueOnce(new Error('bad json'));
		expect(await app.importCollectionFromClipboard()).toBe(false);
		expect(notify.error).toHaveBeenCalledWith('bad json');
	});

	it('copy-as-cURL reports success and failure as toasts without touching the response', async () => {
		const writeText = vi.fn().mockResolvedValue(undefined);
		Object.defineProperty(globalThis, 'navigator', { value: { clipboard: { readText: async () => '', writeText } }, configurable: true });
		vi.mocked(client.generateCurl).mockResolvedValueOnce('curl x');
		sendRequest.mockResolvedValueOnce(response());
		req.url = 'https://e.com';
		await app.send();
		await app.copyAsCurl();
		expect(writeText).toHaveBeenCalledWith('curl x');
		expect(notify.success).toHaveBeenCalled();

		vi.mocked(client.generateCurl).mockRejectedValueOnce(new Error('nope'));
		await app.copyAsCurl();
		expect(notify.error).toHaveBeenCalledWith('nope');
		expect(app.lastResult.kind).toBe('response');
	});
});

describe('cancellation', () => {
	it('Cancel leaves the loading state at once, shows a neutral result and records "cancelled"', async () => {
		let requestId = '';
		sendRequest.mockImplementation((input) => {
			requestId = input.requestId ?? '';
			return new Promise(() => {}); // the backend never answers
		});
		vi.mocked(client.cancelRequest).mockResolvedValue(true);
		req.sessionNew = true;

		const sending = app.send();
		expect(app.isLoading).toBe(true);
		app.cancel();
		await sending;

		expect(app.isLoading).toBe(false);
		expect(app.lastResult).toEqual({ kind: 'cancelled' });
		expect(app.history[0].outcome?.status).toBe('cancelled');
		expect(requestId).not.toBe('');
		expect(client.cancelRequest).toHaveBeenCalledWith(requestId);
		expect(req.sessionNew).toBe(false);
		expect(notify.error).not.toHaveBeenCalled();
	});

	it('a response that arrives after Cancel is ignored', async () => {
		let answer!: () => void;
		sendRequest.mockImplementation(() => new Promise((res) => (answer = () => res(response()))));
		vi.mocked(client.cancelRequest).mockResolvedValue(true);
		const sending = app.send();
		app.cancel();
		await sending;
		answer();
		await Promise.resolve();
		expect(app.lastResult).toEqual({ kind: 'cancelled' });
	});

	it('the backend reporting "request cancelled" is not an error', async () => {
		sendRequest.mockRejectedValueOnce(new Error('request cancelled'));
		await app.send();
		expect(app.lastResult).toEqual({ kind: 'cancelled' });
		expect(app.history[0].outcome?.status).toBe('cancelled');
	});

	it('Cancel does nothing while idle, and can send again afterwards', async () => {
		app.cancel();
		expect(client.cancelRequest).not.toHaveBeenCalled();

		sendRequest.mockImplementationOnce(() => new Promise(() => {}));
		vi.mocked(client.cancelRequest).mockResolvedValue(true);
		const first = app.send();
		app.cancel();
		await first;
		sendRequest.mockResolvedValueOnce(response());
		await app.send();
		expect(app.lastResult.kind).toBe('response');
	});

	it('retries the backend cancel once when it raced ahead of the request registration', async () => {
		vi.useFakeTimers();
		try {
			sendRequest.mockImplementationOnce(() => new Promise(() => {}));
			vi.mocked(client.cancelRequest).mockResolvedValueOnce(false).mockResolvedValueOnce(true);
			const sending = app.send();
			app.cancel();
			await sending;
			await vi.advanceTimersByTimeAsync(150);
			expect(client.cancelRequest).toHaveBeenCalledTimes(2);
		} finally {
			vi.useRealTimers();
		}
	});
});

describe('AppState restore', () => {
	it('restoring history applies the draft and clears the result', async () => {
		sendRequest.mockResolvedValueOnce(response());
		await app.send();
		await app.restoreHistory({ ...emptyDraft(), url: 'https://e.com/old', timestamp: 1 });
		expect(req.url).toBe('https://e.com/old');
		expect(app.lastResult.kind).toBe('none');
	});

	it('refreshEnvironments drops a selection that no longer exists', async () => {
		req.environment = 'gone';
		vi.mocked(client.listEnvironments).mockResolvedValueOnce(['dev']);
		await app.refreshEnvironments();
		expect(app.environments).toEqual(['dev']);
		expect(req.environment).toBe('');
	});
});
