import { describe, expect, it } from 'vitest';
import {
	applyCompletion,
	completionContext,
	describeVariable,
	isSecretVariable,
	matchVariableNames,
	mergeVariables,
	resolveVariables,
	rowsToVariableMap,
	scanVariables,
	SECRET_PLACEHOLDER,
	tokenAt,
} from './variables';

describe('scanVariables', () => {
	it('finds each {{NAME}} with its offsets, allowing inner whitespace', () => {
		const text = 'https://{{HOST}}/v1/{{ id }}?x={{a_1}}';
		const tokens = scanVariables(text);
		expect(tokens.map((t) => t.name)).toEqual(['HOST', 'id', 'a_1']);
		expect(text.slice(tokens[0].start, tokens[0].end)).toBe('{{HOST}}');
		expect(text.slice(tokens[1].start, tokens[1].end)).toBe('{{ id }}');
	});

	it('ignores anything the backend would not expand', () => {
		for (const text of ['{{1abc}}', '{{a-b}}', '{{a b}}', '{{}}', '{ {X} }', '{{X}', '{X}}', '${X}']) {
			expect(scanVariables(text).map((t) => t.name), text).toEqual([]);
		}
		// an extra brace in front: the inner {{X}} is still expanded by the backend
		expect(scanVariables('{{{X}}').map((t) => t.name)).toEqual(['X']);
		expect(scanVariables('')).toEqual([]);
	});

	it('tokenAt returns the token covering an offset, end exclusive', () => {
		const tokens = scanVariables('a{{X}}b');
		expect(tokenAt(tokens, 0)).toBeUndefined();
		expect(tokenAt(tokens, 1)?.name).toBe('X');
		expect(tokenAt(tokens, 5)?.name).toBe('X');
		expect(tokenAt(tokens, 6)).toBeUndefined();
	});
});

describe('merging and rows', () => {
	it('request variables override the environment', () => {
		expect(mergeVariables({ A: 'env', B: 'env' }, { B: 'req' })).toEqual({ A: 'env', B: 'req' });
	});

	it('builds the map from enabled, named rows only', () => {
		expect(
			rowsToVariableMap([
				{ key: ' A ', value: '1' },
				{ key: '', value: 'x' },
				{ key: 'B', value: '2', enabled: false },
				{ key: 'C', value: '3', enabled: true },
			])
		).toEqual({ A: '1', C: '3' });
	});
});

describe('isSecretVariable', () => {
	it('flags names built from secret-looking words in any casing style', () => {
		for (const name of ['TOKEN', 'API_KEY', 'db_password', 'apiKey', 'accessToken', 'CLIENT_SECRET', 'Bearer', 'private_key']) {
			expect(isSecretVariable(name), name).toBe(true);
		}
		for (const name of ['HOST', 'BASE_URL', 'userId', 'monkey', 'PORT', 'tokenizer']) {
			expect(isSecretVariable(name), name).toBe(false);
		}
	});
});

describe('resolveVariables', () => {
	it('substitutes defined variables and leaves undefined ones literal, reporting them once', () => {
		const r = resolveVariables('{{HOST}}/{{MISSING}}/{{MISSING}}/{{ID}}', { HOST: 'https://e.com', ID: '7' });
		expect(r.text).toBe('https://e.com/{{MISSING}}/{{MISSING}}/7');
		expect(r.undefinedNames).toEqual(['MISSING']);
		expect(r.masked).toBe(false);
	});

	it('masks secret-looking variables', () => {
		const r = resolveVariables('https://e.com/?t={{API_TOKEN}}&u={{USER}}', { API_TOKEN: 'sk-123', USER: 'ash' });
		expect(r.text).toBe(`https://e.com/?t=${SECRET_PLACEHOLDER}&u=ash`);
		expect(r.masked).toBe(true);
		expect(r.text).not.toContain('sk-123');
	});

	it('a variable defined as empty is defined', () => {
		const r = resolveVariables('a{{E}}b', { E: '' });
		expect(r).toEqual({ text: 'ab', undefinedNames: [], masked: false });
	});

	it('does not treat inherited object properties as variables', () => {
		expect(resolveVariables('{{toString}}', {}).undefinedNames).toEqual(['toString']);
		expect(describeVariable('constructor', {}).defined).toBe(false);
	});

	it('does not interpret $ patterns in values', () => {
		expect(resolveVariables('{{A}}', { A: '$&-$1' }).text).toBe('$&-$1');
	});
});

describe('describeVariable', () => {
	it('shows values, masks secrets and reports undefined names', () => {
		expect(describeVariable('A', { A: 'x' })).toEqual({ defined: true, display: 'x' });
		expect(describeVariable('API_KEY', { API_KEY: 'k' })).toEqual({ defined: true, display: SECRET_PLACEHOLDER });
		expect(describeVariable('Z', {})).toEqual({ defined: false, display: '' });
	});
});

describe('completionContext', () => {
	it('finds the open {{ before the caret and what was typed', () => {
		expect(completionContext('https://{{', 10)).toEqual({ start: 8, query: '' });
		expect(completionContext('https://{{HO', 12)).toEqual({ start: 8, query: 'HO' });
		expect(completionContext('x={{ ba', 7)).toEqual({ start: 2, query: 'ba' });
	});

	it('is null outside of an open {{', () => {
		expect(completionContext('{{DONE}}', 8)).toBeNull();
		expect(completionContext('{{DONE}} and more', 17)).toBeNull();
		expect(completionContext('plain', 5)).toBeNull();
		expect(completionContext('{ {', 3)).toBeNull();
		expect(completionContext('{{a-b', 5)).toBeNull();
	});

	it('works with the caret in the middle of the text', () => {
		const text = 'a {{HO}} b';
		expect(completionContext(text, 6)).toEqual({ start: 2, query: 'HO' });
	});
});

describe('matchVariableNames', () => {
	const names = ['HOST', 'ID', 'hostname', 'BASE_HOST', 'TOKEN', 'ID'];
	it('lists everything alphabetically for an empty query, deduplicated', () => {
		expect(matchVariableNames(names, '')).toEqual(['BASE_HOST', 'HOST', 'hostname', 'ID', 'TOKEN']);
	});

	it('puts prefix matches before other substring matches, case-insensitively', () => {
		expect(matchVariableNames(names, 'ho')).toEqual(['HOST', 'hostname', 'BASE_HOST']);
		expect(matchVariableNames(names, 'zzz')).toEqual([]);
	});

	it('limits the list', () => {
		const many = Array.from({ length: 30 }, (_, i) => `V${i}`);
		expect(matchVariableNames(many, 'v', 5)).toHaveLength(5);
	});
});

describe('applyCompletion', () => {
	it('replaces the typed prefix with the full variable and puts the caret after it', () => {
		const text = 'https://{{HO/path';
		const ctx = completionContext(text, 12)!;
		expect(applyCompletion(text, 12, ctx, 'HOST')).toEqual({ text: 'https://{{HOST}}/path', caret: 16 });
	});

	it('does not double braces that already follow the caret', () => {
		const text = 'a {{H}} b';
		const ctx = completionContext(text, 5)!;
		expect(applyCompletion(text, 5, ctx, 'HOST')).toEqual({ text: 'a {{HOST}} b', caret: 10 });
		const spaced = 'a {{H }} b';
		const ctx2 = completionContext(spaced, 5)!;
		expect(applyCompletion(spaced, 5, ctx2, 'HOST').text).toBe('a {{HOST}} b');
	});
});
