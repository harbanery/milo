package category

import "fmt"

// formatCode renders the KAT-001 style category code for a sequence number.
func formatCode(sequence int64) string {
	return fmt.Sprintf("KAT-%03d", sequence)
}
