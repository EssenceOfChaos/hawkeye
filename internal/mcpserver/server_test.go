package mcpserver

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The tools never change while the server runs. Saying they can (the SDK's default) makes clients hold a subscriptions/listen request open until the
// API's request timeout, over and over, which the latency metrics count as 30-second requests.
func TestServerDoesNotOfferToolListChanges(t *testing.T) {
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := New(Deps{}).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	caps := cs.InitializeResult().Capabilities
	if caps.Tools == nil {
		t.Fatal("the server doesn't offer its tools")
	}
	if caps.Tools.ListChanged {
		t.Error("the server offers tool list changes, so clients will hold a request open waiting for them")
	}
}
