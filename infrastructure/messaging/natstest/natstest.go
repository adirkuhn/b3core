// Package natstest runs integration tests against a NATS JetStream container.
// Only tests may import it.
package natstest

import (
	"context"
	"log"
	"os/exec"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
)

// URL is the address of the running server.
var URL string

var containerID string

// Suite is a set of tests, such as *testing.M.
type Suite interface {
	Run() int
}

// Run starts a server and runs the tests of one package.
func Run(m Suite) int {
	ctx := context.Background()
	container, err := tcnats.Run(ctx, "nats:2.12-alpine")
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			log.Printf("terminate container: %v", err)
		}
	}()
	if err != nil {
		log.Printf("start NATS (is Docker running?): %v", err)
		return 1
	}
	containerID = container.GetContainerID()
	if URL, err = container.ConnectionString(ctx); err != nil {
		log.Printf("connection string: %v", err)
		return 1
	}
	return m.Run()
}

// Pause freezes the server, which simulates an outage. Resume ends it.
func Pause(t *testing.T) (resume func()) {
	t.Helper()
	docker(t, "pause")
	paused := true
	resume = func() {
		if paused {
			paused = false
			docker(t, "unpause")
		}
	}
	t.Cleanup(resume)
	return resume
}

func docker(t *testing.T, command string) {
	t.Helper()
	if out, err := exec.Command("docker", command, containerID).CombinedOutput(); err != nil {
		t.Fatalf("docker %s: %v: %s", command, err, out)
	}
}
