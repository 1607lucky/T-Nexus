package security

import (
	"fmt"
	"strings"
)

// CheckOutbound 出站白名单检查。disabled 为 true 时直接放行。
func CheckOutbound(cmd string, disabled bool, customs []string) (ok bool, reason string, bad []string) {
	if disabled {
		return true, "", nil
	}
	eps := ExtractOutboundEndpoints(cmd)
	if len(eps) == 0 {
		return true, "", nil
	}
	var badList []string
	for _, ep := range eps {
		if !HostAllowed(ep, customs) {
			badList = append(badList, ep)
		}
	}
	if len(badList) == 0 {
		return true, "", nil
	}
	parts := make([]string, 0, len(badList))
	for _, h := range badList {
		parts = append(parts, "「"+h+"」")
	}
	return false, fmt.Sprintf("命令疑似访问外网，以下地址不在出站白名单，已升级人工审批：%s", strings.Join(parts, "、")), badList
}
