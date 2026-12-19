package database

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"TNexus/mcp/storekit"
)

// ConnFingerprint 连接缓存指纹（含密码，变更即失效）
func ConnFingerprint(rec Record, pass string) string {
	engine := NormalizeEngine(rec.Engine)
	port := rec.Port
	if port <= 0 {
		port = DefaultPort(engine)
	}
	return strings.Join([]string{
		engine,
		rec.Host,
		rec.User,
		strconv.Itoa(port),
		rec.DBName,
		rec.SSLMode,
		rec.SSHTunnel,
		pass,
	}, "\x00")
}

// MissingPasswordErr MySQL/Postgres 远端未设密码时的可读错误
func MissingPasswordErr(rec Record, pass string) error {
	if strings.TrimSpace(pass) != "" {
		return nil
	}
	engine := NormalizeEngine(rec.Engine)
	if engine != "mysql" && engine != "postgres" {
		return nil
	}
	host := strings.TrimSpace(strings.ToLower(rec.Host))
	switch host {
	case "", "127.0.0.1", "localhost", "::1":
		return nil
	}
	return storekit.WrapErr("[denied]", "该数据库尚未设置密码，请先编辑并填写密码后再连接")
}

// FormatSQLDialErr 连通失败文案
func FormatSQLDialErr(pass string, err error) string {
	msg := SanitizeErr(err)
	if strings.TrimSpace(pass) == "" && strings.Contains(msg, "using password: NO") {
		return "未设置密码，服务器拒绝连接。请先编辑并填写密码"
	}
	return msg
}

// SanitizeErr 脱敏并截断数据库驱动错误
func SanitizeErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	msg = strings.ReplaceAll(msg, "password=", "password=[REDACTED]")
	return storekit.Clip(msg, 300)
}

// BuildMySQLDSN 构造 MySQL DSN
func BuildMySQLDSN(rec Record, pass string, port int) string {
	userInfo := url.UserPassword(rec.User, pass)
	return fmt.Sprintf("%s@tcp(%s:%d)/%s?parseTime=true&timeout=10s&readTimeout=60s&writeTimeout=60s&charset=utf8mb4",
		userInfo.String(), rec.Host, port, strings.TrimPrefix(rec.DBName, "/"))
}

// BuildPostgresDSN 构造 Postgres DSN
func BuildPostgresDSN(rec Record, pass string, port int) string {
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
	return u.String()
}
