import { describe, expect, it } from 'vitest';
import { charIndexAt, charLeft, overlaySegments, tokenTooltip } from './var-field';

describe('overlaySegments', () => {
	const vars = { HOST: 'e.com' };

	it('marks defined and undefined variables and keeps the text whole', () => {
		const text = 'https://{{HOST}}/{{ID}}?x=1';
		const segs = overlaySegments(text, vars);
		expect(segs.map((s) => s.text).join('')).toBe(text);
		expect(segs.filter((s) => s.kind !== 'plain').map((s) => [s.text, s.kind])).toEqual([
			['{{HOST}}', 'defined'],
			['{{ID}}', 'undefined'],
		]);
	});

	it('is a single plain segment without variables and empty for empty text', () => {
		expect(overlaySegments('plain', vars)).toEqual([{ text: 'plain', kind: 'plain' }]);
		expect(overlaySegments('', vars)).toEqual([]);
	});

	it('handles variables at the very start and end', () => {
		expect(overlaySegments('{{HOST}}{{HOST}}', vars).map((s) => s.kind)).toEqual(['defined', 'defined']);
	});
});

describe('tokenTooltip', () => {
	it('shows the value, masks secrets and explains undefined variables', () => {
		expect(tokenTooltip('HOST', { HOST: 'e.com' })).toBe('{{HOST}} = e.com');
		expect(tokenTooltip('EMPTY', { EMPTY: '' })).toBe('{{EMPTY}} = (empty)');
		expect(tokenTooltip('API_TOKEN', { API_TOKEN: 'sk-1' })).toBe('{{API_TOKEN}} = •••');
		expect(tokenTooltip('NOPE', {})).toContain('is not defined');
	});

	it('shortens very long values', () => {
		const tip = tokenTooltip('BIG', { BIG: 'x'.repeat(500) });
		expect(tip.length).toBeLessThan(120);
		expect(tip.endsWith('…')).toBe(true);
	});
});

describe('pointer mapping', () => {
	const m = { charWidth: 8, paddingLeft: 12, scrollLeft: 0 };
	it('maps x to a character index and back', () => {
		expect(charIndexAt(12, m)).toBe(0);
		expect(charIndexAt(19, m)).toBe(0);
		expect(charIndexAt(20, m)).toBe(1);
		expect(charIndexAt(5, m)).toBe(0);
		expect(charLeft(3, m)).toBe(36);
	});

	it('accounts for horizontal scrolling', () => {
		const scrolled = { ...m, scrollLeft: 80 };
		expect(charIndexAt(12, scrolled)).toBe(10);
		expect(charLeft(10, scrolled)).toBe(12);
	});

	it('copes with unmeasured fonts', () => {
		expect(charIndexAt(100, { charWidth: 0, paddingLeft: 0, scrollLeft: 0 })).toBe(0);
	});
});
