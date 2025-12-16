package models

// Config represents the application configuration
type Config struct {
	Database    DatabaseConfig    `yaml:"database"`
	Target      TargetConfig      `yaml:"target"`
	Output      OutputConfig      `yaml:"output"`
	Performance PerformanceConfig `yaml:"performance"`
	Limits      LimitsConfig      `yaml:"limits"`
}

// DatabaseConfig holds database connection settings
type DatabaseConfig struct {
	Host           string `yaml:"host"`
	Port           int    `yaml:"port"`
	User           string `yaml:"user"`
	Password       string `yaml:"password"`
	Database       string `yaml:"database"`
	SSLMode        string `yaml:"ssl_mode"`
	MaxConnections int    `yaml:"max_connections"`
	MaxIdleConns   int    `yaml:"max_idle_conns"`
}

// TargetConfig specifies the target table and row to copy
type TargetConfig struct {
	Schema      string `yaml:"schema"`
	Table       string `yaml:"table"`
	WhereClause string `yaml:"where_clause"`
}

// OutputConfig controls the output SQL file
type OutputConfig struct {
	FilePath           string `yaml:"file_path"`
	IncludeCreateTable bool   `yaml:"include_create_table"`
	IncludeSequences   bool   `yaml:"include_sequences"`
}

// PerformanceConfig contains performance tuning options
type PerformanceConfig struct {
	EnableConcurrency   bool `yaml:"enable_concurrency"`
	EnableMetadataCache bool `yaml:"enable_metadata_cache"`
	Workers             int  `yaml:"workers"`
	BufferSize          int  `yaml:"buffer_size"`
	MaxRows             int  `yaml:"max_rows"`
	TimeoutSeconds      int  `yaml:"timeout_seconds"`
}

// LimitsConfig allows configuration of how many related rows to fetch
// Key is "schema.table" or just "table", value is max rows to fetch
type LimitsConfig map[string]int

// TableInfo represents metadata about a database table
type TableInfo struct {
	Schema      string
	Table       string
	Columns     []ColumnInfo
	PrimaryKeys []string
}

// ColumnInfo represents metadata about a table column
type ColumnInfo struct {
	Name         string
	DataType     string
	IsNullable   bool
	DefaultValue *string
}

// ForeignKey represents a foreign key relationship
type ForeignKey struct {
	ConstraintName string
	SourceSchema   string
	SourceTable    string
	SourceColumn   string
	TargetSchema   string
	TargetTable    string
	TargetColumn   string
}

// RowData represents a single row from a table
type RowData struct {
	Schema      string
	Table       string
	PrimaryKeys map[string]interface{}
	Data        map[string]interface{}
	Level       int // Dependency level (0 = target row, 1+ = dependencies)
}

// ExtractionPlan represents the analysis of what will be extracted
type ExtractionPlan struct {
	TargetTable      TableRef
	EstimatedTables  []string
	EstimatedQueries int
	DependencyLevels int
}

// TableRef is a simple reference to a table
type TableRef struct {
	Schema string
	Table  string
}

// Progress represents extraction progress
type Progress struct {
	RowsExtracted   int
	TablesProcessed int
	CurrentTable    string
}
