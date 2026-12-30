import { expect, it } from 'vitest';
import { byApp } from './connections';

it('lists each app once, with its addresses, total and latest time', () => {
	const c = (who: string, destination: string, count: number, last: string) => ({ who, destination, count, last });
	const apps = byApp([
		c('Remote access', '203.0.113.2', 2, '2026-10-30T12:00:00Z'), c('The clock', '203.0.113.9', 3, '2026-11-02T22:05:00Z'),
		c('Remote access', '203.0.113.3', 5, '2026-10-31T09:00:00Z')
	]);
	expect(apps.map((a) => [a.who, a.count, a.last, a.to.length])).toEqual([
		['Remote access', 7, '2026-10-31T09:00:00Z', 2], ['The clock', 3, '2026-11-02T22:05:00Z', 1]
	]);
	expect(byApp([])).toEqual([]);
});
