import { describe, expect, it } from 'vitest';
import { collectionNameFromJson, collectionOptions, saveNotice, wouldOverwriteRequest, wouldReplaceCollection } from './collection-rules';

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

describe('collectionOptions', () => {
	const collections = [{ name: 'pokemon' }, { name: 'Pokedex' }, { name: 'billing' }, { name: 'my-pokemon-tests' }];

	it('lists every collection for an empty field, without a create choice', () => {
		expect(collectionOptions(collections, '').map((o) => o.name)).toEqual(['pokemon', 'Pokedex', 'billing', 'my-pokemon-tests']);
		expect(collectionOptions(collections, '').every((o) => o.kind === 'existing')).toBe(true);
	});

	it('puts prefix matches first and offers to create what is typed', () => {
		const options = collectionOptions(collections, 'poke');
		expect(options).toEqual([
			{ kind: 'existing', name: 'pokemon' },
			{ kind: 'existing', name: 'Pokedex' },
			{ kind: 'existing', name: 'my-pokemon-tests' },
			{ kind: 'new', name: 'poke' },
		]);
	});

	it('does not offer to create a name that exists exactly, but does for one differing in case', () => {
		expect(collectionOptions(collections, 'pokemon').some((o) => o.kind === 'new')).toBe(false);
		expect(collectionOptions(collections, 'POKEMON').some((o) => o.kind === 'new')).toBe(true);
	});

	it('offers only to create when nothing matches, and trims what was typed', () => {
		expect(collectionOptions(collections, '  fresh  ')).toEqual([{ kind: 'new', name: 'fresh' }]);
		expect(collectionOptions([], '')).toEqual([]);
	});
});

describe('saveNotice', () => {
	const collections = [{ name: 'api', requests: [{ name: 'get-pet' }] }];

	it('warns about replacing a request of the same name', () => {
		expect(saveNotice(collections, 'api', 'get-pet')).toMatchObject({ kind: 'overwrite' });
		expect(saveNotice(collections, ' api ', ' get-pet ').text).toContain('replaces it');
	});

	it('says when a collection will be created or a request added', () => {
		expect(saveNotice(collections, 'new', 'x')).toMatchObject({ kind: 'new-collection', text: 'A new collection "new" will be created.' });
		expect(saveNotice(collections, 'api', 'list-pets')).toMatchObject({ kind: 'add' });
	});

	it('says nothing while the form is incomplete', () => {
		expect(saveNotice(collections, '', 'x').kind).toBe('none');
		expect(saveNotice(collections, 'api', '').kind).toBe('none');
	});
});
