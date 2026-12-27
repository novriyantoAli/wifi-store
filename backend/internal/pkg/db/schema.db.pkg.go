package database

import (
	"sync"

	"gorm.io/gorm/schema"
)

// DeclaredColumns returns the database column names GORM will use for model. A
// column-guard test compares that list against the columns its write paths name, so a
// new entity field cannot be silently dropped by every write while the suite stays
// green. It lives here rather than in the test harness because a repository's internal
// guard test may not import the harness: the harness imports domain services, and
// those import the repository, which would close the cycle this helper exists to keep
// open.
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
