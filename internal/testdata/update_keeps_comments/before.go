package test

import (
	"context"

	"github.com/newrelic/go-agent/v3/newrelic"
)

func Foo(ctx context.Context) error {
	// Traced for the dashboard
	defer newrelic.FromContext(ctx).StartSegment("test.OldName").End() // renamed from OldName

	return nil
}
