package handlerreach

import "context"

func Register(s *Service) {}

// Flagged: the transport reaches the repository through the service's field, with no db import.
func get(ctx context.Context, s *Service) {
	s.q.Get(ctx)
}
