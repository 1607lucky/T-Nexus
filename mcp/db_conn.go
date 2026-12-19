package mcp

import (
	"context"
	"database/sql"
	"time"

	sshx "TNexus/connector/ssh"
	"TNexus/mcp/database"

	"github.com/redis/go-redis/v9"
)

// dbConnHost 把 Service 适配为 database.ConnHost
type dbConnHost struct{ s *Service }

func (h dbConnHost) DatabaseByAlias(alias string) (database.Record, error) {
	return h.s.databaseByAlias(alias)
}

func (h dbConnHost) DecryptDBPassword(rec database.Record) (string, error) {
	return h.s.decryptDBPassword(rec)
}

func (h dbConnHost) OpenSSHTunnel(_ context.Context, serverAlias, remoteAddr string) (string, func(), error) {
	cli, err := h.s.dialSSH(serverAlias)
	if err != nil {
		return "", nil, err
	}
	fwd, err := sshx.StartLocalForward(cli, remoteAddr)
	if err != nil {
		return "", nil, err
	}
	return fwd.Addr(), fwd.Close, nil
}

func (s *Service) dbHost() database.ConnHost { return dbConnHost{s} }

func (s *Service) ensureDBPool() {
	if s.dbPool == nil {
		s.dbPool = database.NewPool()
	}
}

// acquireSQL 复用按别名缓存的 *sql.DB；配置变更或断线后重建。
func (s *Service) acquireSQL(ctx context.Context, alias string) (*sql.DB, Database, error) {
	s.ensureDBPool()
	return s.dbPool.AcquireSQL(ctx, s.dbHost(), alias)
}

// acquireRedis 复用按别名缓存的 Redis 客户端。
func (s *Service) acquireRedis(ctx context.Context, alias string) (*redis.Client, Database, error) {
	s.ensureDBPool()
	return s.dbPool.AcquireRedis(ctx, s.dbHost(), alias)
}

// openSQL / openRedis 保留为 acquire 别名，兼容旧调用。
func (s *Service) openSQL(ctx context.Context, alias string) (*sql.DB, Database, error) {
	return s.acquireSQL(ctx, alias)
}

func (s *Service) openRedis(ctx context.Context, alias string) (*redis.Client, Database, error) {
	return s.acquireRedis(ctx, alias)
}

func (s *Service) dropOwnedSQL(alias string) {
	if s.dbPool != nil {
		s.dbPool.DropSQL(alias)
	}
}

func (s *Service) dropOwnedRedis(alias string) {
	if s.dbPool != nil {
		s.dbPool.DropRedis(alias)
	}
}

func (s *Service) dropOwnedDB(alias string) {
	if s.dbPool != nil {
		s.dbPool.Drop(alias)
	}
}

func (s *Service) closeAllDB() {
	if s.dbPool != nil {
		s.dbPool.CloseAll()
	}
}

func (s *Service) TestDatabaseConnection(alias string) (map[string]any, error) {
	s.ensureDBPool()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.dbPool.TestConnection(ctx, s.dbHost(), alias)
}
