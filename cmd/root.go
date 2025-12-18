package cmd

import (
	"github.com/spf13/cobra"
)

var (
	configFile string
	useWebUI   bool
)

var rootCmd = &cobra.Command{
	Use:   "copyrowdeep",
	Short: "Deep copy PostgreSQL rows with all dependencies",
	Long: `CopyRowDeep extracts a row from a PostgreSQL database along with all its 
dependencies (foreign keys and referencing rows), and generates a SQL file 
that can be used to insert the data into another database.

The tool follows foreign key relationships in both directions:
- Dependencies: Tables that the target row references
- Dependents: Tables that reference the target row

It uses concurrent workers for optimal performance and generates INSERT 
statements with ON CONFLICT DO NOTHING to handle existing data gracefully.`,
}

// Execute runs the root command
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&configFile, "config", "c", "config.yml", "config file path")
	rootCmd.AddCommand(copyCmd)
	rootCmd.AddCommand(planCmd)
	rootCmd.AddCommand(versionCmd)
}
