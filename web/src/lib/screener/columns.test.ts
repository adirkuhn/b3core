import { describe, expect, it } from 'vitest';
import { chooseColumns, columns, sortOf, toggled, usualColumns } from './columns.ts';

describe('columns', () => {
	it('keeps a stored choice in the order of the table, else the usual ones', () => {
		expect(chooseColumns(JSON.stringify(['market_cap', 'change']))).toEqual(['change', 'market_cap']);
		expect(chooseColumns(JSON.stringify(['tenant_id']))).toEqual(usualColumns);
		expect(chooseColumns('not json')).toEqual(usualColumns);
		expect(chooseColumns(null)).toEqual(usualColumns);
		// The yield of twelve months, the payout and the rank wait in the menu.
		expect(usualColumns).not.toContain('trailing_yield');
		expect(usualColumns).not.toContain('rank');
	});

	it('adds or removes one column, keeping the order', () => {
		expect(toggled(['change', 'market_cap'], 'trend')).toEqual(['change', 'trend', 'market_cap']);
		expect(toggled(['change', 'market_cap'], 'change')).toEqual(['market_cap']);
		expect(columns.indexOf('change')).toBeLessThan(columns.indexOf('trend'));
	});

	it('sorts by the columns the API can order by', () => {
		expect(sortOf('price_to_book')).toBe('price_to_book');
		expect(sortOf('dividend_yield')).toBe('dividend_yield');
		expect(sortOf('trend')).toBeUndefined();
		expect(sortOf('trailing_yield')).toBeUndefined();
	});
});
