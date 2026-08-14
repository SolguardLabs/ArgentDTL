![ArgentDTL](./assets/banner.png)

# ArgentDTL

[![CI](https://github.com/SolguardLabs/ArgentDTL/actions/workflows/ci.yml/badge.svg)](https://github.com/SolguardLabs/ArgentDTL/actions/workflows/ci.yml)
[![Release integrity](https://github.com/SolguardLabs/ArgentDTL/actions/workflows/release-integrity.yml/badge.svg)](https://github.com/SolguardLabs/ArgentDTL/actions/workflows/release-integrity.yml)
[![Go](https://img.shields.io/badge/Go-1.26.6-00ADD8?logo=go)](./go.mod)
[![Version](https://img.shields.io/badge/version-1.0.0-E9DCC5)](https://github.com/SolguardLabs/ArgentDTL/releases/tag/v1.0.0)

ArgentDTL es un motor de crédito colateralizado que emite DTL contra reservas de USDC segregadas por
cuenta y tramo. El núcleo escrito en Go mantiene deuda, crédito circulante, colateral, liquidaciones,
redenciones y reservas operativas mediante contabilidad determinista. La CLI y el cliente TypeScript
ofrecen una interfaz estable para integración, reconciliación y automatización.

La versión `1.0.0` incorpora un diario de liquidación por fases, checkpoints encadenados, gobierno con
retardo, evaluación de solvencia bajo estrés y una salida JSON versionada.

## Principios de diseño

- **Contabilidad explícita:** deuda de cuenta, deuda global, crédito y reservas se exponen por separado.
- **Colateral por tramos:** cada depósito conserva identidad, estado, importes bloqueados y retirados.
- **Determinismo:** una misma secuencia produce el mismo snapshot y digest.
- **Gobierno diferido:** los cambios sensibles requieren rol, espera mínima y ventana de ejecución.
- **Reconciliación verificable:** cada checkpoint enlaza el estado actual con la raíz anterior.
- **Riesgo cuantificable:** la cobertura se calcula con haircuts, run de redenciones y slippage.
- **Distribución mínima:** el contenedor final contiene únicamente un binario estático sin privilegios.

## Arquitectura

```mermaid
flowchart LR
    Client["Cliente TypeScript"] --> CLI["CLI argentdtl"]
    CLI --> Engine["Engine"]

    Engine --> Accounts["AccountStore"]
    Engine --> Reserves["ReserveStore\ntramos USDC"]
    Engine --> Supply["SupplyLedger\ndeuda y DTL"]
    Engine --> Oracle["PriceOracle"]
    Engine --> Redemption["RedemptionBook"]

    Engine --> Journal["SettlementJournal"]
    Engine --> Risk["RiskAssessment"]
    Engine --> Checkpoints["CheckpointRegistry"]
    Engine --> Governance["GovernanceController"]

    Accounts --> Snapshot["Snapshot JSON v1"]
    Reserves --> Snapshot
    Supply --> Snapshot
    Journal --> Snapshot
    Risk --> Snapshot
    Checkpoints --> Snapshot
    Governance --> Snapshot
```

El motor separa el plano económico del plano de control. Las operaciones de crédito actualizan cuentas,
reservas y supply; el diario registra sus fases. El plano de control aporta roles, operaciones diferidas,
evaluaciones de riesgo y compromisos criptográficos sin alterar la API económica.

## Ciclo económico

```mermaid
sequenceDiagram
    participant U as Cuenta
    participant E as Engine
    participant R as ReserveStore
    participant S as SupplyLedger
    participant J as SettlementJournal

    U->>E: depositar USDC
    E->>R: crear tramo libre
    U->>E: solicitar mint DTL
    E->>R: bloquear colateral requerido
    E->>S: registrar deuda y crédito
    E-->>U: receipt + health ratio

    U->>E: solicitar burn
    E->>J: planificar liquidación
    E->>S: reservar reducción de deuda
    E->>R: liberar tramos
    E->>S: retirar crédito circulante
    E->>J: confirmar liquidación
    E-->>U: receipt + colateral liberado
```

Para una deuda `D` y ratio mínimo `M` expresado en puntos básicos:

```text
requiredCollateral(D) = ceil(D × M / 10,000)
healthBps(C, D)        = floor(C × 10,000 / D)
mintCapacity(C)        = floor(C × 10,000 / M)
```

Con la política por defecto, `M = 15,000`. Emitir `1,000 DTL` exige `1,500 USDC` bloqueados. Las
comisiones de mint se acumulan en la reserva del protocolo y el crédito neto se refleja de forma
independiente de la deuda nominal.

## Modelo de estrés

El motor de riesgo calcula activos y obligaciones económicas tras aplicar supuestos adversos:

```text
stressedCollateral = lockedCollateral × (1 - collateralHaircut)
stressedReserve    = liquidReserve × (1 - reserveHaircut)
liquidationLoss    = accountDebt × liquidationSlippage
economicAssets     = max(0, stressedCollateral + stressedReserve - liquidationLoss)
economicLiability  = max(accountDebt, outstandingCredit) + operatingBuffer
coverageBps        = economicAssets × 10,000 / economicLiability
```

La clasificación resultante es `core`, `watch`, `restricted` o `critical`. El score también incorpora
concentración de deuda, demanda de redención y reconciliación entre deuda global y cuentas.

```mermaid
flowchart TD
    Inputs["Colateral + reserva + deuda + DTL"] --> Haircuts["Haircuts y slippage"]
    Haircuts --> Coverage["Cobertura estresada"]
    Inputs --> Concentration["Concentración y run de redenciones"]
    Coverage --> Tier{"Clasificación"}
    Concentration --> Tier
    Tier --> Core["core"]
    Tier --> Watch["watch"]
    Tier --> Restricted["restricted"]
    Tier --> Critical["critical"]
```

El detalle matemático y varios escenarios numéricos están en
[docs/modelo-economico.md](./docs/modelo-economico.md).

## Gobierno y seguridad operativa

| Rol             | Responsabilidad                                              |
| --------------- | ------------------------------------------------------------ |
| `administrator` | Gestionar miembros y preservar la continuidad administrativa |
| `governor`      | Programar cambios de configuración                           |
| `risk_council`  | Proponer ajustes de parámetros de riesgo                     |
| `guardian`      | Cancelar operaciones pendientes ante una contingencia        |
| `operator`      | Ejecutar tareas operativas autorizadas                       |
| `keeper`        | Capturar reconciliaciones y automatizar controles            |
| `executor`      | Ejecutar operaciones una vez cumplido el retardo             |

La configuración por defecto aplica un retardo de 24 horas y una ventana de ejecución de 48 horas. Una
operación puede depender de otra mediante `predecessor`, lo que permite cambios ordenados y revisables.

Consulte [SECURITY.md](./SECURITY.md) y [docs/gobernanza.md](./docs/gobernanza.md) antes de integrar el
motor en un entorno compartido.

## Estructura del repositorio

```text
.
├── client/                 Cliente TypeScript tipado
├── cmd/argentdtl/          CLI y contrato de comandos
├── docs/                   Arquitectura, economía y operación
├── scripts/                Build, pruebas y CI local
├── src/                    Núcleo económico y plano de control
├── tests/node/             Pruebas de integración por contrato JSON
├── Dockerfile              Imagen mínima multi-stage
├── Makefile                Atajos reproducibles
└── package.json            Tooling Node y versión de distribución
```

## Requisitos

- Go `1.26.6`.
- Node.js `24` o superior.
- npm compatible con el lockfile v3.
- Docker o un runtime OCI, solo para construir la imagen.

## Inicio rápido

```bash
npm ci
npm run build
./bin/argentdtl --version
./bin/argentdtl --list
./bin/argentdtl scenario risk-monitor
```

En Windows, el binario generado es `bin/argentdtl.exe`.

### Ejecutar la validación completa

```bash
npm run ci
```

La compuerta incluye:

- formato Go y Prettier;
- `go vet`;
- pruebas Go con detector de carreras y cobertura;
- pruebas de integración TypeScript;
- build reproducible de la CLI;
- control de tamaño del núcleo.

## CLI

```text
argentdtl --version
argentdtl --list
argentdtl scenario <name> [--compact]
argentdtl audit <name> [--compact]
argentdtl risk <name> [--compact]
argentdtl checkpoint <name> [--compact]
```

Ejemplo de evaluación económica:

```bash
./bin/argentdtl risk risk-monitor --compact
```

Salida abreviada:

```json
{
  "coverage_bps": 27329,
  "shortfall": 0,
  "debt_concentration_bps": 3333,
  "risk_score": 178,
  "tier": "core"
}
```

## Cliente TypeScript

```ts
import { ArgentClient } from "./client/argent.ts";

const client = new ArgentClient("./bin/argentdtl");
const state = client.scenario("risk-monitor");

console.log(state.version);
console.log(state.risk.tier);
console.log(state.checkpoints.at(-1)?.root);
```

La API completa, los tipos y el manejo de errores se documentan en
[docs/cliente.md](./docs/cliente.md).

## Contenedor

```bash
docker build -t argentdtl:1.0.0 .
docker run --rm argentdtl:1.0.0 --version
docker run --rm argentdtl:1.0.0 scenario risk-monitor --compact
```

La imagen final usa un usuario sin privilegios y no incluye compilador, shell ni dependencias de Node.
El proceso no requiere puertos ni almacenamiento persistente para los escenarios deterministas.

## Documentación

- [Arquitectura](./docs/arquitectura.md)
- [Modelo económico](./docs/modelo-economico.md)
- [Gobernanza](./docs/gobernanza.md)
- [Operación](./docs/operacion.md)
- [Observabilidad](./docs/observabilidad.md)
- [Despliegue](./docs/despliegue.md)
- [Cliente TypeScript](./docs/cliente.md)

## Publicación

Una publicación `Production 1.0.0` requiere que `main`, la rama `production` y el objeto pelado del tag
anotado `v1.0.0` resuelvan al mismo commit. El workflow `Release integrity` comprueba referencias,
versión, frontera del repositorio y la suite completa antes de aceptar el artefacto.

## Licencia

Consulte [LICENSE](./LICENSE).
