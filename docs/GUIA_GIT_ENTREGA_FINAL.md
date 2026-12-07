# Guía paso a paso: subir la entrega final con commits de los tres

Todo se hace desde la terminal (o Codespaces) dentro de la carpeta del repositorio. Cada persona hace esto **con su propia cuenta de GitHub**.

## A. Quien sube primero (Cesar): el código nuevo

1. Actualiza tu copia: `git checkout main && git pull`
2. Crea una rama: `git checkout -b feat/entrega-final-poo`
3. Descomprime `entrega_final_repo.zip` sobre la carpeta del repositorio (reemplaza `app-go/`, `docs/` y los README). Borra a mano `app-go/scripts/demo.sh` si quedó.
4. Mira qué cambió: `git status`
5. Comprueba que todo funciona antes de subir: `cd app-go && go vet ./... && go test -race ./... && cd ..`
6. Commit 1, la parte tuya (integración y API): 
   `git add app-go/internal/authclient app-go/internal/httpapi app-go/cmd/server app-go/internal/protocol`
   `git commit -m "feat: integración con FastAPI y API HTTP con net/http"`
7. Commit 2, README y documentos: 
   `git add README.md app-go/README.md docs`
   `git commit -m "docs: README, declaración de IA y evidencias de pruebas"`
8. Sube la rama: `git push -u origin feat/entrega-final-poo`

## B. Ariel y Jorge: su parte con su cuenta

1. `git fetch && git checkout feat/entrega-final-poo && git pull`
2. Revisa el código de tu parte (tabla de `docs/REPARTO_RESPONSABILIDADES.md`) y corre `go test -race ./...` en tu computador. Si encuentras algo para cambiar, cámbialo: ese es tu aporte.
3. Si cambias archivos: `git add <esos archivos>` y `git commit -m "fix: <qué corregiste>"` (o `test:`, `docs:`).
4. `git pull --rebase` y luego `git push`.
5. Cada quien abre una revisión del pull request del compañero (pestaña *Pull requests* en GitHub, *Files changed*, *Review changes*).

## C. Entrega

1. Cuando los tres hayan revisado, en GitHub se hace *Merge pull request* hacia `main`.
2. Copien el enlace del repositorio al informe (sección 14) y suban el PDF en Canvas (*Web URL* con el enlace del repositorio o *Upload* con el PDF, según lo que pida el docente).

No escriban en el informe commits o tareas que no aparezcan en `git log`. Para ver cuántos commits tiene cada uno: `git shortlog -sne`.
