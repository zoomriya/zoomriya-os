// Box Desktop's words in the box's language: English as written in the code,
// the others from the package's po/ (scripts/i18n.py extract and words), loaded
// as /words/<lang>.json. Changing the language changes every word on the page
// at once (the native desktop drew itself again).
//
// _("…") gives the words in the language in use; N_("…") only marks words kept
// in a list, translated with _() where they're shown. Words with {name} in
// them are filled in with fill(). _n(n, '{n} app', '{n} apps') gives the words
// that go with a number, in the form the language has for it: how many forms,
// and which one for a number, come from the language's file (Plural-Forms), so
// never write `n === 1 ? … : …`. unit(3, 'hour') is the browser's own "3 hours".

import languages from '../../../src/languages.json';

/** The languages there are, and which are offered: languages.json, the one list. */
const LANGUAGES: Record<string, { name: string; offered: boolean }> = languages;

/**
 * The languages shown (box-desktop.md §5, decided 13 November 2026): English
 * and French, until a native speaker has checked another (`scripts/i18n.py
 * offer de`).
 */
export const RELEASED: readonly string[] = Object.keys(LANGUAGES).filter((code) => LANGUAGES[code].offered);

/** A language's own name: "Français". */
export function languageName(code: string): string {
	return LANGUAGES[code]?.name ?? code;
}

let words = $state<Record<string, string | string[]>>({});
let language = $state('en');

export function _(text: string): string {
	const said = words[text];
	return (Array.isArray(said) ? said[0] : said) || text;
}

/**
 * Which plural form a number takes: the file gives one digit for each number
 * up to 199 (under ""), and every language repeats itself by hundreds.
 */
export function formOf(rule: string, n: number): number {
	const whole = Math.abs(Math.trunc(n));
	return Number(rule[whole < rule.length ? whole : 100 + (whole % 100)] ?? 0);
}

/** Words that go with a number; {n} is the number, more {parts} as in fill(). */
export function _n(n: number, one: string, other: string, parts: Record<string, string | number> = {}): string {
	const forms = words[one], rule = words[''];
	// A language with one form for every number (Japanese) has just its words.
	const text = Array.isArray(forms) ? forms[formOf(String(rule ?? ''), n)] : forms;
	return fill(text || (n === 1 ? one : other), { n: n.toLocaleString(locale()), ...parts });
}

/** "3 hours", "1 minute", as the language says it. */
export function unit(n: number, what: 'minute' | 'hour' | 'day'): string {
	return new Intl.NumberFormat(locale(), { style: 'unit', unit: what, unitDisplay: 'long' }).format(n);
}

export function N_(text: string): string {
	return text;
}

/** Words with {name} parts, filled in: fill(_("{n} days"), { n: 3 }). */
export function fill(text: string, parts: Record<string, string | number>): string {
	return text.replace(/\{(\w+)\}/g, (all, key: string) => (key in parts ? String(parts[key]) : all));
}

/** The language in use, one of RELEASED. */
export function lang(): string {
	return language;
}

/** The language as Intl and HTML name it (zh-CN). */
export function locale(): string {
	return language.replace('_', '-');
}

/** From now on, words in this language; English for a hidden one, or where it has none. */
export async function use(code: string): Promise<void> {
	const chosen = RELEASED.includes(code) ? code : 'en';
	if (chosen === language && (chosen === 'en' || Object.keys(words).length)) return;
	let loaded: Record<string, string | string[]> = {};
	if (chosen !== 'en') {
		try {
			const answer = await fetch(`/words/${chosen}.json`, { cache: 'no-cache' });
			if (answer.ok) loaded = await answer.json();
		} catch {
			// English, then: the page works on without its translations.
		}
	}
	words = loaded;
	language = chosen;
	document.documentElement.lang = locale();
}
