import { beforeEach, describe, expect, it, vi } from 'vitest';
import { emptyDraft } from '../request-draft';

vi.mock('../notify', () => ({ notify: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() } }));
vi.mock('./confirm.svelte', () => ({ confirm: { ask: vi.fn() } }));

vi.mock('../app-client', () => ({
	sendRequest: vi.fn(),
	cancelRequest: vi.fn(),
	assertionKinds: vi.fn(),
	sensitiveHeaderRules: vi.fn(),
	getEnvironment: vi.fn(),
	saveEnvironment: vi.fn(),
	captureSources: vi.fn(),
	readClipboard: vi.fn(),
	writeClipboard: vi.fn(),
	openImportFile: vi.fn(),
	saveResponseToFile: vi.fn(),
	exportCollectionToFile: vi.fn(),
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
import { isSensitiveHeader, resetSensitiveRules } from '../sensitive-headers';
import { confirm } from './confirm.svelte';
import { AppState } from './app.svelte';
import { RequestState } from './request.svelte';
import { TabsState } from './tabs.svelte';

const sendRequest = vi.mocked(client.sendRequest);
const ask = vi.mocked(confirm.ask);

const responseData = {
	statusCode: 200,
	status: '200 OK',
	proto: 'HTTP/1.1',
	url: 'https://e.com',
	headers: [{ name: 'A', value: 'b' }],
	contentType: '',
	sizeBytes: 0,
	truncated: false,
	body: '',
	isBinary: false,
	elapsedMs: 7,
	timing: { dnsMs: 0, connectMs: 0, tlsMs: 0, firstByteMs: 0, downloadMs: 0, totalMs: 0 },
	request: { method: 'GET', url: 'https://e.com', headers: [], bodySize: 0, body: '', bodyIsBinary: false },
	redirects: [],
	cookies: [],
};

function response(statusCode = 200, body = '{}', assertions: unknown[] = []) {
	return {
		response: { ...responseData, statusCode, body },
		assertions,
	} as unknown as client.ExecuteResult;
}

let req: RequestState;
let app: AppState;

beforeEach(() => {
	vi.resetAllMocks();
	ask.mockResolvedValue(true);
	req = new RequestState();
	req.url = 'https://e.com/start';
	req.markClean();
	app = new AppState(new TabsState(req));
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
		req.formFields = [{ id: '1', key: 'f', value: '', type: 'file', fileName: '', fileContent: '', fileReady: false, contentType: '' }];
		await app.send();
		expect(sendRequest).not.toHaveBeenCalled();
	});

	it('sends the assertion rules with the request and shows the results that come back with the response', async () => {
		req.assertionRules = [{ id: '1', name: 'ok', kind: 'status_equals', target: '200' }];
		const results = [{ rule: { name: 'ok', kind: 'status_equals', target: '200' }, passed: true, message: 'ok' }];
		sendRequest.mockResolvedValueOnce(response(200, '{}', results));
		await app.send();
		expect(sendRequest.mock.calls[0][0].assertions).toEqual([{ name: 'ok', kind: 'status_equals', target: '200', expected: undefined }]);
		expect(app.lastResult).toMatchObject({ kind: 'response', statusCode: 200, assertionResults: results });
	});

	it('a response without assertion results shows none', async () => {
		sendRequest.mockResolvedValueOnce({ response: { ...responseData, elapsedMs: 1 } } as unknown as client.ExecuteResult);
		await app.send();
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
		vi.mocked(client.readClipboard).mockResolvedValue('curl x');
		req.url = 'https://e.com/mine';
		ask.mockResolvedValueOnce(false);
		await app.importFromClipboard('curl');
		expect(req.url).toBe('https://e.com/mine');
		await app.importFromClipboard('curl');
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
		vi.mocked(client.readClipboard).mockResolvedValue('curl -F ...');
		await app.importFromClipboard('curl');
		expect(req.bodyFormat).toBe('form-data');
		expect(req.formFields.map((f) => [f.key, f.type, f.fileReady])).toEqual([['name', 'text', false], ['avatar', 'file', false]]);
		expect(req.blockedReason).toMatch(/"avatar"/);
		expect(notify.warning).toHaveBeenCalledWith(expect.stringContaining('choose "a.png" again'));
		expect(notify.success).toHaveBeenCalled();
	});

	it('Copy as cURL sends the full request input so the backend can resolve variables', async () => {
		vi.mocked(client.writeClipboard).mockResolvedValue(undefined);
		vi.mocked(client.generateCurl).mockResolvedValueOnce('curl x');
		req.url = 'https://{{HOST}}/a';
		req.environment = 'dev';
		req.variables = [{ id: '1', key: 'HOST', value: 'h' }];
		await app.copyAsCurl();
		expect(vi.mocked(client.generateCurl).mock.calls[0][0]).toMatchObject({ url: 'https://{{HOST}}/a', environment: 'dev', variables: { HOST: 'h' } });
	});
});

describe('file import and export', () => {
	it('imports a collection picked in the native dialog, asking before replacing one', async () => {
		app.collections = [collection('pokemon')];
		vi.mocked(client.openImportFile).mockResolvedValue({ name: 'c.json', content: '{"name":"pokemon","requests":[]}' });
		ask.mockResolvedValueOnce(false);
		expect(await app.importFromFile('collection')).toBe(false);
		expect(client.importCollection).not.toHaveBeenCalled();
		expect(await app.importFromFile('collection')).toBe(true);
		expect(client.importCollection).toHaveBeenCalledWith('{"name":"pokemon","requests":[]}');
	});

	it('a cancelled dialog does nothing and shows nothing', async () => {
		vi.mocked(client.openImportFile).mockResolvedValue(null);
		expect(await app.importFromFile('openapi')).toBe(false);
		expect(client.importOpenAPI).not.toHaveBeenCalled();
		expect(notify.error).not.toHaveBeenCalled();
		expect(notify.success).not.toHaveBeenCalled();
	});

	it('imports an OpenAPI file from the dialog', async () => {
		vi.mocked(client.openImportFile).mockResolvedValue({ name: 'api.yaml', content: 'openapi: 3.0.0' });
		vi.mocked(client.importOpenAPI).mockResolvedValue(3);
		expect(await app.importFromFile('openapi')).toBe(true);
		expect(client.importOpenAPI).toHaveBeenCalledWith('openapi: 3.0.0', '');
		expect(notify.success).toHaveBeenCalledWith(expect.stringContaining('3'));
	});

	it('dropped files are detected by content: collection, OpenAPI, cURL', async () => {
		const file = (name: string, content: string) => new File([content], name);
		vi.mocked(client.importOpenAPI).mockResolvedValue(1);
		expect(await app.importDroppedFile(file('spec.json', '{"openapi":"3.0.0"}'))).toBe(true);
		expect(client.importOpenAPI).toHaveBeenCalled();
		expect(client.importCollection).not.toHaveBeenCalled();

		expect(await app.importDroppedFile(file('c.json', '{"name":"n","requests":[]}'))).toBe(true);
		expect(client.importCollection).toHaveBeenCalled();

		vi.mocked(client.importCurl).mockResolvedValue({ method: 'GET', url: 'https://e.com/dropped', headers: {} } as unknown as client.CurlRequest);
		expect(await app.importDroppedFile(file('r.sh', "curl 'https://e.com/dropped'"))).toBe(true);
		expect(req.url).toBe('https://e.com/dropped');
	});

	it('dropped files that are not importable are reported', async () => {
		expect(await app.importDroppedFile(new File(['x'], 'photo.png'))).toBe(false);
		expect(notify.error).toHaveBeenCalledWith(expect.stringContaining('photo.png'));
	});

	it('exports a collection to a file and reports the path; cancelling is silent', async () => {
		const c = collection('pokemon', 'a');
		vi.mocked(client.exportCollectionToFile).mockResolvedValueOnce('/tmp/pokemon.json');
		expect(await app.exportCollectionToFile(c)).toBe(true);
		expect(notify.success).toHaveBeenCalledWith(expect.stringContaining('/tmp/pokemon.json'));

		vi.mocked(client.exportCollectionToFile).mockResolvedValueOnce('');
		vi.mocked(notify.success).mockClear();
		expect(await app.exportCollectionToFile(c)).toBe(false);
		expect(notify.success).not.toHaveBeenCalled();
	});

	it('saves a response through the native dialog and surfaces failures', async () => {
		vi.mocked(client.saveResponseToFile).mockResolvedValueOnce('/tmp/r.json');
		await app.saveResponse('{}', false, 'r.json');
		expect(client.saveResponseToFile).toHaveBeenCalledWith('{}', false, 'r.json');
		await app.saveResponse('AQID', true, 'r.bin');
		expect(client.saveResponseToFile).toHaveBeenLastCalledWith('AQID', true, 'r.bin');
		expect(notify.success).toHaveBeenCalledWith(expect.stringContaining('/tmp/r.json'));

		vi.mocked(client.saveResponseToFile).mockRejectedValueOnce(new Error('disk full'));
		await app.saveResponse('{}', false, 'r.json');
		expect(notify.error).toHaveBeenCalledWith('disk full');
	});

	it('clipboard export uses the native clipboard', async () => {
		vi.mocked(client.exportCollection).mockResolvedValueOnce('{"name":"p"}');
		await app.exportCollection(collection('p'));
		expect(client.writeClipboard).toHaveBeenCalledWith('{"name":"p"}');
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

	it('saving over an existing request does not ask again once the caller confirmed it', async () => {
		app.collections = [collection('pokemon', 'get-pikachu')];
		req.url = 'https://e.com';
		ask.mockClear();
		expect(await app.saveCurrentRequest('pokemon', 'get-pikachu', { overwriteConfirmed: true })).toBe(true);
		expect(ask).not.toHaveBeenCalled();
		expect(client.saveRequest).toHaveBeenCalledTimes(1);
	});

	it('importing a collection over an existing name asks; failures become toasts', async () => {
		app.collections = [collection('pokemon')];
		vi.mocked(client.readClipboard).mockResolvedValue('{"name":"pokemon","requests":[]}');
		ask.mockResolvedValueOnce(false);
		expect(await app.importFromClipboard('collection')).toBe(false);
		expect(client.importCollection).not.toHaveBeenCalled();

		vi.mocked(client.importCollection).mockRejectedValueOnce(new Error('bad json'));
		expect(await app.importFromClipboard('collection')).toBe(false);
		expect(notify.error).toHaveBeenCalledWith('bad json');
	});

	it('copy-as-cURL reports success and failure as toasts without touching the response', async () => {
		const writeText = vi.mocked(client.writeClipboard).mockResolvedValue(undefined);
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

describe('sensitive header rules', () => {
	it('come from the backend; a failure keeps the built-in defaults', async () => {
		vi.mocked(client.sensitiveHeaderRules).mockResolvedValueOnce({ exact: ['x-custom'], suffixes: [] });
		await app.refreshSensitiveHeaders();
		expect(isSensitiveHeader('X-Custom')).toBe(true);
		expect(isSensitiveHeader('Authorization')).toBe(false);

		resetSensitiveRules();
		vi.mocked(client.sensitiveHeaderRules).mockRejectedValueOnce(new Error('offline'));
		await app.refreshSensitiveHeaders();
		expect(isSensitiveHeader('Authorization')).toBe(true);
		expect(notify.error).not.toHaveBeenCalled();
	});
});

describe('assertion kinds', () => {
	it('are loaded from the backend, and a failure is reported without breaking the app', async () => {
		const kinds = [{ kind: 'status_equals', usesTarget: true, usesExpected: false, description: 'Target: code.' }];
		vi.mocked(client.assertionKinds).mockResolvedValueOnce(kinds);
		await app.refreshAssertionKinds();
		expect(app.assertionKinds).toEqual(kinds);

		vi.mocked(client.assertionKinds).mockRejectedValueOnce(new Error('offline'));
		await app.refreshAssertionKinds();
		expect(app.assertionKinds).toEqual(kinds);
		expect(notify.error).toHaveBeenCalledWith(expect.stringContaining('offline'));
	});
});

describe('AppState restore', () => {
	it('loading a saved request restores the full editor state', async () => {
		await app.loadSavedRequest({
			name: 'r',
			method: 'POST',
			url: 'https://e.com/f',
			bodyFormat: 'urlencoded',
			formFields: [{ key: 'a', value: 'b' }],
			timeoutSec: 60,
			sessionName: 's',
			environment: 'dev',
			assertions: [{ kind: 'status_equals', target: '200' }],
			auth: { type: 'basic', username: 'al' },
		} as unknown as client.SavedRequest);
		expect(req).toMatchObject({ method: 'POST', bodyFormat: 'urlencoded', timeoutSec: 60, sessionName: 's', environment: 'dev', authType: 'basic', authUsername: 'al' });
		expect(req.formFields.map((f) => [f.key, f.value])).toEqual([['a', 'b']]);
		expect(req.assertionRules.map((r) => [r.kind, r.target])).toEqual([['status_equals', '200']]);
		expect(req.authNeedsReentry).toBe(true);
	});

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

describe('variables for previews and completion', () => {
	it('merges the selected environment with the request variables, request winning, disabled rows ignored', async () => {
		vi.mocked(client.getEnvironment).mockResolvedValueOnce({ name: 'dev', variables: { HOST: 'dev.example.com', ID: 'env' } } as never);
		req.environment = 'dev';
		req.variables = [
			{ id: '1', key: 'ID', value: 'req', enabled: true },
			{ id: '2', key: 'OFF', value: 'x', enabled: false },
		];
		await app.syncEnvironmentVariables();
		expect(app.variables).toEqual({ HOST: 'dev.example.com', ID: 'req' });
		expect(app.variableNames.sort()).toEqual(['HOST', 'ID']);
	});

	it('clears the environment part when none is selected or it cannot be loaded', async () => {
		vi.mocked(client.getEnvironment).mockResolvedValueOnce({ name: 'dev', variables: { A: '1' } } as never);
		req.environment = 'dev';
		await app.syncEnvironmentVariables();
		expect(app.environmentVariables).toEqual({ A: '1' });
		req.environment = '';
		await app.syncEnvironmentVariables();
		expect(app.environmentVariables).toEqual({});
		vi.mocked(client.getEnvironment).mockRejectedValueOnce(new Error('gone'));
		req.environment = 'broken';
		await app.syncEnvironmentVariables();
		expect(app.environmentVariables).toEqual({});
	});

	it('ignores a slow answer for an environment that is no longer selected', async () => {
		let release!: (env: unknown) => void;
		vi.mocked(client.getEnvironment).mockReturnValueOnce(new Promise((resolve) => (release = resolve)) as never);
		req.environment = 'slow';
		const first = app.syncEnvironmentVariables();
		vi.mocked(client.getEnvironment).mockResolvedValueOnce({ name: 'fast', variables: { F: '1' } } as never);
		req.environment = 'fast';
		await app.syncEnvironmentVariables();
		release({ name: 'slow', variables: { S: '1' } });
		await first;
		expect(app.environmentVariables).toEqual({ F: '1' });
	});
});

describe('history entries', () => {
	it('deleteHistoryEntry removes one request and keeps the rest', async () => {
		sendRequest.mockResolvedValue(response());
		req.url = 'https://e.com/one';
		await app.send();
		req.url = 'https://e.com/two';
		await app.send();
		expect(app.history.map((h) => h.url)).toEqual(['https://e.com/two', 'https://e.com/one']);
		app.deleteHistoryEntry(app.history[0]);
		expect(app.history.map((h) => h.url)).toEqual(['https://e.com/one']);
	});
});

describe('which saved request the editor came from', () => {
	const saved = { name: 'get-pet', method: 'GET', url: 'https://e.com/pets/1' } as unknown as client.SavedRequest;

	it('is remembered when a request is loaded from a collection, and forgotten for other loads', async () => {
		await app.loadSavedRequest(saved, 'api');
		expect(app.savedAs).toEqual({ collection: 'api', name: 'get-pet' });
		await app.restoreHistory({ ...emptyDraft(), url: 'https://e.com/old', timestamp: 1 });
		expect(app.savedAs).toBeNull();
	});

	it('follows a successful save, but not a declined overwrite', async () => {
		vi.mocked(client.saveRequest).mockResolvedValue(undefined as never);
		vi.mocked(client.listCollections).mockResolvedValue([]);
		await app.saveCurrentRequest(' mine ', ' req ');
		expect(app.savedAs).toEqual({ collection: 'mine', name: 'req' });
	});
});

describe('captures after a response', () => {
	function withCaptures(captures: unknown[]) {
		return { ...response(), captures } as unknown as client.ExecuteResult;
	}

	it('writes values into the selected environment on disk and says so', async () => {
		req.environment = 'dev';
		vi.mocked(client.getEnvironment).mockResolvedValue({ name: 'dev', variables: { HOST: 'h', TOKEN: 'old' } } as never);
		vi.mocked(client.saveEnvironment).mockResolvedValue(undefined as never);
		sendRequest.mockResolvedValueOnce(
			withCaptures([
				{ variable: 'TOKEN', ok: true, value: 'abc', message: '' },
				{ variable: 'MISSING', ok: false, value: '', message: 'no match' },
			])
		);
		await app.send();
		expect(client.saveEnvironment).toHaveBeenCalledWith('dev', { HOST: 'h', TOKEN: 'abc' });
		expect(notify.success).toHaveBeenCalledWith('Captured TOKEN → env dev');
		expect(app.lastResult).toMatchObject({ kind: 'response', capturedTo: { kind: 'environment', name: 'dev' } });
		expect(app.lastResult.kind === 'response' && app.lastResult.captures).toHaveLength(2);
	});

	it('without an environment the values go into the request variables, updating a row of that name', async () => {
		req.variables = [{ id: '1', key: 'TOKEN', value: 'old', enabled: false }];
		sendRequest.mockResolvedValueOnce(
			withCaptures([
				{ variable: 'TOKEN', ok: true, value: 'new', message: '' },
				{ variable: 'ID', ok: true, value: '7', message: '' },
			])
		);
		await app.send();
		expect(client.saveEnvironment).not.toHaveBeenCalled();
		expect(req.variables.map((v) => [v.key, v.value, v.enabled])).toEqual([
			['TOKEN', 'new', true],
			['ID', '7', true],
		]);
		expect(notify.success).toHaveBeenCalledWith('Captured TOKEN, ID → request variables');
		expect(app.lastResult).toMatchObject({ capturedTo: { kind: 'variables' } });
	});

	it('writes nothing when every rule failed, and reports a failed environment save without claiming success', async () => {
		sendRequest.mockResolvedValueOnce(withCaptures([{ variable: 'A', ok: false, value: '', message: 'no match' }]));
		await app.send();
		expect(notify.success).not.toHaveBeenCalled();
		expect(app.lastResult).toMatchObject({ capturedTo: null });

		req.environment = 'dev';
		vi.mocked(client.getEnvironment).mockRejectedValue(new Error('disk full'));
		sendRequest.mockResolvedValueOnce(withCaptures([{ variable: 'A', ok: true, value: '1', message: '' }]));
		await app.send();
		expect(notify.error).toHaveBeenCalledWith(expect.stringContaining('disk full'));
		expect(app.lastResult).toMatchObject({ capturedTo: null });
	});

	it('a failed request captures nothing', async () => {
		sendRequest.mockRejectedValueOnce(new Error('connection refused'));
		await app.send();
		expect(client.saveEnvironment).not.toHaveBeenCalled();
	});
});

describe('request tabs', () => {
	function deferred<T>() {
		let resolve!: (value: T) => void;
		const promise = new Promise<T>((r) => (resolve = r));
		return { promise, resolve };
	}

	it('a request keeps running in its tab while another tab is shown, and results never mix', async () => {
		const slow = deferred<client.ExecuteResult>();
		sendRequest.mockReturnValueOnce(slow.promise);
		const tabA = app.tab;
		req.url = 'https://e.com/a';
		const sending = app.send();
		expect(tabA.isLoading).toBe(true);

		app.newTab();
		const tabB = app.tab;
		expect(tabB).not.toBe(tabA);
		expect(app.isLoading).toBe(false); // the shown tab is idle
		tabB.req.url = 'https://e.com/b';
		sendRequest.mockResolvedValueOnce(response(404, 'b-body'));
		await app.send();
		expect(app.lastResult).toMatchObject({ kind: 'response', statusCode: 404, body: 'b-body' });
		expect(tabA.isLoading).toBe(true);

		slow.resolve(response(200, 'a-body'));
		await sending;
		expect(tabA.lastResult).toMatchObject({ kind: 'response', statusCode: 200, body: 'a-body' });
		expect(tabB.lastResult).toMatchObject({ statusCode: 404, body: 'b-body' });
		// switching shows each tab's own result
		app.tabs.activate(tabA.id);
		expect(app.lastResult).toMatchObject({ body: 'a-body' });
		app.tabs.activate(tabB.id);
		expect(app.lastResult).toMatchObject({ body: 'b-body' });
	});

	it('cancel only stops the shown tab', async () => {
		const never = new Promise<client.ExecuteResult>(() => {});
		sendRequest.mockReturnValue(never);
		vi.mocked(client.cancelRequest).mockResolvedValue(true);
		const tabA = app.tab;
		req.url = 'https://e.com/a';
		void app.send();
		app.newTab();
		app.tab.req.url = 'https://e.com/b';
		void app.send();
		expect(tabA.isLoading && app.tab.isLoading).toBe(true);
		app.cancel(); // tab B is shown
		await Promise.resolve();
		await Promise.resolve();
		expect(app.tab.isLoading).toBe(false);
		expect(app.tab.lastResult.kind).toBe('cancelled');
		expect(tabA.isLoading).toBe(true);
		expect(tabA.lastResult.kind).toBe('none');
	});

	it('history is shared and records each tab\'s request', async () => {
		sendRequest.mockResolvedValue(response());
		req.url = 'https://e.com/a';
		await app.send();
		app.newTab();
		app.tab.req.url = 'https://e.com/b';
		await app.send();
		expect(app.history.map((h) => h.url)).toEqual(['https://e.com/b', 'https://e.com/a']);
	});

	it('opening from history goes to the shown tab, or to a new one', async () => {
		const entry = { ...emptyDraft(), url: 'https://e.com/old', timestamp: 1 };
		await app.restoreHistory(entry);
		expect(app.tabs.all).toHaveLength(1);
		expect(req.url).toBe('https://e.com/old');
		await app.restoreHistory({ ...entry, url: 'https://e.com/other' }, true);
		expect(app.tabs.all).toHaveLength(2);
		expect(app.tab.req.url).toBe('https://e.com/other');
		expect(req.url).toBe('https://e.com/old'); // the first tab is untouched
		await app.loadSavedRequest({ name: 'get-pet', method: 'GET', url: 'https://e.com/pets' } as unknown as client.SavedRequest, 'api', true);
		expect(app.tabs.all).toHaveLength(3);
		expect(app.tab.title).toBe('get-pet');
		expect(app.savedAs).toEqual({ collection: 'api', name: 'get-pet' });
	});

	it('closing a tab with unsent edits asks first; a clean tab closes at once', async () => {
		app.newTab();
		const dirty = app.tab;
		dirty.req.url = 'https://e.com/edited';
		ask.mockResolvedValueOnce(false);
		await app.closeTab(dirty.id);
		expect(app.tabs.all).toHaveLength(2);
		expect(ask).toHaveBeenCalledWith(expect.objectContaining({ title: 'Close tab with unsaved changes?' }));
		ask.mockResolvedValueOnce(true);
		await app.closeTab(dirty.id);
		expect(app.tabs.all).toHaveLength(1);

		app.newTab();
		const clean = app.tab;
		ask.mockClear();
		await app.closeTab(clean.id);
		expect(ask).not.toHaveBeenCalled();
		expect(app.tabs.all).toHaveLength(1);
	});

	it('closing a tab cancels its request in flight', async () => {
		sendRequest.mockReturnValue(new Promise<client.ExecuteResult>(() => {}));
		vi.mocked(client.cancelRequest).mockResolvedValue(true);
		app.newTab();
		const running = app.tab;
		running.req.url = 'https://e.com/slow';
		void app.send();
		expect(running.isLoading).toBe(true);
		ask.mockResolvedValue(true);
		await app.closeTab(running.id);
		await vi.waitFor(() => expect(running.isLoading).toBe(false));
		expect(app.tabs.all).toHaveLength(1);
	});

	it('captures from a response are written for the tab that sent it, not the one shown now', async () => {
		const slow = deferred<client.ExecuteResult>();
		sendRequest.mockReturnValueOnce(slow.promise);
		const tabA = app.tab;
		req.url = 'https://e.com/login';
		const sending = app.send();
		app.newTab();
		slow.resolve({ ...response(), captures: [{ variable: 'TOKEN', ok: true, value: 'abc', message: '' }] } as unknown as client.ExecuteResult);
		await sending;
		expect(tabA.req.variables.map((v) => [v.key, v.value])).toEqual([['TOKEN', 'abc']]);
		expect(app.tab.req.variables).toEqual([]);
	});
});
