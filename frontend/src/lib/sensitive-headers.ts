// Which header names carry secrets. The authoritative list lives in Go
// (internal/sensitive) and is loaded at startup (App.SensitiveHeaderRules);
// the defaults below mirror it so masking also works before that call returns.

export interface SensitiveRules {
	exact: string[];
	suffixes: string[];
}

const DEFAULT_RULES: SensitiveRules = {
	exact: [
		'authorization',
		'proxy-authorization',
		'cookie',
		'set-cookie',
		'x-api-key',
		'x-auth-token',
		'x-access-token',
		'x-secret-key',
		'x-csrf-token',
	],
	suffixes: ['-token', '-api-key', '-apikey', '-secret', '-secret-key', '-password'],
};

let rules: SensitiveRules = DEFAULT_RULES;

/** Replaces the rules with the backend's. */
export function setSensitiveRules(next: SensitiveRules): void {
	rules = { exact: next.exact.map((n) => n.toLowerCase()), suffixes: next.suffixes.map((n) => n.toLowerCase()) };
}

export function resetSensitiveRules(): void {
	rules = DEFAULT_RULES;
}

/** True when the header named `name` is known to carry a secret (case-insensitive). */
export function isSensitiveHeader(name: string): boolean {
	const lower = name.trim().toLowerCase();
	return rules.exact.includes(lower) || rules.suffixes.some((suffix) => lower.endsWith(suffix));
}

/** What a masked value looks like in the interface. */
export const MASKED_VALUE = '••••••••';
