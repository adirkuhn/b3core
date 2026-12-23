const en = {
	'common.close_of': 'close of {day}',
	'common.today': 'today',
	'common.next_session': 'next session',
	'common.in_sessions': 'in {n} sessions',
	'common.in_one_session': 'in 1 session',
	'common.language': 'Language',
	'common.log_out': 'Log out',
	'common.nav_main': 'Main',
	'common.nav_account': 'Account',
	'common.market': 'Market',
	'common.ideas': 'Ideas',
	'common.journal': 'Journal',
	'common.portfolio': 'Portfolio',
	'common.screener': 'Screener',
	'common.admin': 'Admin',
	'common.account': 'Account',
	'common.paid': '{amount} paid',
	'common.received': '{amount} received',
	'common.menu': 'Menu'
} as const;

const pt: Record<keyof typeof en, string> = {
	'common.close_of': 'fechamento de {day}',
	'common.today': 'hoje',
	'common.next_session': 'próximo pregão',
	'common.in_sessions': 'em {n} pregões',
	'common.in_one_session': 'em 1 pregão',
	'common.language': 'Idioma',
	'common.log_out': 'Sair',
	'common.nav_main': 'Principal',
	'common.nav_account': 'Conta',
	'common.market': 'Mercado',
	'common.ideas': 'Ideias',
	'common.journal': 'Diário',
	'common.portfolio': 'Carteira',
	'common.screener': 'Filtro',
	'common.admin': 'Admin',
	'common.account': 'Conta',
	'common.paid': '{amount} pagos',
	'common.received': '{amount} recebidos',
	'common.menu': 'Menu'
};

export default { en, pt };
