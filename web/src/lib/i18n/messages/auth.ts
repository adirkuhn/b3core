const en = {
	'auth.log_in': 'Log in',
	'auth.email': 'Email',
	'auth.password': 'Password',
	'auth.log_in_google': 'Log in with Google',
	'auth.setup_title': 'Set up the platform',
	'auth.setup_intro': 'Create the first organisation and its owner, who also administers the platform.',
	'auth.setup_token': 'Setup token',
	'auth.setup_token_hint': 'The admin process writes it to its log when it starts.',
	'auth.organisation': 'Organisation',
	'auth.password_hint': 'At least 12 characters',
	'auth.create_organisation': 'Create organisation',
	'auth.error_title': 'Error',
	'auth.not_found': 'Page not found',
	'auth.cannot_show': 'This page cannot be shown',
	'auth.not_found_hint': 'Check the address, or start again from the first page.',
	'auth.go_home': 'Go to the first page'
} as const;

const pt: Record<keyof typeof en, string> = {
	'auth.log_in': 'Entrar',
	'auth.email': 'E-mail',
	'auth.password': 'Senha',
	'auth.log_in_google': 'Entrar com Google',
	'auth.setup_title': 'Configurar a plataforma',
	'auth.setup_intro': 'Crie a primeira organização e o seu responsável, que também administra a plataforma.',
	'auth.setup_token': 'Token de configuração',
	'auth.setup_token_hint': 'O processo de administração grava o token no log ao iniciar.',
	'auth.organisation': 'Organização',
	'auth.password_hint': 'No mínimo 12 caracteres',
	'auth.create_organisation': 'Criar organização',
	'auth.error_title': 'Erro',
	'auth.not_found': 'Página não encontrada',
	'auth.cannot_show': 'Não foi possível exibir esta página',
	'auth.not_found_hint': 'Confira o endereço ou recomece pela página inicial.',
	'auth.go_home': 'Ir para a página inicial'
};

export default { en, pt };
