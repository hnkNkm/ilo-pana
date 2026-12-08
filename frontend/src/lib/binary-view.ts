// Views of binary response bodies: image previews and hex dumps.

/** Images larger than this are not previewed (the data URL would be held in memory twice). */
export const IMAGE_PREVIEW_LIMIT = 5 * 1024 * 1024;

/** The hex view shows at most this many bytes. */
export const HEX_LIMIT = 64 * 1024;

const IMAGE_TYPE = /^image\/[a-z0-9][a-z0-9.+-]*$/;

export type ImagePreview = { kind: 'image'; src: string } | { kind: 'none'; reason: string };

/**
 * A data URL for previewing an image response, or the reason there is none.
 * `base64` is the body of a binary image; text images (SVG) pass their
 * base64 encoding too, so the caller does not need to care.
 */
export function imagePreview(mediaType: string, base64: string, sizeBytes: number, truncated: boolean): ImagePreview {
	if (!IMAGE_TYPE.test(mediaType)) return { kind: 'none', reason: 'Not an image.' };
	if (truncated) return { kind: 'none', reason: 'The image was cut off at the size limit, so it cannot be displayed.' };
	if (sizeBytes > IMAGE_PREVIEW_LIMIT) return { kind: 'none', reason: 'The image is too large to preview.' };
	if (base64 === '') return { kind: 'none', reason: 'The image is empty.' };
	return { kind: 'image', src: `data:${mediaType};base64,${base64}` };
}

export interface HexDump {
	text: string;
	/** Bytes shown, and the total. */
	shown: number;
	total: number;
}

/** Bytes of a base64 string's start (without decoding all of it). */
function decodePrefix(base64: string, maxBytes: number): Uint8Array {
	const chars = Math.min(base64.length, Math.ceil(maxBytes / 3) * 4);
	const bin = atob(base64.slice(0, chars));
	const n = Math.min(bin.length, maxBytes);
	const bytes = new Uint8Array(n);
	for (let i = 0; i < n; i++) bytes[i] = bin.charCodeAt(i);
	return bytes;
}

/** Classic `offset  hex bytes  |ascii|` dump of the start of a base64-encoded body. */
export function hexDump(base64: string, totalBytes: number, maxBytes = HEX_LIMIT): HexDump {
	const bytes = decodePrefix(base64, maxBytes);
	const lines: string[] = [];
	for (let off = 0; off < bytes.length; off += 16) {
		const row = bytes.subarray(off, off + 16);
		let hex = '';
		let ascii = '';
		for (let i = 0; i < 16; i++) {
			if (i === 8) hex += ' ';
			if (i < row.length) {
				hex += row[i].toString(16).padStart(2, '0') + ' ';
				ascii += row[i] >= 0x20 && row[i] < 0x7f ? String.fromCharCode(row[i]) : '.';
			} else {
				hex += '   ';
			}
		}
		lines.push(`${off.toString(16).padStart(8, '0')}  ${hex} |${ascii}|`);
	}
	return { text: lines.join('\n'), shown: bytes.length, total: Math.max(totalBytes, bytes.length) };
}
