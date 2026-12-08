import { describe, expect, it } from 'vitest';
import { hexDump, IMAGE_PREVIEW_LIMIT, imagePreview } from './binary-view';

describe('imagePreview', () => {
	it('builds a data URL for an image', () => {
		expect(imagePreview('image/png', 'AQID', 3, false)).toEqual({ kind: 'image', src: 'data:image/png;base64,AQID' });
		expect(imagePreview('image/svg+xml', 'PHN2Zy8+', 6, false).kind).toBe('image');
	});

	it('refuses anything that is not a plain image media type', () => {
		expect(imagePreview('text/html', 'AQID', 3, false).kind).toBe('none');
		expect(imagePreview('', 'AQID', 3, false).kind).toBe('none');
		// the media type ends up in a URL: nothing that could break out of it
		expect(imagePreview('image/png;base64,evil', 'AQID', 3, false).kind).toBe('none');
		expect(imagePreview('image/x y', 'AQID', 3, false).kind).toBe('none');
	});

	it('is capped by size and refuses cut-off or empty images', () => {
		expect(imagePreview('image/png', 'AQID', IMAGE_PREVIEW_LIMIT, false).kind).toBe('image');
		expect(imagePreview('image/png', 'AQID', IMAGE_PREVIEW_LIMIT + 1, false)).toMatchObject({ kind: 'none', reason: expect.stringContaining('too large') });
		expect(imagePreview('image/png', 'AQID', 3, true)).toMatchObject({ kind: 'none', reason: expect.stringContaining('cut off') });
		expect(imagePreview('image/png', '', 0, false).kind).toBe('none');
	});
});

describe('hexDump', () => {
	const b64 = (bytes: number[]) => btoa(String.fromCharCode(...bytes));

	it('formats offset, hex and ASCII columns', () => {
		const dump = hexDump(b64([...'Hello, world!'].map((c) => c.charCodeAt(0)).concat([0, 0xff, 0x7f])), 16);
		expect(dump.text).toBe('00000000  48 65 6c 6c 6f 2c 20 77  6f 72 6c 64 21 00 ff 7f  |Hello, world!...|');
		expect(dump.shown).toBe(16);
		expect(dump.total).toBe(16);
	});

	it('pads a short last row and numbers rows by 16', () => {
		const dump = hexDump(b64(Array.from({ length: 20 }, (_, i) => 0x41 + i)), 20);
		const rows = dump.text.split('\n');
		expect(rows).toHaveLength(2);
		expect(rows[1].startsWith('00000010  51 52 53 54')).toBe(true);
		expect(rows[1].endsWith('|QRST|')).toBe(true);
		expect(rows[0].indexOf('|')).toBe(rows[1].indexOf('|'));
	});

	it('shows only the start of a large body', () => {
		const big = btoa('a'.repeat(1000));
		const dump = hexDump(big, 1000, 64);
		expect(dump.shown).toBe(64);
		expect(dump.total).toBe(1000);
		expect(dump.text.split('\n')).toHaveLength(4);
	});

	it('is empty for an empty body', () => {
		expect(hexDump('', 0)).toEqual({ text: '', shown: 0, total: 0 });
	});
});
