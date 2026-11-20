package mcp

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	_ "modernc.org/sqlite"
)

type sqlCacheEntry struct {
	db  *sql.DB
	fp  string
	rec Database
}

type redisCacheEntry struct {
	cli *redis.Client
	fp  string
	rec Database
}

func dbConnFingerprint(rec Database, pass string) string {
	engine := normalizeEngine(rec.Engine)
	port := rec.Port
	if port <= 0 {
		port = defaultDBPort(engine)
	}
	return strings.Join([]string{
		engine,
		rec.Host,
		rec.User,
		strconv.Itoa(port),
		rec.DBName,
		rec.SSLMode,
		pass, // 密码变更使缓存失效
	}, "\x00")
}

// dbMissingPasswordErr MySQL/Postgres 未存密码时禁止静默空口令去连，
// 否则会落到引擎侧「Access denied … (using password: NO)」这种误导文案。
// 本机地址仍允许无密码（常见于本地信任）。
func dbMissingPasswordErr(rec Database, pass string) error {
	if strings.TrimSpace(pass) != "" {
		return nil
	}
	engine := normalizeEngine(rec.Engine)
	if engine != "mysql" && engine != "postgres" {
		return nil
	}
	host := strings.TrimSpace(strings.ToLower(rec.Host))
	switch host {
	case "", "127.0.0.1", "localhost", "::1":
		return nil
	}
	return wrapErr("[denied]", "该数据库尚未设置密码，请先编辑并填写密码后再连接")
}

func formatSQLDialErr(pass string, err error) string {
	msg := sanitizeDBErr(err)
	if strings.TrimSpace(pass) == "" && strings.Contains(msg, "using password: NO") {
		return "未设置密码，服务器拒绝连接。请先编辑并填写密码"
	}
	return msg
}

func (s *Service) ensureDBMaps() {
	s.dbMu.Lock()
	defer s.dbMu.Unlock()
	if s.ownedSQL == nil {
		s.ownedSQL = make(map[string]*sqlCacheEntry)
	}
	if s.ownedRedis == nil {
		s.ownedRedis = make(map[string]*redisCacheEntry)
	}
}

// acquireSQL 复用按别名缓存的 *sql.DB；配置变更或断线后重建。
func (s *Service) acquireSQL(ctx context.Context, alias string) (*sql.DB, Database, error) {
	s.ensureDBMaps()
	alias = strings.TrimSpace(alias)
	rec, err := s.databaseByAlias(alias)
	if err != nil {
		return nil, Database{}, err
	}
	engine := normalizeEngine(rec.Engine)
	if !isSQLEngine(engine) {
		return nil, Database{}, wrapErr("[denied]", "该引擎请使用 Redis 命令路径: "+engine)
	}
	pass, err := s.decryptDBPassword(rec)
	if err != nil {
		return nil, Database{}, err
	}
	if err := dbMissingPasswordErr(rec, pass); err != nil {
		return nil, Database{}, err
	}
	fp := dbConnFingerprint(rec, pass)

	s.dbMu.Lock()
	if e := s.ownedSQL[alias]; e != nil && e.fp == fp && e.db != nil {
		db := e.db
		s.dbMu.Unlock()
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := db.PingContext(pingCtx)
		cancel()
		if err == nil {
			return db, rec, nil
		}
		s.dropOwnedSQL(alias)
	} else {
		if e := s.ownedSQL[alias]; e != nil {
			if e.db != nil {
				_ = e.db.Close()
			}
			delete(s.ownedSQL, alias)
		}
		s.dbMu.Unlock()
	}

	db, err := s.dialSQL(ctx, rec, pass, engine)
	if err != nil {
		return nil, Database{}, err
	}
	s.dbMu.Lock()
	if old := s.ownedSQL[alias]; old != nil && old.db != nil {
		_ = old.db.Close()
	}
	s.ownedSQL[alias] = &sqlCacheEntry{db: db, fp: fp, rec: rec}
	s.dbMu.Unlock()
	return db, rec, nil
}

func (s *Service) dialSQL(ctx context.Context, rec Database, pass, engine string) (*sql.DB, error) {
	port := rec.Port
	if port <= 0 {
		port = defaultDBPort(engine)
	}
	var (
		driver string
		dsn    string
	)
	switch engine {
	case "mysql":
		driver = "mysql"
		userInfo := url.UserPassword(rec.User, pass)
		dsn = fmt.Sprintf("%s@tcp(%s:%d)/%s?parseTime=true&timeout=10s&readTimeout=60s&writeTimeout=60s&charset=utf8mb4",
			userInfo.String(), rec.Host, port, strings.TrimPrefix(rec.DBName, "/"))
	case "postgres":
		driver = "postgres"
		ssl := rec.SSLMode
		if ssl == "" {
			ssl = "disable"
		}
		u := &url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(rec.User, pass),
			Host:   fmt.Sprintf("%s:%d", rec.Host, port),
			Path:   "/" + strings.TrimPrefix(rec.DBName, "/"),
		}
		q := u.Query()
		q.Set("sslmode", ssl)
		q.Set("connect_timeout", "10")
		u.RawQuery = q.Encode()
		dsn = u.String()
	case "sqlite":
		driver = "sqlite"
		path := rec.DBName
		if path == "" {
			path = rec.Host
		}
		if strings.Contains(path, "..") {
			return nil, wrapErr("[denied]", "SQLite 路径不允许 ..")
		}
		dsn = path
	default:
		return nil, wrapErr("[denied]", "不支持的引擎 "+rec.Engine)
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, wrapErr("[denied]", "打开数据库连接失败")
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(10 * time.Minute)
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, wrapErr("[denied]", "数据库连通失败: "+formatSQLDialErr(pass, err))
	}
	return db, nil
}

// acquireRedis 复用按别名缓存的 Redis 客户端。
func (s *Service) acquireRedis(ctx context.Context, alias string) (*redis.Client, Database, error) {
	s.ensureDBMaps()
	alias = strings.TrimSpace(alias)
	rec, err := s.databaseByAlias(alias)
	if err != nil {
		return nil, Database{}, err
	}
	if normalizeEngine(rec.Engine) != "redis" {
		return nil, Database{}, wrapErr("[denied]", "别名不是 redis 引擎")
	}
	pass, err := s.decryptDBPassword(rec)
	if err != nil {
		return nil, Database{}, err
	}
	fp := dbConnFingerprint(rec, pass)

	s.dbMu.Lock()
	if e := s.ownedRedis[alias]; e != nil && e.fp == fp && e.cli != nil {
		cli := e.cli
		s.dbMu.Unlock()
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := cli.Ping(pingCtx).Err()
		cancel()
		if err == nil {
			return cli, rec, nil
		}
		s.dropOwnedRedis(alias)
	} else {
		if e := s.ownedRedis[alias]; e != nil {
			if e.cli != nil {
				_ = e.cli.Close()
			}
			delete(s.ownedRedis, alias)
		}
		s.dbMu.Unlock()
	}

	cli, err := s.dialRedis(ctx, rec, pass)
	if err != nil {
		return nil, Database{}, err
	}
	s.dbMu.Lock()
	if old := s.ownedRedis[alias]; old != nil && old.cli != nil {
		_ = old.cli.Close()
	}
	s.ownedRedis[alias] = &redisCacheEntry{cli: cli, fp: fp, rec: rec}
	s.dbMu.Unlock()
	return cli, rec, nil
}

func (s *Service) dialRedis(ctx context.Context, rec Database, pass string) (*redis.Client, error) {
	port := rec.Port
	if port <= 0 {
		port = 6379
	}
	dbNum := 0
	if rec.DBName != "" {
		if n, e := strconv.Atoi(strings.TrimSpace(rec.DBName)); e == nil {
			dbNum = n
		}
	}
	opt := &redis.Options{
		Addr:            fmt.Sprintf("%s:%d", rec.Host, port),
		Password:        pass,
		DB:              dbNum,
		DialTimeout:     10 * time.Second,
		ReadTimeout:     30 * time.Second,
		WriteTimeout:    30 * time.Second,
		MaxIdleConns:    4,
		MinIdleConns:    1,
		ConnMaxLifetime: 30 * time.Minute,
		ConnMaxIdleTime: 10 * time.Minute,
	}
	if strings.TrimSpace(rec.User) != "" && rec.User != "default" {
		opt.Username = rec.User
	}
	cli := redis.NewClient(opt)
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := cli.Ping(pingCtx).Err(); err != nil {
		_ = cli.Close()
		return nil, wrapErr("[denied]", "Redis 连通失败: "+sanitizeDBErr(err))
	}
	return cli, nil
}

// openSQL / openRedis 保留为 acquire 别名，兼容旧调用。
func (s *Service) openSQL(ctx context.Context, alias string) (*sql.DB, Database, error) {
	return s.acquireSQL(ctx, alias)
}

func (s *Service) openRedis(ctx context.Context, alias string) (*redis.Client, Database, error) {
	return s.acquireRedis(ctx, alias)
}

func (s *Service) dropOwnedSQL(alias string) {
	s.dbMu.Lock()
	defer s.dbMu.Unlock()
	if s.ownedSQL == nil {
		return
	}
	if e := s.ownedSQL[alias]; e != nil {
		if e.db != nil {
			_ = e.db.Close()
		}
		delete(s.ownedSQL, alias)
	}
}

func (s *Service) dropOwnedRedis(alias string) {
	s.dbMu.Lock()
	defer s.dbMu.Unlock()
	if s.ownedRedis == nil {
		return
	}
	if e := s.ownedRedis[alias]; e != nil {
		if e.cli != nil {
			_ = e.cli.Close()
		}
		delete(s.ownedRedis, alias)
	}
}

func (s *Service) dropOwnedDB(alias string) {
	s.dropOwnedSQL(alias)
	s.dropOwnedRedis(alias)
}

func (s *Service) closeAllDB() {
	s.dbMu.Lock()
	defer s.dbMu.Unlock()
	for k, e := range s.ownedSQL {
		if e != nil && e.db != nil {
			_ = e.db.Close()
		}
		delete(s.ownedSQL, k)
	}
	for k, e := range s.ownedRedis {
		if e != nil && e.cli != nil {
			_ = e.cli.Close()
		}
		delete(s.ownedRedis, k)
	}
}

func sanitizeDBErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	msg = strings.ReplaceAll(msg, "password=", "password=[REDACTED]")
	return clip(msg, 300)
}

func (s *Service) TestDatabaseConnection(alias string) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rec, err := s.databaseByAlias(alias)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}, nil
	}
	engine := normalizeEngine(rec.Engine)
	if engine == "redis" {
		cli, _, err := s.acquireRedis(ctx, alias)
		if err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		info, _ := cli.Info(ctx, "server").Result()
		ver := ""
		for _, line := range strings.Split(info, "\n") {
			if strings.HasPrefix(line, "redis_version:") {
				ver = strings.TrimPrefix(line, "redis_version:")
				break
			}
		}
		return map[string]any{"ok": true, "alias": rec.Alias, "engine": "redis", "version": clip(ver, 120)}, nil
	}
	db, _, err := s.acquireSQL(ctx, alias)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}, nil
	}
	var ver string
	q := "SELECT sqlite_version()"
	switch engine {
	case "mysql":
		q = "SELECT VERSION()"
	case "postgres":
		q = "SELECT version()"
	case "sqlite":
		q = "SELECT sqlite_version()"
	}
	_ = db.QueryRowContext(ctx, q).Scan(&ver)
	return map[string]any{
		"ok":      true,
		"alias":   rec.Alias,
		"engine":  engine,
		"version": clip(ver, 120),
	}, nil
}
