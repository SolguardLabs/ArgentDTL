# Operación

## Estados operativos

| Modo         | Entrada                              | Acciones permitidas                          |
| ------------ | ------------------------------------ | -------------------------------------------- |
| Normal       | Tier `core`, reconciliación correcta | Todos los flujos aprobados                   |
| Vigilancia   | Tier `watch`                         | Mantener cierres, limitar nueva exposición   |
| Restringido  | Tier `restricted`                    | Bloquear mint, permitir reducción controlada |
| Contingencia | Tier `critical` o divergencia        | Detener flujos y preservar evidencia         |

La transición de modo debe basarse en datos del mismo epoch y quedar acompañada por un checkpoint.

## Compuerta previa a apertura

1. Confirmar binario y versión: `argentdtl --version`.
2. Verificar que el commit coincide con la rama `production` aprobada.
3. Ejecutar `npm run ci` en el artefacto fuente.
4. Confirmar que no existen operaciones de gobierno expiradas sin revisar.
5. Capturar un snapshot y comprobar invariantes.
6. Ejecutar el stress assessment aprobado.
7. Comparar la raíz con el último checkpoint conservado.

## Rutina de reconciliación

```mermaid
flowchart TD
    Snapshot["Capturar snapshot"] --> Debt["Sumar deuda por cuenta"]
    Debt --> Global["Comparar TotalDebt"]
    Global --> Credit["Sumar DTL por cuenta"]
    Credit --> Supply["Comparar TotalCredit"]
    Supply --> Reserve["Comparar tramos y agregados"]
    Reserve --> Ledger["Validar ledger"]
    Ledger --> Risk["Ejecutar stress assessment"]
    Risk --> Root["Capturar checkpoint"]
```

La reconciliación debe tratar una diferencia de una unidad como señal, no como tolerancia. Los redondeos
están definidos en las funciones económicas y no justifican drift entre vistas del mismo agregado.

## Procedimiento de mint

Antes de aceptar una solicitud:

- cuenta activa;
- protocolo no pausado;
- importe positivo y bajo límite de cuenta;
- supply posterior bajo `MaxSupply`;
- colateral libre suficiente;
- ratio posterior igual o superior al mínimo.

Después:

- receipt con deuda, crédito, fee y health;
- ledger con movimientos de collateral, locked, debt, credit y fees;
- evento `credit_minted`;
- agregados reconciliados.

## Procedimiento de burn

El consumidor debe registrar `SettlementID`, `Status`, `Released`, `Withdrawn` y los valores antes y
después. Solo `committed` constituye cierre operativo. Un resultado no terminal requiere investigación y
no debe reintentarse con la misma intención sin comparar el estado actual.

## Liquidaciones

1. Capturar health y quote utilizado.
2. Confirmar que la cuenta está bajo el umbral de liquidación.
3. Limitar repay por deuda, colateral y máximo del liquidador.
4. Registrar penalización y superávit.
5. Verificar estado final de la cuenta.
6. Reconciliar deuda, reservas y supply.

## Redenciones

Antes de una redención:

- redenciones habilitadas;
- DTL suficiente en la cuenta;
- reserva líquida por encima del floor posterior;
- utilización bajo el límite;
- fee y payout calculados con el redondeo aprobado.

Las ventanas de run deben vigilar `redemptionDemand` frente a `stressedReserve`.

## Runbook de contingencia

### Activación

Active el modo de contingencia cuando ocurra cualquiera:

- deuda o crédito no reconcilian;
- checkpoint actual no coincide;
- shortfall económico positivo;
- tier `critical`;
- operación de gobierno ejecutada con digest inesperado;
- campos económicos negativos o cuenta activa bajo ratio.

### Contención

1. Detener workers de mint, burn y redención.
2. Cancelar operaciones de gobierno que amplíen exposición.
3. No sobrescribir snapshots, logs ni receipts.
4. Registrar commit, versión, epoch y raíz.
5. Separar el análisis de la recuperación.

### Diagnóstico

Construya una tabla por cuenta con deuda, crédito, free, locked y health. Compare después supply, tramos,
ledger y settlements. Identifique la primera transición cuyo estado previo coincide y posterior difiere.

### Recuperación

1. Preparar una corrección y prueba de regresión.
2. Ejecutar toda la suite y un escenario económico equivalente.
3. Programar cualquier migración mediante timelock.
4. Reconciliar antes de reanudar.
5. Abrir primero cierres y liquidaciones.
6. Abrir nueva exposición solo con tier aceptable.
7. Capturar checkpoints en cada fase.

## Cierre diario

- snapshot final conservado;
- checkpoint verificado;
- cero settlements no terminales fuera de SLA;
- operaciones de gobierno inventariadas;
- supply y cuentas reconciliadas;
- assessment almacenado con sus supuestos;
- eventos de alta prioridad revisados.
