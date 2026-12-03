package test

import (
	"context"
	"net/http"

	"github.com/newrelic/go-agent/v3/newrelic"
)

// The carrier is the second parameter.
func Handle(w http.ResponseWriter, r *http.Request) {
	defer newrelic.FromContext(r.Context()).StartSegment("test.Handle").End()

}

// context.Context need not come first.
func Lookup(id string, ctx context.Context) error {
	defer newrelic.FromContext(ctx).StartSegment("test.Lookup").End()

	return nil
}

// The first parameter that is a carrier wins.
func Both(ctx context.Context, r *http.Request) error {
	defer newrelic.FromContext(ctx).StartSegment("test.Both").End()

	return nil
}

// No parameter is a carrier.
func None(id string, w http.ResponseWriter) {
}
