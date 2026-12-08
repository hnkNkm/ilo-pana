import { describe, expect, it } from 'vitest';
import { moveHighlight, suggestUrls } from './url-suggest';

const history = ['https://api.example.com/users', 'https://pokeapi.co/api/v2/pokemon/pikachu', 'http://localhost:8080/Health'];

describe('suggestUrls', () => {
	it('matches substrings case-insensitively, keeping history order', () => {
		expect(suggestUrls(history, 'API')).toEqual(['https://api.example.com/users', 'https://pokeapi.co/api/v2/pokemon/pikachu']);
		expect(suggestUrls(history, 'health')).toEqual(['http://localhost:8080/Health']);
		expect(suggestUrls(history, 'nomatch')).toEqual([]);
	});

	it('suggests the most recent URLs for an empty query, up to the limit', () => {
		expect(suggestUrls(history, '')).toEqual(history);
		expect(suggestUrls(history, '  ', 2)).toEqual(history.slice(0, 2));
	});

	it('does not suggest what is already typed', () => {
		expect(suggestUrls(history, 'https://api.example.com/users')).toEqual([]);
		expect(suggestUrls(history, 'https://api.example.com/user')).toEqual(['https://api.example.com/users']);
	});
});

describe('moveHighlight', () => {
	it('starts at the first (down) or last (up) item and wraps', () => {
		expect(moveHighlight(-1, 1, 3)).toBe(0);
		expect(moveHighlight(-1, -1, 3)).toBe(2);
		expect(moveHighlight(2, 1, 3)).toBe(0);
		expect(moveHighlight(0, -1, 3)).toBe(2);
		expect(moveHighlight(1, 1, 3)).toBe(2);
	});

	it('has no highlight without suggestions', () => {
		expect(moveHighlight(0, 1, 0)).toBe(-1);
	});
});
