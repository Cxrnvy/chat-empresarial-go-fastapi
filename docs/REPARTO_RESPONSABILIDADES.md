# Propuesta de reparto de responsabilidades (entrega final de POO)

Este es el reparto de responsabilidades del grupo. Cada integrante trabajó su parte en su propio equipo. Todos los archivos se subieron al repositorio desde la cuenta de Cesar Arciniegas, porque ya tenía el repositorio clonado y configurado. Por eso el historial de commits muestra quién subió los archivos, no quién escribió cada parte; la tabla de abajo es la referencia de responsabilidades.

| Integrante | Parte propuesta | Carpetas y archivos | Cómo se demuestra |
|---|---|---|---|
| Cesar Arciniegas | Integración con FastAPI y API HTTP; coordinación del repositorio y README | `internal/authclient/`, `internal/httpapi/`, `cmd/server/main.go`, `README.md` | Pruebas de `authclient` y `httpapi`; `scripts/demo_final.sh` secciones 3, 4, 7 y 8 |
| Ariel Guerrero | Cliente: HTTP, canal TCP en vivo y consola | `internal/client/`, `cmd/client/main.go`, `internal/handlers/` | Pruebas de `client`; sección 5 de la demostración (mensajes en vivo) |
| Jorge Aguilar | Entidades, reglas del chat y almacenamiento (editar y borrar) | `internal/models/`, `internal/services/`, `internal/storage/`, `data/` | Pruebas de `models`, `services` y `storage` |

Tareas compartidas: revisar el código de los otros dos (pull request con al menos una revisión), correr `go test ./...` y la demostración en su propio computador, y escribir su parte del informe técnico (secciones 8, 9 y 10 según corresponda).

Si el reparto real fue otro, se cambia aquí y en la sección 2 del informe.
