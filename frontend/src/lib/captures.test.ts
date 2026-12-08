import { describe, expect, it } from 'vitest';
import {
	activeCaptureRules,
	captureProblems,
	captureTarget,
	captureToast,
	capturedValues,
	defaultCapture,
	describeTarget,
	expressionAfterSourceChange,
	isValidVariableName,
	mergeIntoEnvironment,
	mergeIntoRows,
	shownCaptureValue,
	type CaptureSourceInfo,
	type DraftCapture,
} from './captures';

const sources: CaptureSourceInfo[] = [
	{ source: 'json_path', label: 'JSON path', usesExpression: true, expressionHint: 'data.token', description: '' },
	{ source: 'header', label: 'Header', usesExpression: true, expressionHint: 'ETag', description: '' },
	{ source: 'status', label: 'Status code', usesExpression: false, expressionHint: '', description: '' },
	{ source: 'body_regex', label: 'Body regex', usesExpression: true, expressionHint: 'id=(\\d+)', description: '' },
];
const rule = (variable: string, source = 'json_path', expression = ''): DraftCapture => ({ variable, source, expression });

describe('isValidVariableName', () => {
	it('accepts what {{NAME}} can refer to', () => {
		for (const ok of ['TOKEN', '_x', 'a1', 'A_b_9']) expect(isValidVariableName(ok), ok).toBe(true);
		for (const bad of ['', '1a', 'a-b', 'a b', 'é', 'a.b', '{{A}}']) expect(isValidVariableName(bad), bad).toBe(false);
	});
});

describe('defaultCapture and source changes', () => {
	it('starts from the first source the backend lists', () => {
		expect(defaultCapture(sources)).toEqual({ variable: '', source: 'json_path', expression: '' });
		expect(defaultCapture([])).toEqual({ variable: '', source: 'json_path', expression: '' });
	});

	it('clears an expression the new source does not use', () => {
		expect(expressionAfterSourceChange(sources, 'status', 'data.id')).toBe('');
		expect(expressionAfterSourceChange(sources, 'header', 'data.id')).toBe('data.id');
		expect(expressionAfterSourceChange(sources, 'unknown', 'x')).toBe('x');
	});
});

describe('captureProblems', () => {
	it('flags invalid names, repeated names (on the later row) and missing expressions', () => {
		const rows = [rule('TOKEN', 'json_path', 'data.token'), rule('bad-name', 'status'), rule('TOKEN', 'header', ''), rule('X', 'body_regex', '  '), rule('', 'header', '')];
		const p = captureProblems(rows, sources);
		expect(p[0]).toEqual({ variable: '', expression: '' });
		expect(p[1].variable).toContain('letters, digits and underscores');
		expect(p[2].variable).toContain('captured twice');
		expect(p[2].expression).toBe('Header needs an expression.');
		expect(p[3].expression).toBe('Body regex needs an expression.');
		expect(p[4]).toEqual({ variable: '', expression: '' }); // a blank row is simply not sent
	});

	it('lets a JSON path be empty and a status need no expression', () => {
		const p = captureProblems([rule('A', 'json_path', ''), rule('B', 'status', '')], sources);
		expect(p.every((x) => x.variable === '' && x.expression === '')).toBe(true);
	});
});

describe('activeCaptureRules', () => {
	it('sends every named row, trimmed, and skips blank ones', () => {
		expect(activeCaptureRules([rule(' T ', 'header', 'ETag'), rule('  '), rule('bad-name', 'status')])).toEqual([
			{ variable: 'T', source: 'header', expression: 'ETag' },
			{ variable: 'bad-name', source: 'status', expression: '' },
		]);
	});
});

describe('where captured values go', () => {
	it('is the selected environment, else the request variables', () => {
		expect(captureTarget('dev')).toEqual({ kind: 'environment', name: 'dev' });
		expect(captureTarget('')).toEqual({ kind: 'variables' });
		expect(describeTarget(captureTarget('dev'))).toBe('environment "dev"');
		expect(describeTarget(captureTarget(''))).toBe("this request's variables");
	});

	it('takes only successful values, the last one per name', () => {
		const results = [
			{ variable: 'A', ok: true, value: '1', message: '' },
			{ variable: 'B', ok: false, value: '', message: 'no match' },
			{ variable: 'A', ok: true, value: '2', message: '' },
		];
		expect(capturedValues(results)).toEqual({ A: '2' });
	});

	it('writes into an environment without losing its other variables', () => {
		expect(mergeIntoEnvironment({ HOST: 'h', A: 'old' }, { A: 'new', B: 'b' })).toEqual({ HOST: 'h', A: 'new', B: 'b' });
	});

	it('updates and enables an existing variable row, appends new ones, and does not mutate', () => {
		const rows = [
			{ key: 'A', value: 'old', enabled: false },
			{ key: 'KEEP', value: 'k', enabled: true },
		];
		const make = (key: string, value: string) => ({ key, value, enabled: true });
		const out = mergeIntoRows(rows, { A: 'new', B: 'b' }, make);
		expect(out).toEqual([
			{ key: 'A', value: 'new', enabled: true },
			{ key: 'KEEP', value: 'k', enabled: true },
			{ key: 'B', value: 'b', enabled: true },
		]);
		expect(rows[0]).toEqual({ key: 'A', value: 'old', enabled: false });
	});

	it('words the toast with names only', () => {
		expect(captureToast(['TOKEN'], captureTarget('dev'))).toBe('Captured TOKEN → env dev');
		expect(captureToast(['A', 'B'], captureTarget(''))).toBe('Captured A, B → request variables');
	});
});

describe('shownCaptureValue', () => {
	it('masks secret-looking names until revealed', () => {
		expect(shownCaptureValue('API_TOKEN', 'sk-1', false)).toBe('•••');
		expect(shownCaptureValue('API_TOKEN', 'sk-1', true)).toBe('sk-1');
		expect(shownCaptureValue('USER_ID', '42', false)).toBe('42');
	});
});
