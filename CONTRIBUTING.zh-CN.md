# 参与 TTYBeam

[English](CONTRIBUTING.md) | 简体中文

TTYBeam 还很小，所以贡献流程也尽量保持轻量：先开 issue 说明场景，再开一个
范围清楚的 PR。涉及协议、加密或权限边界的改动，请先讨论，不要直接在 PR 里
悄悄改 wire format。

## 本地开发

需要 Go 1.26.11+、Node.js 22+ 和 npm。

```bash
# CLI
go test ./...
go build -o bin/ttybeam ./cmd/ttybeam

# 官网与浏览器站点
cd site
npm ci
npm run dev

# 中继
cd relay
npm ci
npm run check
```

真实终端行为不能只靠单测。改动输入、输出、重连或 raw mode 时，至少手动验证：

1. `ttybeam share` 默认可写，远端能输入、创建会话，并在会话之间切换；
2. `ttybeam share --read-only` 能看所有会话，但不能输入或改动工作区；
3. 可写远端只能关闭非初始终端；初始终端由主机结束整个工作区时一并关闭；
4. 第 25 个终端或第 9 个浏览器连接被拒绝；
5. 手机软键盘输入中文和回车正常；
6. 浏览器断网再连，能收到工作区状态和各终端快照；
7. 关闭主机后房间立即失效；
8. `ttybeam wave share` 能接入当前 Wave 工作区的其他面板，浏览器新建的终端会出现在
   Wave 里；
9. `ttybeam wave join` 能在另一个 Wave 里创建 Web 面板，并连接同一场分享。

## PR 约定

- 一次 PR 只解决一个问题，附带复现步骤和验证命令。
- 英文 README 用英文，中文 README 和中文文档用中文，不在同一种文案里混排；代码标识符、
  协议字段和提交信息可用英文。
- 新增依赖要解释为什么现有依赖不够。
- 不提交密钥、真实分享链接、`.env`、构建产物或 `node_modules`。
- 不降低安全边界：`--read-only` 必须严格限制为只看；默认可写模式下的输入、创建和关闭
  仍要经过输入密钥认证和主机本地限制。
- 文档中的 URL 和命令必须实际可运行，不使用未部署的占位地址。

## 提交信息

推荐 Conventional Commits，例如：

```text
feat(cli): add read-only workspace links
fix(viewer): recover after relay reconnect
docs: explain Wave Terminal integration boundary
```

## 协议变更

修改 `PROTOCOL.zh-CN.md` 时请同时更新 Go 与浏览器页面的测试向量。任何破坏兼容性的改动都
应提升协议版本，并保留一段明确的迁移说明。

## 发布

发布从语义化版本 tag 触发：

```bash
./release/check-version.sh 0.2.0
git add .
git commit -m "release: v0.2.0"
git push origin main
git tag -a v0.2.0 -m "TTYBeam v0.2.0"
git push origin v0.2.0
```

`check-version.sh` 会核对 CLI、站点、relay 和 CHANGELOG 的版本号。Release workflow
会重新跑测试和静态检查，构建四个平台包，核对校验和，发布 GitHub
Release，为 Apple Silicon 和 Intel macOS 构建 Homebrew bottle，再用发布出来的安装脚本
做一次实际安装。想同步更新 `tigerroarm/homebrew-tap`，在仓库 secrets 里配置具有 tap
仓库写权限的 `HOMEBREW_TAP_TOKEN`；没有配置时会跳过 tap 更新，不影响 GitHub Release。
`main` 的 push 还会触发 Pages 和 relay 的部署检查。

## 安全

不要在公开 issue 中贴可利用细节。报告方式见 `SECURITY.zh-CN.md`。

## 许可证

提交贡献即表示你同意以 Apache-2.0 许可证发布该贡献。
