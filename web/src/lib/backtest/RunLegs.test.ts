import { render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import RunLegs from './RunLegs.svelte';

it('tells the share and each leg at the entry, the exit and the expiry, and how each ended', () => {
	render(RunLegs, {
		legs: [
			{ side: 'sell', instrument: 'call', ticker: 'ABCDA400', strike: 40, price: 1.2, quantity: 1 },
			{ side: 'buy', instrument: 'call', ticker: 'ABCDA440', strike: 44, price: 0.3, quantity: 1 }
		],
		spot: 40.1,
		exit: {
			date: '2027-01-08',
			value: -0.5,
			profit: 0.4,
			reason: 'take_profit',
			spot: 41.3,
			leg_prices: [1.4, 0.2]
		},
		hold: { date: '2027-01-15', value: -2, profit: -1.1, spot: 42, leg_prices: [2, 0] },
		fates: ['exercised', 'worthless']
	});
	expect(screen.getByText('Share: 40.10 at the entry, 41.30 at the exit, 42.00 at the expiry.')).toBeTruthy();
	const rows = screen.getAllByRole('row');
	expect(rows[1]?.textContent).toContain('Sell call ABCDA400');
	expect(rows[1]?.textContent).toContain('40.00');
	expect(rows[1]?.textContent).toContain('1.20');
	expect(rows[1]?.textContent).toContain('1.40');
	expect(rows[1]?.textContent).toContain('Exercised (2.00)');
	expect(rows[2]?.textContent).toContain('Expired worthless');
});

it('says when the stored sessions end before the expiry', () => {
	render(RunLegs, {
		legs: [{ side: 'buy', instrument: 'put', ticker: 'ABCDM380', strike: 38, price: 0.5, quantity: 1 }],
		spot: 40,
		exit: { date: '2027-01-08', value: 0.4, profit: -0.1, reason: 'open', spot: 39, leg_prices: [0.4] }
	});
	expect(screen.getByText('Share: 40.00 at the entry, 39.00 at the exit.')).toBeTruthy();
	expect(screen.getAllByRole('row')[1]?.textContent).toContain('—');
});

it('marks a leg priced without a trade on the session of the exit', () => {
	render(RunLegs, {
		legs: [
			{ side: 'buy', instrument: 'stock', ticker: 'ABCD4', price: 58, quantity: 1 },
			{ side: 'sell', instrument: 'call', ticker: 'ABCDK123', strike: 11.16, price: 47.28, quantity: 1 }
		],
		spot: 58,
		exit: {
			date: '2026-11-18',
			value: 11.2,
			profit: 0.48,
			reason: 'exit_by',
			spot: 43.17,
			leg_prices: [43.17, 31.97],
			untraded_legs: [false, true]
		}
	});
	const rows = screen.getAllByRole('row');
	expect(rows[1]?.textContent).not.toContain('No trade');
	expect(rows[2]?.textContent).toContain('31.97 (No trade that day: intrinsic and last time value)');
});

it('tells the dividends the shares received', () => {
	render(RunLegs, {
		legs: [
			{ side: 'buy', instrument: 'stock', ticker: 'ABCD4', price: 40, quantity: 1 },
			{ side: 'sell', instrument: 'call', ticker: 'ABCDB42', strike: 42, price: 1, quantity: 1 }
		],
		spot: 40,
		exit: {
			date: '2027-02-20',
			value: 40.3,
			profit: 1.3,
			reason: 'exit_by',
			spot: 39.5,
			leg_prices: [39.5, 0.2],
			dividends: 1
		},
		hold: { date: '2027-02-26', value: 42, profit: 3, spot: 41.5, leg_prices: [41.5, 0.5], dividends: 1 }
	});
	expect(screen.getByText('Dividends received: 1.00 by the exit, 1.00 by the expiry.')).toBeTruthy();
});

it('says nothing of dividends when none was paid', () => {
	render(RunLegs, {
		legs: [{ side: 'buy', instrument: 'put', ticker: 'ABCDM380', strike: 38, price: 0.5, quantity: 1 }],
		exit: { date: '2027-01-08', value: 0.4, profit: -0.1, reason: 'open', leg_prices: [0.4] }
	});
	expect(screen.queryByText(/Dividends/)).toBeNull();
});
