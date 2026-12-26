const en = {
	'fund.title': 'Fundamentals',
	'fund.as_of': 'Last twelve months to {day}, from the statements filed with the CVM.',
	'fund.next_release':
		'Next results expected about {day}: an estimate, from the day the same period came out a year before.',
	'fund.individual': 'Individual statements: the company files no consolidated ones.',
	'fund.dy5': 'Dividend yield, 5-year average',
	'fund.dy5_help':
		'Dividends and JCP of an average year of the last five, over the price of today. The screener uses this one.',
	'fund.dy12': 'Dividend yield, 12 months',
	'fund.payout': 'Payout, 12 months',
	'fund.payout5': 'Payout, 5 years',
	'fund.payout_help': 'Share of the profit paid out as dividends and JCP.',
	'fund.pe5': 'P/E on the 5-year profit',
	'fund.pe5_help': 'Market value over the average profit of the last five years.',
	'fund.pb': 'P/B',
	'fund.pb_help': 'Market value over the equity of the shareholders.',
	'fund.flag.dividend_may_not_repeat':
		'The last twelve months paid much more than an average year, or more than the profit: this yield may not repeat.',
	'fund.flag.short_history':
		'Fewer than three years of dividends are known, so the yield is of the last twelve months.',
	'fund.flag.unusual_profit':
		'The profit of the last twelve months is more than twice the usual, as after a sale of assets: the P/E may look cheaper than it is.',
	'fund.history': 'History',
	'fund.yearly': 'Yearly',
	'fund.quarterly': 'Quarterly',
	'fund.measure': 'Figure',
	'fund.revenue': 'Revenue',
	'fund.income': 'Profit',
	'fund.dividends': 'Dividends and JCP',
	'fund.margin': 'Net margin',
	'fund.payout_short': 'Payout',
	'fund.quarter': 'Q{quarter} {year}',
	'fund.period': 'Period',
	'fund.unknown': 'not filed',
	'fund.chart_label': '{measure} by period',
	'fund.no_history': 'No full period was filed yet.',
	'fund.all_statements': 'Every statement filed',
	'overview.day': 'Day',
	'overview.year': '52 weeks',
	'overview.volume': 'Average traded, 21 sessions',
	'overview.range': 'from {low} to {high}, now {price}'
} as const;

const pt: Record<keyof typeof en, string> = {
	'fund.title': 'Fundamentos',
	'fund.as_of': 'Últimos doze meses até {day}, pelas demonstrações entregues à CVM.',
	'fund.next_release':
		'Próximo resultado previsto por volta de {day}: estimativa, pelo dia em que o mesmo período saiu no ano anterior.',
	'fund.individual': 'Demonstrações individuais: a empresa não entrega consolidadas.',
	'fund.dy5': 'DY médio de 5 anos',
	'fund.dy5_help':
		'Dividendos e JCP de um ano médio dos últimos cinco, sobre o preço de hoje. É o que o filtro usa.',
	'fund.dy12': 'DY de 12 meses',
	'fund.payout': 'Payout de 12 meses',
	'fund.payout5': 'Payout de 5 anos',
	'fund.payout_help': 'Parte do lucro paga em dividendos e JCP.',
	'fund.pe5': 'P/L sobre o lucro de 5 anos',
	'fund.pe5_help': 'Valor de mercado sobre o lucro médio dos últimos cinco anos.',
	'fund.pb': 'P/VP',
	'fund.pb_help': 'Valor de mercado sobre o patrimônio dos acionistas.',
	'fund.flag.dividend_may_not_repeat':
		'Os últimos doze meses pagaram bem acima de um ano médio, ou mais que o lucro: esse dividendo pode não se repetir.',
	'fund.flag.short_history':
		'Menos de três anos de dividendos conhecidos, então o DY é dos últimos doze meses.',
	'fund.flag.unusual_profit':
		'O lucro dos últimos doze meses é mais que o dobro do normal, como depois de vender um ativo: o P/L pode parecer mais barato do que é.',
	'fund.history': 'Histórico',
	'fund.yearly': 'Anual',
	'fund.quarterly': 'Trimestral',
	'fund.measure': 'Número',
	'fund.revenue': 'Receita',
	'fund.income': 'Lucro',
	'fund.dividends': 'Dividendos e JCP',
	'fund.margin': 'Margem líquida',
	'fund.payout_short': 'Payout',
	'fund.quarter': '{quarter}T{year}',
	'fund.period': 'Período',
	'fund.unknown': 'não entregue',
	'fund.chart_label': '{measure} por período',
	'fund.no_history': 'Nenhum período completo foi entregue ainda.',
	'fund.all_statements': 'Todas as demonstrações entregues',
	'overview.day': 'Dia',
	'overview.year': '52 semanas',
	'overview.volume': 'Volume médio, 21 pregões',
	'overview.range': 'de {low} a {high}, agora {price}'
};

export default { en, pt };
