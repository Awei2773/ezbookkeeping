//go:build s04probe

package datastore

import "github.com/mayswind/ezbookkeeping/pkg/settings"

func S04Open(path string) (*XOrmDatabase, func() error, error) {
	db, e := initializeDatabase(&settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: path, MaxOpenConnection: 1, MaxIdleConnection: 1})
	if e != nil {
		return nil, nil, e
	}
	return db, db.engineGroup.Close, nil
}
