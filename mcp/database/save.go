package database

import (
	"strings"

	"TNexus/crypto"
	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"
)

// SavePlan 合并校验后的落盘计划（不含连接池/Token 引用副作用）
type SavePlan struct {
	Record  Record
	List    []Record
	PrevKey string
	Renamed bool
}

// PrepareSave 校验引擎与必填、合并密文，返回写盘列表与是否改名。
func PrepareSave(in Record, list []Record) (SavePlan, error) {
	in.Alias = strings.TrimSpace(in.Alias)
	if in.Alias == "" {
		in.Alias = strings.TrimSpace(in.Name)
	}
	if in.Alias == "" {
		return SavePlan{}, storekit.WrapErr("", "请填写数据库别名")
	}
	in.Engine = NormalizeEngine(in.Engine)
	switch in.Engine {
	case "mysql", "postgres", "redis", "sqlite":
	default:
		return SavePlan{}, storekit.WrapErr("", "engine 仅支持 mysql / postgres / redis / sqlite")
	}
	in.Host = strings.TrimSpace(in.Host)
	in.User = strings.TrimSpace(in.User)
	in.DBName = strings.TrimSpace(in.DBName)
	switch in.Engine {
	case "sqlite":
		if in.DBName == "" {
			in.DBName = in.Host
		}
		if in.DBName == "" {
			return SavePlan{}, storekit.WrapErr("", "SQLite 请填写数据库文件路径（database 字段）")
		}
		in.Host = in.DBName
	case "redis":
		if in.Host == "" {
			return SavePlan{}, storekit.WrapErr("", "请填写 Redis 主机")
		}
	default:
		if in.Host == "" || in.User == "" {
			return SavePlan{}, storekit.WrapErr("", "请填写主机与用户")
		}
	}
	if in.Port <= 0 {
		in.Port = DefaultPort(in.Engine)
	}
	if in.AIPolicy == "" {
		// 新产品默认：改动需人审，避免「登记即禁用」或误开信任
		in.AIPolicy = policy.Approval
	}
	in.AIPolicy = policy.Normalize(in.AIPolicy)
	in.AIPermissions = NormalizePermissions(in.AIPermissions)
	in.ReadOnly = !HasWritePermission(in.AIPermissions)
	in.SSLMode = strings.TrimSpace(in.SSLMode)
	if in.SSLMode == "" {
		if in.Engine == "postgres" {
			in.SSLMode = "disable"
		}
	}

	prevKey := strings.TrimSpace(in.PreviousAlias)
	if prevKey == "" {
		prevKey = in.Alias
	}
	in.PreviousAlias = ""
	var prev *Record
	prevIdx := -1
	for i := range list {
		if list[i].Alias == prevKey {
			prev = &list[i]
			prevIdx = i
			break
		}
	}
	if prevKey != in.Alias {
		for _, db := range list {
			if db.Alias == in.Alias {
				return SavePlan{}, storekit.WrapErr("", "别名已被占用："+in.Alias)
			}
		}
		if prev == nil {
			return SavePlan{}, storekit.WrapErr("[notfound]", "原数据库不存在："+prevKey)
		}
	}
	if strings.TrimSpace(in.Password) != "" {
		enc, err := crypto.EncryptText(in.Password)
		if err != nil {
			return SavePlan{}, err
		}
		in.EncryptedPass = enc
	} else if prev != nil {
		in.EncryptedPass = prev.EncryptedPass
	}
	in.Password = ""

	if prevIdx >= 0 {
		list[prevIdx] = in
	} else {
		list = append(list, in)
	}
	return SavePlan{
		Record:  in,
		List:    list,
		PrevKey: prevKey,
		Renamed: prevKey != in.Alias,
	}, nil
}
