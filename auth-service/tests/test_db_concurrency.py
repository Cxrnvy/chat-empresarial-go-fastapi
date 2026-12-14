"""Regresión: varias solicitudes a la vez no deben perder ni mezclar datos de sesiones.

Antes, todas las solicitudes compartían una sola conexión de SQLite y, con varios clientes
consultando a la vez, una sesión válida podía aparecer como desconocida y cerrar la sesión de la persona.
"""
import concurrent.futures as cf

from app.db import connect


def test_concurrent_writes_and_reads_do_not_lose_sessions(tmp_path):
    db = connect(str(tmp_path / "concurrency.db"))
    db.execute("INSERT INTO users (username, password_hash, role, created_at) VALUES ('ana', 'x', 'user', 0)")
    db.commit()
    uid = db.execute("SELECT id FROM users WHERE username = 'ana'").fetchone()["id"]

    def one_request(i: int) -> bool:
        sid = f"s{i}"
        db.execute("INSERT INTO sessions (id, user_id, created_at, last_seen, expires_at) VALUES (?,?,0,0,9e9)", (sid, uid))
        db.commit()
        for _ in range(5):
            if db.execute("SELECT id FROM sessions WHERE id = ?", (sid,)).fetchone() is None:
                return False
            db.execute("UPDATE sessions SET last_seen = last_seen + 1 WHERE id = ?", (sid,))
            db.commit()
        return True

    with cf.ThreadPoolExecutor(16) as pool:
        results = list(pool.map(one_request, range(200)))
    assert all(results)
    assert db.execute("SELECT COUNT(*) AS n FROM sessions").fetchone()["n"] == 200
