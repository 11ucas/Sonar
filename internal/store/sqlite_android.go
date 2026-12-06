//go:build android

package store

import (
	"database/sql"

	"github.com/mattn/go-sqlite3"
)

// Android's seccomp rules reject the legacy lstat syscall used by the pure-Go
// SQLite dependency on x86_64. The Android NDK routes SQLite's calls through
// Bionic, which implements lstat using fstatat.
func init() {
	sql.Register("sqlite", &sqlite3.SQLiteDriver{})
}

const sqliteWriteParams = "?_busy_timeout=5000&_synchronous=NORMAL&_foreign_keys=on&_cache_size=-16000"
const sqliteReadParams = "?_busy_timeout=5000&_query_only=on&_cache_size=-16000"
