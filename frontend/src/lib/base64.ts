// Compact encoding for file uploads: Go's JSON decoder reads a []byte field
// from a base64 string, which is far smaller in JS memory and over IPC than
// the number array it replaces.

/** Base64 of the given bytes (chunked, so large files do not overflow the call stack). */
export function bytesToBase64(buffer: ArrayBuffer): string {
	const bytes = new Uint8Array(buffer);
	const CHUNK = 0x8000;
	let binary = '';
	for (let i = 0; i < bytes.length; i += CHUNK) {
		binary += String.fromCharCode(...bytes.subarray(i, i + CHUNK));
	}
	return btoa(binary);
}
