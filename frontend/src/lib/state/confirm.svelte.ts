// One shared confirmation dialog: callers `await confirm.ask(...)`, the
// ConfirmDialog component renders the pending request and settles it.

export interface ConfirmOptions {
	title: string;
	description: string;
	confirmLabel: string;
	/** Style the confirm button as destructive. */
	destructive?: boolean;
}

export interface PendingConfirm extends ConfirmOptions {
	resolve: (confirmed: boolean) => void;
}

export class ConfirmState {
	pending = $state<PendingConfirm | null>(null);

	/** Resolves true when the user confirms, false when they cancel or another question replaces this one. */
	ask(options: ConfirmOptions): Promise<boolean> {
		this.settle(false);
		return new Promise((resolve) => {
			this.pending = { ...options, resolve };
		});
	}

	settle(confirmed: boolean) {
		const current = this.pending;
		this.pending = null;
		current?.resolve(confirmed);
	}
}

export const confirm = new ConfirmState();
