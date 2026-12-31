# 版本号与发版规范

## 版本号

1. 版本号只存在 `mygo.json` 的 `version`。「关于」窗口、安装包文件名和升级检查都读取它。
2. 两次发版之间，版本号带开发标记，例如 `0.3.1-dev`。不带标记的版本号一定是已发布的包。
3. 当前版本 `0.3.0` 还没有开发标记。从下一次发版后开始带标记。
4. 开发版不打标签，不建 Release。

## 发版步骤

1. 去掉 `mygo.json` 里的开发标记，例如 `0.3.1-dev` 改为 `0.3.1`。
2. 在 `CHANGELOG.md` 顶部加 `## <版本> - <日期>`。更新日志面向用户，一行一条。先按上个标签以来的 `git log` 起草，给用户看过再定稿。升级窗口显示这一节的内容。
3. 提交 `chore(release): <版本>`，打注释标签 `v<版本>`。
4. 打标签并推送前，先问用户。用户同意后，推送分支和标签。
5. 运行 `make release`。它检查门禁，打包 Apple 芯片、Intel 芯片和 Windows 三个平台，用 Developer ID 签名 Mac 版，用 `aster-notary` 公证，再上传到草稿 Release。它会覆盖 `build/`，所以在仓库的另一份克隆里运行。
6. 确认 `windows.yml` 在这个提交上通过。下载草稿里的两个 DMG，运行 `spctl -a -t open --context context:primary-signature <dmg>`，确认显示 `Notarized Developer ID`。
7. 运行 `gh release edit v<版本> --draft=false` 发布。已安装的 ZVPN 从最新的 Release 获取升级。
8. 把版本号推进到下一个开发版，例如 `0.3.2-dev`。提交 `chore(release): 开始 <下一个版本>` 并推送，不打标签。用户指定时才升次版本号或主版本号。

## 门禁

`make release` 遇到以下任一情况就停止：

- 版本号带开发标记。
- 已跟踪的文件有未提交的改动。
- 标签 `v<版本>` 不在当前提交上，或不在 `origin/main` 上。
- `CHANGELOG.md` 没有这个版本。

## 发布后

- 不移动、不重打已推送的标签。不把已发布的 Release 改回草稿。发错时发布下一个版本。

## 升级签名密钥

- 私钥在 `~/Library/Application Support/mygo/update-keys/zvpn/mygo-update.key`，公钥在 `mygo.json`。
- 把私钥备份到密码管理器。不要提交私钥。如果私钥丢失，已安装的 ZVPN 无法再自动升级。
