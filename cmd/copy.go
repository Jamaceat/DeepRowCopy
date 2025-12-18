package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/jamaceat/copyrowdeep/internal/database"
	"github.com/jamaceat/copyrowdeep/internal/extractor"
	"github.com/jamaceat/copyrowdeep/internal/generator"
	"github.com/jamaceat/copyrowdeep/internal/models"
)

var (
	verboseMode bool
	skipPlan    bool
	minimalMode bool
)

var copyCmd = &cobra.Command{
	Use:   "copy",
	Short: "Copy a row and its dependencies",
	Long: `Extract a row from the database along with all its dependencies 
and generate a SQL file with INSERT statements.`,
	RunE: runCopy,
}

func init() {
	copyCmd.Flags().BoolVar(&useWebUI, "web", false, "use web UI mode")
	copyCmd.Flags().BoolVarP(&verboseMode, "verbose", "v", false, "enable verbose logging")
	copyCmd.Flags().BoolVar(&skipPlan, "skip-plan", false, "skip the analysis and confirmation step")
	copyCmd.Flags().BoolVarP(&minimalMode, "minimal", "m", false, "minimal context (no incoming FKs)")
}

// logVerbose prints message only if verbose mode is enabled
func logVerbose(format string, args ...interface{}) {
	if verboseMode {
		fmt.Printf("[VERBOSE] "+format+"\n", args...)
	}
}

func runCopy(cmd *cobra.Command, args []string) error {
	// Start timer
	startTime := time.Now()
	if verboseMode {
		fmt.Println("⏱️  Timer started")
		fmt.Println("")
	}

	// Load configuration
	logVerbose("Loading configuration from: %s", configFile)
	config, err := loadConfig(configFile)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	logVerbose("Configuration loaded successfully")
	logVerbose("  - Database: %s@%s:%d/%s", config.Database.User, config.Database.Host, config.Database.Port, config.Database.Database)
	logVerbose("  - Target: %s.%s WHERE %s", config.Target.Schema, config.Target.Table, config.Target.WhereClause)
	logVerbose("  - Workers: %d", config.Performance.Workers)

	// Check if web UI mode
	if useWebUI {
		return runWebUI(config)
	}

	// Connect to database
	fmt.Println("🔌 Connecting to database...")
	connStart := time.Now()
	client, err := database.NewClient(config.Database)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer client.Close()

	fmt.Println("✅ Connected successfully!")
	logVerbose("Connection established in %v", time.Since(connStart))
	fmt.Println()

	// Create extractor with performance settings
	logVerbose("Creating extractor...")
	var ext *extractor.Extractor
	if config.Performance.EnableConcurrency && config.Performance.Workers > 0 {
		logVerbose("  - Concurrency enabled with %d workers", config.Performance.Workers)
		ext = extractor.NewExtractorWithWorkers(client, config.Performance.Workers)
	} else {
		ext = extractor.NewExtractor(client)
	}

	// Set max rows limit if configured
	if config.Performance.MaxRows > 0 {
		ext.SetMaxRows(config.Performance.MaxRows)
	}

	// Set limits configuration
	ext.SetLimits(config.Limits)

	// Set minimal mode if flag is set
	if minimalMode {
		ext.SetMinimalMode(true)
		logVerbose("  - Minimal mode enabled (no incoming FKs)")
	}

	// Set verbose logging function
	ext.SetLogFunc(logVerbose)

	// Enable metadata cache
	if config.Performance.EnableMetadataCache {
		client.EnableCache(true)
	}

	// STEP 1: Analyze what will be extracted (unless skip-plan is set)
	var plan *models.ExtractionPlan
	var analysisTime time.Duration

	if !skipPlan {
		fmt.Println("📊 Analyzing extraction plan...")
		fmt.Println("   (checking actual data to count tables...)")
		analysisStart := time.Now()
		logVerbose("Starting dependency analysis...")

		var err error
		plan, err = ext.AnalyzeExtractionPlan(
			config.Target.Schema,
			config.Target.Table,
			config.Target.WhereClause,
		)
		if err != nil {
			return fmt.Errorf("failed to analyze plan: %w", err)
		}

		analysisTime = time.Since(analysisStart)
		fmt.Printf("✓ Analysis complete: found %d tables\n", len(plan.EstimatedTables))
		logVerbose("Analysis completed in %v", analysisTime)

		// Show extraction plan
		fmt.Println()
		fmt.Println("╔════════════════════════════════════════════════════════════╗")
		fmt.Println("║              EXTRACTION PLAN SUMMARY                       ║")
		fmt.Println("╠════════════════════════════════════════════════════════════╣")
		fmt.Printf("║ Target Table:      %s.%-32s ║\n", plan.TargetTable.Schema, plan.TargetTable.Table)
		fmt.Printf("║ Tables to process: %-39d ║\n", len(plan.EstimatedTables))
		fmt.Printf("║ Estimated queries: %-39d ║\n", plan.EstimatedQueries)
		fmt.Printf("║ Dependency levels: %-39d ║\n", plan.DependencyLevels)
		fmt.Println("╠════════════════════════════════════════════════════════════╣")
		fmt.Println("║ Tables involved:                                           ║")
		for i, table := range plan.EstimatedTables {
			if i >= 10 {
				fmt.Printf("║   ... and %d more tables                                    ║\n", len(plan.EstimatedTables)-10)
				break
			}
			fmt.Printf("║   • %-54s ║\n", table)
		}
		fmt.Println("╠════════════════════════════════════════════════════════════╣")
		fmt.Println("║ ⚠️  This will perform READ-ONLY operations on the source DB║")
		fmt.Println("║ ℹ️  No data will be modified in the database              ║")
		fmt.Println("╚════════════════════════════════════════════════════════════╝")
		fmt.Println()

		// STEP 2: Ask for confirmation
		fmt.Print("Do you want to proceed with the extraction? (yes/no): ")
		var response string
		fmt.Scanln(&response)

		if response != "yes" && response != "y" && response != "Y" && response != "YES" {
			fmt.Println("❌ Extraction cancelled by user")
			return nil
		}
	} else {
		logVerbose("Skipping plan analysis (--skip-plan flag set)")
	}

	fmt.Println()
	fmt.Println("🚀 Starting extraction...")
	if config.Performance.EnableConcurrency && config.Performance.Workers > 0 {
		fmt.Printf("⚡ Using %d concurrent workers\n", config.Performance.Workers)
	}
	fmt.Println()
	extractionStart := time.Now()
	logVerbose("Starting concurrent extraction...")

	// STEP 3: Extract with progress monitoring
	progressChan := ext.GetProgressChannel()

	// Start progress monitor in goroutine
	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		const barWidth = 30
		lastUpdate := ""
		rowCount := 0
		tableCount := 0
		estimatedTables := 0
		if plan != nil {
			estimatedTables = len(plan.EstimatedTables)
		}

		for progress := range progressChan {
			rowCount = progress.RowsExtracted
			tableCount = progress.TablesProcessed

			// Calculate percentage
			percentage := 0
			if estimatedTables > 0 {
				percentage = (tableCount * 100) / estimatedTables
			}

			// Progress bar
			filled := (percentage * barWidth) / 100
			bar := ""
			for i := 0; i < barWidth; i++ {
				if i < filled {
					bar += "█"
				} else {
					bar += "░"
				}
			}

			// Format tables display based on whether we have estimates
			var update string
			if estimatedTables > 0 {
				update = fmt.Sprintf("\r📦 [%s] %3d%% | %d rows | %d/%d tables | %s     ",
					bar,
					percentage,
					rowCount,
					tableCount,
					estimatedTables,
					progress.CurrentTable)
			} else {
				// No estimate available (skip-plan mode)
				update = fmt.Sprintf("\r📦 [%s] | %d rows | %d tables | %s     ",
					bar,
					rowCount,
					tableCount,
					progress.CurrentTable)
			}

			if update != lastUpdate {
				fmt.Print(update)
				lastUpdate = update
			}
		}

		// Final update
		fmt.Print("\r📦 [")
		for i := 0; i < barWidth; i++ {
			fmt.Print("█")
		}
		fmt.Printf("] 100%% | %d rows | %d tables | Complete!                    \n",
			rowCount, tableCount)
	}()

	// Create context with timeout if configured
	ctx := context.Background()
	if config.Performance.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(config.Performance.TimeoutSeconds)*time.Second)
		defer cancel()
	}

	rows, err := ext.ExtractWithContext(
		ctx,
		config.Target.Schema,
		config.Target.Table,
		config.Target.WhereClause,
		verboseMode,
	)

	// Wait for progress monitor to finish
	<-progressDone

	if err != nil {
		fmt.Println()
		return fmt.Errorf("failed to extract data: %w", err)
	}

	extractionTime := time.Since(extractionStart)
	fmt.Println()
	fmt.Printf("✅ Extracted %d rows (including all dependencies)\n", len(rows))
	logVerbose("Extraction completed in %v", extractionTime)

	// STEP 4: Generate SQL
	fmt.Println()
	fmt.Println("📝 Generating SQL statements...")
	generationStart := time.Now()
	logVerbose("Creating SQL generator...")
	gen := generator.NewGenerator(
		client,
		config.Output.IncludeCreateTable,
		config.Output.IncludeSequences,
	)

	logVerbose("Generating INSERT statements...")
	sqlContent, err := gen.Generate(rows)
	if err != nil {
		return fmt.Errorf("failed to generate SQL: %w", err)
	}
	generationTime := time.Since(generationStart)
	logVerbose("SQL generation completed in %v", generationTime)

	// STEP 5: Write to file
	fmt.Printf("💾 Writing to %s...\n", config.Output.FilePath)
	if err := os.WriteFile(config.Output.FilePath, []byte(sqlContent), 0644); err != nil {
		return fmt.Errorf("failed to write output file: %w", err)
	}

	totalTime := time.Since(startTime)

	fmt.Println()
	fmt.Println("╔════════════════════════════════════════════════════════════╗")
	fmt.Println("║                    ✅ SUCCESS!                             ║")
	fmt.Println("╠════════════════════════════════════════════════════════════╣")
	fmt.Printf("║ SQL file: %-48s ║\n", config.Output.FilePath)
	fmt.Printf("║ Rows extracted: %-42d ║\n", len(rows))
	if plan != nil {
		fmt.Printf("║ Tables involved: %-41d ║\n", len(plan.EstimatedTables))
	}
	fmt.Printf("║ Total time: %-45s ║\n", totalTime.Round(time.Millisecond))
	fmt.Println("╠════════════════════════════════════════════════════════════╣")
	if verboseMode {
		fmt.Println("║ ⏱️  Performance Breakdown:                                ║")
		if !skipPlan {
			fmt.Printf("║   Analysis:   %-44s ║\n", analysisTime.Round(time.Millisecond))
		}
		fmt.Printf("║   Extraction: %-44s ║\n", extractionTime.Round(time.Millisecond))
		fmt.Printf("║   Generation: %-44s ║\n", generationTime.Round(time.Millisecond))
		fmt.Println("╠════════════════════════════════════════════════════════════╣")
	}
	fmt.Println("║ ℹ️  To apply these changes to a target database:          ║")
	fmt.Printf("║   psql -h <host> -U <user> -d <db> -f %-19s ║\n", config.Output.FilePath)
	fmt.Println("╚════════════════════════════════════════════════════════════╝")

	if verboseMode {
		fmt.Println()
		fmt.Println("📊 Detailed Statistics:")
		fmt.Printf("   Total execution time: %v\n", totalTime)
		fmt.Printf("   Rows per second: %.2f\n", float64(len(rows))/totalTime.Seconds())
		fmt.Printf("   Tables per second: %.2f\n", float64(len(plan.EstimatedTables))/totalTime.Seconds())
	}

	return nil
}

func loadConfig(path string) (*models.Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var config models.Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	// Set defaults
	if config.Database.SSLMode == "" {
		config.Database.SSLMode = "disable"
	}
	if config.Database.MaxConnections == 0 {
		config.Database.MaxConnections = 25
	}
	if config.Database.MaxIdleConns == 0 {
		config.Database.MaxIdleConns = 10
	}
	if config.Target.Schema == "" {
		config.Target.Schema = "public"
	}
	if config.Output.FilePath == "" {
		config.Output.FilePath = "output.sql"
	}

	// Performance defaults
	if config.Performance.Workers == 0 {
		config.Performance.Workers = 10
	}
	if config.Performance.BufferSize == 0 {
		config.Performance.BufferSize = 100
	}
	// Default to enabled concurrency
	if !config.Performance.EnableConcurrency {
		config.Performance.EnableConcurrency = true
	}
	if !config.Performance.EnableMetadataCache {
		config.Performance.EnableMetadataCache = true
	}

	return &config, nil
}

func runWebUI(config *models.Config) error {
	// Placeholder for web UI implementation
	fmt.Println("🌐 Web UI mode is not yet implemented")
	fmt.Println("Please use the CLI mode for now")
	return nil
}
