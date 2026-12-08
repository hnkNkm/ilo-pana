// Request chaining: rules that take values from a response and where those
// values go. Pure; mirrors the backend's validation (internal/capture).

import { isSecretVariable } from './variables';

export interface CaptureSourceInfo {
	source: string;
	label: string;
	usesExpression: boolean;
	expressionHint: string;
	description: string;
}

/** One capture rule as the editor holds it. */
export interface DraftCapture {
	variable: string;
	source: string;
	expression: string;
}

export interface CaptureResultInfo {
	variable: string;
	ok: boolean;
	value: string;
	message: string;
}

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;

/** True for names `{{NAME}}` can refer to (same rule as the backend). */
export function isValidVariableName(name: string): boolean {
	return NAME.test(name);
}

/** A new rule for the first source of the list (JSON path when the backend lists it first). */
export function defaultCapture(sources: readonly CaptureSourceInfo[]): DraftCapture {
	return { variable: '', source: sources[0]?.source ?? 'json_path', expression: '' };
}

export function findSource(sources: readonly CaptureSourceInfo[], source: string): CaptureSourceInfo | undefined {
	return sources.find((s) => s.source === source);
}

/** What changes when the source of a rule changes: an expression the new source does not use is cleared. */
export function expressionAfterSourceChange(sources: readonly CaptureSourceInfo[], source: string, expression: string): string {
	return findSource(sources, source)?.usesExpression === false ? '' : expression;
}

export interface CaptureProblems {
	variable: string;
	expression: string;
}

/**
 * What is wrong with each rule, in row order ('' = fine). Rows with no name are
 * ignored (a blank row is not sent). A repeated name is reported on the later
 * row, because that one wins.
 */
export function captureProblems(rows: readonly DraftCapture[], sources: readonly CaptureSourceInfo[]): CaptureProblems[] {
	const seen = new Set<string>();
	return rows.map((row) => {
		const name = row.variable.trim();
		const problems: CaptureProblems = { variable: '', expression: '' };
		if (name === '') return problems;
		if (!isValidVariableName(name)) {
			problems.variable = 'Use letters, digits and underscores, starting with a letter or underscore.';
		} else if (seen.has(name)) {
			problems.variable = `"${name}" is captured twice; the later rule wins.`;
		}
		seen.add(name);
		const info = findSource(sources, row.source);
		// a JSON path may be empty (the whole body); the other sources need one
		if (info?.usesExpression && row.source !== 'json_path' && row.expression.trim() === '') {
			problems.expression = `${info.label} needs an expression.`;
		}
		return problems;
	});
}

/** The rules to send: every row with a name (the backend reports malformed ones per rule). */
export function activeCaptureRules(rows: readonly DraftCapture[]): DraftCapture[] {
	return rows
		.filter((r) => r.variable.trim() !== '')
		.map((r) => ({ variable: r.variable.trim(), source: r.source, expression: r.expression }));
}

// ---- Where captured values go ----------------------------------------------------

export type CaptureTarget = { kind: 'environment'; name: string } | { kind: 'variables' };

/** The selected environment, or the request's own variables when there is none. */
export function captureTarget(environment: string): CaptureTarget {
	return environment ? { kind: 'environment', name: environment } : { kind: 'variables' };
}

export function describeTarget(target: CaptureTarget): string {
	return target.kind === 'environment' ? `environment "${target.name}"` : "this request's variables";
}

/** The successful values by variable name (a later rule for the same name wins, as in the backend). */
export function capturedValues(results: readonly CaptureResultInfo[]): Record<string, string> {
	const values: Record<string, string> = {};
	for (const r of results) if (r.ok) values[r.variable] = r.value;
	return values;
}

/** The environment's variables with the captured values written over them. */
export function mergeIntoEnvironment(variables: Record<string, string>, captured: Record<string, string>): Record<string, string> {
	return { ...variables, ...captured };
}

/**
 * Variable rows with the captured values written in: an existing row of that
 * name is updated and enabled, others are appended.
 */
export function mergeIntoRows<R extends { key: string; value: string; enabled?: boolean }>(
	rows: readonly R[],
	captured: Record<string, string>,
	makeRow: (key: string, value: string) => R
): R[] {
	const out = rows.map((r) => ({ ...r }));
	for (const [name, value] of Object.entries(captured)) {
		const row = out.find((r) => r.key.trim() === name);
		if (row) {
			row.value = value;
			row.enabled = true;
		} else {
			out.push(makeRow(name, value));
		}
	}
	return out;
}

/** "Captured TOKEN → env dev" / "Captured A, B → request variables". Never contains a value. */
export function captureToast(names: readonly string[], target: CaptureTarget): string {
	const where = target.kind === 'environment' ? `env ${target.name}` : 'request variables';
	return `Captured ${names.join(', ')} → ${where}`;
}

/** The value as shown: secret-looking names are masked unless revealed. */
export function shownCaptureValue(name: string, value: string, revealed: boolean): string {
	return isSecretVariable(name) && !revealed ? '•••' : value;
}
