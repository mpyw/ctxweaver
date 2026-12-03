package test

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel"
)

func Load(ctx context.Context) error {
	ctx, span := otel.Tracer("test").Start(ctx, "test.Load")
	defer span.End()

	return nil
}

func Handle(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("test").Start(r.Context(), "test.Handle")
	defer span.End()
	r = r.WithContext(ctx)

	_ = Load(r.Context())
}
