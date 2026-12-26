import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import SuggestionCard from '#lib/market/SuggestionCard.svelte';
import { answerWith, problem } from '#lib/testing.ts';
import Trade from './Trade.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(() => invalidateAll.mockReset());

const suggestion: Schemas['Suggestion'] = {
	id: 's1',
	uri: 'urn:b3lab:suggestion:s1',
	underlying: 'ABCD4',
	date: '2026-12-18',
	structure: 'bull_put_spread',
	regime: 'uptrend',
	iv_bracket: 'high',
	season: 'ordinary',
	expiry: '2027-01-15',
	legs: [
		{ side: 'sell', instrument: 'put', ticker: 'ABCDM380', strike: 38, price: 1 },
		{ side: 'buy', instrument: 'put', ticker: 'ABCDM350', strike: 35, price: 0.3 }
	],
	cost: -0.7,
	max_profit: 0.7,
	max_loss: 2.3,
	breakevens: [37.3],
	levels: { entry: 40, stop_lower: 38, target_upper: 44 },
	prob_chart: 0.75,
	prob_theoretical: 0.68,
	status: 'open',
	created_at: '2026-12-18T22:00:00Z'
};
const trade: Schemas['Trade'] = {
	id: 't1',
	uri: 'urn:b3lab:trade:t1',
	suggestion_id: 's1',
	underlying: 'ABCD4',
	structure: 'bull_put_spread',
	expiry: '2027-01-15',
	quantity: 100,
	entry_price: -0.7,
	opened_on: '2026-12-18',
	notes: '<b>x</b>',
	created_at: '2026-12-18T22:00:00Z'
};

it('shows the three measures apart', () => {
	render(SuggestionCard, { suggestion });
	const odds = screen.getByRole('group', { name: 'Three independent measures' });
	expect(odds.textContent).toContain('75%');
	expect(odds.textContent).toContain('68%');
	expect(odds.textContent).toContain('—');
});

it('tells a THL to roll each month within its band', () => {
	render(SuggestionCard, {
		suggestion: {
			...suggestion,
			structure: 'thl',
			levels: { entry: 40, target_lower: 33.4, target_upper: 47.9 },
			plan: { exit_by: '2027-01-14', roll: true }
		}
	});
	expect(
		screen.getByText(
			/sell the next month's call at the same strike while the price stays between 33.40 and 47.90/
		)
	).toBeTruthy();
});

it('opens with the money for the chosen units', async () => {
	render(SuggestionCard, { suggestion, named: true });
	const link = screen.getByRole('link', { name: 'ABCD4' });
	expect(link.getAttribute('href')).toBe('/assets/ABCD4');
	const amount = (name: string) => screen.getByText(name).nextElementSibling?.textContent;
	expect([amount('You receive'), amount('Largest profit'), amount('Largest loss')]).toEqual([
		'R$70.00',
		'R$70.00',
		'R$230.00'
	]);
	await fireEvent.input(screen.getByLabelText('Units'), { target: { value: '200' } });
	expect(amount('Largest loss')).toBe('R$460.00');
});

it('records the legs as the idea priced them, with what was changed', async () => {
	const sent = answerWith(201, trade);
	render(SuggestionCard, { suggestion });
	await fireEvent.click(screen.getByRole('button', { name: 'I executed this' }));
	await fireEvent.input(screen.getByLabelText('Day'), { target: { value: '2026-12-18' } });
	await fireEvent.input(screen.getByLabelText('Price of ABCDM380'), { target: { value: '1.1' } });
	await fireEvent.input(screen.getByLabelText('Quantity of ABCDM350'), { target: { value: '200' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Record trade' }));
	expect(await screen.findByText(/Executed/)).toBeTruthy();
	expect(sent[0]?.body).toEqual({
		quantity: 100,
		day: '2026-12-18',
		legs: [
			{ ticker: 'ABCDM380', side: 'sell', quantity: 100, price: 1.1 },
			{ ticker: 'ABCDM350', side: 'buy', quantity: 200, price: 0.3 }
		]
	});
});

it('records an executed credit with a negative price', async () => {
	const sent = answerWith(201, trade);
	render(SuggestionCard, { suggestion });
	await fireEvent.click(screen.getByRole('button', { name: 'I executed this' }));
	await fireEvent.click(screen.getByLabelText('Net price only'));
	await fireEvent.input(screen.getByLabelText('Day'), { target: { value: '2026-12-18' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Record trade' }));
	expect(await screen.findByText(/Executed/)).toBeTruthy();
	expect(sent).toEqual([
		{
			method: 'POST',
			path: '/api/v1/suggestions/s1/trade',
			body: { quantity: 100, price: -0.7, day: '2026-12-18' }
		}
	]);
});

it('ignores a suggestion once', async () => {
	const sent = answerWith(204);
	render(SuggestionCard, { suggestion });
	await fireEvent.click(screen.getByRole('button', { name: 'Ignore' }));
	expect(await screen.findByText('Ignored')).toBeTruthy();
	expect(sent[0]?.path).toBe('/api/v1/suggestions/s1/ignore');
	expect(screen.queryByRole('button', { name: 'I executed this' })).toBeNull();
});

it('explains a decision that was made elsewhere', async () => {
	answerWith(409, problem(409, 'ALREADY_DECIDED'));
	render(SuggestionCard, { suggestion });
	await fireEvent.click(screen.getByRole('button', { name: 'Ignore' }));
	expect((await screen.findByRole('alert')).textContent).toContain('already');
});

it('closes a credit by paying', async () => {
	const sent = answerWith(200, trade);
	render(Trade, { trade });
	expect(screen.getByText('<b>x</b>')).toBeTruthy();
	await fireEvent.click(screen.getByRole('button', { name: 'Close trade' }));
	await fireEvent.input(screen.getByLabelText('Net price per unit'), { target: { value: '0.2' } });
	await fireEvent.input(screen.getByLabelText('Day'), { target: { value: '2026-12-21' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Record the end' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]?.body).toEqual({ price: -0.2, day: '2026-12-21', reason: 'target' });
});

it('shows a loss once, without a double negative', () => {
	const closed = { exit_price: -0.9, closed_on: '2026-12-21', exit_reason: 'stop', profit: -20 } as const;
	render(Trade, { trade: { ...trade, ...closed } });
	expect(screen.getByText(/lost/).textContent).not.toContain('-');
});

const byLeg: Schemas['Trade'] = {
	...trade,
	notes: '',
	legs: [
		{
			position: 1,
			side: 'sell',
			instrument: 'put',
			ticker: 'ABCDM380',
			strike: 38,
			expiry: '2026-01-16',
			quantity: 100,
			entry_price: 1,
			dust: false,
			last_price: 0.6,
			last_day: '2026-01-16'
		},
		{
			position: 2,
			side: 'buy',
			instrument: 'put',
			ticker: 'ABCDM350',
			strike: 35,
			expiry: '2026-01-16',
			quantity: 100,
			entry_price: 0.3,
			exit_price: 0.1,
			exit_day: '2026-01-10',
			dust: false
		}
	],
	realised_profit: -20,
	open_profit: 40
};

it('shows each leg with its last close and the results apart', () => {
	render(Trade, { trade: byLeg });
	expect(screen.getByText(/40.00 open/)).toBeTruthy();
	expect(screen.getByText(/20.00 realised/)).toBeTruthy();
	expect(screen.getByText(/delayed/i)).toBeTruthy();
	expect(screen.queryByRole('button', { name: 'Close trade' })).toBeNull();
});

it('closes a leg at a price', async () => {
	const sent = answerWith(200, byLeg);
	render(Trade, { trade: byLeg });
	await fireEvent.click(screen.getByRole('button', { name: 'Close ABCDM380' }));
	await fireEvent.input(screen.getByLabelText('Exit price'), { target: { value: '0.05' } });
	await fireEvent.input(screen.getByLabelText('Day'), { target: { value: '2026-12-21' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Record the exit' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]).toEqual({
		method: 'POST',
		path: '/api/v1/trades/t1/legs/1/exit',
		body: { price: 0.05, day: '2026-12-21', reason: 'target' }
	});
});

it('records dust from the expiry on, and undoes an exit', async () => {
	const sent = answerWith(200, byLeg);
	render(Trade, { trade: byLeg });
	await fireEvent.click(screen.getByRole('button', { name: 'ABCDM380 expired worthless' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalledTimes(1));
	await fireEvent.click(screen.getByRole('button', { name: 'Undo the exit of ABCDM350' }));
	await waitFor(() => expect(sent).toHaveLength(2));
	expect(sent[0]).toEqual({ method: 'POST', path: '/api/v1/trades/t1/legs/1/exit', body: { dust: true } });
	expect(sent[1]).toEqual({ method: 'DELETE', path: '/api/v1/trades/t1/legs/2/exit', body: undefined });
	render(Trade, {
		trade: { ...byLeg, id: 't2', legs: byLeg.legs?.map((l) => ({ ...l, expiry: '2999-01-15' })) }
	});
	expect(screen.getAllByRole('button', { name: /expired worthless/ })).toHaveLength(1);
});

it('corrects the entry of each leg', async () => {
	const sent = answerWith(200, byLeg);
	render(Trade, { trade: byLeg });
	await fireEvent.click(screen.getByRole('button', { name: 'Edit entry' }));
	await fireEvent.input(screen.getByLabelText('Entry price of ABCDM380'), { target: { value: '1.05' } });
	await fireEvent.input(screen.getByLabelText('Quantity of ABCDM350'), { target: { value: '300' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]).toEqual({
		method: 'PUT',
		path: '/api/v1/trades/t1',
		body: {
			quantity: 100,
			day: '2026-12-18',
			legs: [
				{ quantity: 100, price: 1.05 },
				{ quantity: 300, price: 0.3 }
			]
		}
	});
});

it('corrects the net price of a trade without legs', async () => {
	const sent = answerWith(200, trade);
	render(Trade, { trade });
	await fireEvent.click(screen.getByRole('button', { name: 'Edit entry' }));
	await fireEvent.input(screen.getByLabelText('Net price per unit'), { target: { value: '0.8' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]?.body).toEqual({ quantity: 100, price: -0.8, day: '2026-12-18', notes: '<b>x</b>' });
});

it('plans a credit spread with a stop and no point to manage', async () => {
	const sent = answerWith(200, trade);
	render(Trade, { trade });
	await fireEvent.click(screen.getByRole('button', { name: 'Plan the exit' }));
	expect(screen.queryByLabelText('Share price to manage at')).toBeNull();
	expect((screen.getByLabelText('Stop: loss of the trade, R$') as HTMLInputElement).required).toBe(true);
	await fireEvent.input(screen.getByLabelText('Stop: loss of the trade, R$'), { target: { value: '500' } });
	await fireEvent.input(screen.getByLabelText('Target: gain of the trade, R$'), { target: { value: '300' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save the plan' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]).toMatchObject({
		method: 'PUT',
		path: '/api/v1/trades/t1/plan',
		body: { stop_loss: 500, take_profit: 300 }
	});
});

it('shows the plan and lets a managed structure set its point', async () => {
	const sent = answerWith(200, trade);
	const planned: Schemas['Trade'] = {
		...trade,
		structure: 'itm_gut',
		plan: { stop_loss: 400, manage_at: 29, manage_from: 31, updated_at: '2026-12-22T12:00:00Z' }
	};
	render(Trade, { trade: planned });
	expect(screen.getByText(/Stop at a loss of R\$\s?400\.00/)).toBeTruthy();
	expect(screen.getByText(/Manage when the share falls to 29\.00/)).toBeTruthy();
	await fireEvent.click(screen.getByRole('button', { name: 'Plan the exit' }));
	await fireEvent.input(screen.getByLabelText('Stop: loss of the trade, R$'), { target: { value: '' } });
	await fireEvent.input(screen.getByLabelText('Share price to manage at'), { target: { value: '33' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save the plan' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]?.body).toEqual({ manage_at: 33 });
});

const box: Schemas['Suggestion'] = {
	...suggestion,
	structure: 'box',
	legs: [
		{ side: 'buy', instrument: 'call', ticker: 'CMIGA110', strike: 10.61, price: 0.43 },
		{ side: 'sell', instrument: 'call', ticker: 'CMIGA113', strike: 11.11, price: 0.15 },
		{ side: 'buy', instrument: 'put', ticker: 'CMIGM113', strike: 11.11, price: 0.29 },
		{ side: 'sell', instrument: 'put', ticker: 'CMIGM110', strike: 10.61, price: 0.08 }
	],
	cost: 0.49,
	max_profit: 0.01,
	max_loss: 0,
	breakevens: [],
	returns: {
		capital: 0.4904,
		max: 0.0196,
		cdi_period: 0.0089,
		cdi_share: 2.2,
		fees: 0.0004,
		min_profit: 0.0096
	},
	outlook: { aim: 'any', fit: 'neutral', reason: 'mid_range', now: true }
};

it('tells a box loses nothing at the expiry and earns at least its least profit, net of the fees', () => {
	render(SuggestionCard, { suggestion: box });
	const amount = (name: string) => screen.getByText(name).nextElementSibling?.textContent;
	expect(amount('Largest loss')).toBe('None at the expiry');
	expect(screen.getByText(/Least profit at any price: R\$0\.96/)).toBeTruthy();
	expect(screen.getByText(/B3 fees of about R\$0\.04, brokerage apart/)).toBeTruthy();
	const outlook = screen.getByRole('group', { name: 'Chart and timing' });
	expect(outlook.textContent).toContain('any direction');
	expect(outlook.textContent).toContain('The chart does not matter');
});

it('sizes a trade that cannot lose by the capital it ties up', async () => {
	render(SuggestionCard, { suggestion: box });
	const risk = screen.getAllByRole('spinbutton')[1];
	if (!risk) throw new Error('no field of the risk');
	await fireEvent.input(risk, { target: { value: '1000' } });
	// R$1000 over R$0.4904 a unit, in lots of 100.
	expect(document.querySelector('.fits')?.textContent).toContain('2,000 units fit');
});

it('tells the move the share usually makes on its results against the one the market prices', () => {
	render(SuggestionCard, {
		suggestion: {
			...suggestion,
			structure: 'long_strangle',
			plan: { exit_by: '2027-01-14', typical_move: 0.08, priced_move: 0.0875 }
		}
	});
	expect(screen.getByText(/usually moves 8[.0]*% on its results; the options price 8\.[78]5?%/)).toBeTruthy();
});
