# 参与 TTYBeam

TTYBeam 还很小，所以贡献流程也尽量保持轻量：先开 issue 说明场景，再开一个
范围清楚的 PR。涉及协议、加密或权限边界的改动，请先讨论，不要直接在 PR 里
悄悄改 wire format。

## 本地开发

需要 Go 1.26.11+、Node.js 22+ 和 npm。

```bash
# CLI
go test ./...
go build -o bin/ttybeam ./cmd/ttybeam

# 官网与 viewer
cd site
npm install
npm run dev

# relay
cd relay
npm install
npm run check
```

真实 PTY 行为不能只靠单测。改动输入、输出、重连或 raw mode 时，至少手动验证：

1. host 启动一个 shell，远端只读链接能看到输出；
2. 只有协作链接能输入；
3. 手机软键盘输入中文和回车正常；
4. viewer 断网再连，能收到 snapshot；
5. 关闭 host 后房间立即失效。

## PR 约定

- 一次 PR 只解决一个问题，附带复现步骤和验证命令。
- 用户可见文案默认简体中文；代码标识符、协议字段和提交信息可用英文。
- 新增依赖要解释为什么现有依赖不够。
- 不提交 secret、真实协作链接、`.env`、构建产物或 `node_modules`。
- 不降低默认安全边界：只读仍是默认，协作链接必须显式生成。
- 文档中的 URL 和命令必须实际可运行，不使用未部署的占位地址。

## 提交信息

推荐 Conventional Commits，例如：

```text
feat(cli): add read-only share links
fix(viewer): recover after relay reconnect
docs: explain Wave Terminal integration boundary
```

## 协议变更

修改 `PROTOCOL.md` 时请同时更新 Go 与 Viewer 的测试向量。任何破坏兼容性的改动都
应提升协议版本，并保留一段明确的迁移说明。

## 安全

不要在公开 issue 中贴可利用细节。报告方式见 `SECURITY.md`。

## License

提交贡献即表示你同意以 Apache-2.0 许可证发布该贡献。
