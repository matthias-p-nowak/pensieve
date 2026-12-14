// Package exchange reads and writes compressed Pensieve JSON snapshots.
package exchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/klauspost/compress/zstd"
	"github.com/matthias-p-nowak/pensieve/internal/store"
)

const maxSnapshotBytes = 512 << 20

// WriteSnapshot serializes a snapshot as JSON inside a Zstandard frame.
func WriteSnapshot(path string, snapshot store.Snapshot) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	encoder, err := zstd.NewWriter(file)
	if err != nil {
		file.Close()
		return err
	}
	encodeErr := json.NewEncoder(encoder).Encode(snapshot)
	closeErr := encoder.Close()
	fileErr := file.Close()
	if encodeErr != nil {
		return encodeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return fileErr
}

// ReadSnapshot decodes a Zstandard JSON snapshot and rejects unknown fields.
func ReadSnapshot(path string) (store.Snapshot, error) {
	var snapshot store.Snapshot
	file, err := os.Open(path)
	if err != nil {
		return snapshot, err
	}
	defer file.Close()
	decoder, err := zstd.NewReader(file, zstd.WithDecoderMaxMemory(maxSnapshotBytes))
	if err != nil {
		return snapshot, err
	}
	defer decoder.Close()
	data, err := io.ReadAll(io.LimitReader(decoder, maxSnapshotBytes+1))
	if err != nil {
		return snapshot, err
	}
	if len(data) > maxSnapshotBytes {
		return snapshot, fmt.Errorf("snapshot exceeds %d MiB limit", maxSnapshotBytes>>20)
	}
	jsonDecoder := json.NewDecoder(bytes.NewReader(data))
	jsonDecoder.DisallowUnknownFields()
	if err := jsonDecoder.Decode(&snapshot); err != nil {
		return snapshot, fmt.Errorf("decode snapshot: %w", err)
	}
	var trailing any
	if err := jsonDecoder.Decode(&trailing); err != io.EOF {
		return snapshot, fmt.Errorf("snapshot must contain exactly one JSON value")
	}
	return snapshot, nil
}
