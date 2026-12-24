import { describe, expect, it } from 'vitest';
import { chooseTheme, isDark, schemeOf } from './theme.svelte.ts';

describe('theme', () => {
	it('keeps a known choice and falls back to the system', () => {
		expect(chooseTheme('dark')).toBe('dark');
		expect(chooseTheme('light')).toBe('light');
		expect(chooseTheme('neon')).toBe('system');
		expect(chooseTheme(null)).toBe('system');
	});

	it('follows the system only when asked to', () => {
		expect(isDark('system', true)).toBe(true);
		expect(isDark('system', false)).toBe(false);
		expect(isDark('light', true)).toBe(false);
		expect(isDark('dark', false)).toBe(true);
	});

	it('sets the colour scheme that light-dark() reads', () => {
		expect(schemeOf('system')).toBe('light dark');
		expect(schemeOf('dark')).toBe('dark');
		expect(schemeOf('light')).toBe('light');
	});
});
