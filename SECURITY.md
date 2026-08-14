# Política de seguridad

## Versiones mantenidas

| Versión   | Estado            |
| --------- | ----------------- |
| `1.0.x`   | Mantenida         |
| `< 1.0.0` | Sin mantenimiento |

La rama `production` identifica el commit aprobado para operación. Los tags de versión son anotados y
su integridad se valida automáticamente frente a esa rama.

## Modelo de confianza

ArgentDTL separa cuatro dominios:

1. Estado económico: cuentas, deuda, DTL y reservas.
2. Liquidación: diario de fases para cada operación de burn.
3. Control: roles, retardo, cancelación y dependencias.
4. Evidencia: snapshots, invariantes y checkpoints encadenados.

La separación facilita detectar divergencias, pero no sustituye la revisión de una transición completa.
Las integraciones deben tratar cada receipt como evidencia de estado y verificar su resultado terminal.

## Invariantes de alta prioridad

- La deuda global debe reconciliar con la suma de deuda por cuenta.
- El DTL circulante debe reconciliar con los balances de cuenta.
- El colateral bloqueado de las reservas no puede exceder el agregado de cuentas.
- Ningún campo económico puede ser negativo.
- Una cuenta activa con deuda debe respetar el ratio mínimo.
- La supply no puede superar `MaxSupply`.
- Una operación de gobierno solo puede ejecutarse dentro de su ventana.
- Cada checkpoint debe enlazar la raíz anterior y comprometer el estado corriente.
- Una operación terminal no puede volver a una fase intermedia.

## Superficie de seguridad

### Motor económico

- `Engine.Mint`
- `Engine.BurnCreditForCollateral`
- `Engine.Liquidate`
- `Engine.Redeem`
- depósitos, retiros y bloqueos de colateral

### Plano de control

- asignación y revocación de roles;
- programación, ejecución y cancelación diferida;
- parámetros de collateral ratio, supply y reservas;
- actualización de precios;
- captura y reconciliación de checkpoints.

### Distribución

- lockfile npm;
- toolchain Go fijada;
- imagen OCI multi-stage;
- workflows de CI e integridad del release;
- tag anotado y rama `production`.

## Configuración recomendada

- Mantener `administrator`, `guardian` y `executor` en identidades separadas.
- Usar al menos dos revisores para cambios de ratio, supply o reservas.
- No reducir el retardo durante una contingencia activa.
- Capturar un checkpoint antes y después de cada cambio de política.
- Bloquear nuevas operaciones si `risk.tier` es `restricted` o `critical`.
- Alertar ante cualquier divergencia de deuda o crédito, aunque sea de una unidad.
- Conservar los digests de release y checkpoints en un sistema independiente.

## Respuesta a incidentes

1. Detener automatizaciones de mint, burn y redención.
2. Preservar el último snapshot, checkpoint y log de eventos.
3. Comparar deuda global, deuda por cuenta, DTL y reservas.
4. Clasificar el estado con el modelo de estrés más conservador aprobado.
5. Cancelar operaciones de gobierno pendientes si amplían exposición.
6. Preparar una corrección reproducible con pruebas de regresión.
7. Reanudar por fases y capturar una nueva raíz en cada compuerta.

El runbook detallado está en [docs/operacion.md](./docs/operacion.md).

## Divulgación coordinada

Utilice **Security → New draft security advisory** en GitHub para abrir un canal privado. Incluya:

- versión y commit exactos;
- precondiciones y permisos requeridos;
- secuencia mínima reproducible;
- transición económica observada;
- activos, obligaciones e invariantes afectados;
- propuesta de prueba de regresión;
- cualquier condición temporal relevante.

No abra un issue público con detalles que permitan reproducir un impacto económico antes de recibir
confirmación del equipo mantenedor.

## Tratamiento de secretos y datos

- No incluya claves, tokens ni credenciales en snapshots o receipts.
- No use variables de entorno compartidas para roles administrativos.
- No publique dumps de cuentas sin aplicar minimización y controles de acceso.
- Rote cualquier credencial que haya aparecido en logs o historiales de comandos.

## Dependencias

El núcleo Go usa exclusivamente la biblioteca estándar. Node se emplea para el cliente y las pruebas de
contrato. Cada release debe ejecutarse con `npm ci`, `go vet`, detector de carreras y la validación de
integridad remota.
