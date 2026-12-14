package exchange

import (
	"reflect"
	"testing"

	"github.com/matthias-p-nowak/pensieve/internal/store"
	"github.com/oklog/ulid/v2"
)

// TestSnapshotRoundTrip checks that metadata and IDs survive JSON+Zstandard encoding.
func TestSnapshotRoundTrip(t *testing.T) {
	start, end := 2, 8
	want := store.Snapshot{FormatVersion: 1, PackageID: ulid.Make().String(), ExportedAt: "2026-12-14T00:00:00Z", Documents: []store.Document{{ID: ulid.Make().String(), Title: "Example", Tags: []string{"one", "two"}, CreatedAt: "created", UpdatedAt: "updated", Sections: []store.Section{{ID: ulid.Make().String(), Ordinal: 0, Heading: "Heading", HeadingLevel: 1, Body: "text", SourceStart: &start, SourceEnd: &end, SourcePositionUnit: "line"}}}}}
	path := t.TempDir() + "/snapshot.json.zst"
	if err := WriteSnapshot(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip mismatch:\n got %#v\nwant %#v", got, want)
	}
}
