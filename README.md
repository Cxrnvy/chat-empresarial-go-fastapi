# Chat empresarial cliente-servidor (Go + FastAPI)

Proyecto Integrador de tercer nivel, Universidad Internacional del Ecuador (UIDE), Ingeniería en Sistemas de Información.

## Descripción del sistema

Chat interno para una empresa de soluciones tecnológicas con dos sedes. Los empleados inician sesión, escriben en salas o en conversaciones directas y pueden volver a leer lo que se dijo. Se compone de tres partes:

| Componente | Carpeta | Tecnología | Estado |
|---|---|---|---|
| Cliente y servidor de chat | `app-go/` | Go (solo `net` y `net/http`), JSON | Entrega final: API HTTP, canal TCP en vivo, integración con FastAPI |
| Servicio de autenticación | `auth-service/` | Python, FastAPI | Implementado (Fundamentos de Seguridad, Fase 3) |
| Red de dos sedes | `network/` | OpenWrt, VLAN, OSPF; simulación en Packet Tracer | Prototipo en Packet Tracer (semana 9) |

## Problema que resuelve

Cuando una empresa no tiene un canal propio, las conversaciones de trabajo terminan en aplicaciones personales: nadie controla quién tiene acceso, el historial se pierde cuando alguien cambia de teléfono y la dirección no puede medir cómo se usa el canal. Un chat interno con cuentas y datos bajo control de la organización resuelve esos tres puntos.

## Requisitos de software y hardware

- Go 1.22 o superior (probado con 1.24.7).
- Python 3 para el servicio de autenticación.
- Cualquier computador con Linux, macOS o Windows (probado en Linux).
- Para la parte de red: Cisco Packet Tracer (simulación) y, desde la semana 10, Raspberry Pi con OpenWrt y switches Cisco.

## Cómo ejecutar el prototipo

Las instrucciones completas están en [`app-go/README.md`](app-go/README.md). En resumen:

```bash
# terminal 1: servicio de autenticación (ver auth-service/README.md)
# terminal 2: servidor de chat
cd app-go && go run ./cmd/server
# terminal 3: cliente
cd app-go && go run ./cmd/client -user ariel
# demostración automática con FastAPI real
bash app-go/scripts/demo_final.sh
```

## Estructura del repositorio

```text
.
├── README.md
├── LICENSE
├── .gitignore
├── app-go/                  # cliente y servidor de chat en Go (ver su README)
│   ├── cmd/                 # client/ y server/
│   ├── internal/            # models, services, storage, authclient, httpapi, handlers, protocol, client
│   ├── data/                # users.json y rooms.json de prueba
│   ├── scripts/demo_final.sh
│   └── go.mod
├── auth-service/            # servicio de autenticación en FastAPI
├── network/                 # Fase 2 de Redes: prototipo de red entre las dos sedes
│   ├── addressing/          # tablas de direccionamiento VLSM
│   ├── configs/             # respaldos de configuración (R-A.txt, SW-A1.txt, etc.)
│   ├── diagrams/            # diagrama de topología actualizado
│   ├── packet-tracer/       # simulación en prototipo_fase2.pkt
│   └── tests/               # capturas y pruebas de conectividad
└── docs/
    ├── etapa1/              # Etapa 1: planeación (PDF y diagramas de casos de uso)
    ├── fase3-seguridad/     # Fundamentos de Seguridad, Fase 3
    ├── fase-final-poo/      # Entrega final de POO: informe PDF y evidencias de pruebas
    ├── DECLARACION_IA.md
    ├── REPARTO_RESPONSABILIDADES.md
    └── GUIA_GIT_ENTREGA_FINAL.md
```

## Estado del proyecto

- [x] Etapa 1: planeación del software
- [x] Prototipo funcional del chat en Go (semana 10)
- [x] Servicio de autenticación FastAPI (Seguridad, Fase 3)
- [x] Integración Go + FastAPI con `net/http` y canal TCP con `net` (entrega final de POO)
- [x] Editar y borrar mensajes propios (PUT y DELETE)
- [ ] TLS entre cliente, servidor y FastAPI
- [ ] Prueba entre equipos reales de las dos sedes (la red está en Packet Tracer / OpenWrt, ver `network/`)
- [ ] Estadísticas y presentación final de las otras materias

## Autores y contribuciones

| Integrante | Usuario de GitHub |
|---|---|
| Cesar Arciniegas | Cxrnvy |
| Ariel Guerrero | [COMPLETAR] |
| Jorge Aguilar | [COMPLETAR] |

Cada integrante hace sus commits desde su propia cuenta. Los mensajes usan un prefijo (`feat:`, `fix:`, `docs:`, `test:`, `chore:`) y antes de subir cambios se hace `git pull --rebase`.

## Licencia, créditos y uso de IA

- **Licencia:** MIT (archivo `LICENSE`).
- **Créditos:** el código de `app-go/` usa solo la biblioteca estándar de Go (`net` y `net/http` para la red). El servicio de `auth-service/` usa FastAPI, PyJWT y argon2-cffi con sus propias licencias. Las referencias bibliográficas están en los documentos de `docs/`.
- **Uso de IA:** se usó Claude (Anthropic, 2026) como apoyo para estructurar código, pruebas y documentos. El equipo revisa el contenido y asume el resultado. Detalle en `docs/DECLARACION_IA.md`.
