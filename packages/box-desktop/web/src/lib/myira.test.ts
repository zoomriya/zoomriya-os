// What the page does once one of Myira's tools has run, and her cards' words.
import { describe, expect, it, vi } from 'vitest';
import { afterStep, asksToSee, cardButton, cardTitle, cardWords } from './myira';

function fakeDesk() {
	return {
		prefs: { theme: 'daylight', keyboard: '', handed: 'right', mouse: { speed: 0, accel: true, natural: false } },
		box: { background: 'jellyfish', lock_after: 5, screen_off_after: 10 }, changed: {} as Record<string, number>,
		apps: { photos: { id: 'photos', name: 'Family Photos' } },
		openTool: vi.fn(), setTheme: vi.fn(), changeLook: vi.fn(), turnNotifications: vi.fn(), pinApp: vi.fn(), savePrefs: vi.fn(),
		refreshWidgets: vi.fn(), languageChanged: vi.fn()
	};
}

describe("Myira's tools on the page", () => {
	it('opens a page or an app', () => {
		const desk = fakeDesk();
		afterStep(desk as never, 'open_page', { page: 'control/network' });
		afterStep(desk as never, 'open_page', { page: 'app:photos' });
		expect(desk.openTool.mock.calls).toEqual([['control', 'network'], ['app:photos']]);
	});
	it('applies a change at once and has the open page read it again', () => {
		const desk = fakeDesk();
		afterStep(desk as never, 'set_look', { style: 'midnight', background: 'ocean' }, { tool: 'control', section: 'appearance' });
		expect(desk.setTheme).toHaveBeenCalledWith('midnight');
		expect(desk.box.background).toBe('ocean');
		afterStep(desk as never, 'set_mouse', { speed: 'fast', main_button: 'right' }, { tool: 'control', section: 'keyboard' });
		expect(desk.prefs.mouse).toEqual({ speed: 0.5, accel: true, natural: false });
		expect(desk.prefs.handed).toBe('left');
		expect(desk.changed).toEqual({ 'control appearance': 1, 'control keyboard': 1 });
		afterStep(desk as never, 'network', {}, { tool: 'control', section: 'network' });
		expect(desk.changed['control network']).toBeUndefined();
	});
	it('says on the card what will change', () => {
		const desk = fakeDesk() as never;
		expect(cardWords(desk, 'set_look', { style: 'midnight', accent: 'green' })).toBe('Midnight, Green');
		expect(cardWords(desk, 'set_notifications', { kind: 'update', on: false })).toBe('Updates: Off');
		expect(cardWords(desk, 'set_launcher', { app: 'Photos', on: true })).toBe('Add Photos');
		expect(cardWords(desk, 'set_screen_times', { screen_off_after: 0 })).toBe('Turn the screen off after: Never');
		expect(cardWords(desk, 'set_volume', { percent: 30 })).toBe('30%');
		expect([cardButton('set_look', {}), cardButton('backup_now', {}), cardButton('library_check', { action: 'pause' })]).toEqual(['Change', 'Start', 'Pause']);
		expect(cardTitle('set_look', 'x')).toBe('Change the appearance');
	});
	it('knows when the admin asks to see a page', () => {
		expect(asksToSee('Show me the logs')).toBe(true);
		expect(asksToSee('Any errors in the logs?')).toBe(false);
	});
});
