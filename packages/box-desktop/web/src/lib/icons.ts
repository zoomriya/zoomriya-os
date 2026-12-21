// The line icons of the top bar, the windows and Control Panel's rows, and
// their badges (the native desktop's icons.py): drawn in the theme's colours
// (CSS's currentColor, from the role's class), or white on a small tile in
// their badge shade.

import { BADGE, BADGE_SHADES, GLYPHS } from './words';
import { linear } from './tiles';

/** A line icon, px across, in currentColor. */
export function glyphSvg(name: string, px: number, width = 1.8): string {
	const body = (GLYPHS[name] ?? '').replaceAll('{c}', 'currentColor');
	return `<svg xmlns="http://www.w3.org/2000/svg" width="${px}" height="${px}" viewBox="0 0 24 24" ` +
		`fill="none" stroke="currentColor" stroke-width="${width}" stroke-linecap="round" ` +
		`stroke-linejoin="round" aria-hidden="true">${body}</svg>`;
}

/** A row's role, where it isn't the accent, says the badge's colour instead. */
const BADGE_ROLE: Record<string, string> = { ok: 'green', warn: 'orange', muted: 'graphite' };

export function badgeShade(name: string, role = 'accent', shade = ''): string {
	return shade || BADGE_ROLE[role] || BADGE[name] || 'blue';
}

let made = 0;

/** A line icon as a small tile: white on its colour. */
export function badgeSvg(name: string, px: number, shade: string): string {
	const [top, bottom] = BADGE_SHADES[shade] ?? BADGE_SHADES.blue;
	const p = `b${++made}-`;
	// A rounded square of one colour, its corners about a quarter of its side,
	// and the icon flat white on it: no sheen, no shadow.
	return `<svg xmlns="http://www.w3.org/2000/svg" width="${px}" height="${px}" viewBox="0 0 24 24" aria-hidden="true"><defs>` +
		linear(`${p}bg`, [[0, top, 1], [1, bottom, 1]]) + '</defs>' +
		`<rect x=".5" y=".5" width="23" height="23" rx="5.6" fill="url(#${p}bg)"/>` +
		'<g transform="translate(3.6 3.6) scale(.7)" fill="none" stroke="#fff" stroke-width="2.1" ' +
		`stroke-linecap="round" stroke-linejoin="round">${(GLYPHS[name] ?? '').replaceAll('{c}', '#fff')}</g>` +
		'</svg>';
}
