#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>
#include <stdio.h>

// SMAppService 状态：0 未注册 / 1 已启用 / 2 待用户允许 / 3 找不到应用；-1 表示系统不支持（macOS < 13）
int tnexusAutoStartStatus(void) {
	if (@available(macOS 13.0, *)) {
		return (int)[SMAppService mainAppService].status;
	}
	return -1;
}

int tnexusAutoStartAvailable(void) {
	if (@available(macOS 13.0, *)) {
		return 1;
	}
	return 0;
}

// 返回 0 成功、1 失败（错误写进 errBuf）、-1 系统不支持
int tnexusAutoStartSet(int enabled, char *errBuf, int errLen) {
	if (@available(macOS 13.0, *)) {
		NSError *error = nil;
		BOOL ok;
		if (enabled) {
			ok = [[SMAppService mainAppService] registerAndReturnError:&error];
		} else {
			ok = [[SMAppService mainAppService] unregisterAndReturnError:&error];
		}
		if (!ok) {
			if (errBuf != NULL && errLen > 0) {
				NSString *msg = error.localizedDescription ?: @"系统拒绝了登录项注册";
				snprintf(errBuf, (size_t)errLen, "%s", msg.UTF8String ?: "");
			}
			return 1;
		}
		return 0;
	}
	return -1;
}

void tnexusOpenLoginItemsSettings(void) {
	if (@available(macOS 13.0, *)) {
		dispatch_async(dispatch_get_main_queue(), ^{
			[SMAppService openSystemSettingsLoginItems];
		});
	}
}
