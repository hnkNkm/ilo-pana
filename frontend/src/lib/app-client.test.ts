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
		insecure: false,
		noFollow: false,
		maxRedirects: 10,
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
					{ key: ' name ', value: 'v', type: 'text', fileName: 'stale.txt', fileContent: 'AQ==', contentType: '' },
					{ key: 'file', value: '', type: 'file', fileName: 'a.bin', fileContent: 'AQI=', contentType: 'x/y' },
					{ key: ' ', value: 'skipped', type: 'text', fileName: '', fileContent: '', contentType: '' },
				],
			})
		);
		expect(p.formFields).toHaveLength(2);
		expect(p.formFields[0]).toMatchObject({ key: 'name', isFile: false, fileName: '', fileContent: '' });
		// base64 string, not a number array: the backend decodes it into bytes
		expect(p.formFields[1]).toMatchObject({ key: 'file', isFile: true, fileName: 'a.bin', fileContent: 'AQI=' });
	});
});

describe('assertions travel with the request', () => {
	it('maps rules to backend rules, keeping their names', () => {
		const p = toRequestParams(input({ assertions: [{ name: 'ok', kind: 'status_equals', target: '200' }, { kind: 'json_path_equals', target: 'a', expected: '1' }] }));
		expect(p.assertions.map((r) => [r.name, r.kind, r.target, r.expected])).toEqual([
			['ok', 'status_equals', '200', undefined],
			[undefined, 'json_path_equals', 'a', '1'],
		]);
		expect(toRequestParams(input()).assertions).toEqual([]);
	});

	it('Copy as cURL params never carry file content', () => {
		const p = toCurlParams(input({ bodyFormat: 'form-data', formFields: [{ key: 'f', value: '', type: 'file', fileName: 'a.png', fileContent: 'AQ==', contentType: 'image/png' }] }));
		expect(p.formFields[0]).toMatchObject({ isFile: true, fileName: 'a.png', fileContent: '' });
	});
});

describe('toCurlParams', () => {
	it('carries the resolved-by-backend inputs: environment, variables, body format and fields', () => {
		const p = toCurlParams(
			input({
				bodyFormat: 'form-data',
				formFields: [
					{ key: ' a ', value: '{{V}}', type: 'text', fileName: '', fileContent: '', contentType: '' },
					{ key: ' ', value: 'skipped', type: 'text', fileName: '', fileContent: '', contentType: '' },
					{ key: 'f', value: '', type: 'file', fileName: 'a.png', fileContent: 'AQ==', contentType: 'image/png' },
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
