# Arquitectura Técnica - CopyRowDeep

## Visión General

CopyRowDeep es una herramienta de línea de comandos construida en Go que realiza copias profundas de filas de PostgreSQL siguiendo todas las relaciones de claves foráneas de manera bidireccional.

## Componentes Principales

### 1. CLI Layer (`cmd/`)

#### root.go
- Comando raíz de Cobra
- Configuración de flags globales
- Punto de entrada para todos los subcomandos

#### copy.go
- Comando principal de extracción
- Orquesta el flujo completo:
  1. Carga de configuración
  2. Conexión a BD
  3. Análisis de plan
  4. Extracción con progreso
  5. Generación de SQL
  6. Escritura de archivo

#### version.go
- Muestra información de versión

### 2. Database Layer (`internal/database/`)

#### client.go

**Responsabilidades:**
- Pool de conexiones con `database/sql`
- Caché de metadata (thread-safe)
- Queries de metadata (tablas, columnas, FK)
- Queries de datos

**Características:**
- Connection pooling con límites configurables
- Caché LRU para metadata con RWMutex
- Soporte para schemas y qualified names
- Queries parametrizadas para seguridad

**APIs principales:**
```go
GetTableInfo(schema, table) -> TableInfo
GetForeignKeys(schema, table) -> []ForeignKey
GetReferencingForeignKeys(schema, table) -> []ForeignKey
QueryRows(schema, table, where, limit) -> []Row
```

### 3. Extraction Layer (`internal/extractor/`)

#### extractor.go

**Arquitectura de Concurrencia:**

```
                    Main Goroutine
                          |
                          v
                  [Initial Query]
                          |
        +-----------------+------------------+
        |                 |                  |
        v                 v                  v
    Worker 1          Worker 2          Worker N
        |                 |                  |
        v                 v                  v
    Work Queue <---- [Work Items] ----> Work Queue
        |                                    |
        v                                    v
    [Process]                           [Process]
        |                                    |
        v                                    v
    Result Chan <---------------------- Result Chan
                          |
                          v
                    [Collector]
                          |
                          v
                    Final Results
```

**Componentes:**

1. **Work Queue** (buffered channel)
   - Contiene `workItem` structs
   - Schema, tabla, where clause, nivel
   - Buffer size configurable

2. **Worker Pool**
   - N goroutines concurrentes
   - Leen del work queue
   - Procesan dependencias
   - Envían resultados
   - Context-aware para cancelación

3. **Deduplication Map**
   - `map[string]bool` con RWMutex
   - Key: `schema.table:pk1=val1:pk2=val2`
   - Previene procesamiento duplicado
   - Thread-safe reads/writes

4. **Progress Channel**
   - Canal dedicado para updates
   - Non-blocking sends
   - Monitoreado por goroutine separada

5. **Result Collector**
   - Goroutine dedicada
   - Agrega todos los resultados
   - Sincronización con WaitGroup

**Algoritmo de Extracción:**

```
1. Query target rows
2. Para cada row:
   a. Marcar como extraído
   b. Agregar a resultados
   c. Queue work item
3. Workers procesan work items:
   a. Get foreign keys (dependencies)
   b. Get referencing FKs (dependents)
   c. Para cada FK:
      - Query referenced row
      - Check dedup map
      - Si no existe:
        * Marcar como extraído
        * Agregar a resultados
        * Queue nuevo work item
4. Repetir hasta work queue vacío
5. Cerrar canales y esperar workers
```

**Limits System:**
- Map de `tableName -> maxRows`
- Configurable por tabla
- 0 = skip table
- Default = 1 row

### 4. Generation Layer (`internal/generator/`)

#### generator.go

**Responsabilidades:**
- Convertir RowData a SQL
- Ordenar por nivel de dependencia
- Generar INSERT statements
- Manejar tipos de datos PostgreSQL

**Proceso:**

```
1. Sort rows por level (descendente)
   - Level 3 (más profundo) primero
   - Level 0 (target) último
   
2. Group por tabla
   - Mejor legibilidad
   - Reduce context switches
   
3. Para cada tabla:
   a. Get table info
   b. Para cada row:
      - Build INSERT statement
      - Format values por tipo
      - Add ON CONFLICT clause
   
4. Opcional: sequence updates
5. Wrap en BEGIN/COMMIT
```

**Formato de VALUES:**
- `NULL` para valores nulos
- `'escaped string'` para strings
- `true/false` para booleanos
- Números sin quotes
- `'\\xhexdata'` para bytea
- `'json'::jsonb` para JSON

**ON CONFLICT:**
```sql
INSERT INTO schema.table (col1, col2)
VALUES (val1, val2)
ON CONFLICT (pk_col) DO NOTHING;
```

### 5. Models Layer (`internal/models/`)

#### models.go

**Estructuras de Datos:**

```go
Config
├── DatabaseConfig
├── TargetConfig
├── OutputConfig
├── PerformanceConfig
└── LimitsConfig (map)

TableInfo
├── Schema
├── Table
├── []ColumnInfo
└── []PrimaryKeys

RowData
├── Schema
├── Table
├── PrimaryKeys (map)
├── Data (map)
└── Level (int)
```

## Flujo de Datos Completo

```
1. CONFIG LOAD
   config.yml -> Config struct

2. DB CONNECTION
   Config -> database.Client
   -> Pool initialization
   -> Cache initialization

3. PLAN ANALYSIS
   Target table + where
   -> Recursive FK discovery
   -> EstimationPlan

4. USER CONFIRMATION
   Display plan
   Wait for confirmation

5. EXTRACTION
   Target query
   -> Work queue
   -> Worker pool processing
   -> Concurrent FK following
   -> Deduplication
   -> Progress updates
   -> Results collection

6. GENERATION
   RowData[]
   -> Sort by level
   -> Group by table
   -> Format SQL
   -> Generate INSERTs

7. OUTPUT
   SQL string -> File
```

## Optimizaciones

### 1. Connection Pooling
- MaxOpenConns: Límite de conexiones
- MaxIdleConns: Pool de conexiones idle
- ConnMaxLifetime: Rotación de conexiones

### 2. Metadata Caching
- Cachea table info, columns, FKs
- RWMutex para concurrencia
- Reduce queries a information_schema

### 3. Concurrent Workers
- Paraleliza procesamiento de tablas
- Buffered channels reducen contention
- Context propagation para cancelación

### 4. Deduplication
- Map con row keys únicos
- Previene re-procesamiento
- Thread-safe con RWMutex

### 5. Limits System
- Control de data volume
- Previene explosión de datos
- Configurable por tabla

## Concurrency Patterns

### Worker Pool Pattern
```go
// Create channels
workChan := make(chan workItem, bufferSize)
resultChan := make(chan *RowData, bufferSize)

// Start workers
for i := 0; i < numWorkers; i++ {
    go worker(workChan, resultChan)
}

// Send work
for _, item := range workItems {
    workChan <- item
}

// Close and wait
close(workChan)
wg.Wait()
```

### Progress Monitoring
```go
// Non-blocking send
select {
case progressChan <- progress:
default:
    // Skip if channel full
}
```

### Deduplication
```go
// Check
e.extractedMux.RLock()
exists := e.extracted[key]
e.extractedMux.RUnlock()

// Insert
e.extractedMux.Lock()
e.extracted[key] = true
e.extractedMux.Unlock()
```

## Error Handling

1. **Connection Errors**
   - Retry logic en database layer
   - Timeouts configurables
   - Connection pool recuperación

2. **Query Errors**
   - Logged pero continúa
   - No detiene extracción completa
   - Error channel para workers

3. **Context Cancellation**
   - Propagado a todos los workers
   - Limpieza de recursos
   - Timeouts respetados

## Testing Strategy

### Unit Tests
- `database/client_test.go`: DB operations
- `extractor/extractor_test.go`: Extraction logic
- `generator/generator_test.go`: SQL generation

### Integration Tests
- End-to-end con TestContainers
- PostgreSQL real en Docker
- Seed data conocido

### Benchmarks
- Worker pool sizes
- Buffer sizes
- Cache effectiveness

## Performance Considerations

### Memory
- Buffered channels limitan memoria
- Stream processing de rows
- No carga todo en memoria

### CPU
- Worker pool size ajustable
- Balance entre I/O wait y CPU
- Context switching overhead

### Network
- Connection pooling reduce latency
- Batch queries cuando posible
- Metadata cache reduce round-trips

### Database
- Prepared statements donde posible
- Index-aware queries
- Limit clauses para control

## Future Enhancements

1. **Streaming Output**
   - Write SQL as generated
   - Reduce memory footprint

2. **Parallel SQL Writing**
   - Multiple files
   - Chunked output

3. **Smart Query Optimization**
   - Batch FK queries
   - JOIN-based extraction

4. **Progress Persistence**
   - Resume interrupted extractions
   - Checkpoint system

5. **Multi-DB Support**
   - MySQL adapter
   - SQL Server adapter
   - Abstract DB interface
