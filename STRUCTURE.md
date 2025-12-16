# Estructura del Proyecto CopyRowDeep

```
copyrowdeep/
│
├── main.go                      # Punto de entrada de la aplicación
│
├── go.mod                       # Dependencias de Go
├── go.sum                       # Checksums de dependencias
│
├── Makefile                     # Comandos de build y desarrollo
├── run.sh                       # Script helper interactivo
│
├── README.md                    # Documentación principal
├── QUICKSTART.md                # Guía de inicio rápido
├── ARCHITECTURE.md              # Documentación de arquitectura
│
├── config.example.yml           # Ejemplo de configuración
├── config.yml                   # Configuración local (gitignored)
│
├── .gitignore                   # Archivos ignorados por git
│
├── cmd/                         # Comandos CLI (Cobra)
│   ├── root.go                  # Comando raíz y configuración
│   ├── copy.go                  # Comando de copia profunda
│   └── version.go               # Comando de versión
│
└── internal/                    # Código interno (no exportable)
    │
    ├── models/                  # Modelos de datos
    │   └── models.go            # Estructuras de Config, TableInfo, RowData
    │
    ├── database/                # Capa de acceso a datos
    │   └── client.go            # Cliente PostgreSQL con pool y caché
    │
    ├── extractor/               # Lógica de extracción
    │   └── extractor.go         # Extractor concurrente con workers
    │
    └── generator/               # Generación de SQL
        └── generator.go         # Generador de INSERT statements

Archivos Generados (no en git):
├── copyrowdeep                  # Binario compilado
└── output.sql                   # Archivo SQL generado
```

## Descripción de Componentes

### Archivos Raíz

- **main.go**: Entry point que delega a cmd.Execute()
- **go.mod/go.sum**: Gestión de dependencias Go
- **Makefile**: Targets para build, run, test, clean
- **run.sh**: Script bash interactivo para operaciones comunes

### Documentación

- **README.md**: Documentación completa con ejemplos
- **QUICKSTART.md**: Guía rápida para empezar en minutos
- **ARCHITECTURE.md**: Diseño técnico detallado

### Configuración

- **config.example.yml**: Template con todas las opciones
- **config.yml**: Configuración personal (no versionada)

### Comandos CLI (cmd/)

#### root.go
- Setup de Cobra
- Flags globales (-c, --config)
- Help y autocompletion

#### copy.go
- Comando principal `copyrowdeep copy`
- Flujo completo de extracción
- Barra de progreso
- Confirmación de usuario
- Manejo de contexto y timeouts

#### version.go
- Comando `copyrowdeep version`
- Info de versión

### Modelos (internal/models/)

#### models.go
Contiene todas las estructuras:

```go
// Configuración
- Config
- DatabaseConfig
- TargetConfig
- OutputConfig
- PerformanceConfig
- LimitsConfig

// Metadata
- TableInfo
- ColumnInfo
- ForeignKey

// Datos
- RowData
- ExtractionPlan
- Progress
- TableRef
```

### Base de Datos (internal/database/)

#### client.go
- Cliente PostgreSQL (lib/pq)
- Connection pooling
- Caché de metadata (thread-safe)
- Queries de schema (tables, columns, FK)
- Queries de datos

APIs principales:
- `NewClient(config)`: Constructor
- `GetTableInfo(schema, table)`: Metadata
- `GetForeignKeys(...)`: FK desde tabla
- `GetReferencingForeignKeys(...)`: FK hacia tabla
- `QueryRows(...)`: Query de datos

### Extractor (internal/extractor/)

#### extractor.go
- Extracción profunda concurrente
- Worker pool pattern
- Channels para work queue
- Deduplication map
- Progress tracking
- Context support para timeouts

APIs principales:
- `NewExtractor(client)`: Constructor
- `NewExtractorWithWorkers(client, N)`: Con workers
- `SetLimits(limits)`: Config de límites
- `AnalyzeExtractionPlan(...)`: Preview
- `ExtractWithContext(ctx, ...)`: Extracción

### Generador (internal/generator/)

#### generator.go
- Generación de SQL
- Sorting por dependency level
- INSERT con ON CONFLICT
- Type-aware formatting
- Sequence updates opcionales

APIs principales:
- `NewGenerator(client, opts)`: Constructor
- `Generate(rows)`: Genera SQL completo

## Flujo de Archivos

### Compilación
```
*.go -> go build -> copyrowdeep (binario)
```

### Ejecución
```
config.yml -> main.go -> cmd/copy.go
                              |
                              v
                      internal/database
                              |
                              v
                      internal/extractor
                              |
                              v
                      internal/generator
                              |
                              v
                         output.sql
```

### Testing
```
*_test.go -> go test -> test results
```

## Convenciones

### Nombres de Archivos
- `snake_case.go` para código
- `UPPERCASE.md` para docs principales
- `lowercase.yml` para configs

### Estructura de Paquetes
- `cmd/`: Comandos CLI exportables
- `internal/`: Código interno no exportable
- Sub-paquetes por responsabilidad

### Imports
- Stdlib primero
- Third-party segundo
- Internal último

### Error Handling
- Wrap errors con contexto
- Propagate hacia arriba
- Log en boundaries

## Archivos de Configuración

### config.yml (usuario)
- Datos de conexión
- Target table/row
- Límites personalizados
- Tune de performance

### config.example.yml (template)
- Todos los campos documentados
- Valores por defecto sensatos
- Ejemplos de límites

## Archivos Generados

### output.sql
- SQL generado por generator
- INSERT statements
- ON CONFLICT clauses
- BEGIN/COMMIT transaction
- Comentarios descriptivos

### copyrowdeep (binario)
- Ejecutable compilado
- Single binary
- No dependencies
- Portable

## Comandos Útiles

```bash
# Ver estructura
tree -I 'copyrowdeep|.git' -L 3

# Contar líneas de código
find . -name "*.go" -not -path "*/vendor/*" | xargs wc -l

# Ver dependencias
go mod graph

# Verificar imports
goimports -l .

# Linting
golangci-lint run

# Build info
go version -m copyrowdeep
```
