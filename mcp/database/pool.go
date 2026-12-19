package database

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"TNexus/mcp/storekit"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	_ "modernc.org/sqlite"
)

// ConnHost 解析登记项并解密密码（由 mcp.Service 适配）
type ConnHost interface {
	DatabaseByAlias(alias string) (Record, error)
	DecryptDBPassword(rec Record) (string, error)
}

// TunnelHost 可选接口：当数据库配置了 sshTunnel 时，通过已登记服务器建立本地回环转发。
type TunnelHost interface {
	OpenSSHTunnel(ctx context.Context, serverAlias, remoteAddr string) (localAddr string, closeFn func(), err error)
}

type sqlEntry struct {
	db          *sql.DB
	fp          string
	rec         Record
	closeTunnel func()
}

type redisEntry struct {
	cli         *redis.Client
	fp          string
	rec         Record
	closeTunnel func()
}

// Pool 按别名缓存 SQL / Redis 连接
type Pool struct {
	mu    sync.Mutex
	sql   map[string]*sqlEntry
	redis map[string]*redisEntry
}

// NewPool 新建空连接池
func NewPool() *Pool {
	return &Pool{
		sql:   map[string]*sqlEntry{},
		redis: map[string]*redisEntry{},
	}
}

func (p *Pool) ensure() {
	if p.sql == nil {
		p.sql = map[string]*sqlEntry{}
	}
	if p.redis == nil {
		p.redis = map[string]*redisEntry{}
	}
}

// AcquireSQL 复用按别名缓存的 *sql.DB；配置变更或断线后重建。
func (p *Pool) AcquireSQL(ctx context.Context, host ConnHost, alias string) (*sql.DB, Record, error) {
	if p == nil || host == nil {
		return nil, Record{}, storekit.WrapErr("[denied]", "数据库连接池未就绪")
	}
	alias = strings.TrimSpace(alias)
	rec, err := host.DatabaseByAlias(alias)
	if err != nil {
		return nil, Record{}, err
	}
	engine := NormalizeEngine(rec.Engine)
	if !IsSQL(engine) {
		return nil, Record{}, storekit.WrapErr("[denied]", "该引擎请使用 Redis 命令路径: "+engine)
	}
	pass, err := host.DecryptDBPassword(rec)
	if err != nil {
		return nil, Record{}, err
	}
	if err := MissingPasswordErr(rec, pass); err != nil {
		return nil, Record{}, err
	}
	fp := ConnFingerprint(rec, pass)

	p.mu.Lock()
	p.ensure()
	if e := p.sql[alias]; e != nil && e.fp == fp && e.db != nil {
		db := e.db
		p.mu.Unlock()
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := db.PingContext(pingCtx)
		cancel()
		if err == nil {
			return db, rec, nil
		}
		p.DropSQL(alias)
	} else {
		if e := p.sql[alias]; e != nil {
			if e.db != nil {
				_ = e.db.Close()
			}
			if e.closeTunnel != nil {
				e.closeTunnel()
			}
			delete(p.sql, alias)
		}
		p.mu.Unlock()
	}

	dialRec := rec
	var closeTunnel func()
	if tunnel := strings.TrimSpace(rec.SSHTunnel); tunnel != "" && engine != "sqlite" {
		th, ok := host.(TunnelHost)
		if !ok {
			return nil, Record{}, storekit.WrapErr("[denied]", "当前运行环境不支持数据库 SSH 隧道")
		}
		port := rec.Port
		if port <= 0 {
			port = DefaultPort(engine)
		}
		remoteAddr := net.JoinHostPort(rec.Host, strconv.Itoa(port))
		localAddr, fn, err := th.OpenSSHTunnel(ctx, tunnel, remoteAddr)
		if err != nil {
			return nil, Record{}, storekit.WrapErr("[denied]", "建立 SSH 隧道失败: "+err.Error())
		}
		lhost, lportStr, err := net.SplitHostPort(localAddr)
		lport, _ := strconv.Atoi(lportStr)
		if err != nil || lport <= 0 {
			if fn != nil {
				fn()
			}
			return nil, Record{}, storekit.WrapErr("[denied]", "SSH 隧道本地地址无效")
		}
		dialRec.Host = lhost
		dialRec.Port = lport
		closeTunnel = fn
	}

	db, err := DialSQL(ctx, dialRec, pass, engine)
	if err != nil {
		if closeTunnel != nil {
			closeTunnel()
		}
		return nil, Record{}, err
	}
	p.mu.Lock()
	p.ensure()
	if old := p.sql[alias]; old != nil {
		if old.db != nil {
			_ = old.db.Close()
		}
		if old.closeTunnel != nil {
			old.closeTunnel()
		}
	}
	p.sql[alias] = &sqlEntry{db: db, fp: fp, rec: rec, closeTunnel: closeTunnel}
	p.mu.Unlock()
	return db, rec, nil
}

// DialSQL 打开并探测一条 SQL 连接（不入池）
func DialSQL(ctx context.Context, rec Record, pass, engine string) (*sql.DB, error) {
	port := rec.Port
	if port <= 0 {
		port = DefaultPort(engine)
	}
	var (
		driver string
		dsn    string
	)
	switch engine {
	case "mysql":
		driver = "mysql"
		dsn = BuildMySQLDSN(rec, pass, port)
	case "postgres":
		driver = "postgres"
		dsn = BuildPostgresDSN(rec, pass, port)
	case "sqlite":
		driver = "sqlite"
		path := rec.DBName
		if path == "" {
			path = rec.Host
		}
		if strings.Contains(path, "..") {
			return nil, storekit.WrapErr("[denied]", "SQLite 路径不允许 ..")
		}
		dsn = path
	default:
		return nil, storekit.WrapErr("[denied]", "不支持的引擎 "+rec.Engine)
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, storekit.WrapErr("[denied]", "打开数据库连接失败")
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(10 * time.Minute)
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, storekit.WrapErr("[denied]", "数据库连通失败: "+FormatSQLDialErr(pass, err))
	}
	return db, nil
}

// AcquireRedis 复用按别名缓存的 Redis 客户端。
func (p *Pool) AcquireRedis(ctx context.Context, host ConnHost, alias string) (*redis.Client, Record, error) {
	if p == nil || host == nil {
		return nil, Record{}, storekit.WrapErr("[denied]", "数据库连接池未就绪")
	}
	alias = strings.TrimSpace(alias)
	rec, err := host.DatabaseByAlias(alias)
	if err != nil {
		return nil, Record{}, err
	}
	if NormalizeEngine(rec.Engine) != "redis" {
		return nil, Record{}, storekit.WrapErr("[denied]", "别名不是 redis 引擎")
	}
	pass, err := host.DecryptDBPassword(rec)
	if err != nil {
		return nil, Record{}, err
	}
	fp := ConnFingerprint(rec, pass)

	p.mu.Lock()
	p.ensure()
	if e := p.redis[alias]; e != nil && e.fp == fp && e.cli != nil {
		cli := e.cli
		p.mu.Unlock()
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := cli.Ping(pingCtx).Err()
		cancel()
		if err == nil {
			return cli, rec, nil
		}
		p.DropRedis(alias)
	} else {
		if e := p.redis[alias]; e != nil {
			if e.cli != nil {
				_ = e.cli.Close()
			}
			if e.closeTunnel != nil {
				e.closeTunnel()
			}
			delete(p.redis, alias)
		}
		p.mu.Unlock()
	}

	dialRec := rec
	var closeTunnel func()
	if tunnel := strings.TrimSpace(rec.SSHTunnel); tunnel != "" {
		th, ok := host.(TunnelHost)
		if !ok {
			return nil, Record{}, storekit.WrapErr("[denied]", "当前运行环境不支持数据库 SSH 隧道")
		}
		port := rec.Port
		if port <= 0 {
			port = 6379
		}
		remoteAddr := net.JoinHostPort(rec.Host, strconv.Itoa(port))
		localAddr, fn, err := th.OpenSSHTunnel(ctx, tunnel, remoteAddr)
		if err != nil {
			return nil, Record{}, storekit.WrapErr("[denied]", "建立 SSH 隧道失败: "+err.Error())
		}
		lhost, lportStr, err := net.SplitHostPort(localAddr)
		lport, _ := strconv.Atoi(lportStr)
		if err != nil || lport <= 0 {
			if fn != nil {
				fn()
			}
			return nil, Record{}, storekit.WrapErr("[denied]", "SSH 隧道本地地址无效")
		}
		dialRec.Host = lhost
		dialRec.Port = lport
		closeTunnel = fn
	}

	cli, err := DialRedis(ctx, dialRec, pass)
	if err != nil {
		if closeTunnel != nil {
			closeTunnel()
		}
		return nil, Record{}, err
	}
	p.mu.Lock()
	p.ensure()
	if old := p.redis[alias]; old != nil {
		if old.cli != nil {
			_ = old.cli.Close()
		}
		if old.closeTunnel != nil {
			old.closeTunnel()
		}
	}
	p.redis[alias] = &redisEntry{cli: cli, fp: fp, rec: rec, closeTunnel: closeTunnel}
	p.mu.Unlock()
	return cli, rec, nil
}

// DialRedis 打开并探测一条 Redis 连接（不入池）
func DialRedis(ctx context.Context, rec Record, pass string) (*redis.Client, error) {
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
		return nil, storekit.WrapErr("[denied]", "Redis 连通失败: "+SanitizeErr(err))
	}
	return cli, nil
}

// DropSQL 关闭并剔除 SQL 缓存
func (p *Pool) DropSQL(alias string) {
	if p == nil {
		return
	}
	alias = strings.TrimSpace(alias)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sql == nil {
		return
	}
	if e := p.sql[alias]; e != nil {
		if e.db != nil {
			_ = e.db.Close()
		}
		if e.closeTunnel != nil {
			e.closeTunnel()
		}
		delete(p.sql, alias)
	}
}

// DropRedis 关闭并剔除 Redis 缓存
func (p *Pool) DropRedis(alias string) {
	if p == nil {
		return
	}
	alias = strings.TrimSpace(alias)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.redis == nil {
		return
	}
	if e := p.redis[alias]; e != nil {
		if e.cli != nil {
			_ = e.cli.Close()
		}
		if e.closeTunnel != nil {
			e.closeTunnel()
		}
		delete(p.redis, alias)
	}
}

// Drop 同时剔除 SQL 与 Redis
func (p *Pool) Drop(alias string) {
	p.DropSQL(alias)
	p.DropRedis(alias)
}

// CloseAll 关闭全部缓存连接
func (p *Pool) CloseAll() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, e := range p.sql {
		if e != nil {
			if e.db != nil {
				_ = e.db.Close()
			}
			if e.closeTunnel != nil {
				e.closeTunnel()
			}
		}
		delete(p.sql, k)
	}
	for k, e := range p.redis {
		if e != nil {
			if e.cli != nil {
				_ = e.cli.Close()
			}
			if e.closeTunnel != nil {
				e.closeTunnel()
			}
		}
		delete(p.redis, k)
	}
}

// TestConnection 探测连通性并返回引擎版本摘要
func (p *Pool) TestConnection(ctx context.Context, host ConnHost, alias string) (map[string]any, error) {
	if host == nil {
		return map[string]any{"ok": false, "error": "数据库连接池未就绪"}, nil
	}
	rec, err := host.DatabaseByAlias(alias)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}, nil
	}
	engine := NormalizeEngine(rec.Engine)
	if engine == "redis" {
		cli, _, err := p.AcquireRedis(ctx, host, alias)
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
		return map[string]any{"ok": true, "alias": rec.Alias, "engine": "redis", "version": storekit.Clip(ver, 120)}, nil
	}
	db, _, err := p.AcquireSQL(ctx, host, alias)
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
		"version": storekit.Clip(ver, 120),
	}, nil
}
