import { describe, expect, it } from 'vitest';
import { bytesToBase64 } from './base64';

const buf = (bytes: number[] | Uint8Array) => new Uint8Array(bytes).buffer;

// Reference: encode 3000-byte slices (a multiple of 3, so no inner padding) with plain btoa.
function reference(bytes: Uint8Array): string {
	let out = '';
	for (let i = 0; i < bytes.length; i += 3000) out += btoa(String.fromCharCode(...bytes.subarray(i, i + 3000)));
	return out;
}

describe('bytesToBase64', () => {
	it('matches the standard encoding, including padding and all byte values', () => {
		expect(bytesToBase64(buf([]))).toBe('');
		expect(bytesToBase64(buf([104, 105]))).toBe('aGk=');
		expect(bytesToBase64(buf([1, 2, 3]))).toBe('AQID');
		const all = Uint8Array.from({ length: 256 }, (_, i) => i);
		expect(bytesToBase64(all.buffer)).toBe(reference(all));
	});

	it('handles files far larger than one chunk', () => {
		const big = new Uint8Array(3 * 1024 * 1024 + 5).map((_, i) => (i * 31) & 0xff);
		expect(bytesToBase64(big.buffer)).toBe(reference(big));
	});
});
