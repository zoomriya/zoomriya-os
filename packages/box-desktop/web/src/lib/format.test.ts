import { expect, it } from 'vitest';
import { checked, duration, planned, setZone } from './format';

it('says a check and a planned restart in a few characters', () => {
	setZone('America/Toronto');
	const now = new Date('2026-12-20T01:00:00Z'); // still the 19th in Toronto
	expect(checked('2026-12-19T11:30:00Z', now)).toBe('Checked today');
	expect(checked('2026-12-19T04:30:00Z', now)).toBe('Checked yesterday');
	expect(checked('2026-12-12T11:30:00Z', now)).toBe('Checked Dec 12');
	expect(checked(null, now)).toBe('Not checked yet');
	expect(planned('2026-12-20T04:30:00Z', now)).toBe('Today at 23:30');
	expect(planned('2026-12-20T08:30:00Z', now)).toBe('Tomorrow at 03:30');
	expect(planned('2026-12-24T08:30:00Z', now)).toBe('Dec 24 at 03:30');
	setZone(undefined);
});

it('gives the uptime in full, or short', () => {
	expect(duration(273600)).toBe('3 days, 4 hours');
	expect(duration(273600, true)).toBe('3 days');
	expect(duration(7200, true)).toBe('2 hours');
});
