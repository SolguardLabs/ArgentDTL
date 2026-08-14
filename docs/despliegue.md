# Despliegue

## Artefactos

La distribución produce:

- binario `argentdtl` o `argentdtl.exe`;
- imagen OCI mínima;
- cliente TypeScript;
- snapshot JSON `argent.snapshot.v1`;
- tag anotado y GitHub Release.

## Toolchain fijada

| Componente     | Versión                               |
| -------------- | ------------------------------------- |
| Go             | `1.26.6`                              |
| Node.js        | `24`                                  |
| Protocolo      | `1.0.0`                               |
| Imagen runtime | distroless Debian 12, usuario nonroot |

Instale dependencias Node de forma reproducible:

```bash
npm ci
```

## Build nativo

```bash
go version
node --version
npm run build
./bin/argentdtl --version
```

Build manual endurecido:

```bash
CGO_ENABLED=0 go build \
  -trimpath \
  -ldflags="-s -w" \
  -o bin/argentdtl \
  ./cmd/argentdtl
```

`CGO_ENABLED=0` elimina dependencias dinámicas del binario Linux. `-trimpath` evita rutas locales en la
información de build.

## Validación previa

```bash
npm run ci
```

No publique si falla alguna de estas compuertas:

- formato;
- vet;
- detector de carreras;
- pruebas Go o TypeScript;
- control de tamaño;
- versión de CLI o package;
- reconciliación del escenario `risk-monitor`.

## Imagen OCI

```bash
docker build --pull -t argentdtl:1.0.0 .
docker inspect argentdtl:1.0.0
docker run --rm argentdtl:1.0.0 --version
```

```mermaid
flowchart LR
    Source["Go source"] --> Builder["golang:1.26.6-alpine"]
    Builder --> Static["Binario estático"]
    Static --> Runtime["distroless nonroot"]
    Runtime --> Verify["--version + scenario"]
```

La imagen final no necesita puerto. El caller puede montar un directorio de salida si desea conservar el
JSON:

```bash
docker run --rm argentdtl:1.0.0 scenario risk-monitor --compact > snapshot.json
```

## Promoción

1. Fusionar el PR aprobado en `main`.
2. Esperar CI verde sobre el commit de merge.
3. Crear o actualizar `production` al mismo SHA.
4. Esperar CI verde de `production`.
5. Crear tag anotado `v1.0.0` sobre ese SHA.
6. Esperar CI e integridad de release.
7. Publicar GitHub Release `Production 1.0.0`.
8. Verificar referencias remotas de forma independiente.

```text
main SHA == production SHA == peeled(v1.0.0) SHA
```

Un tag anotado tiene un objeto propio. Por eso la comparación utiliza su referencia pelada `^{}` y no el
SHA del objeto tag.

## Rollback

No mueva un tag publicado. Ante una regresión:

1. detener promoción;
2. mantener evidencia del release;
3. fijar `production` al último commit aprobado mediante PR o procedimiento autorizado;
4. ejecutar CI en esa rama;
5. publicar una nueva versión correctiva;
6. documentar el commit reemplazado y la razón.

## Verificación del binario

Conserve SHA-256 del artefacto junto con:

- commit de origen;
- versión de Go;
- sistema operativo y arquitectura;
- salida de la suite;
- root del primer checkpoint operativo.

La identidad del contenedor debe fijarse por digest en el entorno que lo consuma, aunque la etiqueta
humana sea `argentdtl:1.0.0`.
