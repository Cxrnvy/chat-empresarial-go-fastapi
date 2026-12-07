# app-go: cliente y servidor del chat empresarial

Esta carpeta tiene la parte en Go del proyecto integrador de Programación Orientada a Objetos (UIDE). Son dos programas que se ejecutan por separado, un **servidor** y un **cliente** de consola, y entre ellos solo hablan por red. Para saber quién es cada persona, el servidor le pregunta al servicio de autenticación en FastAPI (carpeta `auth-service/`); Go no guarda contraseñas ni genera tokens.

Para la red usamos únicamente dos paquetes de la biblioteca estándar, como pidió el profesor:

- `net/http`: la API del servidor (login, salas, mensajes, historial, editar y borrar), el cliente HTTP de la consola y las llamadas a FastAPI.
- `net`: un canal TCP aparte, solo para que los mensajes lleguen en vivo sin tener que consultarlos.

No hay frameworks ni librerías externas. `go.mod` no tiene dependencias.

## Cómo se comunican las piezas

```text
 cliente Go ──HTTP (net/http)──▶ servidor Go ──HTTP (net/http)──▶ FastAPI (auth-service)
     ▲                              │
     └────TCP (net): mensajes en vivo┘
```

1. El cliente hace `POST /login` al servidor. El servidor reenvía usuario y contraseña a FastAPI y devuelve el token que FastAPI emitió.
2. En cada solicitud siguiente el cliente manda `Authorization: Bearer <token>`. El servidor le pregunta a FastAPI de quién es ese token antes de hacer nada.
3. Cuando alguien envía, edita o borra un mensaje por HTTP, el servidor avisa por TCP a las personas conectadas que corresponda.

## Requisitos

- Go 1.22 o superior (los patrones de rutas con método, como `GET /rooms`, se agregaron en Go 1.22). Lo probamos con Go 1.24.7 en Linux.
- Python 3 con las dependencias de `auth-service/requirements.txt` para el servicio de autenticación.
- Bash y `curl` solo si quieren correr la demostración automática.

## Instalación

```bash
git clone https://github.com/Cxrnvy/chat-empresarial-go-fastapi.git
cd chat-empresarial-go-fastapi/app-go
go build ./...
```

## Cómo ejecutar los tres componentes

Cada uno va en su propia terminal. Los puertos de abajo son los que vienen por defecto.

**1. Servicio de autenticación (FastAPI), puerto 8000**

```bash
cd auth-service
python3 -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
export AUTH_SECRET_KEY="$(python3 -c 'import secrets; print(secrets.token_urlsafe(48))')"
python -m app.cli create-admin --username cesar      # pide la contraseña
uvicorn app.server:app --port 8000
```

En FastAPI no hay registro libre: las cuentas las crea un administrador. Con la cuenta `cesar` (administrador) se crean las demás con `POST /admin/users`. Los nombres tienen que coincidir con los de `app-go/data/users.json` (`cesar`, `ariel`, `jorge`; `lucia` está desactivada a propósito para probar ese caso). La contraseña no puede contener el nombre de usuario y debe tener al menos 12 caracteres.

**2. Servidor de chat (Go)**

```bash
cd app-go
go run ./cmd/server
```

| Parámetro | Por defecto | Para qué sirve |
|---|---|---|
| `-http` | `127.0.0.1:8080` | IP y puerto de la API HTTP |
| `-push` | `127.0.0.1:9090` | IP y puerto del canal TCP de mensajes en vivo |
| `-auth-url` | `http://127.0.0.1:8000` | Dirección del servicio FastAPI |
| `-data` | `data` | Carpeta con `users.json`, `rooms.json` y `messages.jsonl` |

En el diseño de red del proyecto el servidor vive en la VLAN 20 de la Sede A. Con esa IP, por ejemplo: `go run ./cmd/server -http 10.10.0.194:8080 -push 10.10.0.194:9090`.

**3. Cliente (Go)**, en otra terminal o en otro computador

```bash
cd app-go
go run ./cmd/client -server http://127.0.0.1:8080 -push 127.0.0.1:9090 -user ariel
```

El cliente pide la contraseña por pantalla. Para automatizar se puede usar la variable de entorno `CHAT_PASSWORD`; la contraseña nunca se pasa como parámetro porque quedaría en el historial de la terminal. Si no ponen `-user`, se entra con `/login <usuario>`.

Para usar el cliente desde otro equipo cambien `-server` y `-push` por la IP del servidor, y arranquen el servidor con una IP o `0.0.0.0` que sea alcanzable desde ahí.

## Comandos del cliente

| Comando | Qué hace | Petición HTTP |
|---|---|---|
| `/login <usuario>` | Inicia sesión | `POST /login` |
| `/logout` | Cierra la sesión | `POST /logout` |
| `/rooms` | Lista las salas | `GET /rooms` |
| `/join <sala>` | Te une a una sala | `POST /rooms/{sala}/join` |
| `/room <sala>` | Elige la sala actual (solo local) | ninguna |
| `/say <sala> <texto>` o texto suelto | Envía un mensaje a una sala | `POST /rooms/{sala}/messages` |
| `/dm <usuario> <texto>` | Mensaje directo | `POST /direct/{usuario}/messages` |
| `/history [sala] [n]` | Últimos mensajes de una sala | `GET /rooms/{sala}/messages?limit=n` |
| `/dmhistory <usuario> [n]` | Últimos mensajes directos | `GET /direct/{usuario}/messages?limit=n` |
| `/edit <id> <texto>` | Cambia un mensaje tuyo | `PUT /messages/{id}` |
| `/delete <id>` | Borra un mensaje tuyo (el administrador puede borrar cualquiera) | `DELETE /messages/{id}` |
| `/who` | Quién tiene sesión | `GET /who` |

## Códigos de respuesta de la API

| Código | Cuándo |
|---|---|
| 200, 201, 204 | Operación realizada (204 al borrar, sin cuerpo) |
| 400 | Mensaje vacío o de más de 1000 caracteres, JSON mal formado, id no numérico, usuario o sala con nombre inválido |
| 401 | Falta el token, es falso, venció o está revocado; contraseña incorrecta |
| 403 | No eres miembro de la sala, el mensaje no es tuyo, cuenta desactivada |
| 404 | La sala, el usuario o el mensaje no existen; la ruta no existe |
| 405 | Método HTTP que esa ruta no admite |
| 503 | FastAPI no responde |
| 500 | Error interno; al cliente solo le llega un mensaje genérico y el detalle queda en el registro del servidor |

## Estructura del código

```text
app-go/
├── cmd/server/main.go       arranca la API HTTP, el canal TCP y los conecta con FastAPI
├── cmd/client/main.go       arranca la consola del cliente
├── internal/models/         entidades: User, Role, Session, Room, Message y los errores de dominio
├── internal/services/       ChatService: reglas del chat (sesiones, salas, mensajes, editar, borrar)
├── internal/storage/        Store (interfaz) y FileStore: usuarios, salas y mensajes en archivos
├── internal/authclient/     cliente HTTP de FastAPI: Login, Validate, Logout
├── internal/httpapi/        rutas y endpoints (net/http), validación del token y códigos de estado
├── internal/handlers/       canal TCP (net): suscripción con token y Hub de conexiones
├── internal/protocol/       cuerpos JSON del HTTP y eventos del canal TCP
├── internal/client/         cliente HTTP, suscripción TCP, comandos y consola
├── data/                    users.json y rooms.json de prueba
└── scripts/demo_final.sh    demostración de extremo a extremo
```

La relación entre las estructuras está explicada en el informe técnico. En corto: `ChatService` contiene un `Store` y un `Authenticator` (composición) y es el único que cambia el estado del chat; `httpapi.API` y `handlers.Handler` solo traducen la red a llamadas al servicio; `Message.Edit` y `Room.AddMember` usan receptor por puntero porque modifican el estado.

## Pruebas

```bash
go vet ./...
go test -race ./...
bash scripts/demo_final.sh          # levanta FastAPI real, el servidor Go y dos clientes
DEMO_HOST=192.168.1.20 bash scripts/demo_final.sh   # lo mismo usando la IP de la máquina
```

La demostración crea una base de datos temporal, usa contraseñas de ejemplo que solo viven durante esa ejecución y borra todo al terminar.

## Limitaciones conocidas

- El tráfico va por HTTP y TCP sin cifrar: el token y los mensajes viajan en claro por la red. Falta TLS.
- La contraseña se ve mientras se escribe en el cliente, porque no usamos librerías externas para ocultarla.
- Las cuentas se crean en FastAPI, pero hay que agregar el mismo nombre a `data/users.json` para que el chat las reconozca. No hay un endpoint de registro en Go.
- Unirse a una sala (`/join`) solo vive en memoria: al reiniciar el servidor se pierde.
- Editar o borrar un mensaje reescribe el archivo `messages.jsonl` completo. Para el volumen de este proyecto alcanza, pero no escalaría.
- Las sesiones del chat viven en memoria; si el servidor se reinicia se recrean con el siguiente token válido.
- No probamos el sistema entre equipos distintos ni sobre el enlace de las dos sedes; solo en una máquina, con `127.0.0.1` y con su IP de red.

## Créditos, licencia y uso de IA

Trabajo grupal de Cesar Arciniegas, Ariel Guerrero y Jorge Aguilar. Licencia MIT (archivo `LICENSE` en la raíz). Usamos Claude (Anthropic) como apoyo para programar, probar y redactar; la declaración completa está en `docs/DECLARACION_IA.md`. No se usó ninguna librería de terceros en Go.
