package consumers

// Handlers returns every event handler of the platform.
func Handlers(reader EventReader, publisher Republisher) []Handler {
	return []Handler{
		NewDeadLetterRetrier(reader, publisher),
	}
}

// Subscriptions names the consumers of each event type.
func Subscriptions() map[string][]string {
	byType := map[string][]string{}
	for _, handler := range Handlers(nil, nil) {
		byType[handler.EventType()] = append(byType[handler.EventType()], handler.Name())
	}
	return byType
}
