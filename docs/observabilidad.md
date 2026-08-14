# Observabilidad y reconciliación

## Fuentes

ArgentDTL expone cinco fuentes complementarias:

1. Receipts por operación.
2. `EventLog` ordenado por epoch.
3. Ledger contable.
4. Snapshot JSON con invariantes y assessment.
5. Checkpoints SHA-256 encadenados.

Ninguna fuente aislada sustituye la reconciliación. Un receipt explica una transición; el snapshot y el
checkpoint prueban el estado agregado observado.

## Indicadores

| Indicador              | Cálculo                              |         Objetivo |
| ---------------------- | ------------------------------------ | ---------------: |
| Debt drift             | `sum(account.debt) - total_debt`     |                0 |
| Credit drift           | `sum(account.credit) - total_credit` |                0 |
| Reserve drift          | tramos vs agregados de cuenta        |                0 |
| Coverage               | `risk.coverage_bps`                  |       ≥ política |
| Shortfall              | `risk.shortfall`                     |                0 |
| Concentración          | `risk.debt_concentration_bps`        |       ≤ política |
| Settlements pendientes | fase no terminal                     |   0 fuera de SLA |
| Checkpoint freshness   | epoch actual - epoch raíz            | según frecuencia |

## Eventos prioritarios

- apertura y cierre de cuenta;
- depósito, lock, release y withdrawal;
- mint y burn de DTL;
- rechazo por límite;
- liquidación;
- redención;
- actualización de oracle;
- financiación de reserva.

Cada evento contiene `id`, `kind`, `epoch`, `subject` y un mapa de campos. Los consumers deben conservar
el orden original y deduplicar por `id`.

## Alertas

### P0

- deuda global distinta a deuda de cuentas;
- crédito global distinto a balances;
- shortfall positivo;
- tier `critical`;
- raíz de checkpoint inválida.

### P1

- tier `restricted`;
- cuenta activa bajo ratio;
- campos negativos;
- settlement no terminal fuera de ventana;
- gobierno ejecutado fuera de ETA o grace.

### P2

- tier `watch`;
- concentración sobre objetivo;
- reserva estresada menor que run de redenciones;
- checkpoint atrasado;
- aumento sostenido de rechazos por límite.

## Pipeline recomendado

```mermaid
flowchart LR
    CLI["CLI --compact"] --> Collector["Collector"]
    Collector --> Validate["Validación de schema"]
    Validate --> Store["Almacén append-only"]
    Store --> Metrics["Métricas"]
    Store --> Reconcile["Reconciliador"]
    Reconcile --> Alerts["Alertas"]
    Store --> Archive["Archivo de roots"]
```

El collector debe rechazar un `schema` desconocido, comprobar que los digests son hexadecimales y
almacenar los supuestos de riesgo junto al resultado.

## Ejemplo de consulta

```bash
./bin/argentdtl scenario risk-monitor --compact > snapshot.json
./bin/argentdtl risk risk-monitor --compact > risk.json
./bin/argentdtl checkpoint risk-monitor --compact > checkpoint.json
```

Comprobaciones mínimas:

```text
snapshot.protocol == "ArgentDTL"
snapshot.version  == "1.0.0"
snapshot.schema   == "argent.snapshot.v1"
risk.digest       tiene 64 caracteres hex
checkpoint.root   tiene 64 caracteres hex
```

## SLO sugeridos

- 100 % de operaciones con receipt persistido.
- 100 % de cambios de gobierno con checkpoint previo y posterior.
- Reconciliación de supply en cada lote y al cierre diario.
- Cero drift aceptado.
- Evaluación de estrés después de cambios de política o reserva.
- Preservación de roots de release y operación en dominios separados.

## Retención

Conserve como mínimo:

- snapshots de cierre;
- checkpoints y cadena de parents;
- parámetros de cada assessment;
- receipts de operaciones sensibles;
- propuestas y payload hashes de gobierno;
- versión y commit del binario emisor.

Los logs auxiliares pueden rotarse, pero la evidencia usada para una reconciliación no debe alterarse.
