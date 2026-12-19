package servers

import (
	"strings"

	"TNexus/crypto"
	"TNexus/mcp/policy"
	"TNexus/mcp/proxysettings"
	"TNexus/mcp/storekit"
)

// SavePlan 合并校验后的落盘计划（不含连接池/引用重命名副作用）
type SavePlan struct {
	Record  Record
	List    []Record
	PrevKey string
	Renamed bool
}

// PrepareSave 校验、合并密文与默认值，返回写盘列表与是否改名。
func PrepareSave(in Record, list []Record) (SavePlan, error) {
	in.Alias = strings.TrimSpace(in.Alias)
	if in.Alias == "" {
		in.Alias = strings.TrimSpace(in.Name)
	}
	if in.Alias == "" {
		return SavePlan{}, storekit.WrapErr("", "请填写服务器别名")
	}
	prevKey := strings.TrimSpace(in.PreviousAlias)
	if prevKey == "" {
		prevKey = in.Alias
	}
	in.PreviousAlias = ""
	in.JumpHost = strings.TrimSpace(in.JumpHost)
	if in.JumpHost != "" && strings.EqualFold(in.JumpHost, in.Alias) {
		return SavePlan{}, storekit.WrapErr("", "跳板机不能指向自身")
	}
	if in.Port <= 0 {
		in.Port = 22
	}
	if in.AIPolicy == "" {
		// 新产品默认：改动需人审，避免「登记即禁用」或误开信任
		in.AIPolicy = policy.Approval
	}
	in.AIPolicy = policy.Normalize(in.AIPolicy)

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
		for _, srv := range list {
			if srv.Alias == in.Alias {
				return SavePlan{}, storekit.WrapErr("", "别名已被占用："+in.Alias)
			}
		}
		if prev == nil {
			return SavePlan{}, storekit.WrapErr("[notfound]", "原服务器不存在："+prevKey)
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
	if strings.TrimSpace(in.KeyPassphrase) != "" {
		enc, err := crypto.EncryptText(in.KeyPassphrase)
		if err != nil {
			return SavePlan{}, err
		}
		in.EncryptedKeyPass = enc
	} else if prev != nil {
		in.EncryptedKeyPass = prev.EncryptedKeyPass
	}
	if prev != nil {
		if in.OS == "" {
			in.OS = prev.OS
		}
		if in.Host == "" {
			in.Host = prev.Host
		}
		if in.User == "" {
			in.User = prev.User
		}
		if in.Port <= 0 {
			in.Port = prev.Port
		}
		if len(in.Tags) == 0 && len(prev.Tags) > 0 {
			in.Tags = prev.Tags
		}
	}
	if policy.Normalize(in.AIPolicy) != policy.Allowlist {
		in.AIAllowlist = nil
	}
	prevProxy := proxysettings.Settings{}
	if prev != nil {
		prevProxy = prev.Proxy
	}
	if err := in.Proxy.PrepareForSave(prevProxy); err != nil {
		return SavePlan{}, err
	}
	in.Password = ""
	in.KeyPassphrase = ""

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
