package example

import (
	"context"
	"fmt"
	"strings"

	"connectrpc.com/connect"

	examplev1 "github.com/tx0tx/template-go/gen/example/v1"
)

// Service implements examplev1connect.ItemServiceHandler over a fixed set of items.
type Service struct {
	items []*examplev1.Item
}

// New returns a Service that knows items.
func New(items ...*examplev1.Item) *Service {
	return &Service{items: items}
}

// Get returns the item with the requested id, or NOT_FOUND.
func (s *Service) Get(_ context.Context, req *connect.Request[examplev1.GetRequest]) (*connect.Response[examplev1.GetResponse], error) {
	for _, item := range s.items {
		if item.GetId() == req.Msg.GetId() {
			return connect.NewResponse(&examplev1.GetResponse{Item: item}), nil
		}
	}

	return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("item %q: %w", req.Msg.GetId(), errNotFound))
}

// List streams the items whose name starts with the requested prefix. It stops
// as soon as the client cancels or goes away.
func (s *Service) List(
	ctx context.Context, req *connect.Request[examplev1.ListRequest], stream *connect.ServerStream[examplev1.ListResponse],
) error {
	for _, item := range s.items {
		if err := ctx.Err(); err != nil {
			return connect.NewError(connect.CodeCanceled, err)
		}

		if !strings.HasPrefix(item.GetName(), req.Msg.GetPrefix()) {
			continue
		}

		if err := stream.Send(&examplev1.ListResponse{Item: item}); err != nil {
			return fmt.Errorf("send item %q: %w", item.GetId(), err)
		}
	}

	return nil
}
