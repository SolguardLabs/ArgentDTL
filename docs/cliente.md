# Cliente TypeScript

## Propósito

`client/argent.ts` proporciona un wrapper tipado sobre la CLI. No interpreta reglas económicas: valida
el contrato de proceso, convierte JSON y expone errores con exit code y stderr.

## Construcción

```bash
npm ci
npm run build
```

```ts
import { ArgentClient } from "../client/argent.ts";

const client = new ArgentClient("../bin/argentdtl");
console.log(client.version());
console.log(client.scenarios());
```

## Escenarios

```ts
const state = client.scenario("mint-burn");

if (state.protocol !== "ArgentDTL") {
  throw new Error("unexpected protocol");
}
if (state.schema !== "argent.snapshot.v1") {
  throw new Error("unsupported schema");
}
```

El consumer debe fijar las versiones aceptadas y rechazar silenciosamente ninguna incompatibilidad.

## Riesgo

```ts
const risk = client.risk("risk-monitor");

switch (risk.tier) {
  case "core":
    break;
  case "watch":
    console.warn("review exposure");
    break;
  case "restricted":
  case "critical":
    throw new Error(`operation blocked: ${risk.tier}`);
}
```

El digest identifica assessment, epoch y supuestos. No compare solo `tier`: conserve también cobertura,
shortfall, concentración y parámetros.

## Checkpoints

```ts
const checkpoint = client.checkpoint("risk-monitor");

if (!/^[0-9a-f]{64}$/.test(checkpoint.root)) {
  throw new Error("invalid checkpoint root");
}
```

Para una secuencia de roots:

```ts
function isLinked(previous: ArgentCheckpoint, current: ArgentCheckpoint): boolean {
  return current.sequence === previous.sequence + 1 && current.parent_root === previous.root;
}
```

## Errores

```ts
import { ArgentClientError } from "../client/argent.ts";

try {
  client.scenario("missing");
} catch (error) {
  if (error instanceof ArgentClientError) {
    console.error(error.exitCode, error.stderr);
  }
}
```

No construya comandos con `shell: true`. El cliente usa `spawnSync` con un array de argumentos para
preservar la frontera entre ejecutable y datos.

## Integración en un worker

```mermaid
flowchart LR
    Scheduler["Scheduler"] --> Client["ArgentClient"]
    Client --> CLI["argentdtl"]
    CLI --> JSON["Snapshot"]
    JSON --> Schema["Schema gate"]
    Schema --> Reconcile["Reconcile"]
    Reconcile --> Store["Append-only store"]
```

Secuencia recomendada:

1. Verificar `version()` al arrancar.
2. Ejecutar el escenario o comando aprobado.
3. Validar protocol, version y schema.
4. Comprobar checks e invariantes.
5. Evaluar tier y thresholds locales.
6. Persistir snapshot y root antes de confirmar el lote.

## Concurrencia

Cada invocación crea un proceso independiente y un estado determinista. Si una integración mantiene un
`Engine` embebido en Go, debe serializar las mutaciones o proporcionar aislamiento por instancia. El
cliente TypeScript no comparte memoria entre llamadas.
