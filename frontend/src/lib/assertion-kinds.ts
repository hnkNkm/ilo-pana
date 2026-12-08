// Presentation rules for assertion kinds. The list of kinds itself comes from
// the backend (assertion.Kinds), so a new kind needs no change here: labels
// are derived from the kind id and hints from the backend's description.

export interface KindInfo {
	kind: string;
	usesTarget: boolean;
	usesExpected: boolean;
	description: string;
}

const WORDS: Record<string, string> = { json: 'JSON', http: 'HTTP', url: 'URL' };

/** "json_path_equals" -> "JSON path equals". */
export function kindLabel(kind: string): string {
	const words = kind.split('_').filter(Boolean).map((w) => WORDS[w] ?? w);
	if (words.length === 0) return kind;
	const first = words[0];
	words[0] = first === first.toUpperCase() ? first : first[0].toUpperCase() + first.slice(1);
	return words.join(' ');
}

export function findKind(kinds: ReadonlyArray<KindInfo>, kind: string): KindInfo | undefined {
	return kinds.find((k) => k.kind === kind);
}

const E_G = 'e.g.';

/**
 * Pulls the hint for the Target or Expected input out of a backend
 * description such as "Target: JSON path; Expected: value. Numbers compare
 * exactly." Falls back to the field name when the description has no hint.
 */
export function placeholderFor(description: string, field: 'target' | 'expected'): string {
	const fallback = field === 'target' ? 'Target' : 'Expected';
	// Protect "e.g." so its period does not end a sentence.
	const text = description.split(E_G).join('e.g\u0000');
	const match = field === 'target' ? /Target:\s*([^;]*?)(?:;|\.(?:\s|$))/ : /Expected:\s*([^;]*?)(?:;|\.(?:\s|$))/;
	const hint = match.exec(text)?.[1]?.split('\u0000').join('.').trim();
	return hint ? hint : fallback;
}

/** The rule a new row starts with: status_equals 200 when available, else the first kind. */
export function defaultRule(kinds: ReadonlyArray<KindInfo>): { kind: string; target: string } {
	if (findKind(kinds, 'status_equals')) return { kind: 'status_equals', target: '200' };
	return { kind: kinds[0]?.kind ?? 'status_equals', target: '' };
}

/** After switching kinds, drop the values of inputs the new kind does not use. */
export function fieldsAfterKindChange(
	rule: { target?: string; expected?: string },
	info: KindInfo | undefined
): { target?: string; expected?: string } {
	if (!info) return { target: rule.target, expected: rule.expected };
	return {
		target: info.usesTarget ? rule.target : '',
		expected: info.usesExpected ? rule.expected : '',
	};
}
