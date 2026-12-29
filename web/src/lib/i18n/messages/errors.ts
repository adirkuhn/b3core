// Texts for the error codes of the API.
const en = {
	'error.INVALID_CREDENTIALS': 'The email or password is wrong.',
	'error.TOO_MANY_ATTEMPTS': 'Too many attempts. Wait 15 minutes and try again.',
	'error.NOT_AUTHENTICATED': 'Your session has ended. Log in again.',
	'error.FORBIDDEN': 'You do not have the right to do this.',
	'error.NOT_FOUND': 'This does not exist, or no longer does.',
	'error.STOP_REQUIRED': 'A credit spread or an iron condor needs a stop.',
	'error.NOT_MANAGED':
		'A credit spread or an iron condor is stopped, not managed: leave the price to manage empty.',
	'error.REALTIME_KEY': 'A MetaTrader 5 or Profit key can only send bars and quotes.',
	'error.REALTIME_KEY_REQUIRED': 'Only a MetaTrader 5 or Profit key can send bars and quotes.',
	'error.INVALID_QUOTES':
		'The quotes must be at most ten minutes old, once each ticker, with positive prices.',
	'error.SERVICE_BUSY': 'The server is busy. Try again in a few seconds.',
	'error.NO_LIVE_QUOTE': 'Your Profit has not sent this share in the last 15 minutes.',
	'error.NO_LIVE_IDEAS': 'The ideas of this share at the prices of your Profit have not been built yet.',
	'error.INVALID_LEGS': 'The legs do not match the position of the trade.',
	'error.TELEGRAM_NOT_CONFIGURED':
		'Telegram is not set up on this server yet. Ask an admin to set up the bot.',
	'error.INVALID_BARS':
		'The bars must start on a multiple of five minutes, be at most two days old and have consistent prices.',
	'error.WATCHLIST_FULL': 'The watchlist holds at most 50 shares, and 10 entries on each. Remove one first.',
	'error.ALREADY_RESOLVED':
		'Somebody has already retried or archived this. Reload the page to see its state.',
	'error.ALREADY_QUEUED': 'This job is already queued or running for that day.',
	'error.INVALID_JOB_DATE':
		'The job cannot run for this day. Choose a past session from 1998 on, or the first day of a past year for the yearly prices.',
	'error.ALREADY_DECIDED':
		'You have already executed or ignored this idea. Reload the page to see its state.',
	'error.ALREADY_CLOSED': 'This trade is already closed. Reload the page to see its result.',
	'error.CLOSED_BY_LEG': 'This trade is closed leg by leg. Close each leg instead.',
	'error.LEG_OPEN': 'This leg has no exit to undo. Reload the page to see its state.',
	'error.NO_LATER_SESSIONS': 'Choose an earlier day: a backtest needs sessions after it.',
	'error.UNKNOWN_FILE':
		'This is not a Negociação or Movimentação export of the investor area. Download the Excel file again.',
	'error.FILE_TOO_BIG': 'The file is too big. Export a shorter period.',
	'error.ALREADY_IMPORTED': 'You imported this file before.',
	'error.TOO_MANY_IMPORTS': 'You have too many imports. Delete old ones first.',
	'error.WRONG_PASSWORD': 'The current password is wrong.',
	'error.EMAIL_TAKEN': 'This email address already belongs to a user.',
	'error.TOO_MANY_API_KEYS': 'You have 10 valid keys already. Revoke one first.',
	'error.RATE_LIMITED': 'Too many requests. Wait a minute and try again.',
	'error.SETUP_REFUSED': 'The setup token is wrong, or the platform is already set up.',
	'error.VALIDATION_FAILED': 'The value is not valid. Check it and try again.',
	'error.INVALID_PARAMETER': 'The address of this page is not valid. Go back and start again.',
	'error.GOOGLE_NOT_CONFIGURED': 'Login with Google is not set up on this platform.',
	'error.GOOGLE_REFUSED': 'Google did not confirm the login. Try again.',
	'error.GOOGLE_NOT_LINKED':
		'This Google account is not linked to a user. Log in with your password and link it on the account page.',
	'error.GOOGLE_TAKEN': 'This Google account is already linked to another user.',
	'error.UNREACHABLE': 'The server cannot be reached. Try again in a moment.',
	'error.unexpected': 'Something went wrong on the server.',
	'error.request_id': 'Something went wrong on the server. Report it with request ID {id}.',
	'error.OUTDATED_PRICES':
		'The last prices of this asset are older than the previous session, so no position is built on them yet.',
	'error.TOO_LITTLE_HISTORY':
		'The asset has too little history to read its chart, so the strategy cannot be saved.',
	'error.TOO_MANY_STRATEGIES': 'You saved 50 strategies on this asset today, the most a day allows.',
	'error.TOO_MANY_CUSTOM_STRATEGIES':
		'The platform has 50 strategies built by admins, the most it allows. Delete one first.',
	'error.BUILT_IN_STRATEGY': 'A strategy of the engine is tuned or turned off, not rewritten or deleted.'
} as const;

const pt: Record<keyof typeof en, string> = {
	'error.INVALID_CREDENTIALS': 'O email ou a senha está errado.',
	'error.TOO_MANY_ATTEMPTS': 'Tentativas demais. Espere 15 minutos e tente de novo.',
	'error.NOT_AUTHENTICATED': 'Sua sessão terminou. Entre de novo.',
	'error.FORBIDDEN': 'Você não tem permissão para fazer isto.',
	'error.NOT_FOUND': 'Isto não existe, ou não existe mais.',
	'error.STOP_REQUIRED': 'Trava de crédito e iron condor precisam de stop.',
	'error.NOT_MANAGED': 'Trava de crédito e iron condor têm stop, não manejo: deixe o preço de manejo vazio.',
	'error.REALTIME_KEY': 'Uma chave do MetaTrader 5 ou do Profit só envia barras e cotações.',
	'error.REALTIME_KEY_REQUIRED': 'Só uma chave do MetaTrader 5 ou do Profit envia barras e cotações.',
	'error.INVALID_QUOTES':
		'As cotações devem ter no máximo dez minutos, uma por ticker, com preços positivos.',
	'error.SERVICE_BUSY': 'O servidor está ocupado. Tente de novo em alguns segundos.',
	'error.NO_LIVE_QUOTE': 'O teu Profit não enviou esta ação nos últimos 15 minutos.',
	'error.NO_LIVE_IDEAS': 'As ideias desta ação com os preços do teu Profit ainda não foram montadas.',
	'error.INVALID_LEGS': 'As pernas não batem com a posição da operação.',
	'error.TELEGRAM_NOT_CONFIGURED':
		'O Telegram ainda não está configurado neste servidor. Peça a um admin para configurar o bot.',
	'error.INVALID_BARS':
		'As barras devem começar num múltiplo de cinco minutos, ter no máximo dois dias e preços coerentes.',
	'error.WATCHLIST_FULL': 'O Acompanhar tem no máximo 50 ações, e 10 entradas em cada. Remova uma antes.',
	'error.ALREADY_RESOLVED':
		'Alguém já tentou de novo ou arquivou isto. Recarregue a página para ver o estado.',
	'error.ALREADY_QUEUED': 'Esta tarefa já está na fila ou rodando para esse dia.',
	'error.INVALID_JOB_DATE':
		'A tarefa não pode rodar para este dia. Escolha um pregão passado a partir de 1998, ou o primeiro dia de um ano passado para os preços anuais.',
	'error.ALREADY_DECIDED': 'Você já executou ou ignorou esta ideia. Recarregue a página para ver o estado.',
	'error.ALREADY_CLOSED': 'Esta operação já está encerrada. Recarregue a página para ver o resultado.',
	'error.CLOSED_BY_LEG': 'Esta operação é encerrada perna a perna. Encerre cada perna.',
	'error.LEG_OPEN': 'Esta perna não tem saída para desfazer. Recarregue a página para ver a situação.',
	'error.NO_LATER_SESSIONS': 'Escolha um dia anterior: o backtest precisa de pregões depois dele.',
	'error.UNKNOWN_FILE':
		'Este não é um arquivo de Negociação ou Movimentação da Área do Investidor. Baixe o arquivo Excel de novo.',
	'error.FILE_TOO_BIG': 'O arquivo é grande demais. Exporte um período menor.',
	'error.ALREADY_IMPORTED': 'Você já importou este arquivo.',
	'error.TOO_MANY_IMPORTS': 'Você tem importações demais. Exclua as antigas antes.',
	'error.WRONG_PASSWORD': 'A senha atual está errada.',
	'error.EMAIL_TAKEN': 'Este email já pertence a um usuário.',
	'error.TOO_MANY_API_KEYS': 'Você já tem 10 chaves válidas. Revogue uma antes.',
	'error.RATE_LIMITED': 'Requisições demais. Espere um minuto e tente de novo.',
	'error.SETUP_REFUSED': 'O token de instalação está errado, ou a plataforma já está instalada.',
	'error.VALIDATION_FAILED': 'O valor não é válido. Confira e tente de novo.',
	'error.INVALID_PARAMETER': 'O endereço desta página não é válido. Volte e comece de novo.',
	'error.GOOGLE_NOT_CONFIGURED': 'O login com Google não está configurado nesta plataforma.',
	'error.GOOGLE_REFUSED': 'O Google não confirmou o login. Tente de novo.',
	'error.GOOGLE_NOT_LINKED':
		'Esta conta Google não está ligada a um usuário. Entre com sua senha e ligue-a na página da conta.',
	'error.GOOGLE_TAKEN': 'Esta conta Google já está ligada a outro usuário.',
	'error.UNREACHABLE': 'O servidor não responde. Tente de novo em instantes.',
	'error.unexpected': 'Algo deu errado no servidor.',
	'error.request_id': 'Algo deu errado no servidor. Informe o ID de requisição {id}.',
	'error.OUTDATED_PRICES':
		'Os últimos preços deste ativo são anteriores ao pregão passado, então ainda não se monta posição sobre eles.',
	'error.TOO_LITTLE_HISTORY':
		'O ativo tem pouco histórico para ler o gráfico, então a estratégia não pode ser salva.',
	'error.TOO_MANY_STRATEGIES': 'Você salvou 50 estratégias neste ativo hoje, o máximo por dia.',
	'error.TOO_MANY_CUSTOM_STRATEGIES':
		'A plataforma já tem 50 estratégias montadas por admins, o máximo. Apague uma antes.',
	'error.BUILT_IN_STRATEGY': 'Uma estratégia do motor é ajustada ou desligada, não reescrita nem apagada.'
};

export default { en, pt };
