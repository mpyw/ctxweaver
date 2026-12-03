package test

import (
	"context"
	"net/http"
)

func Load(ctx context.Context) error {

	return nil
}

func Handle(w http.ResponseWriter, r *http.Request) {

	_ = Load(r.Context())
}
