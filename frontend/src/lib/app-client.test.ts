import { describe, expect, it } from 'vitest';
import { newAssertionRule, toCurlParams, toRequestParams, type SendRequestInput } from './app-client';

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
			method: 'POST',
			url: 'https://e.com',
			body: 'b',
			bodyFormat: '',
			headers: { A: '1' },
			timeoutMs: 12000,
			sessionName: 's',
			sessionNew: true,
			variables: { V: 'v' },
			environment: 'dev',
		});
	});

	it('maps body formats to the backend names', () => {
		expect(toRequestParams(input({ bodyFormat: 'form-data' })).bodyFormat).toBe('multipart');
		expect(toRequestParams(input({ bodyFormat: 'urlencoded' })).bodyFormat).toBe('urlencoded');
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
		expect(p.formFields).toHaveLength(2);
		expect(p.formFields[0]).toMatchObject({ key: 'name', isFile: false, fileName: '', fileContent: [] });
		expect(p.formFields[1]).toMatchObject({ key: 'file', isFile: true, fileName: 'a.bin', fileContent: [1, 2] });
	});
});

describe('toCurlParams', () => {
	it('carries the resolved-by-backend inputs: environment, variables, body format and fields', () => {
		const p = toCurlParams(
			input({
				bodyFormat: 'form-data',
				formFields: [
					{ key: ' a ', value: '{{V}}', type: 'text', fileName: '', fileContent: [], contentType: '' },
					{ key: ' ', value: 'skipped', type: 'text', fileName: '', fileContent: [], contentType: '' },
					{ key: 'f', value: '', type: 'file', fileName: 'a.png', fileContent: [1], contentType: 'image/png' },
				],
			})
		);
		expect(p).toMatchObject({ method: 'POST', url: 'https://e.com', headers: { A: '1' }, bodyFormat: 'multipart', environment: 'dev', variables: { V: 'v' } });
		expect(p.formFields.map((f) => [f.key, f.isFile, f.fileName])).toEqual([['a', false, ''], ['f', true, 'a.png']]);
	});
});

describe('newAssertionRule', () => {
	it('carries the rule name', () => {
		expect(newAssertionRule({ name: 'ok', kind: 'status_equals', target: '200' })).toMatchObject({ name: 'ok', kind: 'status_equals', target: '200' });
	});
});
