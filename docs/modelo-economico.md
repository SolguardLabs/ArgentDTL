# Modelo económico

## Unidades

ArgentDTL trabaja con enteros. En la configuración de referencia, una unidad de USDC y una unidad de DTL
representan la misma unidad contable. Los ratios y comisiones se expresan en puntos básicos (`10,000 =
100 %`).

## Emisión

Para deuda posterior `D'` y ratio mínimo `M`:

```text
requiredCollateral = ceil(D' × M / 10,000)
lockNeeded          = max(0, requiredCollateral - collateralLocked)
mintFee             = ceil(mintUnits × mintFeeBps / 10,000)
accountCredit       = mintUnits - mintFee
```

Ejemplo con `M = 15,000`, fee de `10 bps` y mint de `1,000`:

| Concepto            | Resultado |
| ------------------- | --------: |
| Colateral requerido |     1,500 |
| Deuda creada        |     1,000 |
| Comisión            |         1 |
| DTL recibido        |       999 |

El redondeo de collateral y fees es hacia arriba. Así se evita que importes pequeños eludan el margen o
que una comisión positiva se redondee a cero.

## Salud de cuenta

```text
healthBps = floor(collateralLocked × 10,000 / debt)
```

Una cuenta sin deuda se considera sana. Con deuda:

- `healthBps >= 15,000`: cumple el ratio mínimo por defecto.
- `healthBps < 12,500`: es liquidable con la política por defecto.
- entre ambos umbrales existe una zona de recuperación sin nueva emisión.

```mermaid
flowchart LR
    A["health < 12,500"] --> L["Liquidable"]
    B["12,500 ≤ health < 15,000"] --> R["Recuperación"]
    C["health ≥ 15,000"] --> H["Operativa"]
```

## Burn y liberación

El burn reduce una obligación nominal y retira DTL circulante. La liberación por defecto asociada a una
quema `B` es:

```text
releaseForBurn(B) = ceil(B × minCollateralRatioBps / 10,000)
```

El caller puede solicitar otro importe dentro del límite `MaxReleasePerBurn`; la política comprueba la
salud resultante y el receipt informa deuda, crédito, release, withdrawal y estado terminal.

## Liquidación

Una liquidación consume deuda de una cuenta bajo el umbral y separa:

- deuda repagada;
- colateral capturado;
- penalización;
- superávit que pasa a la reserva del protocolo.

Para deuda `R` y penalización `P`:

```text
penalty = ceil(R × P / 10,000)
```

La liquidación debe limitarse por deuda, colateral disponible y `MaxRepay` del liquidador.

## Redención

La redención quema DTL contra la reserva líquida:

```text
redemptionFee = ceil(units × redemptionFeeBps / 10,000)
payout        = units - redemptionFee
```

El buffer operativo preserva `ReserveFloor` y limita el uso por `MaxReserveUtilization`.

## Stress engine

El stress engine no modifica el estado. Proyecta una liquidación agregada con siete parámetros:

| Parámetro               | Valor por defecto |
| ----------------------- | ----------------: |
| Haircut de colateral    |         1,200 bps |
| Haircut de reserva      |           500 bps |
| Run de redenciones      |         3,500 bps |
| Slippage de liquidación |           800 bps |
| Buffer operativo        |      100 unidades |
| Cobertura mínima        |        12,000 bps |
| Concentración máxima    |         4,000 bps |

### Balance estresado

```text
SC = lockedCollateral × (10,000 - collateralHaircutBps) / 10,000
SR = liquidReserve × (10,000 - reserveHaircutBps) / 10,000
LL = accountDebt × liquidationSlippageBps / 10,000
EA = max(0, SC + SR - LL)
EL = max(accountDebt, outstandingCredit) + operatingBuffer
coverageBps = EA × 10,000 / EL
shortfall   = max(0, EL - EA)
```

Se usa el máximo entre deuda y DTL para no contar dos veces la misma obligación económica.

### Ejemplo diversificado

Tres cuentas tienen `1,000` de deuda y `1,500` de colateral bloqueado cada una. La reserva contiene
`5,003` tras fees.

| Magnitud                |  Resultado |
| ----------------------- | ---------: |
| Colateral estresado     |      3,960 |
| Reserva estresada       |      4,752 |
| Pérdida de liquidación  |        240 |
| Activos económicos      |      8,472 |
| Obligaciones económicas |      3,100 |
| Cobertura               | 27,329 bps |
| Concentración máxima    |  3,333 bps |
| Tier                    |     `core` |

## Clasificación

```mermaid
flowchart TD
    Start["Assessment"] --> Reconcile{"¿Deuda reconciliada?"}
    Reconcile -- No --> Critical["critical"]
    Reconcile -- Sí --> Shortfall{"¿Shortfall > 0?"}
    Shortfall -- Sí --> Critical
    Shortfall -- No --> Coverage{"¿Cobertura < mínimo?"}
    Coverage -- Sí --> Restricted["restricted"]
    Coverage -- No --> WatchGate{"¿Score, run o concentración altos?"}
    WatchGate -- Sí --> Watch["watch"]
    WatchGate -- No --> Core["core"]
```

## Uso operativo

- `core`: operación normal con checkpoints regulares.
- `watch`: reducir límites incrementales y revisar concentración.
- `restricted`: detener nueva exposición y priorizar recuperación.
- `critical`: detener flujos económicos y ejecutar el runbook de incidentes.

Los thresholds deben modificarse mediante gobierno diferido y acompañarse de un checkpoint anterior y
posterior.
