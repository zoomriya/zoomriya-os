// Resizing a window by an edge or a corner: the side that isn't dragged stays
// where it is, the window keeps a usable size and stays on the desktop.

export interface Box {
	x: number;
	y: number;
	width: number;
	height: number;
}

/** Each edge and corner, by compass: n is the top, e the right. */
export const EDGES = ['n', 'e', 's', 'w', 'ne', 'se', 'sw', 'nw'] as const;
export type Edge = (typeof EDGES)[number];

/** The smallest a tool's window gets (its sections beside their page), and an app's. */
export const TOOL_MIN: [number, number] = [620, 320];
export const APP_MIN: [number, number] = [360, 320];

/** Along one direction: the new start and length, after moving one end by d. */
function along(start: number, length: number, d: number, first: boolean, least: number, room: number): [number, number] {
	// A window already smaller, on a small screen, may stay as it is.
	const min = Math.min(least, length), end = start + length;
	if (first) {
		const to = Math.min(end - min, Math.max(Math.min(0, start), start + d));
		return [to, end - to];
	}
	const to = Math.max(start + min, Math.min(Math.max(room, end), end + d));
	return [start, to - start];
}

export function resize(from: Box, edge: Edge, dx: number, dy: number, min: [number, number], desk: { width: number; height: number }): Box {
	const box = { ...from };
	if (edge.includes('w') || edge.includes('e')) {
		[box.x, box.width] = along(from.x, from.width, dx, edge.includes('w'), min[0], desk.width);
	}
	if (edge.includes('n') || edge.includes('s')) {
		[box.y, box.height] = along(from.y, from.height, dy, edge.includes('n'), min[1], desk.height);
	}
	return box;
}
