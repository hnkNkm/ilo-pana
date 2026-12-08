import { describe, expect, it } from 'vitest';
import { cycleIndex, indexAfterClose, indexForShortcut, tabTitle } from './tab-model';

describe('tabTitle', () => {
	it('is the saved name when there is one', () => {
		expect(tabTitle('get-pet', 'GET', 'https://e.com/x')).toBe('get-pet');
		expect(tabTitle('  ', 'GET', 'https://e.com/x')).toBe('GET /x');
	});

	it('is the method and path otherwise, without scheme, host or query', () => {
		expect(tabTitle(null, 'GET', 'https://api.example.com/pets/1?verbose=1#top')).toBe('GET /pets/1');
		expect(tabTitle(undefined, 'POST', 'http://localhost:8080/v1/login')).toBe('POST /v1/login');
		expect(tabTitle(null, 'DELETE', 'api.example.com/pets/9')).toBe('DELETE /pets/9');
	});

	it('falls back to the host when there is no path', () => {
		expect(tabTitle(null, 'GET', 'https://api.example.com')).toBe('GET api.example.com');
		expect(tabTitle(null, 'GET', 'https://api.example.com?x=1')).toBe('GET api.example.com');
	});

	it('understands a leading variable as scheme and host', () => {
		expect(tabTitle(null, 'GET', '{{BASE}}/login')).toBe('GET /login');
		expect(tabTitle(null, 'GET', 'https://{{HOST}}/pets/{{ID}}')).toBe('GET /pets/{{ID}}');
		expect(tabTitle(null, 'GET', '{{BASE_URL}}')).toBe('GET {{BASE_URL}}');
	});

	it('says New request for an empty URL and shortens long titles', () => {
		expect(tabTitle(null, 'GET', '')).toBe('New request');
		expect(tabTitle(null, 'GET', '   ')).toBe('New request');
		const long = tabTitle(null, 'GET', `https://e.com/${'a'.repeat(100)}`);
		expect(long.length).toBeLessThanOrEqual(32);
		expect(long.endsWith('…')).toBe(true);
	});
});

describe('indexAfterClose', () => {
	it('picks the right neighbour, else the left, else nothing', () => {
		expect(indexAfterClose(0, 3)).toBe(0);
		expect(indexAfterClose(1, 3)).toBe(1);
		expect(indexAfterClose(2, 3)).toBe(1);
		expect(indexAfterClose(0, 1)).toBe(-1);
	});
});

describe('indexForShortcut', () => {
	it('goes to the Nth tab, 9 meaning the last, and ignores tabs that do not exist', () => {
		expect(indexForShortcut(1, 3)).toBe(0);
		expect(indexForShortcut(3, 3)).toBe(2);
		expect(indexForShortcut(4, 3)).toBeNull();
		expect(indexForShortcut(9, 3)).toBe(2);
		expect(indexForShortcut(9, 12)).toBe(11);
		expect(indexForShortcut(0, 3)).toBeNull();
	});
});

describe('cycleIndex', () => {
	it('wraps around both ways', () => {
		expect(cycleIndex(2, 1, 3)).toBe(0);
		expect(cycleIndex(0, -1, 3)).toBe(2);
		expect(cycleIndex(1, 1, 3)).toBe(2);
		expect(cycleIndex(0, 1, 0)).toBe(0);
	});
});
