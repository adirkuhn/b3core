package messaging_test

import (
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/infrastructure/messaging"
)

func TestConnectErrorsHideThePassword(t *testing.T) {
	for _, url := range []string{
		"nats://user:s3cret@127.0.0.1:bad",
		"nats://user:s3cret%zz@127.0.0.1:4222",
		"nats://user:s3cret/x@127.0.0.1:4222",
	} {
		conn, err := messaging.Connect(url, "test")
		if err == nil {
			conn.Close()
			t.Errorf("Connect(%q) error = nil", url)
			continue
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("error reveals the password: %v", err)
		}
	}
}
