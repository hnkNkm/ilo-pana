// WCAG contrast of the theme's OKLCH colour tokens. Used by the colour tests
// that guard the palette (app.css) against low-contrast changes.

export interface Oklch {
	L: number;
	C: number;
	H: number;
	/** Opacity 0..1. */
	alpha: number;
}

export type Rgb = [number, number, number];

/** Parses the inside of `oklch(...)`, e.g. "0.5 0.2 260" or "1 0 0 / 15%". */
export function parseOklch(body: string): Oklch {
	const [color, alpha] = body.split('/');
	const [L, C, H] = color.trim().split(/\s+/).map(Number);
	let a = 1;
	if (alpha) a = alpha.includes('%') ? parseFloat(alpha) / 100 : parseFloat(alpha);
	return { L, C, H, alpha: a };
}

const clamp01 = (x: number) => Math.min(1, Math.max(0, x));

/** Linear-light sRGB components of an OKLCH colour (clamped to the gamut). */
export function oklchToLinearRgb({ L, C, H }: Oklch): Rgb {
	const h = (H * Math.PI) / 180;
	const a = C * Math.cos(h);
	const b = C * Math.sin(h);
	const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
	const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
	const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
	return [
		clamp01(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s),
		clamp01(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s),
		clamp01(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s),
	];
}

/** Draws `fg` at `alpha` over the opaque `bg`. */
export function blend(fg: Rgb, bg: Rgb, alpha: number): Rgb {
	return [0, 1, 2].map((i) => fg[i] * alpha + bg[i] * (1 - alpha)) as Rgb;
}

function luminance([r, g, b]: Rgb): number {
	return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG contrast ratio of two opaque colours (1..21). */
export function contrastRatio(a: Rgb, b: Rgb): number {
	const la = luminance(a);
	const lb = luminance(b);
	const [hi, lo] = la > lb ? [la, lb] : [lb, la];
	return (hi + 0.05) / (lo + 0.05);
}

/** The `--name: oklch(...)` tokens declared in one CSS rule block (selector like ":root" or ".dark"). */
export function readTokens(css: string, selector: string): Record<string, Oklch> {
	const start = css.indexOf(`${selector} {`);
	if (start < 0) return {};
	const block = css.slice(start, css.indexOf('}', start));
	const tokens: Record<string, Oklch> = {};
	for (const m of block.matchAll(/--([a-z0-9-]+):\s*oklch\(([^)]*)\)/g)) tokens[m[1]] = parseOklch(m[2]);
	return tokens;
}
