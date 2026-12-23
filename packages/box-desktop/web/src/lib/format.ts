// Sizes, rates, times and durations, as the native desktop wrote them
// (tools.py's size, rate, when and day; app.py's duration), in the box's
// language and its time zone.

import { _, fill, locale, unit } from './i18n.svelte';

/** The box's time zone (setup-status's zone), once known; the browser's until then. */
let zone: string | undefined;

export function setZone(name: string | undefined): void {
	zone = name || undefined;
}

export function size(n: number): string {
	const units = [_('bytes'), _('KB'), _('MB'), _('GB'), _('TB')];
	let unit = 0;
	while (Math.abs(n) >= 1000 && unit < units.length - 1) {
		n /= 1000;
		unit += 1;
	}
	const places = unit ? 1 : 0;
	const value = n.toLocaleString(locale(), { minimumFractionDigits: places, maximumFractionDigits: places, useGrouping: false });
	return `${value} ${units[unit]}`;
}

export function rate(bps: number): string {
	return fill(_('{size}/s'), { size: size(bps) });
}

function parse(stamp: string): Date | null {
	const moment = new Date(stamp);
	return Number.isNaN(moment.getTime()) ? null : moment;
}

function format(moment: Date, options: Intl.DateTimeFormatOptions): string {
	try {
		return new Intl.DateTimeFormat(locale(), { ...options, timeZone: zone }).format(moment);
	} catch {
		return new Intl.DateTimeFormat(locale(), options).format(moment);
	}
}

/** An ISO time as the box's people read it, or "Never". */
export function when(stamp: string | null | undefined): string {
	if (!stamp) return _('Never');
	const moment = parse(stamp);
	if (!moment) return stamp;
	return format(moment, {
		weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
		hourCycle: 'h23'
	});
}

/** An ISO time as a date in words, November 2, 2026, and with at, its time too. */
export function day(stamp: string | null | undefined, at = false): string {
	if (!stamp) return '';
	const moment = parse(stamp);
	if (!moment) return stamp;
	const words = format(moment, { day: 'numeric', month: 'long', year: 'numeric' });
	return at ? fill(_('{date} at {time}'), { date: words, time: clockTime(moment) }) : words;
}

/** How many days from now's day to the moment's, in the box's zone: -1 is yesterday. */
function daysFrom(moment: Date, now: Date): number {
	const midnight = (d: Date): number => {
		const part = (o: Intl.DateTimeFormatOptions): number => {
			try {
				return Number(new Intl.DateTimeFormat('en', { ...o, timeZone: zone }).format(d));
			} catch {
				return Number(new Intl.DateTimeFormat('en', o).format(d));
			}
		};
		return Date.UTC(part({ year: 'numeric' }), part({ month: 'numeric' }) - 1, part({ day: 'numeric' }));
	};
	return Math.round((midnight(moment) - midnight(now)) / 86400000);
}

const shortDay = (moment: Date): string => format(moment, { day: 'numeric', month: 'short' });

/** The last check, in a widget's few characters: Checked today, Checked Dec 12. */
export function checked(stamp: string | null | undefined, now = new Date()): string {
	const moment = stamp ? parse(stamp) : null;
	if (!moment) return _('Not checked yet');
	const days = daysFrom(moment, now);
	if (days === 0) return _('Checked today');
	if (days === -1) return _('Checked yesterday');
	return fill(_('Checked {date}'), { date: shortDay(moment) });
}

/** Something planned, as short: Today at 03:30, Dec 24 at 03:30. */
export function planned(stamp: string | null | undefined, now = new Date()): string {
	const moment = stamp ? parse(stamp) : null;
	if (!moment) return '';
	const time = clockTime(moment);
	const days = daysFrom(moment, now);
	if (days === 0) return fill(_('Today at {time}'), { time });
	if (days === 1) return fill(_('Tomorrow at {time}'), { time });
	return fill(_('{date} at {time}'), { date: shortDay(moment), time });
}

export function clockTime(moment: Date): string {
	return format(moment, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
}

/** The top bar's clock: Thu 12 Nov  17:05. */
export function topBarClock(moment: Date): string {
	return `${format(moment, { weekday: 'short', day: 'numeric', month: 'short' })}  ${clockTime(moment)}`;
}

/** The lock screen's date: Thursday 12 November. */
export function longDate(moment: Date): string {
	return format(moment, { weekday: 'long', day: 'numeric', month: 'long' });
}

/** 3 days, 4 hours; short leaves the hours out once there are days. */
export function duration(seconds: number, short = false): string {
	const days = Math.floor(seconds / 86400);
	if (short && days) return unit(days, 'day');
	let rest = seconds % 86400;
	const hours = Math.floor(rest / 3600);
	rest %= 3600;
	const minutes = Math.floor(rest / 60);
	const parts = days ? [unit(days, 'day')] : [];
	parts.push(hours || days ? unit(hours, 'hour') : unit(minutes, 'minute'));
	return parts.join(', ');
}

export function initials(name: string): string {
	const words = name.replaceAll('_', ' ').split(/\s+/).filter(Boolean);
	const letters = words.length > 1 ? words.slice(0, 2).map((w) => w[0]).join('') : name.slice(0, 2);
	return letters.toUpperCase();
}

/** "Photos" Ph, "General Settings" GS: one or two letters for an app's tile. */
export function appLetters(name: string): string {
	const words = name.split(/\s+/).filter((w) => /^[\p{L}\p{N}]/u.test(w));
	if (words.length > 1) return (words[0][0] + words[1][0]).toUpperCase();
	const word = words[0] ?? '?';
	return word.slice(0, 1).toUpperCase() + word.slice(1, 2).toLowerCase();
}
