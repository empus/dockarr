package tasks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"
)

func TestTaskOutputAndResult(t *testing.T) {
	r := New()
	release := make(chan struct{})
	id := r.Start("demo", func(_ context.Context, w io.Writer) error {
		fmt.Fprint(w, "one\ntw")
		<-release
		fmt.Fprint(w, "o\r\nthree")
		return errors.New("boom")
	})

	var got []string
	go close(release)
	info, ok := r.Follow(context.Background(), id, func(l string) { got = append(got, l) })
	if !ok || info.State != Failed || info.Error != "boom" || info.Ended == nil {
		t.Fatalf("info = %+v", info)
	}
	if want := []string{"one", "two", "three"}; !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	if _, ok := r.Get("missing"); ok {
		t.Fatal("found a missing task")
	}
}
