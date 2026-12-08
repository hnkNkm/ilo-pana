// View logic for input fields that understand {{VAR}}: the highlight overlay's
// segments, tooltip text and the pointer-to-character mapping. Pure.

import { describeVariable, scanVariables, type VariableMap, type VariableToken } from './variables';

/** Longer texts are not highlighted (the overlay is re-rendered per keystroke). */
export const OVERLAY_LIMIT = 200_000;

export interface OverlaySegment {
	text: string;
	kind: 'plain' | 'defined' | 'undefined';
}

/** The text split at its variables, each marked defined or undefined. Plain text is returned whole when there are none. */
export function overlaySegments(text: string, vars: VariableMap, tokens: readonly VariableToken[] = scanVariables(text)): OverlaySegment[] {
	const segments: OverlaySegment[] = [];
	let pos = 0;
	for (const t of tokens) {
		if (t.start > pos) segments.push({ text: text.slice(pos, t.start), kind: 'plain' });
		segments.push({ text: text.slice(t.start, t.end), kind: describeVariable(t.name, vars).defined ? 'defined' : 'undefined' });
		pos = t.end;
	}
	if (pos < text.length) segments.push({ text: text.slice(pos), kind: 'plain' });
	return segments;
}

const MAX_VALUE_SHOWN = 80;

/** One-line explanation of a variable for the tooltip. */
export function tokenTooltip(name: string, vars: VariableMap): string {
	const d = describeVariable(name, vars);
	if (!d.defined) return `{{${name}}} is not defined. Add it under Variables or to the selected environment.`;
	const shown = d.display.length > MAX_VALUE_SHOWN ? `${d.display.slice(0, MAX_VALUE_SHOWN)}…` : d.display;
	return `{{${name}}} = ${shown === '' ? '(empty)' : shown}`;
}

export interface FieldMetrics {
	/** Width of one character of the (monospace) field font, px. */
	charWidth: number;
	paddingLeft: number;
	scrollLeft: number;
}

/** The character offset under pointer position `x` (relative to the field's left edge) in a single-line monospace field. */
export function charIndexAt(x: number, m: FieldMetrics): number {
	if (m.charWidth <= 0) return 0;
	return Math.max(0, Math.floor((x - m.paddingLeft + m.scrollLeft) / m.charWidth));
}

/** Left edge (px, relative to the field) of the character at `index`. */
export function charLeft(index: number, m: FieldMetrics): number {
	return m.paddingLeft + index * m.charWidth - m.scrollLeft;
}
