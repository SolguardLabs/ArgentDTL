# Arquitectura de ArgentDTL

## Alcance

ArgentDTL implementa un motor determinista de crédito DTL respaldado por USDC. El proceso se puede
ejecutar como CLI, integrar como paquete Go o controlar desde el cliente TypeScript. El estado se
mantiene en memoria y se exporta como un contrato JSON versionado, apropiado para workers, pipelines de
reconciliación y pruebas diferenciales.

## Capas

```mermaid
flowchart TB
    subgraph Interfaces["Interfaces"]
        CLI["cmd/argentdtl"]
        TS["client/argent.ts"]
    end

    subgraph Domain["Dominio económico"]
        Engine["Engine"]
        Accounts["AccountStore"]
        Reserves["ReserveStore"]
        Supply["SupplyLedger"]
        Oracle["PriceOracle"]
        Liquidation["Liquidation"]
        Redemption["RedemptionBook"]
    end

    subgraph Control["Control y evidencia"]
        Journal["SettlementJournal"]
        Risk["RiskAssessment"]
        Gov["GovernanceController"]
        CP["CheckpointRegistry"]
        Events["EventLog"]
        Ledger["Ledger"]
    end

    TS --> CLI --> Engine
    Engine --> Accounts
    Engine --> Reserves
    Engine --> Supply
    Engine --> Oracle
    Engine --> Liquidation
    Engine --> Redemption
    Engine --> Journal
    Engine --> Risk
    Engine --> Gov
    Engine --> CP
    Engine --> Events
    Engine --> Ledger
```

## Modelo de cuenta

Una cuenta conserva cuatro magnitudes económicas:

| Campo              | Significado                  |
| ------------------ | ---------------------------- |
| `CreditBalance`    | DTL disponible en la cuenta  |
| `Debt`             | Obligación nominal pendiente |
| `CollateralFree`   | USDC depositado y retirable  |
| `CollateralLocked` | USDC asignado como respaldo  |

El estado puede ser `active`, `frozen`, `liquidating` o `closed`. Las transiciones de colateral se
replican en `CollateralReserve`, cuyos tramos conservan procedencia, etiqueta y acumulados de release y
withdrawal.

## Tramos de reserva

```mermaid
stateDiagram-v2
    [*] --> open: depósito
    open --> locked: lock
    locked --> open: release completo
    locked --> locked: release parcial
    open --> exhausted: withdrawal completo
    locked --> frozen: guardian
    open --> frozen: guardian
```

El orden de recorrido de tramos es estable. Las métricas `Deposited`, `Free`, `Locked` y `Withdrawn`
permiten verificar:

```text
Free + Locked + Withdrawn = Deposited
```

`Released` es un acumulado operativo y no forma parte de esa igualdad porque una unidad liberada pasa de
`Locked` a `Free`.

## Supply y doble representación

`SupplyLedger` conserva dos vistas intencionadamente distintas:

- `TotalDebt`: deuda nominal agregada.
- `TotalCredit`: DTL circulante en wallets.

Las comisiones explican que ambas cifras no sean necesariamente iguales. La reconciliación compara cada
una con su agregado de cuentas, no entre sí.

```mermaid
flowchart LR
    Mint["Mint nominal"] --> Debt["TotalDebt"]
    Mint --> Fee["MintFee"]
    Mint --> Wallet["CreditBalance"]
    Wallet --> Credit["TotalCredit"]
    Fee --> Reserve["ProtocolReserve"]
```

## Diario de liquidación

Cada burn aceptado recibe un `SettlementID` y avanza por las fases:

```text
planned → debt_reserved → reserve_moved → account_posted → supply_posted → committed
```

Una operación no completada termina en `rejected`. El diario es append-only desde el punto de vista de
transiciones y devuelve copias defensivas para impedir que un consumidor modifique la evidencia interna.

## Checkpoints

Un checkpoint compromete:

- versión y epoch;
- política;
- cuentas y reservas ordenadas;
- supply y ledger;
- precios y redenciones;
- diario de liquidación.

```text
root[n] = SHA-256(sequence[n], epoch[n], parentRoot[n], stateDigest[n], subdigests[n])
parentRoot[n] = root[n-1]
```

`VerifyCurrent` recalcula el digest operativo y exige que coincida con el checkpoint más reciente.

## Contrato JSON

Todo snapshot declara:

```json
{
  "protocol": "ArgentDTL",
  "version": "1.0.0",
  "schema": "argent.snapshot.v1"
}
```

Los consumidores deben rechazar schemas desconocidos y no inferir campos ausentes. Los arrays se emiten
en orden determinista para que `state_digest` sea estable.

## Fronteras de responsabilidad

- `Engine` coordina; no debe duplicar cálculos de política.
- `RiskPolicy` define límites y redondeos.
- `ReserveStore` es autoridad sobre tramos.
- `AccountStore` es autoridad sobre agregados por cuenta.
- `SupplyLedger` es autoridad sobre magnitudes globales.
- `GovernanceController` controla cambios diferidos, no lógica económica.
- `CheckpointRegistry` aporta evidencia, no corrige estado.

Esta separación permite probar cada dominio y reconciliar sus interacciones sin acoplar la interfaz a una
base de datos o transporte específico.
