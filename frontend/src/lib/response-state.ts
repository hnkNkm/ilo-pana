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
			/** Media type from the Content-Type header, without parameters ('' when absent). */
			contentType: string;
			assertionResults: AssertionResult[];
	  }
	| { kind: 'error'; message: string }
	/** The user cancelled the request: a neutral state, not an error. */
	| { kind: 'cancelled' };

export const NO_RESULT: LastResult = { kind: 'none' };
export const CANCELLED_RESULT: LastResult = { kind: 'cancelled' };

/** The media type of the Content-Type header (case-insensitive name, parameters dropped). */
export function mediaType(headers: Record<string, string> | undefined): string {
	for (const [name, value] of Object.entries(headers ?? {})) {
		if (name.toLowerCase() === 'content-type') return value.split(';')[0].trim().toLowerCase();
	}
	return '';
}

export interface DownloadInfo {
	extension: string;
	mime: string;
}

/** File type for saving a response body, from its media type. */
export function downloadInfo(contentType: string): DownloadInfo {
	if (contentType === 'application/json' || contentType.endsWith('+json')) return { extension: 'json', mime: 'application/json' };
	if (contentType === 'text/html') return { extension: 'html', mime: 'text/html' };
	if (contentType === 'application/xml' || contentType === 'text/xml' || contentType.endsWith('+xml')) {
		return { extension: 'xml', mime: 'application/xml' };
	}
	return { extension: 'txt', mime: 'text/plain' };
}

export function responseResult(data: ResponseLike, assertionResults: AssertionResult[]): LastResult {
	return {
		kind: 'response',
		statusCode: data.statusCode,
		elapsedMs: data.elapsedMs,
		body: data.body,
		headers: Object.entries(data.headers ?? {})
			.map(([k, v]) => `${k}: ${v}`)
			.join('\n'),
		contentType: mediaType(data.headers),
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
