// Body types of the request editor and how they relate to the Content-Type
// header. Pure; the editor applies the results.

import { looksLikeJson } from './json-format';

export type BodyKind = 'none' | 'json' | 'text' | 'xml' | 'html' | 'urlencoded' | 'multipart';
/** The kinds that use the raw body editor. */
export type RawType = 'none' | 'json' | 'text' | 'xml' | 'html';
export type BodyFormat = 'raw' | 'form-data' | 'urlencoded';

export const BODY_KINDS: ReadonlyArray<{ kind: BodyKind; label: string }> = [
	{ kind: 'json', label: 'JSON' },
	{ kind: 'text', label: 'Text' },
	{ kind: 'xml', label: 'XML' },
	{ kind: 'html', label: 'HTML' },
	{ kind: 'urlencoded', label: 'Form URL-encoded' },
	{ kind: 'multipart', label: 'Multipart form' },
	{ kind: 'none', label: 'None' },
];

export function kindLabel(kind: BodyKind): string {
	return BODY_KINDS.find((k) => k.kind === kind)?.label ?? kind;
}

export function formatToKind(format: BodyFormat, rawType: RawType): BodyKind {
	return format === 'form-data' ? 'multipart' : format === 'urlencoded' ? 'urlencoded' : rawType;
}

/** The body format and raw type a kind stands for; `rawType` is kept when the kind is a form. */
export function kindToFormat(kind: BodyKind, rawType: RawType): { bodyFormat: BodyFormat; rawType: RawType } {
	if (kind === 'multipart') return { bodyFormat: 'form-data', rawType };
	if (kind === 'urlencoded') return { bodyFormat: 'urlencoded', rawType };
	return { bodyFormat: 'raw', rawType: kind };
}

const CONTENT_TYPES: Record<BodyKind, string> = {
	json: 'application/json',
	text: 'text/plain',
	xml: 'application/xml',
	html: 'text/html',
	urlencoded: 'application/x-www-form-urlencoded',
	// the backend writes it with the boundary; none has no body to describe
	multipart: '',
	none: '',
};

/** The Content-Type the editor manages for a kind, '' when it manages none. */
export function contentTypeFor(kind: BodyKind): string {
	return CONTENT_TYPES[kind];
}

/** The media type of a Content-Type value: no parameters, lower case. */
export function mediaTypeOf(value: string): string {
	return value.split(';')[0].trim().toLowerCase();
}

export interface HeaderLike {
	key: string;
	value: string;
	enabled?: boolean;
}

function isContentType(h: HeaderLike): boolean {
	return h.key.trim().toLowerCase() === 'content-type' && h.enabled !== false;
}

/** The raw type a saved request or old draft was most likely written for. */
export function inferRawType(headers: readonly HeaderLike[], body: string): RawType {
	const header = headers.find(isContentType);
	if (header) {
		const type = mediaTypeOf(header.value);
		if (type === 'application/json' || type.endsWith('+json')) return 'json';
		if (type === 'application/xml' || type === 'text/xml' || type.endsWith('+xml')) return 'xml';
		if (type === 'text/html') return 'html';
		if (type.startsWith('text/')) return 'text';
	}
	if (body.trim() === '') return header ? 'json' : 'none';
	return looksLikeJson('', body) ? 'json' : 'text';
}

export type SyncOutcome = 'unchanged' | 'added' | 'replaced' | 'removed' | 'kept-custom';

export interface SyncResult<H extends HeaderLike> {
	headers: H[];
	outcome: SyncOutcome;
	/** For 'kept-custom': the header's own value and the one the new kind would use. */
	current?: string;
	wanted?: string;
}

/**
 * Brings the Content-Type header in line with a new body kind. A header
 * the editor itself set for the previous kind (or an empty one) is replaced or
 * removed; one the user set to something else is never overwritten
 * ('kept-custom'), so the caller can tell the user and offer the change.
 */
export function syncContentType<H extends HeaderLike>(
	headers: readonly H[],
	from: BodyKind,
	to: BodyKind,
	makeRow: (key: string, value: string) => H
): SyncResult<H> {
	const rows = [...headers];
	if (from === to) return { headers: rows, outcome: 'unchanged' };
	const wanted = contentTypeFor(to);
	const index = rows.findIndex(isContentType);
	const existing = index >= 0 ? rows[index] : undefined;

	if (!existing) {
		if (!wanted) return { headers: rows, outcome: 'unchanged' };
		return { headers: [...rows, makeRow('Content-Type', wanted)], outcome: 'added' };
	}

	const type = mediaTypeOf(existing.value);
	const managed = type === '' || type === contentTypeFor(from);
	if (!managed) {
		// The user's own value stays. A body without Content-Type needs no note.
		if (to === 'none') return { headers: rows, outcome: 'unchanged' };
		return { headers: rows, outcome: 'kept-custom', current: existing.value, wanted };
	}
	if (!wanted) {
		rows.splice(index, 1);
		return { headers: rows, outcome: 'removed' };
	}
	if (type === wanted) return { headers: rows, outcome: 'unchanged' };
	rows[index] = { ...existing, value: wanted };
	return { headers: rows, outcome: 'replaced' };
}

/** Sets the Content-Type header to `value` (adds it when there is none). */
export function setContentType<H extends HeaderLike>(headers: readonly H[], value: string, makeRow: (key: string, value: string) => H): H[] {
	const rows = [...headers];
	const index = rows.findIndex(isContentType);
	if (index < 0) return [...rows, makeRow('Content-Type', value)];
	rows[index] = { ...rows[index], value };
	return rows;
}

/** What to tell the user after a sync, or '' when there is nothing to say. */
export function syncNotice(result: SyncResult<HeaderLike>, to: BodyKind): string {
	if (result.outcome !== 'kept-custom') return '';
	if (to === 'multipart' || to === 'urlencoded') {
		return `Your Content-Type "${result.current}" is kept in the list, but ${kindLabel(to)} bodies are always sent with their own Content-Type.`;
	}
	return `Content-Type is "${result.current}", which you set yourself, so it was kept. ${kindLabel(to)} bodies usually use "${result.wanted}".`;
}
