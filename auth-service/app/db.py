"""Tiny SQLite layer. Only hashes are stored, never passwords (C-03)."""
import sqlite3
import threading
from pathlib import Path

SCHEMA = """
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('user', 'admin')),
    active INTEGER NOT NULL DEFAULT 1,
    failed_attempts INTEGER NOT NULL DEFAULT 0,
    locked_until REAL NOT NULL DEFAULT 0,
    created_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id),
    created_at REAL NOT NULL,
    last_seen REAL NOT NULL,
    expires_at REAL NOT NULL,
    revoked INTEGER NOT NULL DEFAULT 0
);
"""


class Database:
    """SQLite access that is safe when many requests arrive at the same time.

    FastAPI runs each sync endpoint in a worker thread. Sharing ONE connection between those threads
    mixed up transactions (one request could commit or roll back another one's work) and made valid
    sessions look unknown under load. Here every thread gets its own connection to the same file, and
    SQLite's WAL mode plus a busy timeout let them take turns. An in-memory database (used by some
    tests) cannot be shared between connections, so it keeps one connection behind a lock.
    """

    def __init__(self, path: str):
        self.path = path
        self._memory = path == ":memory:"
        self._local = threading.local()
        self._lock = threading.RLock()
        self._shared = None
        if self._memory:
            self._shared = self._open()
        else:
            Path(path).parent.mkdir(parents=True, exist_ok=True)
            self._open().close()  # creates the file and the tables once

    def _open(self) -> sqlite3.Connection:
        conn = sqlite3.connect(self.path, check_same_thread=False, timeout=10)
        conn.row_factory = sqlite3.Row
        if not self._memory:
            conn.execute("PRAGMA journal_mode=WAL")
            conn.execute("PRAGMA synchronous=NORMAL")
        conn.execute("PRAGMA busy_timeout=10000")
        conn.executescript(SCHEMA)
        return conn

    def _conn(self) -> sqlite3.Connection:
        if self._memory:
            return self._shared
        conn = getattr(self._local, "conn", None)
        if conn is None:
            conn = self._local.conn = self._open()
        return conn

    def execute(self, sql, params=()):
        if self._memory:
            with self._lock:
                return self._conn().execute(sql, params)
        return self._conn().execute(sql, params)

    def commit(self):
        if self._memory:
            with self._lock:
                return self._conn().commit()
        return self._conn().commit()

    def rollback(self):
        return self._conn().rollback()

    def close(self):
        conn = self._shared if self._memory else getattr(self._local, "conn", None)
        if conn is not None:
            conn.close()


def connect(path: str) -> Database:
    return Database(path)
