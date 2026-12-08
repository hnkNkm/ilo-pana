import { beforeEach, describe, expect, it, vi } from 'vitest';
import { emptyDraft } from '../request-draft';

vi.mock('../app-client', () => ({
	sendRequest: vi.fn(),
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
import { AppState } from './app.svelte';
import { RequestState } from './request.svelte';

const sendRequest = vi.mocked(client.sendRequest);

function response(statusCode = 200, body = '{}') {
	return { statusCode, elapsedMs: 7, body, headers: { A: 'b' } } as unknown as Awaited<ReturnType<typeof client.sendRequest>>;
}

let req: RequestState;
let app: AppState;

beforeEach(() => {
	vi.resetAllMocks();
	req = new RequestState();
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

describe('AppState restore', () => {
	it('restoring history applies the draft and clears the result', async () => {
		sendRequest.mockResolvedValueOnce(response());
		await app.send();
		app.restoreHistory({ ...emptyDraft(), url: 'https://e.com/old', timestamp: 1 });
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
