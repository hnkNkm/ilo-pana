import { describe, expect, it } from 'vitest';
import { duplicateKeys, newKeyValueRow } from './rows';

describe('duplicateKeys', () => {
	it('finds names used more than once, ignoring case and surrounding spaces', () => {
		const rows = [
			{ key: 'Accept' },
			{ key: ' accept ' },
			{ key: 'X-Other' },
			{ key: 'ACCEPT' },
		];
		expect([...duplicateKeys(rows)]).toEqual(['accept']);
	});

	it('ignores blank names and disabled rows', () => {
		expect(duplicateKeys([{ key: '' }, { key: ' ' }]).size).toBe(0);
		expect(duplicateKeys([{ key: 'A', enabled: true }, { key: 'a', enabled: false }]).size).toBe(0);
	});

	it('reports a name once however often it repeats', () => {
		expect(duplicateKeys([{ key: 'A' }, { key: 'a' }, { key: 'A' }].map((r) => ({ ...r }))).size).toBe(1);
	});
});

describe('newKeyValueRow', () => {
	it('creates enabled rows with distinct ids', () => {
		const a = newKeyValueRow('k', 'v');
		expect(a).toMatchObject({ key: 'k', value: 'v', enabled: true });
		expect(newKeyValueRow().id).not.toBe(a.id);
	});
});
