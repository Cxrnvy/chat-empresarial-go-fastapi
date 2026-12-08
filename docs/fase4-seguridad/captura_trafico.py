#!/usr/bin/env python3
"""Captura sencilla de tráfico TCP en la interfaz loopback (solo biblioteca estándar, requiere root).

Guarda lo que viaja por cada puerto indicado, para comprobar después qué vería alguien que escuche
el tráfico (prueba PS-10). Uso:   sudo python3 captura_trafico.py PREFIJO 18080,19090,18443
Se detiene con SIGTERM y escribe un archivo PREFIJO.<puerto>.bin por puerto.
"""
import signal
import socket
import struct
import sys

prefijo = sys.argv[1]
puertos = {int(p) for p in sys.argv[2].split(",")}
try:
    s = socket.socket(socket.AF_PACKET, socket.SOCK_RAW, socket.ntohs(3))
    s.bind(("lo", 0))
except PermissionError:
    print("SIN_PERMISOS", flush=True)
    sys.exit(2)
s.settimeout(0.2)
parar = False


def detener(*_):
    global parar
    parar = True


signal.signal(signal.SIGTERM, detener)
signal.signal(signal.SIGINT, detener)
datos = {}
vistos = set()
print("LISTO", flush=True)
while not parar:
    try:
        paquete, info = s.recvfrom(65535)
    except socket.timeout:
        continue
    # En loopback cada paquete puede aparecer una vez por sentido; nos quedamos con una sola copia.
    if info[2] != 4 and info[2] != 0:
        continue
    if len(paquete) < 54 or paquete[12:14] != b"\x08\x00" or paquete[23] != 6:
        continue
    ihl = (paquete[14] & 0x0F) * 4
    tcp = 14 + ihl
    origen, destino = struct.unpack("!HH", paquete[tcp:tcp + 4])
    seq = struct.unpack("!I", paquete[tcp + 4:tcp + 8])[0]
    carga = paquete[tcp + ((paquete[tcp + 12] >> 4) * 4):]
    if not carga:
        continue
    clave = (origen, destino, seq, len(carga))
    if clave in vistos:
        continue
    vistos.add(clave)
    for p in (origen, destino):
        if p in puertos:
            datos.setdefault(p, bytearray()).extend(carga)
            break
for p, b in datos.items():
    with open(f"{prefijo}.{p}.bin", "wb") as f:
        f.write(b)
