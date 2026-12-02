//go:build integration

package main_test

import (
	"net/http"
	"os/exec"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// imageName is the tag the test builds and runs.
const imageName = "service-integration-test:latest"

// TestImage builds the real image from the Dockerfile, starts it, and checks
// that it reports healthy and ready. It needs Docker: run `make test-integration`.
// The image is built with the docker CLI (BuildKit), because the Dockerfile
// cross-compiles with --platform=$BUILDPLATFORM, which the legacy builder behind
// testcontainers' own build does not understand.
func TestImage(t *testing.T) {
	t.Parallel()

	build := exec.CommandContext(t.Context(), "docker", "build", "--tag", imageName, "../..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("docker build: %v\n%s", err, out)
	}

	ctr, err := testcontainers.Run(t.Context(), imageName,
		testcontainers.WithExposedPorts("8080/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/readyz").WithPort("8080/tcp")),
	)
	testcontainers.CleanupContainer(t, ctr)

	if err != nil {
		t.Fatalf("start the image: %v", err)
	}

	endpoint, err := ctr.PortEndpoint(t.Context(), "8080/tcp", "http")
	if err != nil {
		t.Fatalf("endpoint: %v", err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, endpoint+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}

	defer resp.Body.Close() //nolint:errcheck // nothing to do when closing a test response fails

	if resp.StatusCode != http.StatusOK {
		t.Errorf("/healthz = %d, want 200", resp.StatusCode)
	}
}
