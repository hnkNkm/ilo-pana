import { describe, expect, it } from 'vitest';
import { newAssertionRule, toRequestParams, type SendRequestInput } from './app-client';

function input(over: Partial<SendRequestInput> = {}): SendRequestInput {
	return {
		method: 'POST',
		url: 'https://e.com',
		body: 'b',
		bodyFormat: 'raw',
		formFields: [],
		headers: { A: '1' },
		timeoutSec: 12,
		sessionName: 's',
		sessionNew: true,
		variables: { V: 'v' },
		environment: 'dev',
		...over,
	};
}

describe('toRequestParams', () => {
	it('maps scalar fields and converts seconds to milliseconds', () => {
		const p = toRequestParams(input());
		expect(p).toMatchObject({
			Method: 'POST',
			URL: 'https://e.com',
			Body: 'b',
			BodyFormat: '',
			Headers: { A: '1' },
			TimeoutMs: 12000,
			SessionName: 's',
			SessionNew: true,
			Variables: { V: 'v' },
			Environment: 'dev',
		});
	});

	it('maps body formats to the backend names', () => {
		expect(toRequestParams(input({ bodyFormat: 'form-data' })).BodyFormat).toBe('multipart');
		expect(toRequestParams(input({ bodyFormat: 'urlencoded' })).BodyFormat).toBe('urlencoded');
	});

	it('drops unnamed form fields and only carries file data for file fields', () => {
		const p = toRequestParams(
			input({
				bodyFormat: 'form-data',
				formFields: [
					{ key: ' name ', value: 'v', type: 'text', fileName: 'stale.txt', fileContent: [1], contentType: '' },
					{ key: 'file', value: '', type: 'file', fileName: 'a.bin', fileContent: [1, 2], contentType: 'x/y' },
					{ key: ' ', value: 'skipped', type: 'text', fileName: '', fileContent: [], contentType: '' },
				],
			})
		);
		expect(p.FormFields).toHaveLength(2);
		expect(p.FormFields[0]).toMatchObject({ key: 'name', isFile: false, fileName: '', fileContent: [] });
		expect(p.FormFields[1]).toMatchObject({ key: 'file', isFile: true, fileName: 'a.bin', fileContent: [1, 2] });
	});
});

describe('newAssertionRule', () => {
	it('carries the rule name', () => {
		expect(newAssertionRule({ name: 'ok', kind: 'status_equals', target: '200' })).toMatchObject({ name: 'ok', kind: 'status_equals', target: '200' });
	});
});
