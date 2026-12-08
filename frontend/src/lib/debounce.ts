export interface Debounced<A extends unknown[]> {
	(...args: A): void;
	/** Runs the pending call now, if any. */
	flush(): void;
	cancel(): void;
}

/** Delays `fn` until `ms` after the last call; only the latest arguments are used. */
export function debounce<A extends unknown[]>(fn: (...args: A) => void, ms: number): Debounced<A> {
	let timer: ReturnType<typeof setTimeout> | undefined;
	let pending: A | undefined;

	const run = () => {
		timer = undefined;
		const args = pending;
		pending = undefined;
		if (args) fn(...args);
	};

	const debounced = ((...args: A) => {
		pending = args;
		if (timer !== undefined) clearTimeout(timer);
		timer = setTimeout(run, ms);
	}) as Debounced<A>;

	debounced.flush = () => {
		if (timer !== undefined) clearTimeout(timer);
		run();
	};
	debounced.cancel = () => {
		if (timer !== undefined) clearTimeout(timer);
		timer = undefined;
		pending = undefined;
	};
	return debounced;
}
