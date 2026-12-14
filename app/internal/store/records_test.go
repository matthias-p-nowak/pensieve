package store

import (
	"context"
	"testing"

	"github.com/oklog/ulid/v2"
)

// TestSnapshotImportIsIdempotentAndRejectsConflicts exercises FTS and package safety.
func TestSnapshotImportIsIdempotentAndRejectsConflicts(t *testing.T) {
	ctx := context.Background()
	source, err := OpenAt(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	docID, parentID, childID := ulid.Make().String(), ulid.Make().String(), ulid.Make().String()
	start, end := 1, 5
	doc := Document{ID: docID, Title: "SQLite", Category: "fact", Provenance: "notes.md", CreatedAt: Now(), UpdatedAt: Now(), Tags: []string{"database", "search"}, Sections: []Section{
		{ID: parentID, Ordinal: 0, Heading: "Search", HeadingLevel: 1, Body: "Parent section", SourceStart: &start, SourceEnd: &end, SourcePositionUnit: "line"},
		{ID: childID, Ordinal: 1, Heading: "FTS5", HeadingLevel: 2, ParentSectionID: parentID, Body: "searchable child content", SourcePositionUnit: "line"},
	}}
	if err := source.InsertDocument(ctx, doc); err != nil {
		t.Fatal(err)
	}
	var matches int
	if err := source.SQL.QueryRowContext(ctx, `SELECT count(*) FROM sections_fts WHERE sections_fts MATCH 'searchable'`).Scan(&matches); err != nil {
		t.Fatal(err)
	}
	if matches != 1 {
		t.Fatalf("FTS matches = %d, want 1", matches)
	}
	snapshot, err := source.ExportSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := OpenAt(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer clone.Close()
	if err := clone.ImportSnapshot(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	if err := clone.ImportSnapshot(ctx, snapshot); err != nil {
		t.Fatalf("identical re-import failed: %v", err)
	}
	got, err := clone.ExportSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Documents) != 1 || len(got.Documents[0].Sections) != 2 {
		t.Fatalf("unexpected imported data: %#v", got.Documents)
	}
	conflict := snapshot
	conflict.Documents = append([]Document(nil), snapshot.Documents...)
	conflict.Documents[0].Sections = append([]Section(nil), snapshot.Documents[0].Sections...)
	conflict.Documents[0].Sections[0].Body = "different data"
	newDoc := Document{ID: ulid.Make().String(), CreatedAt: Now(), UpdatedAt: Now(), Tags: []string{}, Sections: []Section{{ID: ulid.Make().String(), Ordinal: 0, Body: "must roll back"}}}
	conflict.Documents = append([]Document{newDoc}, conflict.Documents...)
	if err := clone.ImportSnapshot(ctx, conflict); err == nil {
		t.Fatal("expected conflicting ID to be rejected")
	}
	got, err = clone.ExportSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Documents) != 1 || got.Documents[0].Sections[0].Body != "Parent section" {
		t.Fatal("conflicting import changed stored data")
	}
}
