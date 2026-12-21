import { afterEach, describe, expect, it } from 'vitest';
import { chooseLocale, i18n, t } from './i18n.svelte.ts';
import { formatDay, formatMoney, formatPercent, formatPrice } from './format.ts';

afterEach(() => i18n.set('en'));

describe('language', () => {
	it('follows the browser unless the reader chose one', () => {
		expect(chooseLocale(null, ['pt-BR', 'en'])).toBe('pt-BR');
		expect(chooseLocale(null, ['pt-PT'])).toBe('pt-BR');
		expect(chooseLocale(null, ['de-DE', 'en-GB'])).toBe('en');
		expect(chooseLocale('en', ['pt-BR'])).toBe('en');
		expect(chooseLocale('xx', ['pt-BR'])).toBe('pt-BR');
	});

	it('translates and fills in values', () => {
		expect(t('common.close_of', { day: '18 Dec' })).toBe('close of 18 Dec');
		i18n.set('pt-BR');
		expect(t('common.close_of', { day: '18 dez.' })).toBe('fechamento de 18 dez.');
		expect(document.documentElement.lang).toBe('pt-BR');
	});

	it('writes numbers, money and days in the language', () => {
		expect(formatPrice(40.69)).toBe('40.69');
		expect(formatMoney(78)).toBe('R$78.00');
		expect(formatPercent(0.281)).toBe('28.1%');
		i18n.set('pt-BR');
		expect(formatPrice(40.69)).toBe('40,69');
		expect(formatMoney(78)).toBe('R$\u00a078,00');
		expect(formatPercent(0.281)).toBe('28,1%');
		expect(formatDay('2026-12-18')).toBe('18 de dez. de 2026');
	});
});
