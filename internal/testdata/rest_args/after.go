package test

import (
	"context"

	"go.opentelemetry.io/otel"
)

type User struct{ ID int }

func Fresh(ctx context.Context) error {
	ctx, span := otel.Tracer("").Start(ctx, "test.Fresh")
	defer span.End()

	return nil
}

func Renamed(ctx context.Context, user User) error {
	ctx, span := otel.Tracer("").Start(ctx, "test.Renamed", "user.id", user.ID) // keep me
	defer span.End()

	return nil
}

func Current(ctx context.Context, user User) error {
	ctx, span := otel.Tracer("").Start(ctx, "test.Current", "user.id", user.ID)
	defer span.End()

	return nil
}

func Multiline(ctx context.Context, user User) error {
	ctx, span := otel.Tracer("").Start(ctx, "test.Multiline",
		"user.id", user.ID,
		"user.kind", "admin",
	)
	defer span.End()

	return nil
}

func CustomName(ctx context.Context, user User) error {
	ctx, span := otel.Tracer("").Start(ctx, "feeds:refresh", "user.id", user.ID) //ctxweaver:skip
	defer span.End()

	return nil
}
