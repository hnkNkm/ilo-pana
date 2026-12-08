// The single toast service. Components and state go through `notify` so the
// toast library stays an implementation detail (and is easy to mock in tests).

import { toast } from 'svelte-sonner';

export const notify = {
	success: (message: string) => void toast.success(message),
	error: (message: string) => void toast.error(message),
	info: (message: string) => void toast.info(message),
	warning: (message: string) => void toast.warning(message),
};
