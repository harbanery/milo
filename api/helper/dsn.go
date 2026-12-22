package helper

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var schemaNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// NormalizeDSN converts a Prisma-style DATABASE_URL into a pgx-compatible DSN.
//
// Example input:
//
//	postgres://user:pass@host:5432/db?schema=milo&connection_limit=5
//
// Example output:
//
//	postgres://user:pass@host:5432/db?options=-c%20search_path%3Dmilo%2Cpublic
//
// The "schema" and "connection_limit" query parameters are removed, the schema
// name is extracted (default "milo") and an options search_path parameter is
// appended (URL-encoded) so all connections land on the requested schema.
func NormalizeDSN(databaseURL string) (dsn string, schema string, err error) {
	trimmed := strings.TrimSpace(databaseURL)
	if trimmed == "" {
		return "", "", fmt.Errorf("empty DATABASE_URL")
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", "", fmt.Errorf("failed to parse DATABASE_URL: %w", err)
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return "", "", fmt.Errorf("unsupported DATABASE_URL scheme %q (want postgres:// or postgresql://)", parsed.Scheme)
	}
	if parsed.Host == "" {
		return "", "", fmt.Errorf("DATABASE_URL is missing host")
	}

	query := parsed.Query()
	schema = strings.TrimSpace(query.Get("schema"))
	if schema == "" {
		schema = "milo"
	}
	if !schemaNamePattern.MatchString(schema) {
		return "", "", fmt.Errorf("invalid schema name %q in DATABASE_URL", schema)
	}

	query.Del("schema")
	query.Del("connection_limit")

	rawQuery := query.Encode()
	if rawQuery != "" {
		rawQuery += "&"
	}
	options := url.QueryEscape(fmt.Sprintf("-c search_path=%s,public", schema))
	options = strings.ReplaceAll(options, "+", "%20")
	rawQuery += "options=" + options

	parsed.RawQuery = rawQuery

	return parsed.String(), schema, nil
}
