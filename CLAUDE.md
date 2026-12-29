# CLAUDE.md

Librería base de Go de Aludrey: la usan todos los servicios y procesos de la
empresa, de cualquier negocio. Sólo contiene funcionalidad genérica para usar
recursos de AWS y GCP; nunca reglas ni nombres de un negocio.

## Organización: un paquete por recurso, una implementación por nube

- Cada paquete de `pkg/` es un recurso de nube (almacenamiento, colas, data
  warehouse, parámetros, secretos, ...).
- Si el recurso existe en AWS y en GCP, el paquete define la interfaz común
  (`<Recurso>Provider`), sus tipos y sus errores; cada nube la implementa en
  su subpaquete (`s3`, `cloud-storage`, `sqs`, ...) y `<paquete>/factory`
  elige la implementación según `commons.Cloud` (`CLOUD_AWS`, `CLOUD_GCP`).
  Una nube sin implementación devuelve `commons.ErrUnsupportedCloud`.
- Los tipos de la interfaz son de la lib (`queue.Message`), nunca del SDK de
  una nube, para que cambiar de nube no cambie el código de quien la usa.
- Un recurso que sólo existe en una nube (BigQuery; Secrets Manager, KMS,
  DynamoDB) vive en su paquete sin factory hasta que haga falta la otra.
- `parameter.LoadParameters` es la excepción a la factory explícita: detecta la
  nube con `commons.DetectCloud`, para que la app la llame igual en las dos.
- Toda operación nueva recibe `ctx context.Context` primero.
- `pkg/bucket` y `pkg/persistence` están deprecados (usar `pkg/persistence-v2`);
  las funciones sueltas de `pkg/queue` también (usar `queue.QueueProvider`).

## Compatibilidad

Decenas de repositorios importan la lib. Un nombre exportado existente no se
renombra ni se borra salvo un caso grave: se marca `// Deprecated:` apuntando a
su reemplazo. Lo nuevo sí sigue las convenciones de abajo. Agregar un método a
una interfaz pública es un cambio que se anota en el README.

## Convenciones

- Archivos en `kebab-case` (`sqs-queue-provider.go`, `load-gcs_test.go`).
- Orden de cada archivo: `import`; structs y tipos; `const` y `var`;
  interfaces; constructores (`NewXxx`/`newXxx`); funciones y métodos
  exportados, en el orden de la interfaz; helpers no exportados al final.
- Constantes exportadas nuevas en `UPPER_SNAKE_CASE` (`WRITE_APPEND`,
  `CLOUD_AWS`). Las no exportadas quedan en `camelCase`: en Go la mayúscula
  inicial exporta, y una constante interna no es parte de la API.
- Identificadores con sufijo `Id` (`DatasetId`, `projectId`), nunca `ID`, en
  código nuevo; variables y parámetros en `camelCase`, nunca `snake_case`.
- Sin código comentado, sin referencias a tickets, sin errores ignorados.
- Tests unitarios sin red: fakes con `httptest` (el cliente del SDK apuntado al
  servidor fake) o con la interfaz del SDK. Los que usan recursos reales llevan
  `E2E` en el nombre y van en `_e2e_test.go`; el hook de cobertura
  (`go-coverage-test.sh`, umbral 75%) los excluye y se corren aparte con
  `go test ./... -run E2E`, con credenciales y recursos de prueba.
- La documentación de uso de cada paquete está en el README.
