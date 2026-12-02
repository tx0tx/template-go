package example_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	examplev1 "github.com/tx0tx/template-go/gen/example/v1"
	"github.com/tx0tx/template-go/gen/example/v1/examplev1connect"
	"github.com/tx0tx/template-go/internal/example"
)

func newClient(t *testing.T) examplev1connect.ItemServiceClient { //nolint:ireturn // the generated constructor returns the client interface
	t.Helper()

	svc := example.New(
		&examplev1.Item{Id: "1", Name: "apple"},
		&examplev1.Item{Id: "2", Name: "apricot"},
		&examplev1.Item{Id: "3", Name: "banana"},
	)

	mux := http.NewServeMux()
	mux.Handle(examplev1connect.NewItemServiceHandler(svc))

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return examplev1connect.NewItemServiceClient(srv.Client(), srv.URL)
}

func TestGet(t *testing.T) {
	t.Parallel()

	client := newClient(t)

	t.Run("returns a known item", func(t *testing.T) {
		t.Parallel()

		resp, err := client.Get(t.Context(), connect.NewRequest(&examplev1.GetRequest{Id: "2"}))
		if err != nil || resp.Msg.GetItem().GetName() != "apricot" {
			t.Errorf("Get(2) = %v, %v", resp, err)
		}
	})

	t.Run("an unknown id is NOT_FOUND", func(t *testing.T) {
		t.Parallel()

		_, err := client.Get(t.Context(), connect.NewRequest(&examplev1.GetRequest{Id: "9"}))
		if connect.CodeOf(err) != connect.CodeNotFound {
			t.Errorf("code = %v, want NotFound (err %v)", connect.CodeOf(err), err)
		}
	})
}

func TestListStreamsMatchingItems(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		prefix string
		want   []string
	}{
		{name: "no prefix lists everything", prefix: "", want: []string{"1", "2", "3"}},
		{name: "a prefix filters", prefix: "ap", want: []string{"1", "2"}},
		{name: "no match streams nothing", prefix: "zz", want: nil},
	}

	client := newClient(t)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stream, err := client.List(t.Context(), connect.NewRequest(&examplev1.ListRequest{Prefix: tt.prefix}))
			if err != nil {
				t.Fatalf("List: %v", err)
			}

			var got []string
			for stream.Receive() {
				got = append(got, stream.Msg().GetItem().GetId())
			}

			if err := stream.Err(); err != nil {
				t.Fatalf("stream: %v", err)
			}

			if len(got) != len(tt.want) {
				t.Fatalf("ids = %v, want %v", got, tt.want)
			}

			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("ids = %v, want %v", got, tt.want)
				}
			}
		})
	}
}
