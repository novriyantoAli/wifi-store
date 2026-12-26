package testutil

import (
	"sync"

	"gorm.io/gorm/schema"
)

// DeclaredColumns returns the database column names GORM will use for model. A
// column-guard test compares that list against the columns its write paths name,
// so a new entity field cannot be silently dropped by every write while the suite
// stays green. One implementation, so each domain's guard test reads the schema
// the same way.
func DeclaredColumns(model any) ([]string, error) {
	parsed, err := schema.Parse(model, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		return nil, err
	}

	columns := make([]string, 0, len(parsed.Fields))
	for _, field := range parsed.Fields {
		columns = append(columns, field.DBName)
	}
	return columns, nil
}
