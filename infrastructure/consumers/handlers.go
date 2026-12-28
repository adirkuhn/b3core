package consumers

// Deps are what the event handlers need.
type Deps struct {
	Reader    EventReader
	Publisher Republisher
	Notifier  Notifier
	Deliverer Deliverer
	Checker   Checker
	// Journal checks the open trades against a session.
	Journal Checker
	// Quotes prices the followed entries during the session.
	Quotes QuotesChecker
	// Live prices the watchlist of a user from the quotes of its Profit.
	Live LiveChecker
}

// Handlers returns every event handler of the platform.
func Handlers(d Deps) []Handler {
	return []Handler{
		NewDeadLetterRetrier(d.Reader, d.Publisher),
		NewSignalDetectedNotifier(d.Notifier),
		NewSignalConfirmedNotifier(d.Notifier),
		NewTelegramSender(d.Deliverer),
		NewWatchChecker(d.Checker),
		NewJournalChecker(d.Journal),
		NewWatchQuotesChecker(d.Quotes),
		NewWatchLiveChecker(d.Live),
	}
}

// Subscriptions names the consumers of each event type.
func Subscriptions() map[string][]string {
	byType := map[string][]string{}
	for _, handler := range Handlers(Deps{}) {
		byType[handler.EventType()] = append(byType[handler.EventType()], handler.Name())
	}
	return byType
}
