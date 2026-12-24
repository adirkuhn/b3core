import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { messages } from '#lib/i18n/messages.ts';
import { fromInput, groupSettings, toInput } from './groups.ts';

const setting = (
	key: string,
	group: Schemas['Setting']['group'],
	kind: Schemas['Setting']['kind'] = 'text'
) =>
	({
		key,
		group,
		kind,
		description: key,
		secret: false,
		is_set: false,
		zero_turns_off: false
	}) as Schemas['Setting'];

it('groups settings in the order of the screen and keeps each group sorted as given', () => {
	const got = groupSettings([
		setting('google.client_id', 'site'),
		setting('market.history_years', 'history', 'whole'),
		setting('jobs.rates_time', 'schedule', 'time'),
		setting('market.option_history_years', 'history', 'whole')
	]);
	expect(got.map((g) => [g.group, g.settings.map((s) => s.key)])).toEqual([
		['history', ['market.history_years', 'market.option_history_years']],
		['schedule', ['jobs.rates_time']],
		['site', ['google.client_id']]
	]);
});

it('shows a share as a percentage and stores it as a fraction', () => {
	expect(toInput('share', '0.25')).toBe('25');
	expect(toInput('share', '0.005')).toBe('0.5');
	expect(fromInput('share', '25')).toBe('0.25');
	expect(fromInput('share', '2.5')).toBe('0.025');
	expect(fromInput('share', '')).toBe('');
	expect(toInput('whole', '15')).toBe('15');
	expect(fromInput('whole', '15')).toBe('15');
});

it('has a name and a help for every known setting and group, in both languages', () => {
	const keys = [
		'api.market_data',
		'api.requests_per_minute',
		'app.public_url',
		'chart.rsi_overbought',
		'chart.rsi_oversold',
		'chart.trend_adx',
		'google.client_id',
		'google.client_secret',
		'jobs.daily_prices_time',
		'jobs.delayed_quotes_minutes',
		'jobs.delayed_quotes_tickers',
		'jobs.rates_time',
		'market.history_years',
		'market.option_history_years',
		'realtime.retention_days',
		'strategy.cheap_iv_percentile',
		'strategy.cheap_iv_rank',
		'strategy.debit_min_sessions',
		'strategy.max_debit_share',
		'strategy.rate_min_yield',
		'strategy.rich_iv_percentile',
		'strategy.rich_iv_rank',
		'strategy.short_premium',
		'signals.min_liquidity',
		'telegram.bot_token',
		'telegram.bot_username'
	];
	const groups = [
		'history',
		'schedule',
		'quotes',
		'chart',
		'strategy',
		'screener',
		'alerts',
		'api',
		'site',
		'other'
	];
	for (const lang of [messages.en, messages.pt] as Record<string, string>[]) {
		for (const k of keys) {
			expect(lang[`setting.${k}.label`], k).toBeTruthy();
			expect(lang[`setting.${k}.help`], k).toBeTruthy();
		}
		for (const g of groups) {
			expect(lang[`setting.group.${g}`], g).toBeTruthy();
			expect(lang[`setting.group.${g}.intro`], g).toBeTruthy();
		}
	}
});
