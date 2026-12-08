// Pure logic of the request/response splitter: the stored ratio, clamping to
// minimum pane heights, pointer and keyboard movement.

export const DEFAULT_SPLIT_RATIO = 0.5;
/** Smallest height (px) either pane may be dragged to. */
export const MIN_PANE_PX = 160;
/** Keyboard step as a fraction of the container; Shift takes the large one. */
export const KEY_STEP = 0.02;
export const KEY_STEP_LARGE = 0.1;

/** A stored ratio, or the default when it is missing or unusable. */
export function parseRatio(stored: string | null | undefined): number {
	if (stored === null || stored === undefined || stored.trim() === '') return DEFAULT_SPLIT_RATIO;
	const n = Number(stored);
	return Number.isFinite(n) && n > 0 && n < 1 ? n : DEFAULT_SPLIT_RATIO;
}

export interface Bounds {
	min: number;
	max: number;
}

/**
 * The ratios the top pane may take so both panes keep `minPane` pixels. A
 * container too small for two minimum panes allows only the middle.
 */
export function ratioBounds(containerHeight: number, separatorHeight = 0, minPane = MIN_PANE_PX): Bounds {
	const usable = containerHeight - separatorHeight;
	if (usable <= 0) return { min: DEFAULT_SPLIT_RATIO, max: DEFAULT_SPLIT_RATIO };
	if (usable < 2 * minPane) return { min: 0.5, max: 0.5 };
	return { min: minPane / usable, max: 1 - minPane / usable };
}

export function clampRatio(ratio: number, bounds: Bounds): number {
	return Math.min(bounds.max, Math.max(bounds.min, ratio));
}

/** The ratio for a pointer at `pointerY`, given the container's top edge and height. */
export function ratioFromPointer(pointerY: number, containerTop: number, containerHeight: number): number {
	if (containerHeight <= 0) return DEFAULT_SPLIT_RATIO;
	return (pointerY - containerTop) / containerHeight;
}

/**
 * The ratio after a key on the separator, or null when the key does nothing.
 * Arrow up/left move the divider towards the top, down/right towards the
 * bottom; Home and End go to the limits.
 */
export function ratioAfterKey(key: string, ratio: number, bounds: Bounds, large = false): number | null {
	const step = large ? KEY_STEP_LARGE : KEY_STEP;
	switch (key) {
		case 'ArrowUp':
		case 'ArrowLeft':
			return clampRatio(ratio - step, bounds);
		case 'ArrowDown':
		case 'ArrowRight':
			return clampRatio(ratio + step, bounds);
		case 'Home':
			return bounds.min;
		case 'End':
			return bounds.max;
		default:
			return null;
	}
}

/** aria-valuenow: the top pane's share in whole percent. */
export function percent(ratio: number): number {
	return Math.round(ratio * 100);
}
