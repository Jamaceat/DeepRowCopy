package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/jamaceat/copyrowdeep/internal/database"
	"github.com/jamaceat/copyrowdeep/internal/extractor"
)

var planCmd = &cobra.Command{
	Use:   "plan",
	Short: "Show extraction plan without extracting data",
	Long: `Analyze and display what tables and data would be extracted 
without actually performing the extraction.`,
	RunE: runPlan,
}

func runPlan(cmd *cobra.Command, args []string) error {
	startTime := time.Now()
	fmt.Println("⏱️  Starting plan analysis...")
	fmt.Println("")

	// Load configuration
	config, err := loadConfig(configFile)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Connect to database
	fmt.Println("🔌 Connecting to database...")
	client, err := database.NewClient(config.Database)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer client.Close()
	fmt.Println("✅ Connected successfully!")
	fmt.Println()

	// Create extractor
	var ext *extractor.Extractor
	if config.Performance.EnableConcurrency && config.Performance.Workers > 0 {
		ext = extractor.NewExtractorWithWorkers(client, config.Performance.Workers)
	} else {
		ext = extractor.NewExtractor(client)
	}

	// Set limits configuration
	ext.SetLimits(config.Limits)

	// Enable metadata cache
	if config.Performance.EnableMetadataCache {
		client.EnableCache(true)
	}

	// Analyze extraction plan
	fmt.Println("📊 Analyzing extraction plan...")
	fmt.Println("   (analyzing database schema and dependencies...)")
	analysisStart := time.Now()

	plan, err := ext.AnalyzeExtractionPlan(
		config.Target.Schema,
		config.Target.Table,
		config.Target.WhereClause,
	)
	if err != nil {
		return fmt.Errorf("failed to analyze plan: %w", err)
	}

	analysisTime := time.Since(analysisStart)
	fmt.Printf("✓ Analysis complete in %v\n", analysisTime)
	fmt.Println()

	// Show detailed extraction plan
	fmt.Println("╔════════════════════════════════════════════════════════════╗")
	fmt.Println("║              EXTRACTION PLAN SUMMARY                       ║")
	fmt.Println("╠════════════════════════════════════════════════════════════╣")
	fmt.Printf("║ Target Table:      %s.%-32s ║\n", plan.TargetTable.Schema, plan.TargetTable.Table)
	fmt.Printf("║ WHERE Clause:      %-39s ║\n", truncateString(config.Target.WhereClause, 39))
	fmt.Printf("║ Tables to process: %-39d ║\n", len(plan.EstimatedTables))
	fmt.Printf("║ Estimated queries: %-39d ║\n", plan.EstimatedQueries)
	fmt.Printf("║ Dependency levels: %-39d ║\n", plan.DependencyLevels)
	fmt.Println("╠════════════════════════════════════════════════════════════╣")
	fmt.Println("║ Configuration:                                             ║")
	fmt.Printf("║   Workers:         %-39d ║\n", config.Performance.Workers)
	fmt.Printf("║   Max Rows:        %-39d ║\n", config.Performance.MaxRows)
	fmt.Printf("║   Metadata Cache:  %-39v ║\n", config.Performance.EnableMetadataCache)
	fmt.Println("╠════════════════════════════════════════════════════════════╣")
	fmt.Println("║ Tables involved (in processing order):                    ║")
	for i, table := range plan.EstimatedTables {
		fmt.Printf("║ %3d. %-53s ║\n", i+1, table)
	}
	fmt.Println("╠════════════════════════════════════════════════════════════╣")

	// Show limits if configured
	if len(config.Limits) > 0 {
		fmt.Println("║ Table-specific limits:                                     ║")
		for tableKey, limit := range config.Limits {
			if limit == -1 {
				fmt.Printf("║   %-45s: unlimited ║\n", tableKey)
			} else if limit == 0 {
				fmt.Printf("║   %-45s: skip      ║\n", tableKey)
			} else {
				fmt.Printf("║   %-45s: %-9d ║\n", tableKey, limit)
			}
		}
		fmt.Println("╠════════════════════════════════════════════════════════════╣")
	}

	fmt.Println("║ ⚠️  This is a READ-ONLY analysis                          ║")
	fmt.Println("║ ℹ️  No data will be extracted or modified                ║")
	fmt.Println("╚════════════════════════════════════════════════════════════╝")
	fmt.Println()

	totalTime := time.Since(startTime)
	fmt.Printf("⏱️  Total analysis time: %v\n", totalTime)
	fmt.Println()
	fmt.Println("💡 To proceed with extraction, run:")
	fmt.Println("   make run      (without plan)")
	fmt.Println("   make v        (with verbose logging)")

	return nil
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
