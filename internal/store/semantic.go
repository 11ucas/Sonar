package store

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"
)

// SemanticFileState tracks incremental indexing metadata for one local file.
type SemanticFileState struct {
	HostID      string
	Path        string
	ModTimeNs   int64
	Size        int64
	ContentHash string
	Model       string
	Dim         int
	ChunkCount  int
	IndexedAt   int64
}

// SemanticChunkRecord is one embedded text chunk ready to persist.
type SemanticChunkRecord struct {
	ChunkIndex int
	Text       string
	TextHash   string
	Embedding  []float32
}

// SemanticVectorRecord is a persisted chunk loaded for cosine similarity search.
type SemanticVectorRecord struct {
	Path       string
	ChunkIndex int
	Text       string
	Embedding  []float32
}

func (s *Store) migrateSemanticIndex(fromVer int) error {
	_ = fromVer
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS semantic_files (
			host_id      TEXT NOT NULL DEFAULT 'local',
			path         TEXT NOT NULL,
			mtime_ns     INTEGER NOT NULL DEFAULT 0,
			size         INTEGER NOT NULL DEFAULT 0,
			content_hash TEXT NOT NULL DEFAULT '',
			model        TEXT NOT NULL DEFAULT '',
			dim          INTEGER NOT NULL DEFAULT 0,
			chunk_count  INTEGER NOT NULL DEFAULT 0,
			indexed_at   INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (host_id, path)
		);`,
		`CREATE TABLE IF NOT EXISTS semantic_chunks (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			host_id     TEXT NOT NULL DEFAULT 'local',
			path        TEXT NOT NULL,
			chunk_index INTEGER NOT NULL,
			text        TEXT NOT NULL,
			text_hash   TEXT NOT NULL,
			mtime_ns    INTEGER NOT NULL DEFAULT 0,
			size        INTEGER NOT NULL DEFAULT 0,
			model       TEXT NOT NULL,
			dim         INTEGER NOT NULL,
			embedding   BLOB NOT NULL,
			updated_at  INTEGER NOT NULL DEFAULT 0,
			UNIQUE(host_id, path, chunk_index)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_semantic_chunks_host_model ON semantic_chunks(host_id, model, dim);`,
		`CREATE INDEX IF NOT EXISTS idx_semantic_chunks_path ON semantic_chunks(host_id, path);`,
		`CREATE INDEX IF NOT EXISTS idx_semantic_files_indexed ON semantic_files(indexed_at DESC);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate semantic index: %w", err)
		}
	}
	return nil
}

// encodeSemanticVector stores float32 values as little-endian bytes.
func encodeSemanticVector(vec []float32) []byte {
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

// decodeSemanticVector decodes little-endian float32 bytes.
func decodeSemanticVector(buf []byte) ([]float32, error) {
	if len(buf)%4 != 0 {
		return nil, fmt.Errorf("invalid semantic vector byte length %d", len(buf))
	}
	vec := make([]float32, len(buf)/4)
	for i := range vec {
		vec[i] = math.Float32frombits(binary.LittleEndian.Uint32(buf[i*4:]))
	}
	return vec, nil
}

// ReplaceSemanticFile removes stale chunks for a file and stores the new chunk
// set and file state atomically. An empty chunk list clears the file's chunks.
func (s *Store) ReplaceSemanticFile(ctx context.Context, state SemanticFileState, chunks []SemanticChunkRecord) error {
	if state.HostID == "" {
		state.HostID = "local"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM semantic_chunks WHERE host_id = ? AND path = ?`, state.HostID, state.Path); err != nil {
		return err
	}
	if len(chunks) == 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM semantic_files WHERE host_id = ? AND path = ?`, state.HostID, state.Path); err != nil {
			return err
		}
		return tx.Commit()
	}
	state.ChunkCount = len(chunks)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO semantic_files(host_id, path, mtime_ns, size, content_hash, model, dim, chunk_count, indexed_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(host_id, path) DO UPDATE SET
			mtime_ns = excluded.mtime_ns,
			size = excluded.size,
			content_hash = excluded.content_hash,
			model = excluded.model,
			dim = excluded.dim,
			chunk_count = excluded.chunk_count,
			indexed_at = excluded.indexed_at
	`, state.HostID, state.Path, state.ModTimeNs, state.Size, state.ContentHash, state.Model, state.Dim, state.ChunkCount, state.IndexedAt); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO semantic_chunks(host_id, path, chunk_index, text, text_hash, mtime_ns, size, model, dim, embedding, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, chunk := range chunks {
		dim := len(chunk.Embedding)
		if dim == 0 {
			return fmt.Errorf("semantic chunk %d for %s has empty embedding", chunk.ChunkIndex, state.Path)
		}
		if _, err := stmt.ExecContext(ctx, state.HostID, state.Path, chunk.ChunkIndex, chunk.Text, chunk.TextHash,
			state.ModTimeNs, state.Size, state.Model, dim, encodeSemanticVector(chunk.Embedding), state.IndexedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateSemanticFileMetadata refreshes a file's change-detection metadata
// without rewriting its stored chunks (used when content hash is unchanged).
func (s *Store) UpdateSemanticFileMetadata(ctx context.Context, hostID, path string, mtimeNs, size, indexedAt int64) error {
	if hostID == "" {
		hostID = "local"
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE semantic_files SET mtime_ns = ?, size = ?, indexed_at = ?
		WHERE host_id = ? AND path = ?
	`, mtimeNs, size, indexedAt, hostID, path)
	return err
}

// DeleteSemanticFile removes semantic chunks and state for one path.
func (s *Store) DeleteSemanticFile(ctx context.Context, hostID, path string) error {
	if hostID == "" {
		hostID = "local"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM semantic_chunks WHERE host_id = ? AND path = ?`, hostID, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM semantic_files WHERE host_id = ? AND path = ?`, hostID, path); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteSemanticPath removes semantic data for a path and its subtree.
func (s *Store) DeleteSemanticPath(ctx context.Context, hostID, path string) error {
	if hostID == "" {
		hostID = "local"
	}
	clean := cleanIndexPath(path)
	where := subtreeQuery(clean)
	args := subtreeArgs(hostID, clean)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM semantic_chunks WHERE `+where, args...); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM semantic_files WHERE `+where, args...)
	return err
}

// ClearSemanticIndex removes every stored semantic file state and chunk.
func (s *Store) ClearSemanticIndex(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM semantic_chunks`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM semantic_files`); err != nil {
		return err
	}
	return tx.Commit()
}

// GetSemanticFileState returns incremental metadata for one indexed file.
func (s *Store) GetSemanticFileState(ctx context.Context, hostID, path string) (SemanticFileState, bool, error) {
	if hostID == "" {
		hostID = "local"
	}
	var st SemanticFileState
	err := s.readDB.QueryRowContext(ctx, `
		SELECT host_id, path, mtime_ns, size, content_hash, model, dim, chunk_count, indexed_at
		FROM semantic_files WHERE host_id = ? AND path = ?
	`, hostID, path).Scan(&st.HostID, &st.Path, &st.ModTimeNs, &st.Size, &st.ContentHash, &st.Model, &st.Dim, &st.ChunkCount, &st.IndexedAt)
	if err == sql.ErrNoRows {
		return SemanticFileState{}, false, nil
	}
	if err != nil {
		return SemanticFileState{}, false, err
	}
	return st, true, nil
}

// ListSemanticFileStatesUnder returns file states keyed by path under a root.
func (s *Store) ListSemanticFileStatesUnder(ctx context.Context, hostID, root string) (map[string]SemanticFileState, error) {
	if hostID == "" {
		hostID = "local"
	}
	clean := cleanIndexPath(root)
	args := subtreeArgs(hostID, clean)
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT host_id, path, mtime_ns, size, content_hash, model, dim, chunk_count, indexed_at
		FROM semantic_files WHERE `+subtreeQuery(clean), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]SemanticFileState)
	for rows.Next() {
		var st SemanticFileState
		if err := rows.Scan(&st.HostID, &st.Path, &st.ModTimeNs, &st.Size, &st.ContentHash, &st.Model, &st.Dim, &st.ChunkCount, &st.IndexedAt); err != nil {
			return nil, err
		}
		out[st.Path] = st
	}
	return out, rows.Err()
}

// SemanticIndexCounts returns the number of indexed files and chunks.
func (s *Store) SemanticIndexCounts(ctx context.Context) (files, chunks int, err error) {
	if err = s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM semantic_files`).Scan(&files); err != nil {
		return 0, 0, err
	}
	if err = s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM semantic_chunks`).Scan(&chunks); err != nil {
		return 0, 0, err
	}
	return files, chunks, nil
}

// ListSemanticVectors loads all chunk embeddings for a host/model/dim so the
// caller can rank them with pure-Go cosine similarity.
func (s *Store) ListSemanticVectors(ctx context.Context, hostID, model string, dim int) ([]SemanticVectorRecord, error) {
	if hostID == "" {
		hostID = "local"
	}
	if dim <= 0 {
		return nil, nil
	}
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT path, chunk_index, text, embedding
		FROM semantic_chunks
		WHERE host_id = ? AND model = ? AND dim = ?
		ORDER BY path ASC, chunk_index ASC
	`, hostID, model, dim)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SemanticVectorRecord
	for rows.Next() {
		var rec SemanticVectorRecord
		var blob []byte
		if err := rows.Scan(&rec.Path, &rec.ChunkIndex, &rec.Text, &blob); err != nil {
			return nil, err
		}
		vec, err := decodeSemanticVector(blob)
		if err != nil {
			return nil, err
		}
		rec.Embedding = vec
		out = append(out, rec)
	}
	return out, rows.Err()
}
