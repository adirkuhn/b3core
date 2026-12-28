import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { describeNotification, netPrice, notificationLink, notificationSource } from './describe';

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
			{ kind: 'previewed', setup: 'rsi_early_breakout', direction: 'bullish', level: 43, price: 41.6 },
			/Preview \(not confirmed\): PETR4 makes an Early RSI breakout, breakout up at 41\.60.*close beyond 43\.00 confirms it or not/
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
		],
		[
			{ kind: 'stop_reached', structure: 'bull_put_spread', trade_id: 't', level: 500, price: -520 },
			/PETR4: the Bull put spread reached its stop on Dec 22, 2026: a loss of R\$\s?520\.00 for a stop of R\$\s?500\.00/
		],
		[
			{ kind: 'target_reached', structure: 'fence', trade_id: 't', level: 300, price: 310 },
			/the Fence reached its target.*a gain of R\$\s?310\.00/
		],
		[
			{ kind: 'manage_point', structure: 'itm_gut', trade_id: 't', level: 29, price: 29.4 },
			/PETR4 reached the point to manage the .*, 29\.00, on Dec 22, 2026: it closed at 29\.40/
		],
		[
			{
				kind: 'roll_due',
				structure: 'covered_call',
				trade_id: 't',
				leg: 'PETRA400',
				quantity: 900,
				expiry: '2027-01-15',
				price: 5.2,
				level: 7.1
			},
			/roll PETRA400.*expiring Jan 15, 2027.*buy it back at 5\.20.*at least at 7\.10, 900 options/
		],
		[
			{ kind: 'mesh_step', structure: 'fence', trade_id: 't', direction: 'bullish', level: 31.93, price: 32 },
			/PETR4 closed at 32\.00 on Dec 22, 2026, a step above the last lot of the Fence mesh, 31\.93: time for another lot/
		],
		[
			{ kind: 'mesh_step', structure: 'fence', trade_id: 't', direction: 'bearish', level: 30, price: 29.8 },
			/below the first lot.*30\.00: time to close it and turn to a rise/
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

it('links the news of a trade to the journal', () => {
	expect(
		notificationLink({ ...base, kind: 'stop_reached', trade_id: 'a/b' } as Schemas['Notification'])
	).toBe('/journal#trade-a%2Fb');
	expect(notificationLink({ ...base, kind: 'detected' } as Schemas['Notification'])).toBe('/assets/PETR4');
});

it('names the prices of a notification of the session', () => {
	const n = { ...base, kind: 'entry_reached', quoted_at: '2026-12-22T15:42:00Z' } as Schemas['Notification'];
	expect(notificationSource({ ...n, source: 'b3_delayed' })).toBe('B3, 15 min delayed, 12:42');
	expect(notificationSource({ ...n, source: 'mt5' })).toBe('real time (MT5), 12:42');
	expect(notificationSource({ ...n, source: 'profit' })).toBe('real time (Profit), 12:42');
	expect(notificationSource({ ...base, kind: 'detected' } as Schemas['Notification'])).toBeUndefined();
});
