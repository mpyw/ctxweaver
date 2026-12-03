package test

import (
	"context"
	"net/http"
)

// The carrier is the second parameter.
func Handle(w http.ResponseWriter, r *http.Request) {}

// context.Context need not come first.
func Lookup(id string, ctx context.Context) error {

	return nil
}

// The first parameter that is a carrier wins.
func Both(ctx context.Context, r *http.Request) error {

	return nil
}

// No parameter is a carrier.
func None(id string, w http.ResponseWriter) {
}
