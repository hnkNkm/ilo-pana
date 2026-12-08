import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { blend, contrastRatio, oklchToLinearRgb, parseOklch, readTokens, type Oklch, type Rgb } from './contrast';

describe('contrast helpers', () => {
	it('black on white is 21:1 and identical colours are 1:1', () => {
		const white = oklchToLinearRgb(parseOklch('1 0 0'));
		const black = oklchToLinearRgb(parseOklch('0 0 0'));
		expect(contrastRatio(black, white)).toBeCloseTo(21, 0);
		expect(contrastRatio(white, white)).toBe(1);
	});

	it('parses alpha as a percentage or fraction', () => {
		expect(parseOklch('1 0 0 / 15%').alpha).toBeCloseTo(0.15);
		expect(parseOklch('1 0 0 / 0.5').alpha).toBeCloseTo(0.5);
		expect(parseOklch('0.5 0.2 260').alpha).toBe(1);
	});
});

// Read as plain text: the CSS pipeline would compile the tokens away.
const appCss = readFileSync(new URL('../app.css', import.meta.url), 'utf8');
const light = readTokens(appCss, ':root');
const dark = { ...light, ...readTokens(appCss, '.dark') };

function rgb(theme: Record<string, Oklch>, name: string): Rgb {
	const token = theme[name];
	if (!token) throw new Error(`token --${name} not found`);
	return oklchToLinearRgb(token);
}

const THEMES: [string, Record<string, Oklch>][] = [
	['light', light],
	['dark', dark],
];

describe.each(THEMES)('palette contrast (%s theme)', (_name, theme) => {
	const background = rgb(theme, 'background');
	// bg-muted/30, the response and code panels
	const panel = blend(rgb(theme, 'muted'), background, 0.3);
	const surfaces: [string, Rgb][] = [
		['background', background],
		['card', rgb(theme, 'card')],
		['muted', rgb(theme, 'muted')],
		['panel', panel],
	];
	const textColours = ['foreground', 'muted-foreground', 'success', 'warning', 'info', 'violet', 'destructive'];

	it('every text colour reads at 4.5:1 on every surface it is used on', () => {
		const failures: string[] = [];
		for (const t of textColours) {
			for (const [sn, sv] of surfaces) {
				const ratio = contrastRatio(rgb(theme, t), sv);
				if (ratio < 4.5) failures.push(`${t} on ${sn}: ${ratio.toFixed(2)}`);
			}
		}
		expect(failures).toEqual([]);
	});

	it('status fills carry their foreground text at 4.5:1 (badges, timing bar legend, search marks)', () => {
		const failures: string[] = [];
		for (const s of ['success', 'warning', 'info', 'violet', 'destructive']) {
			const ratio = contrastRatio(rgb(theme, `${s}-foreground`), rgb(theme, s));
			if (ratio < 4.5) failures.push(`${s}: ${ratio.toFixed(2)}`);
		}
		expect(failures).toEqual([]);
	});

	it('timing bar colours stand out from their track at 3:1 (graphical objects)', () => {
		for (const s of ['success', 'warning', 'info', 'violet', 'primary']) {
			expect(contrastRatio(rgb(theme, s), rgb(theme, 'muted')), s).toBeGreaterThanOrEqual(3);
		}
	});

	it('non-current search marks (warning at 25%) keep body text readable', () => {
		const mark = blend(rgb(theme, 'warning'), panel, 0.25);
		expect(contrastRatio(rgb(theme, 'foreground'), mark)).toBeGreaterThanOrEqual(4.5);
	});

	it('the focus ring is visible against the background at 3:1', () => {
		expect(contrastRatio(rgb(theme, 'ring'), background)).toBeGreaterThanOrEqual(3);
	});

	it('input borders are visible against the background at 3:1', () => {
		const input = theme.input;
		const border = blend(oklchToLinearRgb(input), background, input.alpha);
		expect(contrastRatio(border, background)).toBeGreaterThanOrEqual(3);
	});
});
