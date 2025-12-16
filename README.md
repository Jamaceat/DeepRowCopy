# CopyRowDeep 🚀

Una herramienta en Go para copiar filas de PostgreSQL de forma profunda, siguiendo todas las dependencias de claves foráneas en ambas direcciones.

## 🎯 Características

- **Copia Profunda**: Sigue automáticamente todas las relaciones de claves foráneas
- **Bidireccional**: Extrae tanto dependencias (FK hacia otras tablas) como dependientes (FK desde otras tablas)
- **Concurrencia Optimizada**: Usa workers concurrentes con canales de Go para máximo rendimiento
- **Configuración Flexible**: Control granular sobre cuántas filas extraer de cada tabla relacionada
- **SQL Inteligente**: Genera INSERT statements con `ON CONFLICT DO NOTHING` para manejar duplicados
- **Caché de Metadata**: Cachea información de tablas para reducir queries
- **Barra de Progreso**: Visualización en tiempo real del progreso de extracción
- **Pool de Conexiones**: Gestión eficiente de conexiones a la base de datos

## 📦 Instalación

```bash
# Clonar el repositorio
git clone https://github.com/jamaceat/copyrowdeep.git
cd copyrowdeep

# Instalar dependencias
go mod download

# Compilar
go build -o copyrowdeep

# O ejecutar directamente
go run main.go
```

## ⚙️ Configuración

Crea un archivo `config.yml` basado en el ejemplo:

```bash
cp config.example.yml config.yml
```

Ejemplo de configuración:

```yaml
# Conexión a la base de datos
database:
  host: localhost
  port: 5432
  user: postgres
  password: postgres
  database: mydb
  ssl_mode: disable
  max_connections: 25
  max_idle_conns: 10

# Fila objetivo a copiar
target:
  schema: public
  table: users
  where_clause: "id = 123"

# Configuración de salida
output:
  file_path: output.sql
  include_create_table: false
  include_sequences: true

# Optimización de rendimiento
performance:
  enable_concurrency: true
  enable_metadata_cache: true
  workers: 10              # Número de workers concurrentes
  buffer_size: 100         # Tamaño del buffer de canales
  max_rows: 0              # Máximo de filas totales (0 = sin límite)
  timeout_seconds: 300     # Timeout de operación

# Límites por tabla (relaciones uno-a-muchos)
# Las LLAVES son los NOMBRES DE LAS TABLAS
# Los VALORES son la cantidad de filas a extraer
limits:
  # Formato: "nombre_tabla: cantidad"
  public.orders: 5         # Máximo 5 órdenes por usuario
  order_items: -1          # TODAS las order_items (sin límite)
  comments: 3              # Máximo 3 comentarios
  audit_logs: 0            # 0 = OMITIR esta tabla completamente
  
  # Valores especiales:
  # -1 = sin límite (todas las filas)
  # 0 = omitir tabla
  # N > 0 = máximo N filas
  # Por defecto (no especificado): 1 fila
```

## 🚀 Uso

### Comando Básico

```bash
# Usar config.yml por defecto
./copyrowdeep copy

# Especificar archivo de configuración
./copyrowdeep copy --config mi-config.yml
```

### Ejemplo de Flujo

```bash
$ ./copyrowdeep copy

🔌 Connecting to database...
✅ Connected successfully!

📊 Analyzing extraction plan...
   (checking actual data to count tables...)
✓ Analysis complete: found 8 tables

╔════════════════════════════════════════════════════════════╗
║              EXTRACTION PLAN SUMMARY                       ║
╠════════════════════════════════════════════════════════════╣
║ Target Table:      public.users                            ║
║ Tables to process: 8                                       ║
║ Estimated queries: 15                                      ║
║ Dependency levels: 3                                       ║
╠════════════════════════════════════════════════════════════╣
║ Tables involved:                                           ║
║   • public.users                                           ║
║   • public.profiles                                        ║
║   • public.orders                                          ║
║   • public.order_items                                     ║
║   • public.products                                        ║
║   • public.categories                                      ║
║   • public.addresses                                       ║
║   • public.payments                                        ║
╠════════════════════════════════════════════════════════════╣
║ ⚠️  This will perform READ-ONLY operations on the source DB║
║ ℹ️  No data will be modified in the database              ║
╚════════════════════════════════════════════════════════════╝

Do you want to proceed with the extraction? (yes/no): yes

🚀 Starting extraction...
⚡ Using 10 concurrent workers

📦 [██████████████████████████████] 100% | 45 rows | 8 tables | Complete!

✅ Extracted 45 rows (including all dependencies)

📝 Generating SQL statements...
💾 Writing to output.sql...

╔════════════════════════════════════════════════════════════╗
║                    ✅ SUCCESS!                             ║
╠════════════════════════════════════════════════════════════╣
║ SQL file: output.sql                                       ║
║ Rows extracted: 45                                         ║
║ Tables involved: 8                                         ║
╠════════════════════════════════════════════════════════════╣
║ ℹ️  To apply these changes to a target database:          ║
║   psql -h <host> -U <user> -d <db> -f output.sql          ║
╚════════════════════════════════════════════════════════════╝
```

## 📄 Archivo SQL Generado

El archivo SQL generado incluye:

1. **Orden de Dependencias**: Las filas se ordenan por nivel de dependencia (dependencias primero)
2. **INSERT con ON CONFLICT**: Maneja duplicados automáticamente
3. **Agrupación por Tabla**: Las inserciones se agrupan por tabla para mejor legibilidad
4. **Actualizaciones de Secuencias**: Opcional, para evitar conflictos de IDs

Ejemplo de salida:

```sql
-- Generated by CopyRowDeep
-- Deep copy SQL with dependency resolution

BEGIN;

-- Inserting 1 row(s) into public.categories
INSERT INTO public.categories (id, name, description) 
VALUES (1, 'Electronics', 'Electronic devices') 
ON CONFLICT (id) DO NOTHING;

-- Inserting 2 row(s) into public.products
INSERT INTO public.products (id, category_id, name, price) 
VALUES (10, 1, 'Laptop', 999.99) 
ON CONFLICT (id) DO NOTHING;

INSERT INTO public.products (id, category_id, name, price) 
VALUES (11, 1, 'Mouse', 29.99) 
ON CONFLICT (id) DO NOTHING;

-- Inserting 1 row(s) into public.users
INSERT INTO public.users (id, email, name, created_at) 
VALUES (123, 'user@example.com', 'John Doe', '2024-01-15 10:30:00') 
ON CONFLICT (id) DO NOTHING;

-- Sequence updates
SELECT setval('public.categories_id_seq', (SELECT COALESCE(MAX(id), 1) FROM public.categories), true);
SELECT setval('public.products_id_seq', (SELECT COALESCE(MAX(id), 1) FROM public.products), true);

COMMIT;
```

## 🏗️ Arquitectura

### Estructura del Proyecto

```
copyrowdeep/
├── cmd/                    # Comandos CLI (Cobra)
│   ├── root.go            # Comando raíz
│   ├── copy.go            # Comando de copia
│   └── version.go         # Versión
├── internal/
│   ├── database/          # Cliente de base de datos
│   │   └── client.go      # Pool de conexiones y caché
│   ├── extractor/         # Extractor concurrente
│   │   └── extractor.go   # Lógica de extracción profunda
│   ├── generator/         # Generador de SQL
│   │   └── generator.go   # Generación de INSERT statements
│   └── models/            # Modelos de datos
│       └── models.go      # Estructuras de configuración y datos
├── config.example.yml     # Ejemplo de configuración
├── go.mod                 # Dependencias de Go
├── main.go                # Punto de entrada
└── README.md              # Esta documentación
```

### Componentes Principales

#### 1. Database Client (`internal/database`)
- Pool de conexiones con `database/sql`
- Caché de metadata (tablas, columnas, claves foráneas)
- Queries thread-safe con mutex

#### 2. Extractor (`internal/extractor`)
- **Workers Concurrentes**: Pool de goroutines que procesan tablas en paralelo
- **Canales**: Comunicación entre workers usando canales buffered
- **Deduplicación**: Map thread-safe para evitar extraer la misma fila múltiples veces
- **Seguimiento Profundo**: Sigue FK en ambas direcciones recursivamente
- **Límites Configurables**: Respeta límites por tabla para relaciones uno-a-muchos

#### 3. Generator (`internal/generator`)
- Ordena filas por nivel de dependencia
- Genera INSERT statements con ON CONFLICT
- Formatea valores según el tipo de datos PostgreSQL
- Opcional: genera CREATE TABLE y actualizaciones de secuencias

## 🔧 Características Avanzadas

### Límites por Tabla

El campo `limits` en la configuración controla **cuántas filas extraer de cada tabla relacionada**. Las **llaves** son los **nombres de las tablas** y los **valores** son el número de filas a extraer.

#### Formato

```yaml
limits:
  nombre_tabla: cantidad
  # o con schema completo:
  schema.tabla: cantidad
```

#### Valores Especiales

- **`-1`**: Sin límite, extrae **TODAS** las filas de esa tabla
- **`0`**: **OMITE** la tabla completamente (no extrae ninguna fila)
- **`N > 0`**: Extrae máximo **N filas** de esa tabla
- **Sin especificar**: Por defecto extrae **1 fila**

#### Ejemplos

```yaml
limits:
  # TODAS las órdenes del usuario (sin límite)
  orders: -1
  
  # TODOS los items de cada orden
  order_items: -1
  
  # Máximo 5 direcciones
  addresses: 5
  
  # Máximo 3 comentarios
  comments: 3
  
  # OMITIR tablas de auditoría (no queremos logs)
  audit_logs: 0
  activity_logs: 0
  sessions: 0
  
  # Con schema completo
  public.orders: 10
  public.users: 1
  
  # Tablas no especificadas: por defecto 1 fila
  # profiles: 1 (implícito)
```

#### Cómo Funciona

1. **Búsqueda de límite**: Cuando encuentra una relación, busca el límite en este orden:
   - Primero: `schema.tabla` (ej: `public.orders`)
   - Segundo: `tabla` (ej: `orders`)
   - Por defecto: `1` si no está especificado

2. **Aplicación**: 
   - Si `users` tiene muchos `orders` y configuras `orders: 5`, tomará máximo 5 órdenes
   - Si configuras `orders: -1`, tomará todas las órdenes del usuario
   - Si configuras `orders: 0`, no tomará ninguna orden

3. **Ejemplo práctico**:
   ```yaml
   target:
     table: users
     where_clause: "id = 123"
   
   limits:
     orders: -1        # Todas las órdenes del usuario 123
     order_items: -1   # Todos los items de cada orden
     payments: 5       # Máximo 5 pagos
     audit_logs: 0     # Sin logs
   ```
   
   Resultado: Usuario + todas sus órdenes + todos los items + máximo 5 pagos (sin logs)

### Concurrencia

El sistema usa un patrón de worker pool:

```
                    Work Queue
                        ↓
    ┌─────────────────────────────────────┐
    │   Worker 1   Worker 2   Worker N    │
    └─────────────────────────────────────┘
                        ↓
                  Result Channel
                        ↓
                   Collector
```

- **Workers**: Procesan tablas en paralelo
- **Canales Buffered**: Evitan bloqueos
- **Deduplicación**: Map compartido con RWMutex
- **Progreso**: Canal dedicado para updates en tiempo real

### Caché de Metadata

Reduce queries repetitivos:

```go
// Primera vez: query a information_schema
tableInfo := client.GetTableInfo("public", "users")

// Llamadas subsecuentes: retorna desde caché
tableInfo := client.GetTableInfo("public", "users") // Instantáneo
```

## 🎓 Mejores Prácticas

### 1. Ajustar Workers según Carga

```yaml
# Base de datos local
performance:
  workers: 10

# Base de datos remota con alta latencia
performance:
  workers: 20

# Base de datos con pocos recursos
performance:
  workers: 3
```

### 2. Usar Límites Apropiados

```yaml
limits:
  # Tablas transaccionales: limitar
  orders: 5
  
  # Tablas de referencia: más permisivo
  product_details: 1
  
  # Tablas de log/auditoría: omitir
  access_logs: 0
  activity_logs: 0
```

### 3. Timeout para Queries Grandes

```yaml
performance:
  timeout_seconds: 600  # 10 minutos para datasets grandes
```

### 4. Max Rows para Protección

```yaml
performance:
  max_rows: 1000  # Evitar extracciones masivas accidentales
```

## 📚 Dependencias

- `github.com/lib/pq` - Driver PostgreSQL
- `github.com/spf13/cobra` - Framework CLI
- `gopkg.in/yaml.v3` - Parser YAML

## 🤝 Contribuir

Las contribuciones son bienvenidas! Por favor:

1. Fork el proyecto
2. Crea una rama para tu feature (`git checkout -b feature/amazing-feature`)
3. Commit tus cambios (`git commit -m 'Add amazing feature'`)
4. Push a la rama (`git push origin feature/amazing-feature`)
5. Abre un Pull Request

## 📝 Licencia

Este proyecto está bajo la licencia MIT.

## 🙏 Créditos

Desarrollado por [jamaceat](https://github.com/jamaceat)

## 🐛 Reportar Bugs

Si encuentras un bug, por favor abre un issue en GitHub con:
- Descripción del problema
- Pasos para reproducirlo
- Versión de Go y PostgreSQL
- Archivo de configuración (sin credenciales)

## 🗺️ Roadmap

- [ ] Soporte para otros motores de BD (MySQL, SQL Server)
- [ ] Web UI interactiva
- [ ] Exportación a múltiples formatos (JSON, CSV)
- [ ] Visualización de grafo de dependencias
- [ ] Modo dry-run más detallado
- [ ] Tests unitarios completos
- [ ] Benchmarks de rendimiento

---

**¡Feliz copia profunda! 🚀**
