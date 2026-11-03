// Package version 统一应用版本号。
//
// 正式构建由 build.sh / dev.sh / scripts/package-dmg.sh / scripts/release-windows.ps1
// 通过 -ldflags "-X TNexus/version.Value=<git tag>" 注入；源码里的默认值只用于
// 没走脚本的本地构建与测试。发布时只需打 tag（例如 v0.2.0），不需要手改任何文件。
package version

// Value 当前版本号（不含 v 前缀）
var Value = "0.0.0-dev"
