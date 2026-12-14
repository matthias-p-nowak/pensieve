package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"github.com/oklog/ulid/v2"
)

// Document is an authoritative record and all of its searchable sections.
type Document struct {
	ID         string    `json:"id"`
	Title      string    `json:"title,omitempty"`
	Category   string    `json:"category,omitempty"`
	Provenance string    `json:"provenance,omitempty"`
	CreatedAt  string    `json:"created_at"`
	UpdatedAt  string    `json:"updated_at"`
	Tags       []string  `json:"tags"`
	Sections   []Section `json:"sections"`
}

// Section is a searchable piece of a document with optional source metadata.
type Section struct {
	ID                 string `json:"id"`
	Ordinal            int    `json:"ordinal"`
	Heading            string `json:"heading,omitempty"`
	HeadingLevel       int    `json:"heading_level,omitempty"`
	ParentSectionID    string `json:"parent_section_id,omitempty"`
	Body               string `json:"body"`
	SourceStart        *int   `json:"source_start,omitempty"`
	SourceEnd          *int   `json:"source_end,omitempty"`
	SourcePositionUnit string `json:"source_position_unit,omitempty"`
}

// Snapshot is the versioned portable Pensieve data format.
type Snapshot struct {
	FormatVersion int        `json:"format_version"`
	PackageID     string     `json:"package_id"`
	ExportedAt    string     `json:"exported_at"`
	Documents     []Document `json:"documents"`
}

// InsertDocument transactionally inserts a new document and its sections.
func (db *DB) InsertDocument(ctx context.Context, doc Document) error {
	tx, err := db.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = insertDocument(ctx, tx, doc); err != nil {
		return err
	}
	return tx.Commit()
}

// ExportSnapshot returns a complete snapshot without SQLite's derived indexes.
func (db *DB) ExportSnapshot(ctx context.Context) (Snapshot, error) {
	out := Snapshot{FormatVersion: 1, PackageID: ulid.Make().String(), ExportedAt: Now(), Documents: []Document{}}
	rows, err := db.SQL.QueryContext(ctx, `SELECT id,COALESCE(title,''),COALESCE(category,''),COALESCE(provenance,''),created_at,updated_at FROM documents ORDER BY id`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var doc Document
		if err := rows.Scan(&doc.ID, &doc.Title, &doc.Category, &doc.Provenance, &doc.CreatedAt, &doc.UpdatedAt); err != nil {
			rows.Close()
			return out, err
		}
		out.Documents = append(out.Documents, doc)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	for i := range out.Documents {
		doc := &out.Documents[i]
		trs, err := db.SQL.QueryContext(ctx, `SELECT tag FROM document_tags WHERE document_id=? ORDER BY tag`, doc.ID)
		if err != nil {
			return out, err
		}
		for trs.Next() {
			var tag string
			if err := trs.Scan(&tag); err != nil {
				trs.Close()
				return out, err
			}
			doc.Tags = append(doc.Tags, tag)
		}
		if err := trs.Err(); err != nil {
			trs.Close()
			return out, err
		}
		trs.Close()
		if doc.Tags == nil {
			doc.Tags = []string{}
		}
		srs, err := db.SQL.QueryContext(ctx, `SELECT id,ordinal,COALESCE(heading,''),COALESCE(heading_level,0),COALESCE(parent_section_id,''),body,source_start,source_end,COALESCE(source_position_unit,'') FROM sections WHERE document_id=? ORDER BY ordinal`, doc.ID)
		if err != nil {
			return out, err
		}
		for srs.Next() {
			var sec Section
			var start, end sql.NullInt64
			if err := srs.Scan(&sec.ID, &sec.Ordinal, &sec.Heading, &sec.HeadingLevel, &sec.ParentSectionID, &sec.Body, &start, &end, &sec.SourcePositionUnit); err != nil {
				srs.Close()
				return out, err
			}
			if start.Valid {
				n := int(start.Int64)
				sec.SourceStart = &n
			}
			if end.Valid {
				n := int(end.Int64)
				sec.SourceEnd = &n
			}
			doc.Sections = append(doc.Sections, sec)
		}
		if err := srs.Err(); err != nil {
			srs.Close()
			return out, err
		}
		srs.Close()
	}
	return out, nil
}

// ImportSnapshot validates and transactionally imports a snapshot without overwriting conflicts.
func (db *DB) ImportSnapshot(ctx context.Context, snapshot Snapshot) error {
	if snapshot.FormatVersion != 1 {
		return fmt.Errorf("unsupported snapshot format version %d", snapshot.FormatVersion)
	}
	if _, err := ulid.ParseStrict(snapshot.PackageID); err != nil {
		return fmt.Errorf("invalid package ID: %w", err)
	}
	if snapshot.ExportedAt == "" {
		return errors.New("snapshot exported_at is required")
	}
	seenDocs := map[string]bool{}
	for _, doc := range snapshot.Documents {
		if seenDocs[doc.ID] {
			return fmt.Errorf("duplicate document ID %q", doc.ID)
		}
		seenDocs[doc.ID] = true
		if err := validateDocument(doc); err != nil {
			return err
		}
	}
	tx, err := db.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, doc := range snapshot.Documents {
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM documents WHERE id=?`, doc.ID).Scan(&exists)
		if err == nil {
			actual, err := loadDocument(ctx, tx, doc.ID)
			if err != nil {
				return err
			}
			normalizeDocument(&doc)
			normalizeDocument(&actual)
			if !reflect.DeepEqual(doc, actual) {
				return fmt.Errorf("document ID conflict: %s", doc.ID)
			}
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if err := insertDocument(ctx, tx, doc); err != nil {
			return fmt.Errorf("import document %s: %w", doc.ID, err)
		}
	}
	return tx.Commit()
}

// validateDocument checks stable IDs and section relationships before writing.
func validateDocument(doc Document) error {
	if _, err := ulid.ParseStrict(doc.ID); err != nil {
		return fmt.Errorf("invalid document ID: %w", err)
	}
	if doc.CreatedAt == "" || doc.UpdatedAt == "" {
		return fmt.Errorf("document %s has missing timestamps", doc.ID)
	}
	if len(doc.Sections) == 0 {
		return fmt.Errorf("document %s has no sections", doc.ID)
	}
	ids := map[string]Section{}
	for _, s := range doc.Sections {
		if _, err := ulid.ParseStrict(s.ID); err != nil {
			return fmt.Errorf("invalid section ID: %w", err)
		}
		if _, ok := ids[s.ID]; ok {
			return fmt.Errorf("duplicate section ID %s", s.ID)
		}
		ids[s.ID] = s
	}
	ordinals := map[int]bool{}
	for _, s := range doc.Sections {
		if s.Ordinal < 0 || ordinals[s.Ordinal] {
			return fmt.Errorf("document %s has duplicate or negative section ordinal", doc.ID)
		}
		ordinals[s.Ordinal] = true
		if s.ParentSectionID != "" {
			p, ok := ids[s.ParentSectionID]
			if !ok || p.Ordinal >= s.Ordinal {
				return fmt.Errorf("section %s has invalid parent", s.ID)
			}
		}
	}
	for i := range doc.Tags {
		if doc.Tags[i] == "" {
			return fmt.Errorf("document %s has an empty tag", doc.ID)
		}
	}
	return nil
}

// insertDocument writes one document, its sections, and its tags using a transaction.
func insertDocument(ctx context.Context, tx *sql.Tx, doc Document) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO documents(id,title,category,provenance,created_at,updated_at) VALUES(?,?,?,?,?,?)`, doc.ID, nullable(doc.Title), nullable(doc.Category), nullable(doc.Provenance), doc.CreatedAt, doc.UpdatedAt); err != nil {
		return err
	}
	sections := append([]Section(nil), doc.Sections...)
	sort.Slice(sections, func(i, j int) bool { return sections[i].Ordinal < sections[j].Ordinal })
	for _, s := range sections {
		var parent any
		if s.ParentSectionID != "" {
			parent = s.ParentSectionID
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sections(id,document_id,ordinal,heading,heading_level,parent_section_id,body,source_start,source_end,source_position_unit) VALUES(?,?,?,?,?,?,?,?,?,?)`, s.ID, doc.ID, s.Ordinal, nullable(s.Heading), nullableInt(s.HeadingLevel), parent, s.Body, s.SourceStart, s.SourceEnd, nullable(s.SourcePositionUnit)); err != nil {
			return err
		}
	}
	tags := append([]string(nil), doc.Tags...)
	sort.Strings(tags)
	for i, tag := range tags {
		if i > 0 && tag == tags[i-1] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO document_tags(document_id,tag) VALUES(?,?)`, doc.ID, tag); err != nil {
			return err
		}
	}
	return nil
}

// loadDocument reads the canonical authoritative record from a transaction.
func loadDocument(ctx context.Context, tx *sql.Tx, id string) (Document, error) {
	var doc Document
	err := tx.QueryRowContext(ctx, `SELECT id,COALESCE(title,''),COALESCE(category,''),COALESCE(provenance,''),created_at,updated_at FROM documents WHERE id=?`, id).Scan(&doc.ID, &doc.Title, &doc.Category, &doc.Provenance, &doc.CreatedAt, &doc.UpdatedAt)
	if err != nil {
		return doc, err
	}
	doc.Tags = []string{}
	rows, err := tx.QueryContext(ctx, `SELECT tag FROM document_tags WHERE document_id=? ORDER BY tag`, id)
	if err != nil {
		return doc, err
	}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return doc, err
		}
		doc.Tags = append(doc.Tags, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return doc, err
	}
	rows.Close()
	doc.Sections = []Section{}
	rows, err = tx.QueryContext(ctx, `SELECT id,ordinal,COALESCE(heading,''),COALESCE(heading_level,0),COALESCE(parent_section_id,''),body,source_start,source_end,COALESCE(source_position_unit,'') FROM sections WHERE document_id=? ORDER BY ordinal`, id)
	if err != nil {
		return doc, err
	}
	for rows.Next() {
		var s Section
		var start, end sql.NullInt64
		if err := rows.Scan(&s.ID, &s.Ordinal, &s.Heading, &s.HeadingLevel, &s.ParentSectionID, &s.Body, &start, &end, &s.SourcePositionUnit); err != nil {
			rows.Close()
			return doc, err
		}
		if start.Valid {
			n := int(start.Int64)
			s.SourceStart = &n
		}
		if end.Valid {
			n := int(end.Int64)
			s.SourceEnd = &n
		}
		doc.Sections = append(doc.Sections, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return doc, err
	}
	rows.Close()
	return doc, nil
}

// normalizeDocument sorts tags and guarantees non-nil slices for stable comparison.
func normalizeDocument(doc *Document) {
	sort.Strings(doc.Tags)
	unique := doc.Tags[:0]
	for _, tag := range doc.Tags {
		if len(unique) == 0 || unique[len(unique)-1] != tag {
			unique = append(unique, tag)
		}
	}
	doc.Tags = unique
	if doc.Tags == nil {
		doc.Tags = []string{}
	}
	sort.Slice(doc.Sections, func(i, j int) bool { return doc.Sections[i].Ordinal < doc.Sections[j].Ordinal })
}

// nullable converts optional strings to SQL NULL.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullableInt converts zero optional integer metadata to SQL NULL.
func nullableInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}
