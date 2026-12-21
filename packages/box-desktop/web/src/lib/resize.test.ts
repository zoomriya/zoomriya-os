import { describe, expect, it } from 'vitest';
import { resize, TOOL_MIN } from './resize';

const from = { x: 100, y: 50, width: 800, height: 500 };
const desk = { width: 1280, height: 720 };
const by = (edge: Parameters<typeof resize>[1], dx: number, dy: number, box = from) => resize(box, edge, dx, dy, TOOL_MIN, desk);

describe('resizing a window', () => {
	it('moves only the edge that is dragged', () => {
		expect(by('e', 60, 99)).toEqual({ ...from, width: 860 });
		expect(by('s', 99, 40)).toEqual({ ...from, height: 540 });
		expect(by('w', -60, 0)).toEqual({ ...from, x: 40, width: 860 });
		expect(by('n', 0, 30)).toEqual({ ...from, y: 80, height: 470 });
		expect(by('nw', -10, -20)).toEqual({ x: 90, y: 30, width: 810, height: 520 });
	});
	it('keeps a usable size, with the other side in place', () => {
		expect(by('e', -700, 0).width).toBe(TOOL_MIN[0]);
		const narrow = by('w', 700, 0);
		expect(narrow.width).toBe(TOOL_MIN[0]);
		expect(narrow.x + narrow.width).toBe(900);
	});
	it('stays on the desktop', () => {
		expect(by('se', 9999, 9999)).toEqual({ ...from, width: 1180, height: 670 });
		expect(by('nw', -9999, -9999)).toEqual({ x: 0, y: 0, width: 900, height: 550 });
	});
	it('does not jump when the window already reaches past an edge', () => {
		const out = { ...from, x: -50 };
		expect(by('w', 0, 0, out)).toEqual(out);
		const right = { ...from, x: 700 };
		expect(by('e', 0, 0, right)).toEqual(right);
	});
});
