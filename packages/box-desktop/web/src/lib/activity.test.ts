import { describe, expect, it } from 'vitest';

import { activityText } from './activity';

describe('activityText', () => {
	it('keeps every line as it was written in English', () => {
		for (const line of [
			'Signed in',
			'Added a device: Emma: phone',
			'Family Photos turned off',
			"Removed the family's email account; sign-in codes by email turned off for 2",
			'Sign-in locked for 15 minutes after 5 wrong codes',
			'Something new'
		])
			expect(activityText(line)).toBe(line);
	});
});
