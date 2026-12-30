// The firewall's counted connections, by app.

import type { Answer } from './api';

export interface AppConnections {
	who: string;
	count: number;
	/** The latest of its addresses' times. */
	last: string;
	to: Answer[];
}

/** Each app once, in the order first listed, with its addresses. */
export function byApp(listed: Answer[]): AppConnections[] {
	const apps = new Map<string, AppConnections>();
	for (const c of listed) {
		const who = c.who || c.account || '';
		const app: AppConnections = apps.get(who) ?? { who, count: 0, last: '', to: [] };
		app.count += c.count ?? 0;
		if (c.last && (!app.last || Date.parse(c.last) > Date.parse(app.last))) app.last = c.last;
		app.to.push(c);
		apps.set(who, app);
	}
	return [...apps.values()];
}
