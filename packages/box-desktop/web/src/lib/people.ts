// People's rules, as the native desktop's people.py had them.

import { _, fill } from './i18n.svelte';

/** ZOOMRIYA ID's shortest password, and a child's most parents or guardians. */
export const MIN_PASSWORD = 8;
export const MAX_GUARDIANS = 2;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type Person = Record<string, any>;

export function shownName(person: Person): string {
	return person.display_name || person.username || '';
}

/** Accounts that are on first, admins first among them, then by name. */
export function inOrder(people: Person[]): Person[] {
	const key = (p: Person) => [p.is_active === false ? 1 : 0, p.role !== 'admin' ? 1 : 0, shownName(p).toLowerCase()] as const;
	return [...people].sort((a, b) => {
		const x = key(a), y = key(b);
		return x[0] - y[0] || x[1] - y[1] || x[2].localeCompare(y[2]);
	});
}

/** Who can be a child's parent or guardian: adults whose account is on. */
export function guardianChoices(people: Person[], leavingOut?: number): Person[] {
	return inOrder(people).filter((p) => p.is_active && p.kind !== 'child' && (p.level ?? 'adult') === 'adult' && p.id !== leavingOut);
}

/** Somewhere the admin is signed in (ZOOMRIYA ID's /auth/me/sessions). */
export interface Device {
	id: string;
	app: 'box-desktop' | 'box-screen' | null;
	browser: string | null;
	system: string | null;
	address: string | null;
	last_used_at: string;
	current: boolean;
}

/** "Chrome on Windows": the same words as the apps' @zoomriya/web/account. */
export function deviceName(device: Device): string {
	if (device.app === 'box-screen') return _('Box Desktop at the box');
	const { browser, system } = device;
	const where = browser && system ? fill(_('{browser} on {system}'), { browser, system }) : (browser ?? system ?? '');
	if (device.app === 'box-desktop') return where ? fill(_('Box Desktop, {where}'), { where }) : _('Box Desktop');
	return where || _('Unknown device');
}

export function passwordProblem(first: string, again: string): string {
	if (first.length < MIN_PASSWORD) return _('Use at least 8 characters.');
	if (first !== again) return _("The passwords don't match.");
	return '';
}

export function detailsProblem(name: string, username: string, child: boolean, guardians: number[]): string {
	if (!name.trim()) return _('Enter their name.');
	if (!username.trim() || /\s/.test(username.trim())) return _('Enter a username with no spaces.');
	if (child && !guardians.length) return _('Choose a parent or guardian.');
	return '';
}
