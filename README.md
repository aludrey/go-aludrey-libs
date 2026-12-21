# go-aludrey-libs
Golang aludrey Libs

Pre-Commit

1) brew install pre-commit
2) pre-commit install


## Organización

Cada paquete es un recurso de nube. Si el recurso existe en AWS y en GCP, el
paquete define la interfaz común y cada nube la implementa en su subpaquete;
la `factory` del paquete elige la implementación según `commons.Cloud`
(`commons.CLOUD_AWS`, `commons.CLOUD_GCP`), así quien la usa no depende de la nube:

| Recurso | Interfaz | AWS | GCP | Factory |
|---|---|---|---|---|
| Almacenamiento | `persistence-v2.PersistenceProvider` | `persistence-v2/s3` | `persistence-v2/cloud-storage` | `persistence-v2/factory` |
| Colas | `queue.QueueProvider` | `queue/sqs` | (pendiente: Pub/Sub) | `queue/factory` |
| Repositorio (documentos por clave) | `repository.Repository[T]` | `repository/dynamo-repository-v2` | `repository/firestore-repository` | `repository/factory` |
| Data warehouse | `bigquery.Provider`, `bigquery.Client` | — | `bigquery` | — |
| Parámetros, secretos, KMS | funciones del paquete | `parameter`, `secret`, `kms` | — | — |

Los recursos que sólo existen en una nube (BigQuery en GCP; Parameter Store,
Secrets Manager y KMS en AWS) no tienen factory hasta que haga falta la otra
nube. Las escrituras condicionales del repositorio (`repository.ConditionalRepository`)
sólo existen en DynamoDB.

```go
storage, err := persistencefactory.New(persistencefactory.Config{Cloud: commons.CLOUD_AWS, AwsRegion: "us-east-2"})
queues, err := queuefactory.New(queuefactory.Config{Cloud: commons.CLOUD_AWS, AwsRegion: "us-east-2"})
products, err := repositoryfactory.New[Product](ctx, repositoryfactory.Config{Cloud: commons.CLOUD_AWS, AwsRegion: "us-east-2"}, "products", []string{"id"})
```

## Queue:

#### func SendMessage(ctx context.Context, queueURL string, message string, delaySeconds int64) error
----
  
### Parámetros:
- ctx: Contexto de la operación.
- queueURL: URL de la cola.
- message: Cuerpo del mensaje a enviar.
- delaySeconds: Tiempo de retraso en segundos antes de que el mensaje esté disponible. Puede ser 0 para ningún retraso.
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
SendMessage envía un mensaje a una cola con un posible retraso antes de estar disponible para su consumo.
Retorna un error si la operación de envío falla.

### Ejemplo
        file, err := aludrey_queue.SendMessage(context.Background(), "http://aludrey-dev-sqs-test", "Hello, I'm an example!", 5)

Envia el mensaje <i>Hello, I'm an example!</i> a la cola con URL <i>http://aludrey-dev-sqs-test</i> con un delay de <i>5</i> segundos.

----
#### func DeleteMessage(ctx context.Context, queueURL string, receiptHandle string) error
----
  
### Parámetros:
- ctx: Contexto de la operación.
- queueURL: URL de la cola.
- receiptHandle: Handle del recibo del mensaje que se va a eliminar.
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
DeleteMessage elimina un mensaje específico de una cola.
Retorna un error si la operación de eliminación falla.

### Ejemplo
        err := aludrey_queue.DeleteMessage(context.Background(), "http://aludrey-dev-sqs-test", "receipt_handle_test")

Elimina el mensaje con receiptHandle <i>receipt_handle_test</i> de la cola con URL <i>http://aludrey-dev-sqs-test</i>

----
#### func GetMessages(ctx context.Context, queueURL string, maxNumberOfMessages int64, visibilityTimeout int64) ([]*sqs.Message, error)
----
  
### Parámetros:
- ctx: Contexto de la operación.
- queueURL: URL de la cola.
- maxNumberOfMessages: Número máximo de mensajes para recuperar.
- visibilityTimeout: Tiempo en segundos durante el cual el mensaje no estará disponible para ser recuperado nuevamente.
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
GetMessages recupera mensajes de una cola.
Retorna un slice de mensajes y un error si la operación de recuperación falla.

### Ejemplo
        messages, err := aludrey_queue.GetMessages(context.Background(), "http://aludrey-dev-sqs-test", 5, 30)

Recibe una cantidad máxima de <i>10</i> mensajes de la cola con URL <i>http://aludrey-dev-sqs-test</i> con un tiempo de visibilidad de <i>30</i> segundos.




----
#### func GetMessagesAvailable(queueURL) (int64, error)
----
  
### Parámetros:
- queueURL: URL de la cola de SQS a leer.
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
GetMessagesAvailable cuenta mensajes disponibles en una cola de SQS.
Retorna cantidad de mensajes y un error si la operación de recuperación falla.

### Ejemplo
        cantMsg, err := aludrey_queue.GetMessagesAvailable("http://aludrey-dev-sqs-test")


----
#### QueueProvider

Las funciones de arriba quedan como `Deprecated`: no reciben `ctx` y devuelven tipos del SDK de SQS. Para código nuevo, `queue.QueueProvider` (`factory.New` o `sqs.NewSQSQueueProvider(region)`) ofrece, todas con `ctx`:

- `QueueURL(ctx, queueName)`: URL de una cola por su nombre.
- `SendMessage(ctx, queueURL, body, delaySeconds)`.
- `ReceiveMessages(ctx, queueURL, queue.ReceiveOptions{MaxNumberOfMessages, VisibilityTimeout, WaitTimeSeconds}) ([]queue.Message, error)`: lectura con long polling (`WaitTimeSeconds` de 0 a 20). Con `VisibilityTimeout` 0 los mensajes se leen sin ocultarlos a otros consumidores.
- `ApproximateMessageCount(ctx, queueURL)`: cantidad aproximada de mensajes visibles (`queue.ErrInvalidMessageCount` si la nube no informa un número).
- `ChangeMessageVisibility(ctx, queueURL, receiptHandle, visibilityTimeout)`: extiende o libera (con 0) la visibilidad de un mensaje leído.
- `DeleteMessage(ctx, queueURL, receiptHandle)`.

```go
        messages, err := queues.ReceiveMessages(ctx, queueURL, queue.ReceiveOptions{MaxNumberOfMessages: 10, WaitTimeSeconds: 2})
```

#### func GetQueueURL(queueName string) (string, error)
----

### Parámetros:
- queueName: Nombre de la cola.

### Devuelve:
- La URL de la cola en la cuenta de las credenciales en uso, o un error si no existe o no se puede consultar.

### Descripción:
GetQueueURL resuelve la URL de una cola por su nombre, para no fijar el ID de cuenta en la configuración.

### Ejemplo
        queueURL, err := aludrey_queue.GetQueueURL("aludrey-dev-sqs-test")

## Bucket:

#### DownloadFile(ctx context.Context, bucketName string, itemFile string) (*os.File, error)</b>
----
  
### Parámetros:
- ctx: Contexto de la operación
- bucketName: Nombre del bucket del que se va a ejecutar la operación
- itemFile: Archivo que se va a descarcar, incluye el camino dentro del bucket
  
### Devuelve:
- Referencia al archivo descargado
- Error en caso de no poder completar la operación
  
### Descripción:
Intenta descargar el archivo descrito en <i>itemFile</i> del bucket con nombre <i>bucketName</i> y devuelve una referencia al archivo descargado o error en caso de no poder completar la operación

### Ejemplo
        file, err := aludrey_bucket.DownloadFile(context.Background(), "ejemplo-s3", "subdir/test.txt")

Descarga el archivo <i>text.txt</i> con el mismo nombre desde el bucket <i>ejemplo-s3</i> y devuelve la referencia al archivo

----
#### DeleteFile(ctx context.Context, bucketName string, itemFile string) error
----
  
### Parámetros:
- ctx: Contexto de la operación
- bucketName: Nombre del bucket del que se va a ejecutar la operación
- itemFile: Archivo que se intenta eliminar, incluye el camino dentro del bucket
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
Intenta eliminar el archivo descrito en <i>itemFile</i> del bucket con nombre <i>bucketName</i> y devuelve un error en caso de no poder completar la operación

### Ejemplo
        err := aludrey_bucket.DeleteFile(context.Background(), "ejemplo-s3", "subdir/test.txt")

Elimina el archivo <i>text.txt</i> en la carpeta <i>subdir</i> en el bucket <i>ejemplo-s3</i>

----
#### UploadFile(ctx context.Context, bucketName string, localItem string, itemFile string) error
----
  
### Parámetros:
- ctx: Contexto de la operación
- bucketName: Nombre del bucket del que se va a ejecutar la operación
- localItem: Ruta, en el sistema de archivos local, del archivo que se desea subir, puede ser relativa o absoluta
- itemFile: Ruta destino en el bucket hacia el que se va a ejecutar la operación
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
Intenta subir el archivo descrito por <i>localItem</i> al bucket con nombre <i>bucketName</i> y ruta del archivo en el bucket. Devuelve error en caso de no completar la operación

### Ejemplo
        err := aludrey_bucket.UploadFile(context.Background(), "ejemplo-s3", "subdir/test.txt", "bucketsubdir/test.txt")

Lee el archivo <i>subdir/test.txt</i> y lo sube para el bucket <i>ejemplo-s3</i> con ruta <i>bucketsubdir/test.txt</i>

----
#### ListFiles(ctx context.Context, bucketName string, itemFile string) ([]string, error)
----
  
### Parámetros:
- ctx: Contexto de la operación
- bucketName: Nombre del bucket del que se va a ejecutar la operación
- itemFile: Ruta dentro del bucket de la cual se van a listar los archivos
  
### Devuelve:
- Lista de archivos
- Error en caso de no poder completar la operación
  
### Descripción:
Lee del bucket <i>bucketName</i> los archivos en la ruta <i>itemFile</i> y devuelve la lista de archivos en caso de existir. Devuelve error en caso de no poder leer de la ruta especificada

### Ejemplo
        err := aludrey_bucket.ListFiles(context.Background(), "ejemplo-s3", "subdir/")

Obtiene la lista de archivos en la ruta <i>subdir/</i> del bucket <i>ejemplo-s3</i>

----
#### CopyFile(ctx context.Context, bucketName string, itemFile string, destBucketName string, destItemFile string) error
----
  
### Parámetros:
- ctx: Contexto de la operación
- bucketName: Nombre del bucket de origen
- itemFile: Ruta, dentro del bucket de origen, del archivo que se va a copiar
- destBucketName: Nombre del bucket de destino
- destItemFile: Ruta, dentro del bucket de destino, del archivo copiado
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
Copia del bucket <i>bucketName</i> el contenido del archivo <i>itemFile</i> al bucket <i>destBucketName</i> con ruta <i>destItemFile</i>

### Ejemplo
        err := aludrey_bucket.CopyFile(context.Background(), "ejemplo-s3", "test.txt", "ejemplo-s3-destino", "text.txt")

Copia el archivo <i>test.txt</i> del bucket <i>ejemplo-s3</i> al archivo <i>text.txt</i> en el bucket <i>ejemplo-s3-destino</i>

----
#### MoveFile(ctx context.Context, bucketName string, itemFile string, destBucketName string, destItemFile string) error
----
  
### Parámetros:
- ctx: Contexto de la operación
- bucketName: Nombre del bucket de origen
- itemFile: Ruta, dentro del bucket de origen, del archivo que se va a mover
- destBucketName: Nombre del bucket de destino
- destItemFile: Ruta, dentro del bucket de destino, del archivo movido
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
Mueve del bucket <i>bucketName</i> el contenido del archivo <i>itemFile</i> al bucket <i>destBucketName</i> con ruta <i>destItemFile</i>

### Ejemplo
        err := aludrey_bucket.MoveFile(context.Background(), "ejemplo-s3", "test.txt", "ejemplo-s3-destino", "text.txt")

Mueve el archivo <i>test.txt</i> del bucket <i>ejemplo-s3</i> al archivo <i>text.txt</i> en el bucket <i>ejemplo-s3-destino</i>

## Persistence v2 (S3 y Cloud Storage)

`pkg/persistence-v2` expone la interfaz `persistencev2.PersistenceProvider`, implementada para S3 en `pkg/persistence-v2/s3` (`s3.NewS3PersistenceProvider(region)`) y para Cloud Storage en `pkg/persistence-v2/cloud-storage` (`cloudstorage.NewGCPPersistenceProvider(config)`). El almacenamiento de una nube cualquiera se obtiene con `factory.New(factory.Config{...})`. Además de `OpenFile`, `DownloadFile`, `DeleteFile`, `UploadLocalFile`, `UploadStream`, `ListFiles`, `MoveFile` y `CopyFile`, incluye los métodos descritos abajo.

Errores comunes (comparar con `errors.Is`):
- `persistencev2.ErrObjectNotFound`: el objeto no existe.
- `persistencev2.ErrObjectTooLarge`: el objeto supera el máximo pedido en `ReadFile`.
- `persistencev2.ErrInvalidArgument`: un parámetro es inválido (bucket o clave vacíos, `maxBytes <= 0`, `ttl` fuera de rango). La operación no llega al proveedor.

**Paginación**: `ListObjects` y `ListFiles` recorren todas las páginas del listado (S3 devuelve como mucho 1000 objetos por página), así que devuelven todos los objetos bajo el prefijo. Un bucket vacío o un prefijo sin objetos devuelven una lista vacía, no un error.

----
#### OpenFile(ctx context.Context, repoName string, filePath string) (io.ReadCloser, error)

Abre el objeto como stream, sin escribirlo en disco ni cargarlo en memoria; quien llama cierra el reader. Igual en S3 y Cloud Storage: un objeto inexistente devuelve un error que envuelve `ErrObjectNotFound` (en Cloud Storage también `cloudstorage.ErrFileNotFound`). `MoveFile` y `CopyFile` de S3 escapan la clave de origen, así que admiten espacios, `+` y caracteres no ASCII.

#### ListObjects(repoName string, prefix string) ([]persistencev2.ObjectInfo, error)
----

### Parámetros:
- repoName: Nombre del bucket
- prefix: Prefijo de las claves a listar (`""` lista todo el bucket)

### Devuelve:
- Lista de `ObjectInfo` con `Key`, `Size` (bytes), `LastModified` y `ETag` (sin comillas en ambos proveedores)
- Error en caso de no poder completar el listado

### Ejemplo
        objects, err := provider.ListObjects("releases-bucket", "desktop/stable/")
        for _, object := range objects {
            fmt.Println(object.Key, object.Size, object.LastModified, object.ETag)
        }

----
#### ReadFile(repoName string, filePath string, maxBytes int64) ([]byte, error)
----

### Parámetros:
- repoName: Nombre del bucket
- filePath: Clave del objeto
- maxBytes: Tamaño máximo aceptado, mayor que 0

### Devuelve:
- Los bytes exactos del objeto
- `ErrObjectNotFound` si no existe, `ErrObjectTooLarge` si ocupa más de `maxBytes`, o el error de lectura o de cierre

### Descripción:
Lee el objeto completo en memoria, sin escribir en disco (a diferencia de `DownloadFile`, que crea el archivo en el directorio de trabajo). Sirve para archivos pequeños como firmas o manifiestos. Nunca lee más de `maxBytes + 1` bytes.

### Ejemplo
        signature, err := provider.ReadFile("releases-bucket", "desktop/stable/app.sig", 64*1024)
        if errors.Is(err, persistencev2.ErrObjectNotFound) {
            // no hay firma publicada
        }

----
#### PresignDownloadURL(repoName string, filePath string, ttl time.Duration) (string, time.Time, error)
----

### Parámetros:
- repoName: Nombre del bucket
- filePath: Clave del objeto
- ttl: Validez de la URL. Debe ser mayor que 0 y como mucho `persistencev2.MaxPresignTTL` (7 días)

### Devuelve:
- URL `GET` que permite descargar el objeto sin credenciales, también desde un bucket privado
- Instante en que la URL expira, leído de la propia URL firmada
- Error en caso de no poder firmar

### Descripción:
En S3 firma con SigV4 usando las credenciales del proceso. En Cloud Storage firma con V4 usando la clave privada de la cuenta de servicio del provider. Al expirar, la URL responde `403`. Firmar no comprueba que el objeto exista: si no existe, la URL responde `404` al usarla.

**Credenciales temporales (S3)**: si el proceso usa credenciales temporales (rol de ECS/Lambda, SSO, `AssumeRole`), la URL deja de funcionar cuando expiran esas credenciales, aunque no se haya cumplido el `ttl`. Para URLs de larga duración, usa credenciales cuya vida supere el `ttl`.

**Cloud Storage**: la validez se expresa en segundos enteros y el cliente la trunca, así que la URL puede durar hasta un segundo menos que `ttl`. El instante devuelto es el real.

### Ejemplo
        url, expiresAt, err := provider.PresignDownloadURL("releases-bucket", "desktop/stable/app.dmg", 15*time.Minute)

## Parameter:

#### func LoadParameters(environment string, appName string) error
----
  
### Parámetros:
- environment: Se refiere al ambiente de despliegue.
- appName: Nombre de la aplicación.
  
### Devuelve:
- Error en caso de no poder completar la operación
  
### Descripción:
LoadParameters busca en los Parameter Store de la nube aquellos cuyo nombre contengan el prefijo formado por los parámetros <i>environment</i> y <i>appName</i>. Así, si un parámetro se encuentra almacenado como <i>/DEV/TEST_APP/PORT</i>, la función deberá ser llamada <i>parameter.LoadParameters("DEV", "TEST_APP")</i> y creará la variable de entorno <i>PORT</i> con el valor asociado en el <i>Parameter Store</i>

### Ejemplo
        err := parameter.LoadParameters("DEV", "TEST_APP")

Crea las variables de entorno bajo el camino <i>/DEV/TEST_APP</i> con el nombre y valor asignados en el Parameter Store.

----
## Database:

#### func FindById(ctx context.Context, tableName string, id string, itemType interface{}) (interface{}, error)
----
  
### Parámetros:
- ctx: El contexto de la aplicación.
- tableName: Nombre de la tabla.
- id: Id de la búsqueda
- itemType: El tipo de elemento al que se va a mapear la consulta
  
### Devuelve:
- Devuelve un objeto del tipo del parámetro <i>itemType</i> con los valores de la consulta o un error en caso de no poder completar la operación
  
### Descripción:
FindById realiza una consulta a la entidad <i>tableName</i> buscando el registro con id <i>id</i> y retorna los valores, en caso de encontrarlos, en un objeto del tipo pasado en <i>itemType</i>. En caso de no completar la operación o no encontrar el <i>id</i> devuelve un error

### Ejemplo
        mockItem := &Item{
		Id:   "",
		Name: "",
	}
        item, err := FindById(ctx, "test_table", "1", mockItem)

Busca en <i>test_table</i> el registro con <i>id=1</i>

----
#### func FindAll(ctx context.Context, tableName string, itemType interface{}) ([]interface{}, error)
----
  
### Parámetros:
- ctx: El contexto de la aplicación.
- tableName: Nombre de la tabla.
- itemType: El tipo de elemento al que se va a mapear la consulta.
  
### Devuelve:
- Devuelve una lista de objetos del tipo del parámetro <i>itemType</i> con los valores de la consulta o un error en caso de no poder completar la operación
  
### Descripción:
FindAll realiza una consulta a la entidad <i>tableName</i> y retorna todos los valores encontrados en una lista de objetos del tipo pasado en <i>itemType</i>. En caso de no completar la operación devuelve un error

### Ejemplo
        mockItem := &Item{
		Id:   "",
		Name: "",
	}
        item, err := FindAll(ctx, "test_table", mockItem)

Obtiene todos los registros de la table <i>test_table</i>

----
#### func PutItem(ctx context.Context, tableName string, item interface{}) error
----
  
### Parámetros:
- ctx: El contexto de la aplicación.
- tableName: Nombre de la tabla.
- item: El registro a insertar.
  
### Devuelve:
- Devuelve error en caso de no completar la operación.
  
### Descripción:
PutItem agrega el registro descrito en <i>item</i> a la tabla <i>tableName</i>

### Ejemplo
        mockItem := &Item{
		Id:   "5",
		Name: "Prueba",
	}
        err := PutItem(ctx, "test_table", mockItem)

Agrega el registro descrito en <i>mockItem</i> a la tabla <i>test_table</i>

----
#### func DeleteItem(ctx context.Context, tableName string, id string) error
----
  
### Parámetros:
- ctx: El contexto de la aplicación.
- tableName: Nombre de la tabla.
- id: El id del registro de la operación.
  
### Devuelve:
- Devuelve error en caso de no completar la operación.
  
### Descripción:
DeleteItem elimina el registro con id <i>id</i> de la tabla <i>tableName</i>

### Ejemplo
        err := DeleteItem(ctx, "test_table", "5")

Elimina el registro con <i>id=5</i> de la tabla <i>test_table</i>


## Notifier
----
#### func WithPrefix(prefix string)
----
  
### Parámetros:
- prefix: prefijo para los mensajes

### Descripción:
Configura <i>prefix</i> como prefijo para todos los mensajes

### Ejemplo
       n Notifier
       n.WithPrefix("Error de facturación")
----
#### func Notify(msg string) error
----
### Parámetros:
- msg: mensaje a notificar
  
### Devuelve:
- Devuelve error en caso de no completar la operación.
  
### Descripción:
Notifica el mensaje <i>msg</i> con el prefijo configurado

### Ejemplo
        err := Notify("Error al facturar")

## GoogleChatNotifier
----
#### func NewGoogleChatNotifier(webhookURL string) Notifier
----
### Parámetros:
- msg: webhookURL: URL del webhook de Google Chat
  
### Devuelve:
- Devuelve un objeto Notifier
  
### Descripción:
Crea un nuevo objeto Notifier para enviar mensajes a Google Chat

### Ejemplo
        n := NewGoogleChatNotifier("https://chat.googleapis.com/...")


## Logger
----
#### func SetLevel(level Level)
----
### Parámetros:
- level: Nivel de log a configurar
### Descripción:
Configura el nivel de log a mostrar en el stream de logs
### Ejemplo
        logger.SetLevel(InfoLevel)
----
#### func WithFields(keyValues Fields) Logger
----
### Parámetros:
- keyValues: Mapa de campos a agregar al log
### Devuelve:
- Un nuevo Logger con los campos agregados
### Descripción:
Agrega campos al log, estos se agregarán solo en la próxima entrada
### Ejemplo
        n := logger.WithFields(Fields{"key1": "value1", "key2": "value2"})
----
#### func WithRequestId(requestId string) Logger
----
### Parámetros:
- requestId: ID de la solicitud
### Devuelve:
- Un nuevo Logger con el ID de solicitud agregado
### Descripción:
Agrega el ID de solicitud al log, este se agregará en todas las futuras entradas
#### Ejemplo
        n := logger.WithRequestId("fafafa")
----
#### func WithStreamName(streamName string) Logger
----
### Parámetros:
- streamName: Nombre del stream
### Devuelve:
- Un nuevo Logger con el nombre del stream agregado
### Descripción:
Agrega el nombre del stream al log, este se agregará en todas las futuras entradas
### Ejemplo
        n := logger.WithStreamName("stream1")

----
#### func Panic(args ...interface{})
----
#### func Fatal(args ...interface{})
----
#### func Error(args ...interface{})
----
#### func Warn(args ...interface{})
----
#### func Info(args ...interface{})
----
#### func Debug(args ...interface{})
----
#### func Trace(args ...interface{})
----
#### func Print(args ...interface{})
----
### Parámetros:
- Cualquier cantidad de argumentos, intentará imprimirlos sin importar el tipo

### Descripción:
Agrega un mensaje al log con el nivel correspondiente, en el stream de logs configurado

### Ejemplo
        logger.Info("Mensaje de información")

## LogrusLogger
#### func NewLogger(config LogrusLoggerConfig) Logger
----
### Parámetros:
- config: Configuración del logger
### Devuelve:
- Un nuevo Logger
### Descripción:
Crea un nuevo Logger con la configuración dada. Es compatible con firehose, aunque se le pueden agregar más hooks en el futuro
### Ejemplo
    var logger Logger = NewLogger(LogrusLoggerConfig{
        Level:        InfoLevel,
        ReportCaller: true,
        FirehoseHook: &loggerHooks.FirehoseHookConfig{
            DefaultStreamName: "aludrey-dev-us-e2-logs-apps",
            Env:               "dev",
            AppName:           "library-test",
            AwsRegion:         "us-east-2",
        },
    })

## Encryption

Paquete de encriptación con soporte para RSA-OAEP y esquema híbrido RSA+AES-GCM.

- **Hybrid (RSA+AES-GCM):** Para datos de cualquier tamaño. Genera una llave AES aleatoria, encripta los datos con AES-GCM y la llave con RSA-OAEP.
- **RSA-OAEP directo:** Solo para datos pequeños (menores al tamaño de la llave RSA, ej. tokens, llaves, IDs cortos).

----
#### func EncryptHybrid(plaintext string, pubKeyStr string) (string, error)
----

### Parámetros:
- plaintext: Texto plano a encriptar (puede ser de cualquier tamaño).
- pubKeyStr: Llave pública RSA en base64 (formato PKIX).

### Devuelve:
- String con formato `encryptedAESKey:encryptedData` (ambos en base64).
- Error en caso de fallo.

### Descripción:
Encripta datos usando un esquema híbrido: genera una llave AES-256 aleatoria, encripta los datos con AES-GCM y luego encripta la llave AES con RSA-OAEP SHA-256. Usar cuando los datos pueden exceder el tamaño máximo de RSA.

### Ejemplo
        encrypted, err := encryption.EncryptHybrid("datos sensibles de gran tamaño", publicKeyBase64)

----
#### func DecryptHybrid(ciphertext string, privateKey string) (string, error)
----

### Parámetros:
- ciphertext: Texto encriptado con formato `encryptedAESKey:encryptedData`.
- privateKey: Llave privada RSA en base64 (PKCS8 o PKCS1).

### Devuelve:
- Texto plano desencriptado.
- Error en caso de fallo.

### Descripción:
Inversa de EncryptHybrid. Desencripta la llave AES con RSA y luego los datos con AES-GCM.

### Ejemplo
        plaintext, err := encryption.DecryptHybrid(encrypted, privateKeyBase64)

----
#### func EncryptRSAOAEP(plaintext string, pubKeyB64 string) (string, error)
----

### Parámetros:
- plaintext: Texto plano a encriptar (debe ser menor al tamaño de la llave RSA).
- pubKeyB64: Llave pública RSA en base64 (formato PKIX).

### Devuelve:
- Texto encriptado en base64.
- Error en caso de fallo.

### Descripción:
Encripta directamente con RSA-OAEP SHA-256. Solo para datos pequeños (tokens, llaves, IDs cortos). Para datos mayores, usar EncryptHybrid.

### Ejemplo
        encrypted, err := encryption.EncryptRSAOAEP("token-corto", publicKeyBase64)

----
#### func DecryptRSAOAEP(ciphertext string, privateKeyB64 string) (string, error)
----

### Parámetros:
- ciphertext: Texto encriptado en base64.
- privateKeyB64: Llave privada RSA en base64 (PKCS8 o PKCS1).

### Devuelve:
- Texto plano desencriptado.
- Error en caso de fallo.

### Descripción:
Desencripta directamente con RSA-OAEP SHA-256. Solo para datos que fueron encriptados con EncryptRSAOAEP.

### Ejemplo
        plaintext, err := encryption.DecryptRSAOAEP(encrypted, privateKeyBase64)

## BigQuery

Paquete `pkg/bigquery`. Encapsula la mecánica de acceso a Google BigQuery para que los servicios no usen el SDK `cloud.google.com/go/bigquery` directamente: provider con cliente cacheado, scan estricto de filas, paginación count + page, poda de tablas wildcard y binding de parámetros. El SQL de dominio queda en el servicio; el armado del SQL son funciones puras testeables sin red y la ejecución va aparte.

----
#### func NewProvider(projectID string, credentialsJSON string) (Provider, error)
----

### Parámetros:
- projectID: Proyecto de GCP.
- credentialsJSON: JSON crudo del key del service account (tal como sale de Secrets Manager). No toca disco.

### Devuelve:
- Un `Provider` con el cliente construido una sola vez y retenido. Es seguro para uso concurrente; llamar a `Close()` en el shutdown del servicio.

### Descripción:
Construye el cliente de BigQuery una única vez. Reemplaza el patrón de crear un cliente por request.

### Ejemplo
        credentialsJSON, err := bigquery.CredentialsFromSecret("dev", "gestion-aludrey", "bigquery-key", "us-east-2")
        provider, err := bigquery.NewProvider("mi-proyecto", credentialsJSON)
        defer provider.Close()

----
#### Provider.Read(ctx, sql string, params []Param) (Rows, error) / Provider.Count(ctx, sql string, params []Param) (int64, error)
----

### Descripción:
`Read` ejecuta la query y devuelve las filas sin materializar (combinar con `ScanAll`). `Count` lee la primera fila de un `COUNT(*)` / `COUNT(DISTINCT x)` como `int64` y falla con `ErrNoRows` o `ErrNotScalar` si la forma no es la esperada; nunca devuelve 0 por un type assertion silencioso.

----
#### Provider.Exec(ctx, sql string, params []Param) (int64, error)
----

### Parámetros:
- sql: un statement DML (`INSERT`, `UPDATE`, `DELETE`, `MERGE`). Los valores van siempre como `@param`, nunca interpolados.
- params: parámetros nombrados (`bigquery.P`). Para escribir un `NULL` usar el alias tipado (`bigquery.NullString{}`), nunca `nil`.

### Devuelve:
- La cantidad de filas afectadas.
- El error del job si falló, o `ErrNotDML` si el statement no es DML.

### Descripción:
Ejecuta el statement, espera a que el job termine y lee `NumDMLAffectedRows` de las estadísticas. Con 0 filas afectadas el servicio puede distinguir "no existe" (un `UPDATE ... WHERE id = @id`) sin una lectura previa. El SQL de dominio queda en el servicio.

### Ejemplo
        updated, err := provider.Exec(ctx,
            "UPDATE `proj.ds.table` SET active = FALSE WHERE id = @id",
            []bigquery.Param{bigquery.P("id", id)})
        // updated == 0 → no existe

----
#### Provider.Insert(ctx, table string, values []Param) (InsertResult, error)
----

### Parámetros:
- table: referencia completa de la tabla, con backticks.
- values: una columna por `Param`; el nombre del `Param` es el nombre de la columna. Se interpola tal cual en el SQL: tiene que salir del código, nunca de input externo.

### Devuelve:
- `InsertResult{CreatedAt, CreatedBy}`: los valores de auditoría (`CreatedBy` vacío = `NULL`).
- `ErrNoInsertValues`, o el error del job.

### Descripción:
Inserta una fila. Si `values` incluye `created_at` y/o `created_by`, el valor que trae se ignora y la lib pone el suyo: `created_at` = hora UTC (en microsegundos, como la guarda un `TIMESTAMP`), `created_by` = el usuario cargado con `bigquery.WithCreatedBy(ctx, user)`, `NULL` si no hay. Las tablas sin esas columnas simplemente no las incluyen. `bigquery.CreatedByFrom(ctx)` lee el usuario del context (por ejemplo desde un fake de `Provider`).

### Ejemplo
        ctx = bigquery.WithCreatedBy(ctx, user)
        audit, err := provider.Insert(ctx, "`proj.ds.table`", []bigquery.Param{
            bigquery.P("id", id),
            bigquery.P("name", name),
            bigquery.P(bigquery.CreatedAtColumn, nil),
            bigquery.P(bigquery.CreatedByColumn, nil),
        })
        // audit.CreatedAt / audit.CreatedBy → lo que quedó guardado

----
#### func ScanAll[T any](rows Rows) ([]T, error)
----

### Descripción:
Materializa todas las filas en `[]T`. A diferencia del loader del SDK, que saltea en silencio las columnas sin campo destino (dejando el campo en zero value), compara el schema del resultado contra los campos mapeados de `T` (tag `bigquery:"columna"` o nombre del campo ignorando mayúsculas) y devuelve `ErrUnmappedColumn` si alguna columna del SELECT no encontró destino. Un campo de `T` sin columna en el SELECT es válido y queda en zero value.

### Ejemplo
        type invoiceRow struct {
            Idunico      bigquery.NullString `bigquery:"idunico"`
            FechaFactura bigquery.NullString `bigquery:"fecha_factura"`
        }
        rows, err := provider.Read(ctx, sql, params)
        records, err := bigquery.ScanAll[invoiceRow](rows)

----
#### func QueryPage[T any](ctx, p Provider, countSQL, pageSQL string, filterParams, pageParams []Param, opts ...PageOption) (Page[T], error)
----

### Parámetros:
- countSQL / pageSQL: Ambas queries ya armadas por el consumidor (ver `CountSQL`, `Paginate`).
- filterParams: Parámetros de la cláusula de filtro; van a las dos queries.
- pageParams: Parámetros de LIMIT/OFFSET (los que devuelve `Paginate`); van sólo a la page query.
- opts: `bigquery.Parallel()` para correr ambas queries concurrentes.

### Devuelve:
- `Page[T]{Total, Rows}` con las filas ya escaneadas con `ScanAll`.

### Descripción:
Por default corre secuencial y, si el total es 0, **no ejecuta la page query** (BigQuery cobra los bytes leídos aunque el resultado esté vacío). Con `Parallel()` corre ambas a la vez, para casos donde el total siempre es > 0 (dashboards).

### Ejemplo
        where := bigquery.WhereClause(suffixCondition, "pais = @pais")
        pageSQL, pageParams, err := bigquery.Paginate("SELECT ... FROM "+table+" "+where+" ORDER BY fecha_factura DESC", page, pageSize)
        result, err := bigquery.QueryPage[invoiceRow](ctx, provider, bigquery.CountSQL(table, where), pageSQL, filterParams, pageParams)

----
#### Builders puros: WhereClause, CountSQL, Paginate, TableSuffixCondition, TableSuffix
----

### Descripción:
- `WhereClause(conditions ...string) string`: une condiciones con AND y antepone `WHERE`; `""` si no hay ninguna.
- `CountSQL(table, where string) string`: `SELECT COUNT(*) FROM <table> <where>`.
- `Paginate(sql string, page, pageSize int) (string, []Param, error)`: agrega `LIMIT @pageSize OFFSET @offset` y devuelve los params. `page` es 1-based; valida `page >= 1` y `pageSize >= 1`.
- `TableSuffixCondition(from, to time.Time) (string, bool)`: predicado `_TABLE_SUFFIX BETWEEN / >= / <=` con fechas `YYYYMMDD`. El valor va interpolado como literal a propósito (BigQuery sólo poda el wildcard con una expresión constante, con `@param` escanea todas las tablas). El literal sale únicamente de `TableSuffix`, que exige exactamente 8 dígitos; un valor inválido descarta ese bound y nunca llega al SQL.

### Ejemplo
        condition, pruned := bigquery.TableSuffixCondition(from, to)
        // condition == "_TABLE_SUFFIX BETWEEN '20260210' AND '20260215'"

----
#### func CredentialsFromSecret(environment, appName, secretName, region string) (string, error)
----

### Descripción:
Lee de AWS Secrets Manager (vía `pkg/secret`) el secreto con payload `{"filename": ..., "content": ...}` y devuelve `content` (el JSON del key) listo para `NewProvider`. Es una función aparte del constructor para que el servicio decida la política de fallo (p. ej. loguear y seguir arrancando).

----
#### func NewClient(projectID, credentialsJSON string) (Client, error) — carga de CSV desde Cloud Storage
----

### Descripción:
`Client` reúne `Provider` (queries) y `Loader` (cargas) con las mismas credenciales en memoria: un cliente de BigQuery y uno de Cloud Storage, construidos una vez con `context.Background()`. `Close()` libera ambos. Usar en lugar de `NewProvider` cuando el servicio además carga archivos.

`Loader`:
- `TableExists(ctx, datasetID, tableID) (bool, error)`.
- `LoadCSVFromGCS(ctx, LoadCSVRequest) (LoadResult, error)`: lanza el job de carga **sin esperar**. BigQuery lee el objeto directo de `gs://` (el servicio no descarga el archivo). Todas las columnas son `STRING`, nombradas desde el encabezado con `ColumnNames` (caracteres inválidos → `_`, duplicados → `_2`, `_3`, ...). La tabla se crea si no existe y la carga falla si ya tiene datos (`WRITE_EMPTY`): nunca sobreescribe ni agrega. Un CSV sin encabezado falla con `ErrEmptyHeader` y uno con encabezado mal formado (comillas) con `ErrInvalidHeader`, para que el servicio distinga un archivo defectuoso de una falla de red.
- `LoadFromGCS(ctx, LoadRequest) (JobInfo, error)`: carga archivos de Cloud Storage (`SOURCE_FORMAT_JSON` NDJSON por defecto, `SOURCE_FORMAT_AVRO` o `SOURCE_FORMAT_PARQUET`) con schema tipado en una tabla que se crea si no existe. `WriteMode` (`WRITE_APPEND` por defecto, `WRITE_TRUNCATE`, `WRITE_EMPTY`), `Partitioning` por tiempo y hasta 4 `ClusteringFields`. Lanza el job **sin esperar**: esperar con `WaitJob`. Los pedidos inválidos fallan antes de llamar a BigQuery (`ErrEmptySourceURIs`, `ErrEmptySchema`, `ErrInvalidWriteMode`, ...).
- `JobStatus(ctx, JobRef)` / `WaitJob(ctx, JobRef)`: estado actual o final (un job fallido no es error de `WaitJob`, se informa en `JobInfo.Err`). `JobInfo.ErrorDetails` trae hasta 20 errores puntuales de BigQuery (fila, columna, ubicación): `Err` suele ser un resumen genérico y el detalle para corregir el archivo está ahí.

**Idempotencia**: el ID del job se deriva de bucket + objeto + *generation* del objeto + número de intento. BigQuery rechaza IDs repetidos, así que reintentar la misma versión del archivo devuelve el job existente (`LoadResult.Reused = true`) en lugar de cargar dos veces; si ese job falló, se usa el siguiente intento (hasta 5, luego `ErrLoadAttemptsExhausted`). Re-subir el archivo cambia la generation y habilita una carga nueva.

### Ejemplo
        client, err := bigquery.NewClient("mi-proyecto", credentialsJSON)
        defer client.Close() // en el graceful shutdown

        result, err := client.LoadCSVFromGCS(ctx, bigquery.LoadCSVRequest{
            SourceURI: "gs://mi-bucket/pending/Ventas.csv",
            DatasetID: "Imports",
            TableID:   "Ventas",
            Delimiter: ';',
            Labels:    map[string]string{"run_id": runID},
        })
        info, err := client.WaitJob(ctx, result.Job.Ref)
        if info.Succeeded() { /* info.OutputRows filas en info.DatasetID.info.TableID */ }

## Repository (DynamoDB y Firestore)

`repository.Repository[T]` guarda entidades identificadas por los campos `keys`, con la misma semántica en las
dos nubes:

- `FindAll(filters)`: los registros no borrados que cumplen todos los filtros; cada filtro acepta cualquiera de
  sus valores (`map[string][]string{"name": {"Fanta", "Sprite"}}`).
- `FindById(id)`: si no existe o está borrado de forma lógica devuelve `repository.ErrItemNotFound`
  (mensaje `item not found`).
- `Create(entity)`: escribe la entidad completa, pisando la existente, con `created_at` y `updated_at` (RFC3339).
- `Update(entity)`: reemplaza los campos de la entidad y `updated_at`, sin tocar `created_at`, `deleted_at`
  ni los campos que la entidad no tiene; si no existe, la crea.
- `Delete(id)`: borra el registro; borrar uno inexistente no es un error.
- `SoftDelete(id)`: marca `deleted_at`; si no existe o ya está borrado devuelve `repository.ErrItemNotFound`.

#### func factory.New[T](ctx context.Context, config factory.Config, name string, keys []string) (repository.Repository[T], error)
----
`pkg/repository/factory` elige la implementación según `config.Cloud`: `commons.CLOUD_AWS` usa DynamoDB
(`AwsRegion`, `name` es la tabla), `commons.CLOUD_GCP` usa Firestore (`GcpConfig`, `name` es la colección).
Otra nube devuelve `commons.ErrUnsupportedCloud`.

#### func NewDynamoRepository[T](region string, tableName string, keys []string, opts ...Option) repository.Repository[T]
----
`pkg/repository/dynamo-repository-v2`. Por defecto `FindAll` hace un único `Scan`, así que sólo devuelve la
primera página (hasta 1 MB leído), como siempre. Con `dynamorepository.WithPagination()` recorre todas las
páginas; la factory la activa siempre, para que `FindAll` devuelva lo mismo en las dos nubes.
`NewDynamoConditionalRepository` acepta las mismas opciones.

        repo := dynamorepository.NewDynamoRepository[Product]("us-east-2", "products", []string{"id"}, dynamorepository.WithPagination())

#### func NewFirestoreRepository[T](ctx context.Context, config firestorerepository.Config, collection string, keys []string) (repository.Repository[T], error)
----
`pkg/repository/firestore-repository`. `config` trae `ProjectId`, `DatabaseId` (vacío usa `(default)`) y
`CredentialsJSON` (el key de la cuenta de servicio). El cliente se reutiliza entre repositorios del mismo
proyecto, base y credenciales.

- El ID del documento son los valores de `keys` en orden, unidos con `#` (`north#A-1`). Las claves pueden ser
  texto o enteros (`int*`, `uint*`, que se escriben en base 10: `-7#100`), nunca floats, y no pueden contener
  `/`. En la entidad los campos conservan su tipo; sólo el ID es texto, y en `FindById` los valores se pasan
  como texto (`map[string]string{"ids": "-7", "range_start": "100"}`).
- Las entidades se leen con `DataTo`, así que los structs necesitan la etiqueta `firestore` además de
  `dynamodbav`, con el mismo nombre de campo.
- `FindAll` traduce cada filtro a `Where(campo, "in", valores)` y recorre la consulta completa. Firestore
  limita una consulta a 30 valores en total entre todos los `in`, y combinar filtros sobre varios campos
  puede requerir un índice compuesto (el error de Firestore trae el link para crearlo).

### Ejemplo
        type Product struct {
            Id   string `dynamodbav:"id" firestore:"id"`
            Name string `dynamodbav:"name" firestore:"name"`
        }

        products, err := repositoryfactory.New[Product](ctx, repositoryfactory.Config{
            Cloud:     commons.CLOUD_GCP,
            GcpConfig: firestorerepository.Config{ProjectId: "mi-proyecto", CredentialsJSON: credentials},
        }, "products", []string{"id"})

        _, err = products.Create(Product{Id: "1", Name: "Fanta"})
        product, err := products.FindById(map[string]string{"id": "1"})
        if errors.Is(err, repository.ErrItemNotFound) { /* ... */ }


#### func NewDynamoConditionalRepository[T](region string, tableName string, keys []string) repository.ConditionalRepository[T]
----

### Descripción:
Igual que `NewDynamoRepository` (`pkg/repository/dynamo-repository-v2`), pero el repositorio devuelto suma
escrituras condicionales. La condición se evalúa en DynamoDB junto con la escritura, de forma atómica: de dos
llamadas concurrentes que la usan, solo una la cumple. Es lo que necesitan los registros de un solo uso (un
nonce, un token, un lock), donde `FindById` + `Delete` deja una ventana en la que ambas pasan.

Si la condición no se cumple, las dos operaciones devuelven `repository.ErrConditionFailed` (comparar con
`errors.Is`): no es un fallo de infraestructura. Una condición sin expresión se rechaza.

#### func (r *DynamoRepository[T]) CreateIf(ctx context.Context, entity T, condition repository.Condition) (*T, error)
----
Crea el registro (con `created_at`/`updated_at`, como `Create`) solo si se cumple la condición.

#### func (r *DynamoRepository[T]) DeleteIf(ctx context.Context, id map[string]string, condition repository.Condition) error
----
Borra el registro solo si se cumple la condición.

### Ejemplo
        repo := dynamorepository.NewDynamoConditionalRepository[Nonce]("us-east-2", "aludrey-wallet-dev-auth-nonces", []string{"nonce"})

        // Emitir sin pisar uno existente
        _, err := repo.CreateIf(ctx, Nonce{Nonce: n, ExpiresAt: exp}, repository.Condition{
            Expression: "attribute_not_exists(#nonce)",
            Names:      map[string]string{"#nonce": "nonce"},
        })

        // Consumir una sola vez y solo si no venció
        err = repo.DeleteIf(ctx, map[string]string{"nonce": n}, repository.Condition{
            Expression: "attribute_exists(#nonce) AND #expires_at > :now",
            Names:      map[string]string{"#nonce": "nonce", "#expires_at": "expires_at"},
            Values:     map[string]interface{}{":now": time.Now().Unix()},
        })
        if errors.Is(err, repository.ErrConditionFailed) {
            // inexistente, ya usado o vencido
        }
