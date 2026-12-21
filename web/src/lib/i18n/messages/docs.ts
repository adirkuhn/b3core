const en = {
	'docs.title': 'API reference',
	'docs.error_auth': 'The key is wrong, has expired or was revoked.',
	'docs.error_read_only': 'The key has read access, but the request changes data.',
	'docs.error_market_data': 'This platform does not give prices of B3 to programs.',
	'docs.error_rate': 'Wait for the seconds in Retry-After.',
	'docs.intro_before': 'Create a key on your',
	'docs.account_page': 'account page',
	'docs.intro_after':
		'and send it with each request. Keep it on a server: web pages of other sites cannot call this API.',
	'docs.times':
		'Times are in UTC and days are trading days in São Paulo. A list ends when {next_cursor} is missing. Send it as {cursor} to get the next page. Ignore fields that you do not know, because new ones may be added.',
	'docs.download': 'Download the OpenAPI 3.1 contract',
	'docs.limits': 'Limits and errors',
	'docs.limits_text':
		'{remaining} says how many requests you have left, and {reset} in how many seconds you get new ones. Errors have a {code} for your program and a {request_id} for questions.',
	'docs.unavailable': 'The API reference cannot be loaded. Try again in a moment.',
	'docs.type': 'Type',
	'docs.meaning': 'Meaning',
	'docs.optional': 'optional',
	'docs.parameter': 'Parameter',
	'docs.body': 'Body',
	'docs.answer': 'Answer {status}',
	'docs.no_body': 'The answer is {status} without a body.',
	'docs.list_of': 'list of {type}',
	'docs.one_of': 'One of {values}',
	'docs.from_to': 'From {min} to {max}',
	'docs.at_least': 'At least {min}',
	'docs.at_most_chars': 'At most {max} characters',
	'docs.by_default': '{value} by default'
} as const;

const pt: Record<keyof typeof en, string> = {
	'docs.title': 'Referência da API',
	'docs.error_auth': 'A chave está errada, expirou ou foi revogada.',
	'docs.error_read_only': 'A chave tem acesso de leitura, mas a requisição altera dados.',
	'docs.error_market_data': 'Esta plataforma não fornece cotações da B3 para programas.',
	'docs.error_rate': 'Aguarde os segundos indicados em Retry-After.',
	'docs.intro_before': 'Crie uma chave na sua',
	'docs.account_page': 'página da conta',
	'docs.intro_after':
		'e envie-a em cada requisição. Mantenha-a em um servidor: páginas web de outros sites não podem chamar esta API.',
	'docs.times':
		'Os horários estão em UTC e os dias são pregões em São Paulo. Uma lista termina quando {next_cursor} não vem na resposta. Envie-o como {cursor} para obter a próxima página. Ignore campos que você não conhece, porque novos campos podem ser adicionados.',
	'docs.download': 'Baixar o contrato OpenAPI 3.1',
	'docs.limits': 'Limites e erros',
	'docs.limits_text':
		'{remaining} informa quantas requisições ainda restam, e {reset} em quantos segundos você recebe novas. Os erros trazem um {code} para o seu programa e um {request_id} para dúvidas.',
	'docs.unavailable': 'Não foi possível carregar a referência da API. Tente novamente em instantes.',
	'docs.type': 'Tipo',
	'docs.meaning': 'Significado',
	'docs.optional': 'opcional',
	'docs.parameter': 'Parâmetro',
	'docs.body': 'Corpo',
	'docs.answer': 'Resposta {status}',
	'docs.no_body': 'A resposta é {status}, sem corpo.',
	'docs.list_of': 'lista de {type}',
	'docs.one_of': 'Um de {values}',
	'docs.from_to': 'De {min} a {max}',
	'docs.at_least': 'No mínimo {min}',
	'docs.at_most_chars': 'No máximo {max} caracteres',
	'docs.by_default': '{value} por padrão'
};

export default { en, pt };
