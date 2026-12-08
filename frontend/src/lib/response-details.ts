// Pure view logic for the Timing, Request and Cookies response tabs.

import type { CookieInfo, HopInfo, SentRequestInfo, TimingInfo } from './response-state';

export type TimingPhase = 'dns' | 'connect' | 'tls' | 'wait' | 'download';

export interface TimingSegment {
	phase: TimingPhase;
	label: string;
	ms: number;
	/** Where the bar starts and how wide it is, in percent of the whole bar. */
	offsetPct: number;
	widthPct: number;
}

const LABELS: Record<TimingPhase, string> = {
	dns: 'DNS lookup',
	connect: 'TCP connect',
	tls: 'TLS handshake',
	wait: 'Waiting (first byte)',
	download: 'Download',
};

/**
 * Lays the phases of a request out on one bar. The backend's first-byte time
 * includes DNS, connect and TLS, so what remains after them is the wait for
 * the server (plus time spent on redirects, if any). Every phase is returned,
 * zero-width when it did not happen, so the table stays stable between requests.
 */
export function timingSegments(t: TimingInfo): TimingSegment[] {
	const wait = Math.max(0, t.firstByteMs - t.dnsMs - t.connectMs - t.tlsMs);
	const parts: [TimingPhase, number][] = [
		['dns', t.dnsMs],
		['connect', t.connectMs],
		['tls', t.tlsMs],
		['wait', wait],
		['download', t.downloadMs],
	];
	const sum = parts.reduce((acc, [, ms]) => acc + ms, 0);
	const scale = Math.max(t.totalMs, sum);
	let offset = 0;
	return parts.map(([phase, ms]) => {
		const widthPct = scale > 0 ? (ms / scale) * 100 : 0;
		const segment = { phase, label: LABELS[phase], ms, offsetPct: scale > 0 ? (offset / scale) * 100 : 0, widthPct };
		offset += ms;
		return segment;
	});
}

/** "0.4 ms", "12 ms", "1.23 s". */
export function formatMs(ms: number): string {
	if (ms >= 1000) return `${(ms / 1000).toFixed(2)} s`;
	if (ms >= 10) return `${Math.round(ms)} ms`;
	return `${ms.toFixed(1)} ms`;
}

/** "45 s", "5 min", "2 h", "30 d". */
export function formatSeconds(seconds: number): string {
	const trim = (n: number) => String(parseFloat(n.toFixed(1)));
	if (seconds < 60) return `${seconds} s`;
	if (seconds < 3600) return `${trim(seconds / 60)} min`;
	if (seconds < 86400) return `${trim(seconds / 3600)} h`;
	return `${trim(seconds / 86400)} d`;
}

/** When a cookie expires, as a short phrase. */
export function cookieLifetime(c: CookieInfo): string {
	if (c.maxAge < 0) return 'deleted';
	if (c.maxAge > 0) return `${formatSeconds(c.maxAge)} (Max-Age)`;
	if (c.expires) return c.expires.replace('T', ' ').replace(/:\d\dZ$/, ' UTC');
	return 'Session';
}

/** Flag badges of a cookie, in a fixed order. */
export function cookieFlags(c: CookieInfo): string[] {
	const flags: string[] = [];
	if (c.secure) flags.push('Secure');
	if (c.httpOnly) flags.push('HttpOnly');
	if (c.sameSite) flags.push(`SameSite=${c.sameSite}`);
	return flags;
}

export interface ChainStep {
	/** Status of the response to this step ("301", or the final status text). */
	status: string;
	/** Method of the request that got the response; '' for the final step (the method may have changed). */
	method: string;
	url: string;
}

/** The redirects followed plus the final response, in order. A direct response is a chain of one. */
export function redirectChain(hops: HopInfo[], finalStatus: string, finalUrl: string): ChainStep[] {
	const steps: ChainStep[] = hops.map((h) => ({ status: String(h.statusCode), method: h.method, url: h.url }));
	steps.push({ status: finalStatus, method: '', url: finalUrl });
	return steps;
}

/** One-line description of the sent body. */
export function requestBodySummary(req: SentRequestInfo, formatBytes: (n: number) => string): string {
	if (req.bodySize === 0) return 'No body';
	const size = req.bodySize > 0 ? formatBytes(req.bodySize) : 'unknown size';
	if (req.bodyIsBinary) return `Binary body, ${size}`;
	if (req.bodySize > 0 && req.body.length < req.bodySize && new TextEncoder().encode(req.body).length < req.bodySize) {
		return `${size}: showing the start`;
	}
	return size;
}
