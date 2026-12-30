import { describe, expect, it } from 'vitest';
import { homeCase, type RemoteStatus } from '../tools/remote';

const base: RemoteStatus = {
	box_key: 'k', devices: 1, connected: 0, pairing: false, tor: true, away: true, port: 443,
	reach: { outside_ipv4: null, ipv6: [], published: [] }
};
const with_ = (reach: Partial<RemoteStatus['reach']>, more: Partial<RemoteStatus> = {}): RemoteStatus =>
	({ ...base, ...more, reach: { ...base.reach, ...reach } });

describe('remote access: how the box is reached', () => {
	it('off says nothing more', () => {
		const s = with_({ ipv6: ['2a02::1'] }, { away: false });
		expect(homeCase(s)).toBe('off');
	});
	it('IPv6', () => {
		const s = with_({ ipv6: ['2a02::1'], outside_ipv4: '81.2.69.142' });
		expect(homeCase(s)).toBe('ipv6');
	});
	it('no IPv6', () => {
		expect(homeCase(with_({ outside_ipv4: '81.2.69.142' }))).toBe('ipv4');
	});
});
