# Inicio Rápido - CopyRowDeep

## 1. Instalación

```bash
# Clonar
git clone https://github.com/jamaceat/copyrowdeep.git
cd copyrowdeep

# Instalar dependencias
go mod download

# Compilar
make build
# O simplemente: go build -o copyrowdeep main.go
```

## 2. Configuración

```bash
# Copiar ejemplo de configuración
cp config.example.yml config.yml

# Editar con tus datos
nano config.yml
```

Configuración mínima:

```yaml
database:
  host: localhost
  port: 5432
  user: tu_usuario
  password: tu_password
  database: tu_base_datos

target:
  schema: public
  table: users
  where_clause: "id = 123"

output:
  file_path: output.sql

performance:
  enable_concurrency: true
  workers: 10
```

## 3. Ejecución

```bash
# Ejecutar
./copyrowdeep copy

# O con archivo de configuración personalizado
./copyrowdeep copy --config mi-config.yml
```

## 4. Aplicar el SQL Generado

```bash
# En tu base de datos objetivo
psql -h localhost -U usuario -d base_datos -f output.sql

# O con Docker
docker exec -i postgres_container psql -U usuario -d base_datos < output.sql
```

## Ejemplo Completo

```bash
# 1. Configurar
cat > config.yml <<EOF
database:
  host: localhost
  port: 5432
  user: postgres
  password: secret
  database: production_db

target:
  schema: public
  table: orders
  where_clause: "id = 12345"

output:
  file_path: order_12345.sql

performance:
  workers: 5

limits:
  order_items: 100
  payments: 10
  audit_logs: 0
EOF

# 2. Extraer
./copyrowdeep copy

# 3. Revisar SQL generado
cat order_12345.sql

# 4. Aplicar a staging
psql -h staging-db -U postgres -d staging < order_12345.sql
```

## Casos de Uso Comunes

### 1. Copiar un Usuario con Todos sus Datos

```yaml
target:
  table: users
  where_clause: "email = 'user@example.com'"

limits:
  orders: 50
  addresses: 10
  wishlists: 5
```

### 2. Copiar una Orden Específica

```yaml
target:
  table: orders
  where_clause: "order_number = 'ORD-2024-001'"

limits:
  order_items: 0  # Todas las items
  shipments: 0    # Todos los envíos
```

### 3. Copiar Datos de Testing

```yaml
target:
  table: test_cases
  where_clause: "category = 'regression'"

performance:
  max_rows: 1000  # Limitar total de filas
  workers: 20     # Más concurrencia

limits:
  test_results: 5
  test_logs: 0    # Omitir logs
```

## Troubleshooting

### Error de conexión

```bash
# Verificar conectividad
psql -h localhost -U postgres -d mydb -c "SELECT 1"
```

### Timeout

```yaml
performance:
  timeout_seconds: 600  # Aumentar a 10 minutos
```

### Memoria alta

```yaml
performance:
  workers: 3        # Reducir workers
  buffer_size: 50   # Reducir buffer
  max_rows: 5000    # Limitar filas totales
```

### SQL muy grande

```yaml
limits:
  # Limitar tablas problemáticas
  logs: 0
  audit_trail: 0
  sessions: 1
```
