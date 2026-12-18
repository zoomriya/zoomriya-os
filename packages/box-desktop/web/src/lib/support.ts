// Support Center's helpers (the native desktop's support.py).

import { day } from './format';
import { _, _n, fill } from './i18n.svelte';
import type { Answer } from './api';

export const SUPPORT_URL = 'zoomriya.com/support';

/** The OS's support period (os-release's SUPPORT_END), as a date in words. */
export function updatesUntil(status: Answer): string {
	const end = status.support_end ?? '';
	return end ? fill(_('Until {date}'), { date: day(end) }) : '';
}

/** A bundle's checks in a few words. */
export function findings(bundle: Answer): string {
	const errors = bundle.errors ?? 0, warnings = bundle.warnings ?? 0;
	if (!errors && !warnings) return _('No problems found');
	const parts = [];
	if (errors) parts.push(_n(errors, '{n} problem', '{n} problems'));
	if (warnings) parts.push(_n(warnings, '{n} warning', '{n} warnings'));
	return parts.join(', ');
}
