// The outcome of the last request as a single value, so the response panel
// can never show parts of one result next to parts of another.

import type { AssertionResult } from './app-client';
import type { CaptureResultInfo, CaptureTarget } from './captures';

export const EMPTY_BODY_PLACEHOLDER = '(empty response body)';

export interface HeaderField {
	name: string;
	value: string;
}

/** Phase breakdown in milliseconds. */
export interface TimingInfo {
	dnsMs: number;
	connectMs: number;
	tlsMs: number;
	firstByteMs: number;
	downloadMs: number;
	totalMs: number;
}

/** The request as written to the connection; values are unmasked. */
export interface SentRequestInfo {
	method: string;
	url: string;
	headers: HeaderField[];
	/** Full body length in bytes; -1 when unknown. */
	bodySize: number;
	/** The start of a text body ('' for none or binary). */
	body: string;
	bodyIsBinary: boolean;
}

export interface HopInfo {
	method: string;
	url: string;
	statusCode: number;
}

export interface CookieInfo {
	name: string;
	value: string;
	domain: string;
	path: string;
	/** RFC 3339 (UTC), '' for a session cookie. */
	expires: string;
	/** Seconds; 0 = not set, negative = delete. */
	maxAge: number;
	secure: boolean;
	httpOnly: boolean;
	sameSite: string;
	raw: string;
}

/** The subset of the backend response (response.ResponseData) the panel needs. */
export interface ResponseLike {
	statusCode: number;
	status: string;
	proto: string;
	url: string;
	headers: HeaderField[];
	contentType: string;
	sizeBytes: number;
	truncated: boolean;
	body: string;
	bodyBase64?: string;
	isBinary: boolean;
	elapsedMs: number;
	warning?: string;
	timing: TimingInfo;
	request: SentRequestInfo;
	redirects: HopInfo[];
	cookies: CookieInfo[];
}

export type LastResult =
	| { kind: 'none' }
	| {
			kind: 'response';
			statusCode: number;
			/** Status text as received, e.g. "200 OK". */
			status: string;
			proto: string;
			/** The URL the response came from (after redirects). */
			url: string;
			/** Header fields in received order; repeated headers appear once per value. Values are unmasked. */
			headers: HeaderField[];
			/** Media type from the Content-Type header, without parameters ('' when absent). */
			contentType: string;
			/** Bytes received. With `truncated` the body was longer and this is the limit it was cut at. */
			sizeBytes: number;
			truncated: boolean;
			/** The raw body text exactly as received ('' for binary content). */
			body: string;
			/** Base64 of the bytes of a binary body ('' for text). */
			bodyBase64: string;
			isBinary: boolean;
			elapsedMs: number;
			/** A note from the backend (e.g. undefined variables); '' when none. */
			warning: string;
			timing: TimingInfo;
			request: SentRequestInfo;
			/** Redirects followed before this response, in order. */
			redirects: HopInfo[];
			cookies: CookieInfo[];
			assertionResults: AssertionResult[];
			/** One outcome per capture rule, in rule order. */
			captures: CaptureResultInfo[];
			/** Where the captured values were written; null when none were, or writing failed. */
			capturedTo: CaptureTarget | null;
	  }
	| { kind: 'error'; message: string }
	/** The user cancelled the request: a neutral state, not an error. */
	| { kind: 'cancelled' };

export const NO_RESULT: LastResult = { kind: 'none' };
export const CANCELLED_RESULT: LastResult = { kind: 'cancelled' };

/** The media type of a Content-Type header value (parameters dropped, lower case). */
export function mediaType(contentType: string | undefined): string {
	return (contentType ?? '').split(';')[0].trim().toLowerCase();
}

export interface DownloadInfo {
	extension: string;
	mime: string;
}

const BINARY_TYPES: Record<string, string> = {
	'image/png': 'png',
	'image/jpeg': 'jpg',
	'image/gif': 'gif',
	'image/webp': 'webp',
	'image/avif': 'avif',
	'image/bmp': 'bmp',
	'image/svg+xml': 'svg',
	'image/x-icon': 'ico',
	'image/vnd.microsoft.icon': 'ico',
	'application/pdf': 'pdf',
	'application/zip': 'zip',
	'application/gzip': 'gz',
};

/** File type for saving a response body, from its media type. Binary bodies never default to text. */
export function downloadInfo(contentType: string, isBinary = false): DownloadInfo {
	const known = BINARY_TYPES[contentType];
	if (known) return { extension: known, mime: contentType };
	if (isBinary) return { extension: 'bin', mime: 'application/octet-stream' };
	if (contentType === 'application/json' || contentType.endsWith('+json')) return { extension: 'json', mime: 'application/json' };
	if (contentType === 'text/html') return { extension: 'html', mime: 'text/html' };
	if (contentType === 'application/xml' || contentType === 'text/xml' || contentType.endsWith('+xml')) {
		return { extension: 'xml', mime: 'application/xml' };
	}
	return { extension: 'txt', mime: 'text/plain' };
}

export function responseResult(data: ResponseLike, assertionResults: AssertionResult[], captures: CaptureResultInfo[] = []): LastResult {
	return {
		kind: 'response',
		statusCode: data.statusCode,
		status: data.status,
		proto: data.proto,
		url: data.url,
		headers: data.headers ?? [],
		contentType: mediaType(data.contentType),
		sizeBytes: data.sizeBytes,
		truncated: data.truncated,
		body: data.body,
		bodyBase64: data.bodyBase64 ?? '',
		isBinary: data.isBinary,
		elapsedMs: data.elapsedMs,
		warning: data.warning ?? '',
		timing: data.timing,
		request: data.request,
		redirects: data.redirects ?? [],
		cookies: data.cookies ?? [],
		assertionResults,
		captures,
		capturedTo: null,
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
