# ArgentDTL

![banner](./assets/banner.png)

ArgentDTL es un laboratorio CTF escrito en Go que modela un protocolo local de
emision de creditos DTL respaldados por reservas bloqueadas. La suite publica en
TypeScript cubre flujos de mint, burn, reservas, limites, liquidacion y
redencion a traves de una CLI determinista.

El proyecto no requiere servicios externos ni contratos desplegados. Todo el
estado vive en memoria y los escenarios exportan snapshots JSON para facilitar
auditoria, fuzzing y tests diferenciales.

## Componentes

- `src/engine.go`: API de alto nivel para cuentas, mint, burn y reservas.
- `src/reserve.go`: tramos de colateral bloqueado y liberaciones.
- `src/supply.go`: deuda global, emision y quema de credito DTL.
- `src/liquidation.go`: subasta y cierre de posiciones bajo umbral.
- `src/redemption.go`: redenciones contra el buffer de reservas del protocolo.
- `src/scenario.go`: escenarios publicos que usan los tests TypeScript.
- `cmd/argentdtl`: CLI de build y ejecucion local.

## Requisitos

- Go 1.22 o superior.
- Node 24 o superior para ejecutar los tests TypeScript.

## Uso

```bash
npm test
go test ./...
go run ./cmd/argentdtl --list
go run ./cmd/argentdtl scenario mint-burn
```

## Scripts

```bash
npm run build
npm run test
npm run ci
npm run loc
```

`npm run loc` comprueba que `src/` se mantiene en la banda esperada del lab.

## Estado del lab

ArgentDTL esta disenado como un CTF de contabilidad critica. Los tests publicos
validan operaciones correctas y propiedades de solvencia aparentes, pero no
pretenden cubrir todos los caminos de error ni garantizar atomicidad interna.

