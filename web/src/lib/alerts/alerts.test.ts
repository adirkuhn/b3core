import { describe, expect, it } from 'vitest';
import { isTelegramLink, parseTickers, signalQuery } from './alerts';

describe('signalQuery', () => {
	it('keeps only the filters the contract knows', () => {
		const query = signalQuery(
			new URLSearchParams('direction=bullish&status=late&cursor=20&x=1&setup=rsi_divergence')
		);
		expect(query).toEqual({ direction: 'bullish', cursor: '20', setup: 'rsi_divergence' });
		expect(signalQuery(new URLSearchParams('setup=moon'))).toEqual({});
	});
	it('is empty without filters', () => {
		expect(signalQuery(new URLSearchParams(''))).toEqual({});
	});
});

describe('parseTickers', () => {
	it('reads tickers separated by commas or spaces', () => {
		expect(parseTickers(' petr4, VALE3  itub4,,PETR4')).toEqual({
			tickers: ['PETR4', 'VALE3', 'ITUB4'],
			invalid: []
		});
	});
	it('names what is not a ticker', () => {
		expect(parseTickers('PETR4 abc PETRA330')).toEqual({ tickers: ['PETR4'], invalid: ['ABC', 'PETRA330'] });
	});
});

describe('isTelegramLink', () => {
	it('accepts only links to t.me over https', () => {
		expect(isTelegramLink('https://t.me/b3core_bot?start=abc')).toBe(true);
		expect(isTelegramLink('http://t.me/b3core_bot')).toBe(false);
		expect(isTelegramLink('javascript:alert(1)')).toBe(false);
		expect(isTelegramLink('https://t.me.evil.example/x')).toBe(false);
		expect(isTelegramLink('not a url')).toBe(false);
	});
});
