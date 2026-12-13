package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSessionArchiveSearchIncludesEvictedEntries(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "session.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	c := New(fakeEngine{}, WithLogArchive(file))
	c.Log("old unique needle\x1b[31m")
	for i := range 1000 {
		c.Log(fmt.Sprintf("recent %d", i))
	}
	if strings.Contains(strings.Join(c.Snapshot().Logs, "\n"), "needle") {
		t.Fatal("fixture did not evict old entry")
	}
	result, err := SearchLogs(t.Context(), file.Name(), "NEEDLE", LogSearchOptions{})
	if err != nil || !reflect.DeepEqual(result.Lines, []string{"old unique needle"}) ||
		result.Matches != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	if c.Snapshot().LogCount != 1001 {
		t.Fatal("incorrect archive count")
	}
}

func TestArchiveSearchPaginationAndCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.log")
	var data strings.Builder
	for i := range 1001 {
		fmt.Fprintf(&data, "match %04d\n", i)
	}
	if err := os.WriteFile(path, []byte(data.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ skip, first, last, length int }{{0, 601, 1000, 400}, {400, 201, 600, 400}, {800, 0, 200, 201}, {-1, 0, 200, 201}} {
		result, err := SearchLogs(t.Context(), path, "match", LogSearchOptions{Skip: tc.skip})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Lines) != tc.length ||
			result.Lines[0] != fmt.Sprintf("match %04d", tc.first) ||
			result.Lines[len(result.Lines)-1] != fmt.Sprintf("match %04d", tc.last) ||
			result.Matches != 1001 {
			t.Fatalf("skip %d: %+v", tc.skip, result)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := SearchLogs(
		ctx,
		path,
		"match",
		LogSearchOptions{},
	); !errors.Is(
		err,
		context.Canceled,
	) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestArchiveLiveTailMatchesFreshSearch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.log")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var previous *LogSearchResult
	for _, batch := range []int{1, 399, 3, 800, 41} {
		for i := range batch {
			if _, err := fmt.Fprintf(f, "needle %d/%d\nother\n", batch, i); err != nil {
				t.Fatal(err)
			}
		}
		var old []string
		if previous != nil {
			old = slices.Clone(previous.Lines)
		}
		got, err := SearchLogs(t.Context(), path, "needle", LogSearchOptions{Previous: previous})
		if err != nil {
			t.Fatal(err)
		}
		if previous != nil && !slices.Equal(old, previous.Lines) {
			t.Fatal("refresh changed the visible page in place")
		}
		want, err := SearchLogs(t.Context(), path, "needle", LogSearchOptions{})
		if err != nil || got.Matches != want.Matches || got.Before != want.Before ||
			!slices.Equal(got.Lines, want.Lines) || len(got.Lines) > LogSearchPageSize {
			t.Fatalf(
				"batch %d: got %d matches, want %d, err=%v",
				batch,
				got.Matches,
				want.Matches,
				err,
			)
		}
		previous = &got
	}
	changed, err := SearchLogs(t.Context(), path, "other", LogSearchOptions{Previous: previous})
	if err != nil || len(changed.Lines) == 0 || changed.Lines[0] != "other" {
		t.Fatal("changed query reused unrelated matches")
	}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	empty, err := SearchLogs(t.Context(), path, "needle", LogSearchOptions{Previous: previous})
	if err != nil || empty.Matches != 0 || len(empty.Lines) > 0 {
		t.Fatal("truncated archive kept old matches")
	}
}

func TestArchivePagesKeepTheirSnapshotAfterAppend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.log")
	var data strings.Builder
	for i := range 1001 {
		fmt.Fprintf(&data, "match %04d\n", i)
	}
	if err := os.WriteFile(path, []byte(data.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	initial, err := SearchLogs(t.Context(), path, "match", LogSearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1001; i < 1021; i++ {
		fmt.Fprintf(&data, "match %04d\n", i)
	}
	if err := os.WriteFile(path, []byte(data.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	var matches []string
	for _, skip := range []int{800, 400, 0} {
		page, err := SearchLogs(
			t.Context(),
			path,
			"match",
			LogSearchOptions{Skip: skip, Before: initial.Before},
		)
		if err != nil {
			t.Fatal(err)
		}
		if page.Matches != initial.Matches || page.Before != initial.Before {
			t.Fatal("page escaped the original archive snapshot")
		}
		matches = append(matches, page.Lines...)
	}
	if len(matches) != 1001 {
		t.Fatalf("got %d matches; want 1001", len(matches))
	}
	for i, line := range matches {
		if line != fmt.Sprintf("match %04d", i) {
			t.Fatalf("match %d was skipped or repeated: %q", i, line)
		}
	}
	latest, err := SearchLogs(t.Context(), path, "match", LogSearchOptions{})
	if err != nil || latest.Matches != 1021 || latest.Lines[len(latest.Lines)-1] != "match 1020" {
		t.Fatalf("fresh search did not include appended matches: %+v %v", latest, err)
	}
}
