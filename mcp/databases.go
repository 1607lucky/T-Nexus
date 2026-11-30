package mcp

import (
	"fmt"
	"strings"

	"TNexus/mcp/database"
)

type Database = database.Record

type databasesFileData struct {
	Databases []Database `yaml:"databases"`
}

func normalizeEngine(e string) string     { return database.NormalizeEngine(e) }
func defaultDBPort(engine string) int     { return database.DefaultPort(engine) }
func isSQLEngine(engine string) bool      { return database.IsSQL(engine) }
func publicDatabase(db Database) Database { return database.Public(db) }

func (s *Service) listDatabaseRecords() []Database { return database.LoadAll() }

func (s *Service) writeDatabases(list []Database) error { return database.WriteAll(list) }

func (s *Service) ListDatabaseRecordsPublic() []Database {
	list := s.listDatabaseRecords()
	out := make([]Database, 0, len(list))
	for _, db := range list {
		out = append(out, publicDatabase(db))
	}
	return out
}

func (s *Service) databaseByAlias(alias string) (Database, error) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return Database{}, wrapErr("[notfound]", "db 别名不能为空")
	}
	for _, db := range s.listDatabaseRecords() {
		if strings.EqualFold(db.Alias, alias) {
			return db, nil
		}
	}
	return Database{}, wrapErr("[notfound]", "未找到数据库别名 "+alias)
}

func (s *Service) SaveDatabase(in Database) error {
	plan, err := database.PrepareSave(in, s.listDatabaseRecords())
	if err != nil {
		return err
	}
	if plan.Renamed {
		s.dropOwnedDB(plan.PrevKey)
		if s.tokens != nil {
			_ = s.tokens.RenameDatabaseAlias(plan.PrevKey, plan.Record.Alias)
		}
	}
	s.dropOwnedDB(plan.Record.Alias)
	return s.writeDatabases(plan.List)
}

func (s *Service) DeleteDatabase(alias string) error {
	alias = strings.TrimSpace(alias)
	list := s.listDatabaseRecords()
	out := make([]Database, 0, len(list))
	for _, db := range list {
		if db.Alias == alias {
			continue
		}
		out = append(out, db)
	}
	s.dropOwnedDB(alias)
	return s.writeDatabases(out)
}

func (s *Service) decryptDBPassword(db Database) (string, error) {
	plain, err := database.DecryptPassword(db)
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}
	return plain, nil
}

func sanitizeDBErr(err error) string { return database.SanitizeErr(err) }

func dbMissingPasswordErr(rec Database, pass string) error {
	return database.MissingPasswordErr(rec, pass)
}

func formatSQLDialErr(pass string, err error) string {
	return database.FormatSQLDialErr(pass, err)
}
