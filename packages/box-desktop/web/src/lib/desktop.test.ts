// The web desktop's own rules, as the native desktop's tests checked them
// (tests/box-desktop before): the menu's search, the accents, sizes and
// times, app tiles, the fixed address and People's rules.

import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it, vi } from 'vitest';
import { grouped, sections, TOOLS } from './desk.svelte';
import { appLetters, duration, initials, size } from './format';
import { withTool } from './myira';
import { fixedSettings, maskOf, prefixLength } from './network';
import { detailsProblem, guardianChoices, inOrder, passwordProblem } from './people';
import { fold, search } from './search';
import { appSvg, crc32 } from './tiles';
import { lang, languageName, RELEASED, use } from './i18n.svelte';
import { ACCENTS, driveHealth, driveIsSick, HELP, SECTION_WORDS, SETTINGS } from './words';

function everySection(): Map<string, string> {
	const found = new Map<string, string>();
	for (const kind of Object.keys(TOOLS)) for (const [id, title] of sections(kind, true)) found.set(`${kind} ${id}`, title);
	return found;
}

const find = (typed: string) =>
	search(typed, Object.fromEntries(Object.entries(TOOLS).map(([k, [e]]) => [k, e])), everySection(), HELP);

describe("the top bar's search", () => {
	it('points every entry at a real section', () => {
		const known = everySection();
		for (const [kind, section] of SECTION_WORDS) expect(known.has(`${kind} ${section}`), `${kind} ${section}`).toBe(true);
		for (const [kind, section] of SETTINGS) expect(known.has(`${kind} ${section}`), `${kind} ${section}`).toBe(true);
		for (const [, , kind, section] of HELP) expect(known.has(`${kind} ${section}`), `${kind} ${section}`).toBe(true);
	});

	it('can find every section', () => {
		expect(new Set(SECTION_WORDS.map(([k, s]) => `${k} ${s}`))).toEqual(new Set(everySection().keys()));
	});

	it('lists each setting once', () => {
		const all = SETTINGS.map((s) => s.join(' '));
		expect(all.filter((s, i) => all.indexOf(s) !== i)).toEqual([]);
	});

	it("groups Control Panel's sections under titles, each once", () => {
		for (const withSound of [true, false]) {
			const groups = grouped('control', withSound);
			expect(groups.map((g) => g.title)).toEqual(['Connections', 'Hardware', 'People & security', 'Preferences', 'System']);
			const ids = groups.flatMap((g) => g.items.map(([id]) => id));
			expect(ids).toEqual(sections('control', withSound).map(([id]) => id));
			expect(new Set(ids).size).toBe(ids.length);
		}
		expect(grouped('storage', true).map((g) => g.title)).toEqual(['']);
	});

	it('finds what people type', () => {
		for (const [typed, kind, section] of [
			['ssh', 'control', 'access'], ['reboot', 'control', 'restarts'], ['wifi', 'control', 'network'],
			['time zone', 'control', 'time'], ['firewall', 'control', 'security'], ['diagnostics', 'support', 'diagnostics'],
			['serial', 'support', 'contact'], ['RESOLUTION', 'control', 'display'], ['factory reset', 'control', 'restore'],
			['hot', 'resources', 'temperature'], ['wallpaper', 'control', 'appearance'], ['accent', 'control', 'appearance'],
			['dark', 'control', 'appearance']
		]) {
			expect(find(typed).map((f) => `${f.kind} ${f.section}`), typed).toContain(`${kind} ${section}`);
		}
	});

	it('finds actions, and nothing for nothing', () => {
		expect(find('log out').map((f) => f.action)).toContain('sign-out');
		expect(find('dark').map((f) => f.action)).toContain('midnight');
		expect(find('lock').map((f) => f.action)).toContain('lock');
		expect(find('lock').map((f) => `${f.kind} ${f.section}`)).toContain('control display');
		expect(find('backup').map((f) => `${f.kind} ${f.section}`)).toContain('storage backups');
		expect(find('zzzq')).toEqual([]);
		expect(find('   ')).toEqual([]);
		expect(fold('Réseau')).toBe('reseau');
	});
});

describe('the accents', () => {
	const lum = (colour: string) => {
		const channel = (i: number) => {
			const c = parseInt(colour.slice(i, i + 2), 16) / 255;
			return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
		};
		return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
	};
	const contrast = (a: string, b: string) => {
		const [high, low] = [lum(a), lum(b)].sort((x, y) => y - x);
		return (high + 0.05) / (low + 0.05);
	};

	it('each reads at 4.5:1 in both themes', () => {
		for (const [key, [, day, , night]] of Object.entries(ACCENTS)) {
			expect(contrast(day, '#f2f4f7'), key).toBeGreaterThanOrEqual(4.5);
			expect(contrast(day, '#ffffff'), key).toBeGreaterThanOrEqual(4.5);
			expect(contrast(night, '#21283a'), key).toBeGreaterThanOrEqual(4.5);
			expect(contrast(night, '#0b0e1a'), key).toBeGreaterThanOrEqual(4.5);
		}
	});
});

describe('words for numbers', () => {
	it('sizes', () => {
		expect(size(0)).toBe('0 bytes');
		expect(size(999)).toBe('999 bytes');
		expect(size(1500)).toBe('1.5 KB');
		expect(size(2_000_000_000_000)).toBe('2.0 TB');
	});

	it('how long it has run', () => {
		expect(duration(3 * 86400 + 4 * 3600 + 120)).toBe('3 days, 4 hours');
		expect(duration(86400)).toBe('1 day, 0 hours');
		expect(duration(600)).toBe('10 minutes');
	});

	it("initials and an app's letters", () => {
		expect(initials('Anna Miller')).toBe('AM');
		expect(initials('emma')).toBe('EM');
		expect(appLetters('Photos')).toBe('Ph');
		expect(appLetters('General Settings')).toBe('GS');
	});

	it("keeps each other app's colour as the native desktop chose it (zlib's CRC-32)", () => {
		expect(crc32('photos') % 8).toBe(1);
		expect(crc32('settings') % 8).toBe(5);
		expect(appSvg('notes', 'Notes', 64)).toContain('>No<');
	});
	it("draws our apps with their own icon, as the apps show it", () => {
		const photos = appSvg('photos', 'Photos', 64);
		expect(photos).not.toContain('<text');
		expect(photos).toContain('stroke="#fff"');
	});
});

describe('a fixed address', () => {
	it('takes a mask either way', () => {
		expect(prefixLength('255.255.255.0')).toBe(24);
		expect(prefixLength('24')).toBe(24);
		expect(prefixLength('255.0.255.0')).toBeNull();
		expect(maskOf(20)).toBe('255.255.240.0');
	});

	it("is the agent's fields, or words for the person", () => {
		expect(fixedSettings('192.168.1.40', '255.255.255.0', '192.168.1.1', '')).toEqual(
			{ mode: 'fixed', address: '192.168.1.40/24', gateway: '192.168.1.1', dns: ['192.168.1.1'] });
		expect(() => fixedSettings('192.168.1', '255.255.255.0', '', '')).toThrow(/192.168.1.40/);
		expect(() => fixedSettings('192.168.1.40', 'nope', '', '')).toThrow(/255.255.255.0/);
	});
});

describe('People', () => {
	const family = [
		{ id: 1, username: 'emma', display_name: 'Emma', role: 'admin', is_active: true, kind: 'adult', level: 'adult' },
		{ id: 2, username: 'zed', display_name: 'Zed', role: 'family', is_active: true, kind: 'adult', level: 'adult' },
		{ id: 3, username: 'kid', display_name: 'Grace', role: 'family', is_active: true, kind: 'child', level: 'child' },
		{ id: 4, username: 'rose', display_name: 'Rose', role: 'family', is_active: false, kind: 'adult', level: 'adult' }
	];

	it('lists admins first, then by name, the turned off last', () => {
		expect(inOrder(family).map((p) => p.id)).toEqual([1, 3, 2, 4]);
	});

	it("a child's parents are adults whose account is on", () => {
		expect(guardianChoices(family).map((p) => p.id)).toEqual([1, 2]);
		expect(guardianChoices(family, 1).map((p) => p.id)).toEqual([2]);
	});

	it('checks passwords and details', () => {
		expect(passwordProblem('short', 'short')).toMatch(/8 characters/);
		expect(passwordProblem('long enough', 'long enougH')).toMatch(/match/);
		expect(passwordProblem('long enough', 'long enough')).toBe('');
		expect(detailsProblem('', 'x', false, [])).toMatch(/name/);
		expect(detailsProblem('Sarah', 'pri ya', false, [])).toMatch(/no spaces/);
		expect(detailsProblem('Sarah', 'sarah', true, [])).toMatch(/guardian/);
		expect(detailsProblem('Sarah', 'sarah', true, [1])).toBe('');
	});
});

describe("the OS's name", () => {
	it('is never written into a page with its version (the os-release template has it)', () => {
		const walk = (dir: string): string[] => readdirSync(dir).flatMap((f: string) => {
			const path = join(dir, f);
			return statSync(path).isDirectory() ? walk(path) : [path];
		});
		for (const path of walk(join(import.meta.dirname, '..')).filter((p) => /\.(ts|svelte)$/.test(p) && !p.endsWith('.test.ts'))) {
			expect(readFileSync(path, 'utf8'), path).not.toMatch(/ZOOMRIYA OS \d/);
		}
	});
});

describe('languages', () => {
	it('shows English and French only for now; a hidden language shows English', async () => {
		expect(RELEASED).toEqual(['en', 'fr']);
		expect(languageName('ta')).toBe('தமிழ்'); // known, hidden
		for (const hidden of ['ta', 'de', 'es', 'ja', 'zh_CN', 'xx']) {
			await use(hidden);
			expect(lang()).toBe('en');
		}
	});
});

describe('the app that comes with every app', () => {
	it('shows only while another app is installed', async () => {
		const { desk } = await import('./desk.svelte');
		desk.gotApps([{ id: 'settings', name: 'General Settings', dock: true }]);
		expect(desk.shownApps).toEqual([]);
		desk.gotApps([{ id: 'settings', name: 'General Settings', dock: true }, { id: 'photos', name: 'Photos' }]);
		expect(desk.shownApps.map((a) => a.id).sort()).toEqual(['photos', 'settings']);
		expect(desk.inDock('settings')).toBe(true);
		expect(desk.inDock('photos')).toBe(false);
	});

	it('is on the dock until an admin takes it off, and can go back', async () => {
		const { desk } = await import('./desk.svelte');
		const both = [{ id: 'settings', name: 'General Settings', dock: true }, { id: 'photos', name: 'Photos' }];
		vi.stubGlobal('fetch', () => new Promise(() => {}));
		desk.member = { id: 1, username: 'sam', name: 'Sam' };
		desk.gotApps(both);
		desk.pinApp('settings', false);
		expect(desk.inDock('settings')).toBe(false);
		desk.pinApp('settings', true);
		expect(desk.inDock('settings')).toBe(true);
		// Removed and installed again: as new.
		desk.pinApp('settings', false);
		desk.gotApps([both[1]]);
		desk.gotApps(both);
		expect(desk.inDock('settings')).toBe(true);
		desk.member = null;
	});

	it('opens each app at its route', async () => {
		const { desk } = await import('./desk.svelte');
		// Opened by IP address while the box has a name: the page's own address,
		// the only one it may frame (a white window otherwise).
		desk.boxName = 'box.local';
		vi.stubGlobal('location', { hostname: '192.168.2.10' });
		desk.gotApps([{ id: 'settings', route: '/' }, { id: 'photos', route: '/photos/' }, { id: 'notes' }]);
		expect(desk.appAddress('settings')).toBe('https://192.168.2.10/');
		expect(desk.appAddress('photos')).toBe('https://192.168.2.10/photos/');
		expect(desk.appAddress('notes')).toBe('https://192.168.2.10/notes/');
		desk.appBase = 'http://zoomriya.localhost:7480/';
		expect(desk.appAddress('settings')).toBe('http://zoomriya.localhost:7480/');
		expect(desk.appAddress('notes')).toBe('http://zoomriya.localhost:7480/notes/');
		desk.appBase = '';
		vi.unstubAllGlobals();
	});
});

describe("Myira's panel, opened from a tool's ?", () => {
	it('names the tool only in a question about the window itself', () => {
		for (const q of ['what is this?', 'What can I do here?', 'how do I use this page', 'What’s this?', "C'est quoi ça ?", 'À quoi ça sert ?', 'Que puis-je faire ici ?'])
			expect(withTool('In Log Center: ', q)).toBe('In Log Center: ' + q);
		for (const q of ['what time is it?', 'hi', 'how do I boil an egg?', 'what day is it here', 'what is the weather this week?', '/web', 'why is it slow?', 'Quelle heure est-il ?', 'Comment ça va ?'])
			expect(withTool('In Log Center: ', q)).toBe(q);
	});
});

describe("a drive's health", () => {
	it("knows every word the agent has for it (disks.go)", () => {
		const agent = readFileSync(join(__dirname, '../../../../zoomriya-agent/src/disks.go'), 'utf8');
		const words = [...agent.matchAll(/health\w+\s+= "([a-z-]+)"/g)].map((m) => m[1]);
		expect(words.sort()).toEqual(['check-soon', 'healthy', 'replace-now', 'unknown']);
		expect(words.map((w) => driveHealth(w)[0])).toEqual(['warning', 'healthy', 'failing', 'unknown']);
	});

	it('asks for attention only when a drive is going bad', () => {
		expect(['healthy', 'unknown', undefined, 'check-soon', 'replace-now'].map(driveIsSick)).toEqual([false, false, false, true, true]);
	});
});

describe('the bell', () => {
	it('clears what is there, and shows what comes after', async () => {
		const { desk } = await import('./desk.svelte');
		const save = vi.spyOn(desk, 'savePrefs').mockImplementation(() => {});
		const first = { time: '2026-12-19T10:00:00Z', kind: 'update', message: 'One' };
		desk.notes = [first];
		expect(desk.unread().length).toBe(1);
		desk.clearNotes();
		expect(save).toHaveBeenCalled();
		expect(desk.shownNotes()).toEqual([]);
		desk.notes = [first, { time: '2026-12-19T11:00:00Z', kind: 'update', message: 'Two' }];
		expect(desk.shownNotes().map((n) => n.message)).toEqual(['Two']);
		expect(desk.unread().length).toBe(1);
		save.mockRestore();
	});
});
