import { describe, expect, it } from 'vitest';
import {
	addLeg,
	bodyOf,
	draftOf,
	emptyDraft,
	needsLater,
	removeLeg,
	type Draft,
	type LegDraft
} from './custom.ts';

function leg(d: Draft, i: number): LegDraft {
	const l = d.legs[i];
	if (!l) throw new Error(`no leg ${i}`);
	return l;
}

describe('the editor of a strategy built by an admin', () => {
	it('starts with one call bought at the money', () => {
		const d = emptyDraft();
		expect(d.legs).toHaveLength(1);
		expect(leg(d, 0)).toMatchObject({ side: 'buy', instrument: 'call', ratio: '1', strike: 'atm' });
	});

	it('sends shares as fractions and leaves the empty fields out', () => {
		const d = emptyDraft();
		d.name = '  Trava de alta ';
		addLeg(d);
		Object.assign(leg(d, 1), { side: 'sell', strike: 'from_leg', from: '0', value: '10' });
		d.regimes = ['uptrend'];
		d.takeProfit = '50';
		const got = bodyOf(d);
		expect(got.ok).toBe(true);
		if (!got.ok) return;
		expect(got.body.name).toBe('Trava de alta');
		expect(got.body.template.legs[0]).toEqual({ side: 'buy', instrument: 'call', ratio: 1, strike: 'atm' });
		expect(got.body.template.legs[1]).toEqual({
			side: 'sell',
			instrument: 'call',
			ratio: 1,
			strike: 'from_leg',
			from: 0,
			value: 0.1
		});
		expect(got.body.template.take_profit).toBe(0.5);
		expect(got.body.template.stop_loss).toBeUndefined();
		expect(got.body.template.later_expiry).toBeUndefined();
	});

	it('takes a delta as it is and a stock without a strike', () => {
		const d = emptyDraft();
		Object.assign(leg(d, 0), { strike: 'delta', value: '0.3' });
		addLeg(d);
		Object.assign(leg(d, 1), { instrument: 'stock' });
		const got = bodyOf(d);
		expect(got.ok && got.body.template.legs[0]?.value).toBe(0.3);
		expect(got.ok && got.body.template.legs[1]).toEqual({ side: 'buy', instrument: 'stock', ratio: 1 });
	});

	it('asks for the later expiry only when a leg is taken later', () => {
		const d = emptyDraft();
		expect(needsLater(d)).toBe(false);
		leg(d, 0).later = true;
		expect(needsLater(d)).toBe(true);
		const got = bodyOf(d);
		expect(got.ok && got.body.template.later_expiry).toEqual({ nearest: 10, typical: 21, farthest: 130 });
	});

	it('names the field it cannot read', () => {
		const d = emptyDraft();
		Object.assign(leg(d, 0), { strike: 'delta', value: 'abc' });
		expect(bodyOf(d)).toEqual({ ok: false, field: 'template.legs.0.value' });
		leg(d, 0).value = '0.3';
		d.expiryNearest = '';
		expect(bodyOf(d)).toEqual({ ok: false, field: 'template.expiry' });
	});

	it('keeps at most four legs, at least one, and moves the links to the legs removed', () => {
		const d = emptyDraft();
		for (let i = 0; i < 5; i++) addLeg(d);
		expect(d.legs).toHaveLength(4);
		Object.assign(leg(d, 2), { strike: 'from_leg', from: '1' });
		Object.assign(leg(d, 3), { strike: 'from_leg', from: '2' });
		removeLeg(d, 1);
		expect(d.legs).toHaveLength(3);
		expect(d.legs[1]).toMatchObject({ strike: 'atm', from: '' });
		expect(d.legs[2]).toMatchObject({ strike: 'from_leg', from: '1' });
		while (d.legs.length > 1) removeLeg(d, 0);
		removeLeg(d, 0);
		expect(d.legs).toHaveLength(1);
	});

	it('reads a stored template back into the form', () => {
		const d = draftOf(
			{
				id: '0190c0de-0000-7000-8000-000000000000',
				uri: 'urn:b3lab:strategy:custom:x',
				name: 'Put ratio',
				description: '1x2',
				created_at: '2026-12-28T10:00:00Z',
				updated_at: '2026-12-28T10:00:00Z',
				template: {
					legs: [
						{ side: 'buy', instrument: 'put', ratio: 1, strike: 'delta', value: 0.4 },
						{ side: 'sell', instrument: 'put', ratio: 2, strike: 'from_leg', from: 0, value: -0.05 }
					],
					expiry: { nearest: 10, typical: 21, farthest: 45 },
					stop_loss: 0.5,
					exit_sessions: 3
				}
			},
			false
		);
		expect(d.enabled).toBe(false);
		expect(leg(d, 0).value).toBe('0.4');
		expect(d.legs[1]).toMatchObject({ ratio: '2', value: '-5', from: '0' });
		expect(d.stopLoss).toBe('50');
		expect(d.exitSessions).toBe('3');
	});
});
