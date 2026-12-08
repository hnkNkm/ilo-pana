// The outcome of the last request as a single value, so the response panel
// can never show parts of one result next to parts of another.

import type { AssertionResult } from './app-client';

export const EMPTY_BODY_PLACEHOLDER = '(empty response body)';

/** The subset of the backend response the panel needs. */
export interface ResponseLike {
	statusCode: number;
	elapsedMs: number;
	body: string;
	headers: Record<string, string>;
}

export type LastResult =
	| { kind: 'none' }
	| {
			kind: 'response';
			statusCode: number;
			elapsedMs: number;
			/** The raw body exactly as received (used for copy, download and size). */
			body: string;
			/** One "Name: value" line per header. */
			headers: string;
			assertionResults: AssertionResult[];
	  }
	| { kind: 'error'; message: string };

export const NO_RESULT: LastResult = { kind: 'none' };

export function responseResult(data: ResponseLike, assertionResults: AssertionResult[]): LastResult {
	return {
		kind: 'response',
		statusCode: data.statusCode,
		elapsedMs: data.elapsedMs,
		body: data.body,
		headers: Object.entries(data.headers ?? {})
			.map(([k, v]) => `${k}: ${v}`)
			.join('\n'),
		assertionResults,
	};
}

/**
 * Applies an error message from the editor. A non-empty message replaces the
 * whole previous result; an empty one only dismisses a shown error and never
 * discards a response.
 */
export function applyError(current: LastResult, message: string): LastResult {
	if (message) return { kind: 'error', message };
	return current.kind === 'error' ? NO_RESULT : current;
}

/** Body text for the view only; the placeholder is never copied or downloaded. */
export function displayBody(body: string): string {
	return body === '' ? EMPTY_BODY_PLACEHOLDER : body;
}
