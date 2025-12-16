package database

import (
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/jamaceat/copyrowdeep/internal/models"
	_ "github.com/lib/pq"
)

// Client represents a database client with connection pooling and metadata caching
type Client struct {
	db     *sql.DB
	config models.DatabaseConfig

	// Metadata cache
	metadataCache      map[string]*models.TableInfo
	foreignKeysCache   map[string][]models.ForeignKey
	referencingFKCache map[string][]models.ForeignKey
	cacheMutex         sync.RWMutex
	cacheEnabled       bool
}

// NewClient creates a new database client
func NewClient(config models.DatabaseConfig) (*Client, error) {
	connStr := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		config.Host, config.Port, config.User, config.Password,
		config.Database, config.SSLMode,
	)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Set connection pool settings
	db.SetMaxOpenConns(config.MaxConnections)
	db.SetMaxIdleConns(config.MaxIdleConns)
	db.SetConnMaxLifetime(time.Minute * 5)

	// Test connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &Client{
		db:                 db,
		config:             config,
		metadataCache:      make(map[string]*models.TableInfo),
		foreignKeysCache:   make(map[string][]models.ForeignKey),
		referencingFKCache: make(map[string][]models.ForeignKey),
		cacheEnabled:       true,
	}, nil
}

// Close closes the database connection
func (c *Client) Close() error {
	return c.db.Close()
}

// DB returns the underlying database connection
func (c *Client) DB() *sql.DB {
	return c.db
}

// EnableCache enables or disables metadata caching
func (c *Client) EnableCache(enabled bool) {
	c.cacheEnabled = enabled
}

// GetTableInfo retrieves metadata about a table
func (c *Client) GetTableInfo(schema, table string) (*models.TableInfo, error) {
	cacheKey := fmt.Sprintf("%s.%s", schema, table)

	// Check cache
	if c.cacheEnabled {
		c.cacheMutex.RLock()
		if info, ok := c.metadataCache[cacheKey]; ok {
			c.cacheMutex.RUnlock()
			return info, nil
		}
		c.cacheMutex.RUnlock()
	}

	// Query table columns
	query := `
		SELECT 
			column_name,
			data_type,
			is_nullable,
			column_default
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2
		ORDER BY ordinal_position
	`

	rows, err := c.db.Query(query, schema, table)
	if err != nil {
		return nil, fmt.Errorf("failed to query columns: %w", err)
	}
	defer rows.Close()

	var columns []models.ColumnInfo
	for rows.Next() {
		var col models.ColumnInfo
		var isNullable string
		var defaultValue sql.NullString

		if err := rows.Scan(&col.Name, &col.DataType, &isNullable, &defaultValue); err != nil {
			return nil, fmt.Errorf("failed to scan column: %w", err)
		}

		col.IsNullable = isNullable == "YES"
		if defaultValue.Valid {
			col.DefaultValue = &defaultValue.String
		}

		columns = append(columns, col)
	}

	if len(columns) == 0 {
		return nil, fmt.Errorf("table %s.%s not found or has no columns", schema, table)
	}

	// Query primary keys
	pkQuery := `
		SELECT a.attname
		FROM pg_index i
		JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
		WHERE i.indrelid = $1::regclass AND i.indisprimary
	`

	pkRows, err := c.db.Query(pkQuery, fmt.Sprintf("%s.%s", schema, table))
	if err != nil {
		return nil, fmt.Errorf("failed to query primary keys: %w", err)
	}
	defer pkRows.Close()

	var primaryKeys []string
	for pkRows.Next() {
		var pk string
		if err := pkRows.Scan(&pk); err != nil {
			return nil, fmt.Errorf("failed to scan primary key: %w", err)
		}
		primaryKeys = append(primaryKeys, pk)
	}

	info := &models.TableInfo{
		Schema:      schema,
		Table:       table,
		Columns:     columns,
		PrimaryKeys: primaryKeys,
	}

	// Cache the result
	if c.cacheEnabled {
		c.cacheMutex.Lock()
		c.metadataCache[cacheKey] = info
		c.cacheMutex.Unlock()
	}

	return info, nil
}

// GetForeignKeys retrieves all foreign keys FROM this table TO other tables
func (c *Client) GetForeignKeys(schema, table string) ([]models.ForeignKey, error) {
	cacheKey := fmt.Sprintf("%s.%s", schema, table)

	// Check cache
	if c.cacheEnabled {
		c.cacheMutex.RLock()
		if fks, ok := c.foreignKeysCache[cacheKey]; ok {
			c.cacheMutex.RUnlock()
			return fks, nil
		}
		c.cacheMutex.RUnlock()
	}

	query := `
		SELECT
			tc.constraint_name,
			tc.table_schema AS source_schema,
			tc.table_name AS source_table,
			kcu.column_name AS source_column,
			ccu.table_schema AS target_schema,
			ccu.table_name AS target_table,
			ccu.column_name AS target_column
		FROM information_schema.table_constraints AS tc
		JOIN information_schema.key_column_usage AS kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_schema = kcu.table_schema
		JOIN information_schema.constraint_column_usage AS ccu
			ON ccu.constraint_name = tc.constraint_name
			AND ccu.table_schema = tc.table_schema
		WHERE tc.constraint_type = 'FOREIGN KEY'
			AND tc.table_schema = $1
			AND tc.table_name = $2
	`

	rows, err := c.db.Query(query, schema, table)
	if err != nil {
		return nil, fmt.Errorf("failed to query foreign keys: %w", err)
	}
	defer rows.Close()

	var fks []models.ForeignKey
	for rows.Next() {
		var fk models.ForeignKey
		if err := rows.Scan(
			&fk.ConstraintName,
			&fk.SourceSchema, &fk.SourceTable, &fk.SourceColumn,
			&fk.TargetSchema, &fk.TargetTable, &fk.TargetColumn,
		); err != nil {
			return nil, fmt.Errorf("failed to scan foreign key: %w", err)
		}
		fks = append(fks, fk)
	}

	// Cache the result
	if c.cacheEnabled {
		c.cacheMutex.Lock()
		c.foreignKeysCache[cacheKey] = fks
		c.cacheMutex.Unlock()
	}

	return fks, nil
}

// GetReferencingForeignKeys retrieves all foreign keys FROM other tables TO this table
func (c *Client) GetReferencingForeignKeys(schema, table string) ([]models.ForeignKey, error) {
	cacheKey := fmt.Sprintf("%s.%s", schema, table)

	// Check cache
	if c.cacheEnabled {
		c.cacheMutex.RLock()
		if fks, ok := c.referencingFKCache[cacheKey]; ok {
			c.cacheMutex.RUnlock()
			return fks, nil
		}
		c.cacheMutex.RUnlock()
	}

	query := `
		SELECT
			tc.constraint_name,
			tc.table_schema AS source_schema,
			tc.table_name AS source_table,
			kcu.column_name AS source_column,
			ccu.table_schema AS target_schema,
			ccu.table_name AS target_table,
			ccu.column_name AS target_column
		FROM information_schema.table_constraints AS tc
		JOIN information_schema.key_column_usage AS kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_schema = kcu.table_schema
		JOIN information_schema.constraint_column_usage AS ccu
			ON ccu.constraint_name = tc.constraint_name
			AND ccu.table_schema = tc.table_schema
		WHERE tc.constraint_type = 'FOREIGN KEY'
			AND ccu.table_schema = $1
			AND ccu.table_name = $2
	`

	rows, err := c.db.Query(query, schema, table)
	if err != nil {
		return nil, fmt.Errorf("failed to query referencing foreign keys: %w", err)
	}
	defer rows.Close()

	var fks []models.ForeignKey
	for rows.Next() {
		var fk models.ForeignKey
		if err := rows.Scan(
			&fk.ConstraintName,
			&fk.SourceSchema, &fk.SourceTable, &fk.SourceColumn,
			&fk.TargetSchema, &fk.TargetTable, &fk.TargetColumn,
		); err != nil {
			return nil, fmt.Errorf("failed to scan foreign key: %w", err)
		}
		fks = append(fks, fk)
	}

	// Cache the result
	if c.cacheEnabled {
		c.cacheMutex.Lock()
		c.referencingFKCache[cacheKey] = fks
		c.cacheMutex.Unlock()
	}

	return fks, nil
}

// QueryRows queries rows from a table with an optional WHERE clause
func (c *Client) QueryRows(schema, table, whereClause string, limit int) ([]map[string]interface{}, error) {
	query := fmt.Sprintf("SELECT * FROM %s.%s", schema, table)

	if whereClause != "" {
		query += " WHERE " + whereClause
	}

	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	rows, err := c.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query rows: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	var results []map[string]interface{}
	for rows.Next() {
		// Create a slice of interface{} to hold each column value
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Create a map for this row
		rowMap := make(map[string]interface{})
		for i, col := range columns {
			val := values[i]
			// Convert []byte to string for easier handling
			if b, ok := val.([]byte); ok {
				rowMap[col] = string(b)
			} else {
				rowMap[col] = val
			}
		}

		results = append(results, rowMap)
	}

	return results, nil
}
