## 变更内容

- **原有行为**：
- **改动后行为**：

## 本地隔离验证

请写明实际在隔离环境（非本机真实数据目录）运行过的命令与结果，以及未覆盖的平台或场景：

- [ ] `node scripts/check-format.mjs`
- [ ] `go vet ./...`
- [ ] 相关 Go 单测 / `task test`
- [ ] `task frontend:verify` / `task frontend:build`

## 开源与隐私自检

- [ ] 未使用真实账号、真实邮箱、Token、API Key、私钥或私有会话数据作为测试夹具或截图。
- [ ] 已通过 Go 与前端架构边界及物理行数门禁，未绕过或放宽现有检查。
- [ ] 若修改了 RPC / 事件 / JSON 契约，已执行 `task bindings` 并人工核对 `frontend/src/mygo.ts` 与前端适配层差异。
- [ ] 若引入第三方代码、字体或图标，已注明来源并保留原许可与署名。
