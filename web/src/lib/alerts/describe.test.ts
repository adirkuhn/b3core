import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { describeNotification, netPrice } from './describe';

const base = { id: 'n', uri: 'u', ticker: 'PETR4', date: '2026-12-22', created_at: '2026-12-22T22:00:00Z' };

it('tells every kind in words', () => {
	const cases: [Partial<Schemas['Notification']>, RegExp][] = [
		[
			{ kind: 'detected', setup: 'rsi_divergence', direction: 'bearish', level: 30 },
			/PETR4: RSI divergence, breakout down on Dec 22, 2026, level 30\.00/
		],
		[
			{ kind: 'detected', setup: 'bollinger_reentry', direction: 'bullish' },
			/PETR4: Closed outside.*breakout up on Dec 22/
		],
		[
			{
				kind: 'confirmed',
				setup: 'rsi_early_breakout',
				direction: 'bullish',
				level: 40,
				confirmed_on: '2026-12-23'
			},
			/confirmed the Early RSI breakout, breakout up of Dec 22, 2026 on Dec 23, 2026/
		],
		[
			{ kind: 'level_reached', mark: 'buy_below', level: 36, price: 35.8 },
			/low of 35\.80.*price to buy, 36\.00/
		],
		[
			{ kind: 'level_reached', mark: 'sell_above', level: 40, price: 40.2 },
			/high of 40\.20.*price to sell, 40\.00/
		],
		[
			{ kind: 'idea_new', structure: 'fence', cost: -0.4, expiry: '2027-01-15' },
			/new idea: Fence expiring Jan 15, 2027, 0\.40 credit/
		],
		[
			{ kind: 'entry_reached', structure: 'fence', cost: 0.15, level: 0.2, expiry: '2027-01-15' },
			/Fence expiring Jan 15, 2027 reached your entry of 0\.20 debit: 0\.15 debit/
		]
	];
	for (const [n, want] of cases) {
		expect(describeNotification({ ...base, ...n } as Schemas['Notification'])).toMatch(want);
	}
});

it('reads a net price as a credit or a debit', () => {
	expect(netPrice(-0.3)).toBe('0.30 credit');
	expect(netPrice(0.3)).toBe('0.30 debit');
	expect(netPrice(0)).toBe('no cost');
});
