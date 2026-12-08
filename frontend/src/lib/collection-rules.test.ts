import { describe, expect, it } from 'vitest';
import { collectionNameFromJson, wouldOverwriteRequest, wouldReplaceCollection } from './collection-rules';

const collections = [{ name: 'pokemon', requests: [{ name: 'get-pikachu' }] }];

describe('collectionNameFromJson', () => {
	it('reads the name of an exported collection', () => {
		expect(collectionNameFromJson('{"name":" pokemon ","requests":[]}')).toBe('pokemon');
	});

	it('returns null for unreadable or nameless input', () => {
		expect(collectionNameFromJson('not json')).toBeNull();
		expect(collectionNameFromJson('{"requests":[]}')).toBeNull();
		expect(collectionNameFromJson('{"name":"  "}')).toBeNull();
		expect(collectionNameFromJson('[]')).toBeNull();
		expect(collectionNameFromJson('null')).toBeNull();
	});
});

describe('wouldOverwriteRequest', () => {
	it('detects a same-named request in the same collection only', () => {
		expect(wouldOverwriteRequest(collections, 'pokemon', 'get-pikachu')).toBe(true);
		expect(wouldOverwriteRequest(collections, ' pokemon ', ' get-pikachu ')).toBe(true);
		expect(wouldOverwriteRequest(collections, 'pokemon', 'other')).toBe(false);
		expect(wouldOverwriteRequest(collections, 'digimon', 'get-pikachu')).toBe(false);
		expect(wouldOverwriteRequest(collections, '', 'get-pikachu')).toBe(false);
	});
});

describe('wouldReplaceCollection', () => {
	it('detects an existing collection of the same name', () => {
		expect(wouldReplaceCollection(collections, 'pokemon')).toBe(true);
		expect(wouldReplaceCollection(collections, 'new')).toBe(false);
		expect(wouldReplaceCollection(collections, null)).toBe(false);
	});
});
