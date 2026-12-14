# Guía de pruebas de Redes en la infraestructura real (Raspberry Pi + switches Cisco)

Basada en los archivos del kit del curso (01 Guía, 02 Qué se puede cambiar, 03 Bloc de notas, switches). No hay comandos de equipos que no usen. Cada prueba lleva un ID del plan de la Fase 1 de Redes (C, R, D, S, X, M) y otro de Seguridad (PS) cuando aplica.

Regla de oro: **cada prueba termina en una captura con fecha y hora visible, o en una salida de comando copiada a un .txt**. Sin evidencia, el informe la marca como pendiente.

## 0. Antes de empezar (una sola vez)
1. Lean las guías 01 y 02. Lo único que pueden cambiar es el hotspot y las IP/puertos de su aplicación.
2. Pidan por privado al coordinador: clave de root de las Pi, clave del hotspot y clave OSPF. **No las pongan en GitHub, en el informe ni en capturas.**
3. Laptop servidor: IP fija en la VLAN 20 (Sede A: 10.10.20.1 a .13, gateway 10.10.20.14), conectada a Fa0/7 a Fa0/10 del switch.
4. La app debe escuchar en 0.0.0.0, no en 127.0.0.1. Revisen en `app-go/README.md` cómo se indican la dirección y el puerto del servidor, del canal en vivo y la URL de FastAPI, y usen la IP real del servidor.
5. **Puerto 9090 (importante).** El firewall del curso solo deja pasar TCP 8080 y 8000. Nuestro chat usa también el canal en vivo (9090 por defecto, parámetro `-push`). En la Parte 7 del bloc de notas 03 cambien solo la línea: `PUERTOS="8080 8000 9090"` y peguen el bloque en R1 y en R2. Si no, el canal en vivo no funcionará entre VLAN. Es el único cambio de firewall permitido.
6. Si su laptop usa Linux en vez de Windows, la guía trae comandos de PowerShell. El equivalente de ping, `curl`, `nmap` y `ssh` funciona igual.

## 1. Conectividad (C)
| ID | Procedimiento | Esperado | Evidencia |
|---|---|---|---|
| C-01 | Ping entre dos equipos de la misma VLAN | Sin pérdida | Captura |
| C-02 | Desde un PC en VLAN 10, `ping 10.10.20.14` y al servidor | Responde (existe regla de ping de usuarios a servidores) | Captura |
| C-03 | Desde un PC de la Sede B (VLAN 10) al servidor de la Sede A: `tracert 10.10.20.x` | Pasa por R2 y por R1 | Captura del recorrido |
| C-04 | `ping -c 3 openwrt.org` en cada Pi | Salida a Internet por cada sede | Salida de comando |
| C-05 | En SW-A1: `show interfaces trunk` y `show interfaces fa0/48 status` | Trunk con VLAN 10,20,30,99 y nativa 999 | Captura |

## 2. Enrutamiento (R) y redundancia (D)
| ID | Comando | Esperado |
|---|---|---|
| R-01 | En cada Pi: `vtysh -c "show ip ospf neighbor"` | El vecino 2.2.2.2 (o 1.1.1.1) en estado Full |
| R-02 | `vtysh -c "show ip route ospf"` | Las redes de la otra sede aprendidas por OSPF |
| R-03 | Apagar y volver a encender el hotspot; medir cuánto tarda en volver el vecino | Tiempo registrado (cronómetro del celular) |
| D-01 | En SW-A1/SW-A2: `show etherchannel summary`; retirar un cable del grupo con ping continuo | Po1 en uso, pérdida mínima |
| D-02 | `show spanning-tree vlan 10` en los cuatro switches | SW-A1 y SW-B1 son raíz; el resto, raíz secundaria |

Nota: la Sede A usa LACP (Fa0/21 a 24) y la Sede B usa PAgP. En SW-A2, los Fa0/23 y 24 están dañados y se usan Fa0/19 y 20. El informe lo dice así.

## 3. Servicios (S)
| ID | Procedimiento | Esperado |
|---|---|---|
| S-01 | `ipconfig /all` (o `ip a`) en PC de VLAN 10, 30 y 99; en la Pi `cat /tmp/dhcp.leases` | IP dentro del rango y gateway correcto |
| S-02 | En la Pi `nft list ruleset \| grep -i masq`; ver en el log del servidor de chat la columna `origen=` | Hay NAT hacia Internet; el servidor ve la IP real de la laptop entre sedes |
| S-03 | Desde VLAN 10 de ambas sedes: login con curl o con el cliente del chat | Respuesta 200 con token |
| S-04 | Chat en vivo entre un usuario de la Sede A y uno de la Sede B | Mensaje recibido por el canal TCP (requiere haber abierto el 9090) |

## 4. Seguridad de red (X)
| ID | Procedimiento | Esperado |
|---|---|---|
| X-01 (PS-11) | Desde VLAN 10: `nmap -Pn -p 1-10000 IP_SERVIDOR` | Solo 8080, 8000 y 9090 abiertos |
| X-02 | Desde VLAN 30: `Test-NetConnection IP_SERVIDOR -Port 8000` (o `nc -vz`) | Falla: los invitados no llegan a los servidores |
| X-03 (PS-12) | Desde VLAN 99: `ssh root@10.10.99.10`. Desde VLAN 10, el mismo comando | Entra desde VLAN 99; desde VLAN 10 se rechaza |
| X-04 | En la Pi: `logread \| grep reject` | Cada bloqueo registrado |
| X-05 | SSH al switch (comando con algoritmos antiguos de la guía 01, sección 10) | Funciona solo desde VLAN 99 |

## 5. Medidas (M)
- 100 pings dentro de una sede y entre sedes: `ping -n 100 IP` en Windows o `ping -c 100 IP` en Linux. Guarden la salida completa (mínimo, promedio, máximo, pérdida).
- Repitan la medición tres veces y anoten fecha y hora. Con eso hacemos tabla y gráfico en la sección 6 del informe.

## 6. Repetir la validación de seguridad en la red real
- Con la app corriendo en la VLAN 20: `bash docs/fase4-seguridad/validacion_fase4.sh` sigue probando en loopback; no sirve como prueba entre sedes. Para eso usen curl contra la IP real del servidor desde otra laptop.
- PS-10 con tráfico real: Wireshark en la laptop servidor, filtro `tcp.port == 8080 or tcp.port == 9090`, mientras un cliente de la otra sede inicia sesión. Debería verse la contraseña y el token en claro (hallazgo H-01).

## 7. Qué guardar (carpeta `network/tests/` del repo)
Un archivo .txt por prueba con la salida de comandos, capturas .png con fecha, y la tabla de resultados. **Sin claves, sin respaldos .tar.gz y sin capturas que muestren claves.**
