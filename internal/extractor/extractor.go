package extractor

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jamaceat/copyrowdeep/internal/database"
	"github.com/jamaceat/copyrowdeep/internal/models"
)

// workItem represents a work item for extraction
type workItem struct {
	schema      string
	table       string
	whereClause string
	level       int
}

// Extractor handles deep extraction of rows with their dependencies
type Extractor struct {
	client      *database.Client
	workers     int
	maxRows     int
	limits      models.LimitsConfig
	minimalMode bool // If true, only follow outgoing FKs (no incoming)

	// Target tracking for minimal mode
	targetSchema  string
	targetTable   string
	targetRowKeys map[string]bool // Keys of original WHERE rows

	// Progress tracking
	progressChan    chan models.Progress
	progressMux     sync.Mutex
	rowCount        int
	tableCount      int
	currentTable    string
	processedTables map[string]bool // Track unique tables

	// Deduplication
	extracted    map[string]bool
	extractedMux sync.RWMutex

	// Verbose logging
	logFunc func(string, ...interface{})
}

// NewExtractor creates a new extractor with default settings
func NewExtractor(client *database.Client) *Extractor {
	return NewExtractorWithWorkers(client, 1)
}

// NewExtractorWithWorkers creates a new extractor with specified number of workers
func NewExtractorWithWorkers(client *database.Client, workers int) *Extractor {
	if workers < 1 {
		workers = 1
	}

	return &Extractor{
		client:          client,
		workers:         workers,
		progressChan:    make(chan models.Progress, 100),
		extracted:       make(map[string]bool),
		processedTables: make(map[string]bool),
		limits:          make(models.LimitsConfig),
	}
}

// SetMaxRows sets the maximum total rows to extract (0 = unlimited)
func (e *Extractor) SetMaxRows(max int) {
	e.maxRows = max
}

// SetLimits sets the limits configuration
func (e *Extractor) SetLimits(limits models.LimitsConfig) {
	e.limits = limits
}

// SetLogFunc sets the verbose logging function
func (e *Extractor) SetLogFunc(logFunc func(string, ...interface{})) {
	e.logFunc = logFunc
}

// SetMinimalMode enables or disables minimal mode (only outgoing FKs)
func (e *Extractor) SetMinimalMode(enabled bool) {
	e.minimalMode = enabled
}

// log calls the log function if it's set
func (e *Extractor) log(format string, args ...interface{}) {
	if e.logFunc != nil {
		e.logFunc(format, args...)
	}
}

// GetProgressChannel returns the progress channel
func (e *Extractor) GetProgressChannel() <-chan models.Progress {
	return e.progressChan
}

// AnalyzeExtractionPlan analyzes what will be extracted without actually extracting
func (e *Extractor) AnalyzeExtractionPlan(schema, table, whereClause string) (*models.ExtractionPlan, error) {
	plan := &models.ExtractionPlan{
		TargetTable: models.TableRef{Schema: schema, Table: table},
	}

	e.log("Building dependency graph for %s.%s...", schema, table)

	// Build dependency graph
	visited := make(map[string]bool)
	maxLevel := 0

	var analyze func(s, t string, level int) error
	analyze = func(s, t string, level int) error {
		key := fmt.Sprintf("%s.%s", s, t)
		if visited[key] {
			e.log("  [Level %d] %s (already visited)", level, key)
			return nil
		}
		visited[key] = true

		e.log("  [Level %d] Analyzing %s...", level, key)

		if level > maxLevel {
			maxLevel = level
		}

		plan.EstimatedTables = append(plan.EstimatedTables, key)
		plan.EstimatedQueries++

		// Get foreign keys (dependencies we need to follow)
		fks, err := e.client.GetForeignKeys(s, t)
		if err != nil {
			return err
		}

		if len(fks) > 0 {
			e.log("    → Found %d outgoing FK(s) (dependencies)", len(fks))
		}
		for _, fk := range fks {
			e.log("      FK: %s.%s → %s.%s", fk.SourceSchema, fk.SourceTable, fk.TargetSchema, fk.TargetTable)
			if err := analyze(fk.TargetSchema, fk.TargetTable, level+1); err != nil {
				return err
			}
		}

		// Get referencing foreign keys (tables that reference this one)
		// Skip in minimal mode (only follow outgoing FKs)
		if !e.minimalMode {
			refFks, err := e.client.GetReferencingForeignKeys(s, t)
			if err != nil {
				return err
			}

			if len(refFks) > 0 {
				e.log("    ← Found %d incoming FK(s) (dependents)", len(refFks))
			}
			for _, fk := range refFks {
				e.log("      FK: %s.%s ← %s.%s", fk.TargetSchema, fk.TargetTable, fk.SourceSchema, fk.SourceTable)
				if err := analyze(fk.SourceSchema, fk.SourceTable, level+1); err != nil {
					return err
				}
			}
		}

		return nil
	}

	if err := analyze(schema, table, 0); err != nil {
		return nil, err
	}

	plan.DependencyLevels = maxLevel + 1

	e.log("Analysis complete: %d tables, %d levels", len(plan.EstimatedTables), plan.DependencyLevels)

	return plan, nil
}

// ExtractWithContext extracts a row and all its dependencies with context support
func (e *Extractor) ExtractWithContext(ctx context.Context, schema, table, whereClause string, verbose bool) ([]*models.RowData, error) {
	defer close(e.progressChan)

	// Query initial rows
	rows, err := e.client.QueryRows(schema, table, whereClause, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to query target rows: %w", err)
	}

	if len(rows) == 0 {
		return nil, fmt.Errorf("no rows found matching criteria")
	}

	// Get table info to identify primary keys
	tableInfo, err := e.client.GetTableInfo(schema, table)
	if err != nil {
		return nil, err
	}

	// Store target table info for minimal mode
	e.targetSchema = schema
	e.targetTable = table
	e.targetRowKeys = make(map[string]bool)

	// Create work queue and result collector with large buffers
	workChan := make(chan workItem, 100000) // Very large buffer
	resultChan := make(chan *models.RowData, 100000)
	errorChan := make(chan error, e.workers)

	var wg sync.WaitGroup
	var pendingWork int32 // Atomic counter

	// Start workers
	for i := 0; i < e.workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for work := range workChan {
				if verbose {
					fmt.Printf("[WORKER %d] Processing: %s.%s (pending=%d)\n", workerID, work.schema, work.table, atomic.LoadInt32(&pendingWork))
				}

				// Check context
				select {
				case <-ctx.Done():
					atomic.AddInt32(&pendingWork, -1)
					return
				default:
				}

				// Check if we've hit the max rows limit
				if e.maxRows > 0 {
					e.extractedMux.RLock()
					count := len(e.extracted)
					e.extractedMux.RUnlock()
					if count >= e.maxRows {
						atomic.AddInt32(&pendingWork, -1)
						continue
					}
				}

				// Get limit for this table
				limit := e.getTableLimit(work.schema, work.table)
				if limit == 0 {
					atomic.AddInt32(&pendingWork, -1)
					continue // Skip this table
				}

				if err := e.processWork(ctx, work, workChan, resultChan, limit, &pendingWork); err != nil {
					select {
					case errorChan <- err:
					default:
					}
				}

				// Decrement work counter AFTER processing complete
				pending := atomic.AddInt32(&pendingWork, -1)
				if verbose {
					fmt.Printf("[WORKER %d] Done: %s.%s (pending=%d)\n", workerID, work.schema, work.table, pending)
				}
			}
		}(i)
	}

	// Result collector
	var results []*models.RowData
	var collectorWg sync.WaitGroup
	collectorWg.Add(1)
	go func() {
		defer collectorWg.Done()
		for row := range resultChan {
			results = append(results, row)
		}
	}()

	// Queue initial rows
	for _, row := range rows {
		pks := make(map[string]interface{})
		for _, pkCol := range tableInfo.PrimaryKeys {
			if val, ok := row[pkCol]; ok {
				pks[pkCol] = val
			}
		}

		rowData := &models.RowData{
			Schema:      schema,
			Table:       table,
			PrimaryKeys: pks,
			Data:        row,
			Level:       0,
		}

		// Add to results
		resultChan <- rowData

		// Store original target row keys for minimal mode
		targetKey := e.makeRowKey(schema, table, pks)
		e.targetRowKeys[targetKey] = true

		// Mark as extracted
		rowKey := e.getRowKey(rowData)
		e.extractedMux.Lock()
		e.extracted[rowKey] = true
		e.extractedMux.Unlock()

		// Update progress
		e.updateProgress(schema + "." + table)

		// Queue dependencies
		atomic.AddInt32(&pendingWork, 1)
		workChan <- workItem{
			schema:      schema,
			table:       table,
			whereClause: e.buildWhereFromRow(tableInfo, row),
			level:       0,
		}
	}

	// Wait for all pending work to complete
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		pending := atomic.LoadInt32(&pendingWork)
		if pending == 0 {
			if verbose {
				fmt.Printf("[VERBOSE] All work complete (pending=0), closing channels\n")
			}
			break
		}

		select {
		case <-ctx.Done():
			if verbose {
				fmt.Printf("[VERBOSE] Context cancelled (pending=%d)\n", pending)
			}
			close(workChan)
			wg.Wait()
			close(resultChan)
			collectorWg.Wait()
			return nil, ctx.Err()
		case <-ticker.C:
			if verbose {
				fmt.Printf("[VERBOSE] Waiting... pending=%d\n", pending)
			}
		default:
			time.Sleep(50 * time.Millisecond)
		}
	}

	// Close work channel and wait for workers
	close(workChan)
	wg.Wait()

	// Close result channel and wait for collector
	close(resultChan)
	collectorWg.Wait()

	// Check for errors
	select {
	case err := <-errorChan:
		return nil, err
	default:
	}

	return results, nil
}

// processWork processes a single work item
func (e *Extractor) processWork(ctx context.Context, work workItem, workChan chan<- workItem, resultChan chan<- *models.RowData, limit int, pendingWork *int32) error {
	// Check context
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	// Get foreign keys (tables this table depends on)
	fks, err := e.client.GetForeignKeys(work.schema, work.table)
	if err != nil {
		return err
	}

	// Skip if no where clause (nothing to query)
	if work.whereClause == "" {
		return nil
	}

	// Query current table with limit
	rows, err := e.client.QueryRows(work.schema, work.table, work.whereClause, limit)
	if err != nil {
		return err
	}

	e.log("    Queried %s.%s: found %d row(s)", work.schema, work.table, len(rows))

	// Extract foreign key dependencies
	for _, row := range rows {
		for _, fk := range fks {
			if val, ok := row[fk.SourceColumn]; ok && val != nil {
				targetTableInfo, err := e.client.GetTableInfo(fk.TargetSchema, fk.TargetTable)
				if err != nil {
					continue
				}

				// Build where clause for the referenced row
				whereClause := fmt.Sprintf("%s = %v", fk.TargetColumn, e.formatValue(val))

				// Query the referenced row
				refRows, err := e.client.QueryRows(fk.TargetSchema, fk.TargetTable, whereClause, 1)
				if err != nil {
					continue
				}

				for _, refRow := range refRows {
					pks := make(map[string]interface{})
					for _, pkCol := range targetTableInfo.PrimaryKeys {
						if v, ok := refRow[pkCol]; ok {
							pks[pkCol] = v
						}
					}

					rowData := &models.RowData{
						Schema:      fk.TargetSchema,
						Table:       fk.TargetTable,
						PrimaryKeys: pks,
						Data:        refRow,
						Level:       work.level + 1,
					}

					// Check if already extracted
					rowKey := e.getRowKey(rowData)
					e.extractedMux.Lock()
					if !e.extracted[rowKey] {
						e.extracted[rowKey] = true
						// Increment counter BEFORE unlock to ensure it's counted
						atomic.AddInt32(pendingWork, 1)
						e.extractedMux.Unlock()

						// Send result
						resultChan <- rowData
						e.updateProgress(fk.TargetSchema + "." + fk.TargetTable)

						// Queue for further processing
						workChan <- workItem{
							schema:      fk.TargetSchema,
							table:       fk.TargetTable,
							whereClause: e.buildWhereFromRow(targetTableInfo, refRow),
							level:       work.level + 1,
						}
					} else {
						e.extractedMux.Unlock()
					}
				}
			}
		}
	}

	// Get referencing foreign keys (tables that reference this table)
	// Skip in minimal mode (only follow outgoing FKs)
	if !e.minimalMode {
		refFks, err := e.client.GetReferencingForeignKeys(work.schema, work.table)
		if err != nil {
			return err
		}

		// Process referencing tables (tables that point to this one)
		for _, fk := range refFks {
			// For incoming FKs, get limit but use 999999 (unlimited) unless explicitly set to 0
			refLimit := e.getTableLimit(fk.SourceSchema, fk.SourceTable)
			if refLimit == 0 {
				e.log("    Skipping %s.%s (limit=0)", fk.SourceSchema, fk.SourceTable)
				continue
			}
			// For incoming FKs, if limit is 1 (default), treat as unlimited
			// User should explicitly set a limit if they want to restrict incoming references
			if refLimit == 1 {
				refLimit = 999999 // Effectively unlimited
			}

			refTableInfo, err := e.client.GetTableInfo(fk.SourceSchema, fk.SourceTable)
			if err != nil {
				e.log("    Error getting table info for %s.%s: %v", fk.SourceSchema, fk.SourceTable, err)
				continue
			}

			// Process each row from current table to find referencing rows
			for _, row := range rows {
				if val, ok := row[fk.TargetColumn]; ok && val != nil {
					// Build where clause: fk.SourceColumn = val
					refWhereClause := fmt.Sprintf("%s = %v", fk.SourceColumn, e.formatValue(val))

					refRows, err := e.client.QueryRows(fk.SourceSchema, fk.SourceTable, refWhereClause, refLimit)
					if err != nil {
						e.log("    Error querying %s.%s: %v", fk.SourceSchema, fk.SourceTable, err)
						continue
					}

					e.log("    Found %d referencing row(s) in %s.%s", len(refRows), fk.SourceSchema, fk.SourceTable)

					for _, refRow := range refRows {
						// Try to add, but ignore if channels are closed (context still active)
						if !e.addRowIfNew(ctx, fk.SourceSchema, fk.SourceTable, refTableInfo, refRow, work.level+1, workChan, resultChan, pendingWork) {
							// Only return error if context is actually done
							select {
							case <-ctx.Done():
								return ctx.Err()
							default:
								// Channels might be closed but context is still active, continue
							}
						}
					}
				}
			}
		}
	}

	return nil
}

// makeRowKey creates a unique key for a row based on schema, table, and PKs
func (e *Extractor) makeRowKey(schema, table string, pks map[string]interface{}) string {
	key := fmt.Sprintf("%s.%s", schema, table)
	for pkCol, pkVal := range pks {
		key += fmt.Sprintf(":%s=%v", pkCol, pkVal)
	}
	return key
}

// getTableLimit returns the limit for a given table
// Returns -1 for unlimited, 0 to skip, positive number for limit
func (e *Extractor) getTableLimit(schema, table string) int {
	// Check full qualified name
	fullName := fmt.Sprintf("%s.%s", schema, table)
	if limit, ok := e.limits[fullName]; ok {
		if limit == -1 {
			return 999999 // Unlimited (internal representation)
		}
		return limit
	}

	// Check table name only
	if limit, ok := e.limits[table]; ok {
		if limit == -1 {
			return 999999 // Unlimited (internal representation)
		}
	}

	// Default limit
	return 1
}

// getRowKey generates a unique key for a row based on schema, table, and primary keys
func (e *Extractor) getRowKey(row *models.RowData) string {
	key := fmt.Sprintf("%s.%s", row.Schema, row.Table)
	for pkCol, pkVal := range row.PrimaryKeys {
		key += fmt.Sprintf(":%s=%v", pkCol, pkVal)
	}
	return key
}

// buildWhereFromRow builds a WHERE clause from a row's primary keys
func (e *Extractor) buildWhereFromRow(tableInfo *models.TableInfo, row map[string]interface{}) string {
	var conditions []string
	for _, pkCol := range tableInfo.PrimaryKeys {
		if val, ok := row[pkCol]; ok {
			conditions = append(conditions, fmt.Sprintf("%s = %v", pkCol, e.formatValue(val)))
		}
	}

	if len(conditions) == 0 {
		return ""
	}

	result := conditions[0]
	for i := 1; i < len(conditions); i++ {
		result += " AND " + conditions[i]
	}
	return result
}

// formatValue formats a value for SQL
func (e *Extractor) formatValue(val interface{}) string {
	if val == nil {
		return "NULL"
	}

	switch v := val.(type) {
	case string:
		return fmt.Sprintf("'%s'", v)
	case int, int32, int64, float32, float64:
		return fmt.Sprintf("%v", v)
	default:
		// For timestamps and other types, format and clean up
		str := fmt.Sprintf("%v", v)
		// Fix double timezone issue: "2024-12-31 23:59:59 +0000 +0000" -> "2024-12-31 23:59:59+00"
		str = strings.Replace(str, " +0000 +0000", "+00", 1)
		str = strings.Replace(str, " +0000 UTC", "+00", 1)
		return fmt.Sprintf("'%s'", str)
	}
}

// addRowIfNew checks if row is new, adds it if so, returns true if added
func (e *Extractor) addRowIfNew(ctx context.Context, schema, table string, tableInfo *models.TableInfo, row map[string]interface{}, level int, workChan chan<- workItem, resultChan chan<- *models.RowData, pendingWork *int32) bool {
	pks := make(map[string]interface{})
	for _, pkCol := range tableInfo.PrimaryKeys {
		if v, ok := row[pkCol]; ok {
			pks[pkCol] = v
		}
	}

	// In minimal mode, skip additional rows from target table
	if e.minimalMode && schema == e.targetSchema && table == e.targetTable {
		rowKey := e.makeRowKey(schema, table, pks)
		if !e.targetRowKeys[rowKey] {
			// This is not an original target row, skip it
			return false
		}
	}

	rowData := &models.RowData{
		Schema:      schema,
		Table:       table,
		PrimaryKeys: pks,
		Data:        row,
		Level:       level,
	}

	// Check if already extracted
	rowKey := e.getRowKey(rowData)
	e.extractedMux.Lock()
	if e.extracted[rowKey] {
		e.extractedMux.Unlock()
		return false // Already extracted
	}
	e.extracted[rowKey] = true
	// Increment counter BEFORE unlock to ensure it's counted
	atomic.AddInt32(pendingWork, 1)
	e.extractedMux.Unlock()

	// Add to results
	resultChan <- rowData
	e.updateProgress(schema + "." + table)

	// Queue for further processing
	workChan <- workItem{
		schema:      schema,
		table:       table,
		whereClause: e.buildWhereFromRow(tableInfo, row),
		level:       level,
	}

	return true
}

// updateProgress updates progress tracking and sends to channel
func (e *Extractor) updateProgress(table string) {
	e.progressMux.Lock()
	defer e.progressMux.Unlock()

	e.rowCount++

	// Track unique tables only
	if !e.processedTables[table] {
		e.processedTables[table] = true
		e.tableCount++
	}

	e.currentTable = table

	select {
	case e.progressChan <- models.Progress{
		RowsExtracted:   e.rowCount,
		TablesProcessed: e.tableCount,
		CurrentTable:    e.currentTable,
	}:
	default:
		// Channel full, skip this update
	}
}
