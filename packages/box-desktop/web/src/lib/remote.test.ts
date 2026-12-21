import { describe, expect, it } from 'vitest';
import { homeCase, type RemoteStatus } from '../tools/remote';

const base: RemoteStatus = {
	box_key: 'k', devices: 1, connected: 0, pairing: false, tor: true, away: true, port: 443,
	reach: { outside_ipv4: null, port_mapped: null, ipv6: [], double_nat: null, published: [], published_at: null }
};
const with_ = (reach: Partial<RemoteStatus['reach']>, more: Partial<RemoteStatus> = {}): RemoteStatus =>
	({ ...base, ...more, reach: { ...base.reach, ...reach } });

describe('remote access: how the box is reached', () => {
	it('off says nothing more', () => {
		const s = with_({ ipv6: ['2a02::1'] }, { away: false });
		expect(homeCase(s)).toBe('off');
	});
	it('a port the router opened is best', () => {
		const s = with_({ port_mapped: '81.2.69.142:443', outside_ipv4: '81.2.69.142', double_nat: false });
		expect(homeCase(s)).toBe('open');
	});
	it('IPv6 without a port', () => {
		const s = with_({ ipv6: ['2a02::1'], outside_ipv4: '81.2.69.142', double_nat: false });
		expect(homeCase(s)).toBe('ipv6');
	});
	it('two routers in a row', () => {
		const s = with_({ outside_ipv4: '81.2.69.142', double_nat: true });
		expect(homeCase(s)).toBe('double');
	});
	it('a shared address with no IPv6', () => {
		expect(homeCase(base)).toBe('shared');
	});
});
