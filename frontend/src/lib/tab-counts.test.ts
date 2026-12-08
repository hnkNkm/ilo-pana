import { describe, expect, it } from 'vitest';
import { countActiveRows } from './tab-counts';

describe('countActiveRows', () => {
	it('counts named, enabled rows only', () => {
		expect(
			countActiveRows([
				{ key: 'a', enabled: true },
				{ key: 'b', enabled: false },
				{ key: ' ', enabled: true },
				{ key: 'c' },
				{ key: '' },
			])
		).toBe(2);
		expect(countActiveRows([])).toBe(0);
	});
});
