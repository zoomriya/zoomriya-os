// The family's activity lines in the admin's language. The same list as the
// apps' @zoomriya/web/activity: a new line goes in both.

import { _, fill, N_ } from './i18n.svelte';

/**
 * Every line ZOOMRIYA ID and the apps write. They are kept in English, once
 * for the whole family; each admin reads them in their own language. A new
 * line that isn't here yet is shown as it was written.
 */
const LINES: readonly string[] = [
	N_('Signed in'),
	N_('Signed out a device: {name}'),
	N_('Signed out everywhere'),
	N_('Wrong password'),
	N_('Wrong sign-in code'),
	N_('Tried to sign in to a turned-off account'),
	N_('Sign-in locked for {minutes} minutes after {tries} wrong passwords'),
	N_('Sign-in locked for {minutes} minutes after {tries} wrong codes'),
	N_('Chose their own password'),
	N_('Changed their password'),
	N_('Password reset by an admin'),
	N_(
		'Let back in at the box with the setup code: a new password, sign-in codes by email turned off'
	),
	N_('Turned on sign-in codes by email'),
	N_('Turned off sign-in codes by email'),
	N_('Moved sign-in codes to a new email address'),
	N_('Sign-in codes by email turned off by an admin'),
	N_('Added to the family'),
	N_('Added to the family as a child'),
	N_('Deleted the account of {name}'),
	N_('This box was restored from the backup of {date} by {name}'),
	N_('Made an AI app key: {name}'),
	N_('Removed an AI app key: {name}'),
	N_("Set the family's email account"),
	N_("Changed the family's email account"),
	N_("Removed the family's email account"),
	N_("Removed the family's email account; sign-in codes by email turned off for {count}"),
	N_('A new device can read their private chats'),
	N_('Added a device: {name}'),
	N_('Started sharing from a browser: {name}'),
	N_('Made a guest link: {name}'),
	N_("Chose Myira's model: {name}"),
	N_('Backups take {name}'),
	N_('Backups leave out {name}'),
	N_('Where the family lives: {place}'),
	N_('Street maps: {places}'),
	N_('{name} turned on'),
	N_('{name} turned off')
];

const patterns = LINES.map((line) => {
	const names = [...line.matchAll(/\{(\w+)\}/g)].map((part) => part[1]);
	const literal = line
		.split(/\{\w+\}/)
		.map((text) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
		.join('(.+)');
	return { line, names, pattern: new RegExp(`^${literal}$`) };
}).sort((a, b) => a.names.length - b.names.length);

/** A line's words in the member's language. */
export function activityText(what: string): string {
	for (const { line, names, pattern } of patterns) {
		const found = pattern.exec(what);
		if (found) return fill(_(line), Object.fromEntries(names.map((name, i) => [name, found[i + 1]])));
	}
	return what;
}

/** Where it happened: "The box", or ZOOMRIYA ID's or an app's own name. */
export function activitySource(source: string): string {
	return source === 'The box' ? _('The box') : source;
}
