import { afterEach, describe, expect, it } from 'vitest';
import { isSensitiveHeader, resetSensitiveRules, setSensitiveRules } from './sensitive-headers';

afterEach(resetSensitiveRules);

// The same vectors as internal/sensitive/sensitive_test.go.
describe('isSensitiveHeader (default rules mirror Go)', () => {
	it('flags credentials, cookies, API keys and tokens, case-insensitively', () => {
		for (const name of [
			'Authorization',
			'authorization',
			'Proxy-Authorization',
			'Cookie',
			'Set-Cookie',
			'X-Api-Key',
			'X-Auth-Token',
			'X-Access-Token',
			'X-Secret-Key',
			'X-CSRF-Token',
			'X-Refresh-Token',
			'X-Service-Api-Key',
			'X-Client-Secret',
			'X-DB-PASSWORD',
		]) {
			expect(isSensitiveHeader(name), name).toBe(true);
		}
	});

	it('leaves ordinary headers alone', () => {
		for (const name of ['Content-Type', 'Accept', 'X-Request-Id', 'User-Agent', 'Keyboard', 'Tokenizer', 'ETag']) {
			expect(isSensitiveHeader(name), name).toBe(false);
		}
	});
});

describe('setSensitiveRules', () => {
	it('uses the backend rules once loaded', () => {
		setSensitiveRules({ exact: ['X-Custom'], suffixes: ['-pin'] });
		expect(isSensitiveHeader('x-custom')).toBe(true);
		expect(isSensitiveHeader('X-User-Pin')).toBe(true);
		expect(isSensitiveHeader('Authorization')).toBe(false);
	});
});
