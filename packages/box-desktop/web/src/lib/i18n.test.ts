import { describe, expect, it } from 'vitest';
import { _n, formOf, unit } from './i18n.svelte';

describe('words that go with a number', () => {
	it('are English as written, until a language is loaded', () => {
		expect([1, 2, 1200].map((n) => _n(n, '{n} app', '{n} apps'))).toEqual(['1 app', '2 apps', '1,200 apps']);
		expect(unit(3, 'hour')).toBe('3 hours');
	});

	it("take the form the language's file says", () => {
		// Polish: one, a few (2 to 4, not 12 to 14), many.
		const polish = Array.from({ length: 200 }, (_x, n) =>
			n === 1 ? 0 : n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 10 || n % 100 >= 20) ? 1 : 2
		).join('');
		expect([1, 3, 5, 13, 22, 1003, 1012].map((n) => formOf(polish, n))).toEqual([0, 1, 2, 2, 1, 1, 2]);
	});
});
