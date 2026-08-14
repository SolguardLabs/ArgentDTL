# Gobernanza

## Objetivo

El plano de gobierno separa propuesta, espera, ejecución y cancelación. No ejecuta lógica económica por
sí mismo: produce una operación verificable que un adaptador autorizado aplica al componente objetivo.

## Roles

| Rol             | Capacidades                                           |
| --------------- | ----------------------------------------------------- |
| `administrator` | Otorgar y revocar roles                               |
| `governor`      | Programar y cancelar operaciones                      |
| `risk_council`  | Programar cambios de riesgo                           |
| `guardian`      | Cancelar una operación pendiente                      |
| `operator`      | Ejecutar procedimientos operativos fuera del timelock |
| `keeper`        | Automatizar checkpoints y comprobaciones              |
| `executor`      | Marcar una operación lista como ejecutada             |

El último administrador no puede revocarse. Se recomienda separar identidades y utilizar políticas de
aprobación externas para `administrator`, `guardian` y `executor`.

## Ciclo de una operación

```mermaid
stateDiagram-v2
    [*] --> scheduled: schedule
    scheduled --> executed: eta ≤ now ≤ expiresAt
    scheduled --> cancelled: guardian o governor
    scheduled --> expired: now > expiresAt
    executed --> [*]
    cancelled --> [*]
    expired --> [*]
```

Con los valores por defecto:

```text
minimumDelay = 86,400 epochs
gracePeriod  = 172,800 epochs
expiresAt    = eta + gracePeriod
```

## Identidad de payload

`GovernanceCall` incluye:

- componente `target`;
- nombre estable de `method`;
- SHA-256 de los argumentos serializados;
- descripción legible;
- operación predecesora opcional.

El payload completo debe conservarse en el sistema de propuestas. ArgentDTL almacena el digest para que
la ejecución pueda compararlo con el artefacto aprobado.

## Dependencias

Una migración puede dividirse en varias operaciones:

```mermaid
flowchart LR
    A["1. Pausar nueva exposición"] --> B["2. Actualizar política"]
    B --> C["3. Capturar checkpoint"]
    C --> D["4. Reanudar"]
```

Cada paso declara el anterior como `predecessor`. El executor no puede saltarse el orden.

## Procedimiento recomendado

1. Serializar parámetros de forma canónica.
2. Calcular el SHA-256 y adjuntarlo a la revisión.
3. Capturar un checkpoint previo.
4. Programar con una ETA que cumpla el retardo.
5. Revisar efectos sobre supply, ratios, redenciones y reservas.
6. Cancelar si cambia alguna precondición material.
7. Ejecutar dentro de la ventana.
8. Aplicar el payload exacto mediante el adaptador.
9. Ejecutar `Engine.Validate`, stress assessment y reconciliación.
10. Capturar un checkpoint posterior.

## Matriz de cambios

| Cambio             | Proponente    | Revisión mínima         | Compuerta posterior            |
| ------------------ | ------------- | ----------------------- | ------------------------------ |
| Ratio de colateral | Risk council  | Economía + seguridad    | Assessment y health de cuentas |
| Max supply         | Governor      | Economía + operaciones  | Supply y concentración         |
| Reserva mínima     | Risk council  | Tesorería + operaciones | Run de redenciones             |
| Fees               | Governor      | Producto + economía     | DTL neto y reserva             |
| Pausa              | Guardian      | Incidente activo        | Snapshot y checklist           |
| Roles              | Administrator | Seguridad               | Enumeración de miembros        |

## Cancelación de emergencia

El guardian debe cancelar, no ejecutar, una operación cuando:

- el digest aprobado no coincide con el artefacto;
- el estado económico cambió materialmente durante el retardo;
- el assessment pasó a `restricted` o `critical`;
- el predecessor fue cancelado o expiró;
- existe una investigación de reconciliación abierta.

La cancelación es terminal. Para reintentar se debe crear una operación nueva con un identificador y ETA
nuevos.
