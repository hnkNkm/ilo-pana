import { describe, expect, it } from 'vitest';
import { clampRatio, DEFAULT_SPLIT_RATIO, KEY_STEP, KEY_STEP_LARGE, MIN_PANE_PX, parseRatio, percent, ratioAfterKey, ratioBounds, ratioFromPointer } from './split';

describe('parseRatio', () => {
	it('reads a stored ratio and falls back to the default for anything unusable', () => {
		expect(parseRatio('0.35')).toBe(0.35);
		for (const bad of [null, undefined, '', ' ', 'abc', '0', '1', '-0.2', '1.5', 'NaN']) {
			expect(parseRatio(bad as string | null | undefined), String(bad)).toBe(DEFAULT_SPLIT_RATIO);
		}
	});
});

describe('ratioBounds', () => {
	it('keeps both panes at the minimum height', () => {
		const b = ratioBounds(800, 8);
		expect(b.min * (800 - 8)).toBeCloseTo(MIN_PANE_PX);
		expect((1 - b.max) * (800 - 8)).toBeCloseTo(MIN_PANE_PX);
	});

	it('allows only the middle in a container too small for two panes', () => {
		expect(ratioBounds(300)).toEqual({ min: 0.5, max: 0.5 });
		expect(ratioBounds(0)).toEqual({ min: DEFAULT_SPLIT_RATIO, max: DEFAULT_SPLIT_RATIO });
	});
});

describe('clampRatio and pointer', () => {
	const b = { min: 0.2, max: 0.8 };
	it('clamps to the bounds', () => {
		expect(clampRatio(0.05, b)).toBe(0.2);
		expect(clampRatio(0.95, b)).toBe(0.8);
		expect(clampRatio(0.5, b)).toBe(0.5);
	});

	it('maps the pointer position to a ratio of the container', () => {
		expect(ratioFromPointer(300, 100, 800)).toBe(0.25);
		expect(ratioFromPointer(50, 100, 800)).toBeLessThan(0);
		expect(ratioFromPointer(10, 0, 0)).toBe(DEFAULT_SPLIT_RATIO);
	});
});

describe('ratioAfterKey', () => {
	const b = { min: 0.2, max: 0.8 };
	it('moves by a step in either direction, with Shift for a larger one', () => {
		expect(ratioAfterKey('ArrowDown', 0.5, b)).toBeCloseTo(0.5 + KEY_STEP);
		expect(ratioAfterKey('ArrowRight', 0.5, b)).toBeCloseTo(0.5 + KEY_STEP);
		expect(ratioAfterKey('ArrowUp', 0.5, b)).toBeCloseTo(0.5 - KEY_STEP);
		expect(ratioAfterKey('ArrowLeft', 0.5, b, true)).toBeCloseTo(0.5 - KEY_STEP_LARGE);
	});

	it('stops at the limits and jumps with Home and End', () => {
		expect(ratioAfterKey('ArrowUp', 0.21, b)).toBe(0.2);
		expect(ratioAfterKey('ArrowDown', 0.79, b)).toBe(0.8);
		expect(ratioAfterKey('Home', 0.5, b)).toBe(0.2);
		expect(ratioAfterKey('End', 0.5, b)).toBe(0.8);
	});

	it('ignores other keys', () => {
		expect(ratioAfterKey('Enter', 0.5, b)).toBeNull();
		expect(ratioAfterKey('a', 0.5, b)).toBeNull();
	});
});

describe('percent', () => {
	it('reports whole percent', () => {
		expect(percent(0.504)).toBe(50);
		expect(percent(0.255)).toBe(26);
	});
});
