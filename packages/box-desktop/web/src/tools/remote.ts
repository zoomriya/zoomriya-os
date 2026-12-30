// Control Panel › Remote access: how the box is reached away from home
// (zoomriya-connect docs/direct-plus.md §4, §8 A).
// What connectd measures, through box-desktopd (/api/connect/v1/...). The
// way through when nothing direct works is never named on screen.

import { del, get, put } from '../lib/api';
import type { DevicesStatus } from './devices';

/** What connectd knows about being reached from away. */
export interface Reach {
	/** The home's address as the internet sees it, if known. */
	outside_ipv4: string | null;
	/** The box's own lasting IPv6 addresses. */
	ipv6: string[];
	/** The addresses paired devices find. */
	published: string[];
}

export interface RemoteStatus extends DevicesStatus {
	reach: Reach;
	/** The way through when no direct path works is ready. */
	tor: boolean;
	/** Remote access away from home is on. */
	away: boolean;
	port: number;
}

/** The home's case, best first. */
export type Case = 'off' | 'ipv6' | 'ipv4';

export function homeCase(s: RemoteStatus): Case {
	if (!s.away) return 'off';
	return s.reach.ipv6.length ? 'ipv6' : 'ipv4';
}

export const setAway = (on: boolean, password?: string) => put('/api/connect/v1/away', { on, password });

/** The family's own name, as connectd reports it (never the key). */
export interface NamesStatus {
	domain: string | null;
	home: string | null;
	share: string | null;
	records: string[];
	records_at: number | null;
	certificate_days: number | null;
	/** The CAA record to add, so only this box can get certificates. */
	caa: string | null;
	problem: string | null;
	/** Certificates in the public logs that the box did not ask for. */
	strangers: string[];
}

/** What the admin types: the domain, and the key that changes its records (RFC 2136). */
export interface NamesSettings {
	domain: string;
	dns: { server: string; zone: string; key_name: string; algorithm: string; secret: string };
	acme_dns?: { url: string; subdomain: string; username: string; password: string } | null;
}

/** How guests reach the box: the door, with the family's own name, or a
 * direct connection from their browser. */
export interface GuestsStatus {
	door: string | null;
	door_reachable: boolean | null;
	door_only_viewer: boolean | null;
	checked_at: number | null;
	problem: string | null;
	/** A guest link is on and the box waits for guests' browsers. */
	web_listening?: boolean;
	/** Public servers connected that introduce them. */
	web_introducers?: number;
}

export const names = () => get<NamesStatus>('/api/connect/v1/names');
export const guests = () => get<GuestsStatus>('/api/connect/v1/guests');
export const setNames = (s: NamesSettings, password: string) => put('/api/connect/v1/names', { ...s, password });
export const forgetNames = (password: string) => del('/api/connect/v1/names', { password });
