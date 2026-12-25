import { render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import WatchPlan from './WatchPlan.svelte';

const watch: Schemas['Watch'] = {
	confirm: 41.9,
	target: 44,
	projected: false,
	stop: 38.73,
	reward_risk: 0.9,
	pace: 3,
	turns: [
		{ horizon: 'short', price: 42.1 },
		{ horizon: 'long', price: 45 }
	],
	history: { episodes: 7, target: 4, stop: 2, to_target: 6, to_stop: 3 },
	volume_ratio: 0.8,
	rsi: 56
};

it('says what confirms, where it aims and fails, and what the same reading did before', () => {
	render(WatchPlan, { props: { watch, direction: 'bullish', close: 41.57 } });
	expect(screen.getByText('Confirms with a close above 41.90.')).toBeTruthy();
	expect(screen.getByText(/Target 44\.00, stop 38\.73: 0\.9 to gain for each 1 at risk\./)).toBeTruthy();
	expect(screen.getByText(/at least 3 sessions at the pace of a usual day/)).toBeTruthy();
	expect(
		screen.getByText(
			'In the last 500 sessions this reading came 7 times: 4 reached the target first, in a median of 6 sessions; 2 the stop, in 3; 1 neither within 40 sessions. That is the past, not a forecast.'
		)
	).toBeTruthy();
	expect(screen.getByText('Short term stops going against with a close above 42.10.')).toBeTruthy();
	expect(screen.getByText('Long term stops going against with a weekly close above 45.00.')).toBeTruthy();
	// The checklist does not tell by colour alone.
	const checks = screen.getAllByRole('listitem').filter((li) => li.closest('.checks'));
	expect(checks.map((li) => li.getAttribute('data-ok'))).toEqual(['false', 'true', 'true']);
	expect(screen.getByText(/Volume 0\.8× its 20-session average/)).toBeTruthy();
});

it('says when the reading never came and when the target is projected', () => {
	render(WatchPlan, {
		props: {
			watch: { ...watch, projected: true, history: { episodes: 0, target: 0, stop: 0 }, turns: [] },
			direction: 'bearish',
			close: 41.57
		}
	});
	expect(screen.getByText('Confirms with a close below 41.90.')).toBeTruthy();
	expect(screen.getByText(/no level beyond the close, so two usual days away/)).toBeTruthy();
	expect(screen.getByText('This reading did not come in the last 500 sessions.')).toBeTruthy();
});
