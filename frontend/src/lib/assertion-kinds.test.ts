import { describe, expect, it } from 'vitest';
import { defaultRule, fieldsAfterKindChange, findKind, kindLabel, placeholderFor, type KindInfo } from './assertion-kinds';

const kinds: KindInfo[] = [
	{ kind: 'status_equals', usesTarget: true, usesExpected: false, description: 'Target: exact status code, e.g. 200.' },
	{ kind: 'status_range', usesTarget: true, usesExpected: false, description: 'Target: status range, e.g. 200-299 or 2xx.' },
	{ kind: 'json_path_equals', usesTarget: true, usesExpected: true, description: 'Target: JSON path; Expected: value. Numbers compare exactly. With [*]: every match must equal it.' },
	{ kind: 'json_path_length', usesTarget: true, usesExpected: true, description: 'Target: JSON path of an array, string or object; Expected: N, >N, <N, >=N or <=N. With [*]: every match must satisfy it.' },
	{ kind: 'header_exists', usesTarget: true, usesExpected: false, description: 'Target: response header name (case-insensitive).' },
	{ kind: 'future_kind', usesTarget: false, usesExpected: false, description: 'Passes when something new happens.' },
];

describe('kindLabel', () => {
	it('humanizes kind ids, upper-casing JSON', () => {
		expect(kindLabel('status_equals')).toBe('Status equals');
		expect(kindLabel('json_path_not_exists')).toBe('JSON path not exists');
		expect(kindLabel('response_time_below')).toBe('Response time below');
		expect(kindLabel('body_matches')).toBe('Body matches');
		expect(kindLabel('mystery')).toBe('Mystery');
		expect(kindLabel('')).toBe('');
	});
});

describe('placeholderFor', () => {
	it('takes the hint for each input from the backend description', () => {
		expect(placeholderFor(kinds[0].description, 'target')).toBe('exact status code, e.g. 200');
		expect(placeholderFor(kinds[1].description, 'target')).toBe('status range, e.g. 200-299 or 2xx');
		expect(placeholderFor(kinds[2].description, 'target')).toBe('JSON path');
		expect(placeholderFor(kinds[2].description, 'expected')).toBe('value');
		expect(placeholderFor(kinds[3].description, 'target')).toBe('JSON path of an array, string or object');
		expect(placeholderFor(kinds[3].description, 'expected')).toBe('N, >N, <N, >=N or <=N');
		expect(placeholderFor(kinds[4].description, 'target')).toBe('response header name (case-insensitive)');
	});

	it('falls back to the field name when there is no hint', () => {
		expect(placeholderFor(kinds[5].description, 'target')).toBe('Target');
		expect(placeholderFor(kinds[5].description, 'expected')).toBe('Expected');
		expect(placeholderFor(kinds[0].description, 'expected')).toBe('Expected');
	});
});

describe('defaultRule / findKind', () => {
	it('starts with status_equals 200, or the first kind when that is gone', () => {
		expect(defaultRule(kinds)).toEqual({ kind: 'status_equals', target: '200' });
		expect(defaultRule(kinds.slice(2))).toEqual({ kind: 'json_path_equals', target: '' });
		expect(defaultRule([])).toEqual({ kind: 'status_equals', target: '' });
		expect(findKind(kinds, 'header_exists')?.usesTarget).toBe(true);
		expect(findKind(kinds, 'nope')).toBeUndefined();
	});
});

describe('fieldsAfterKindChange', () => {
	it('clears inputs the new kind does not use and keeps the rest', () => {
		const rule = { target: 'a.b', expected: '1' };
		expect(fieldsAfterKindChange(rule, kinds[0])).toEqual({ target: 'a.b', expected: '' });
		expect(fieldsAfterKindChange(rule, kinds[2])).toEqual({ target: 'a.b', expected: '1' });
		expect(fieldsAfterKindChange(rule, kinds[5])).toEqual({ target: '', expected: '' });
	});

	it('leaves values alone for a kind the backend does not know', () => {
		expect(fieldsAfterKindChange({ target: 'x', expected: 'y' }, undefined)).toEqual({ target: 'x', expected: 'y' });
	});
});
