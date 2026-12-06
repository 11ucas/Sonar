//go:build !android

package store

import _ "modernc.org/sqlite"

const sqliteWriteParams = "?_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=cache_size(-16000)"
const sqliteReadParams = "?_pragma=busy_timeout(5000)&_pragma=query_only(ON)&_pragma=cache_size(-16000)"
