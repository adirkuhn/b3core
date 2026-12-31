import account from './messages/account.ts';
import admin from './messages/admin.ts';
import alerts from './messages/alerts.ts';
import auth from './messages/auth.ts';
import common from './messages/common.ts';
import components from './messages/components.ts';
import docs from './messages/docs.ts';
import errors from './messages/errors.ts';
import fundamentals from './messages/fundamentals.ts';
import journal from './messages/journal.ts';
import market from './messages/market.ts';
import portfolio from './messages/portfolio.ts';
import screener from './messages/screener.ts';
import swing from './messages/swing.ts';

// Each area keeps its English and Portuguese side by side; the type makes a
// missing Portuguese text a compile error.
export const messages = {
	en: {
		...common.en,
		...components.en,
		...market.en,
		...account.en,
		...admin.en,
		...auth.en,
		...docs.en,
		...journal.en,
		...portfolio.en,
		...screener.en,
		...swing.en,
		...fundamentals.en,
		...alerts.en,
		...errors.en
	},
	pt: {
		...common.pt,
		...components.pt,
		...market.pt,
		...account.pt,
		...admin.pt,
		...auth.pt,
		...docs.pt,
		...journal.pt,
		...portfolio.pt,
		...screener.pt,
		...swing.pt,
		...fundamentals.pt,
		...alerts.pt,
		...errors.pt
	}
};

export type MessageKey = keyof typeof messages.en;
