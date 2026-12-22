# S04 数据库测试探针

适用 Linux x86_64、Go 1.27.3、gcc、Git、tar。提供含指定提交的本地仓库路径。首次编译需下载 go.mod 依赖或命中缓存。运行脚本会在临时目录导出 a0dab1e 的已提交代码，加入两个带 s04probe 标签的文件。结束时清理临时目录，不加载部署配置，不读取工作树改动。

```bash
bash run.sh /path/to/ezbookkeeping 1
S04_RACE=1 bash run.sh /path/to/ezbookkeeping 20
```

预期每条 go test 命令输出 ok。Go 编译缓存保留。手动设置 S04_PROBE_CHILD 会干扰进程测试，脚本先清除此变量。建议使用脚本运行，勿在正式服务构建中启用该标签。

- TestS04Native 使用两个同秒出资分量，注入无效分类及回调末尾错误，再验证成功与非空账户期初保护。
- TestS04Requests 对同一路径打开两个独立引擎，同号竞争，异体、跨动作及跨用户验证。
- TestS04Lease 按指定顺序推进 epoch，检验过期写入和重复发布。
- TestS04Crash 在子进程提交前和提交后硬退出。重新查询时确认重放不多记。
- TestS04Transfer 在目标账户更新时由临时触发器拒绝写入，恢复后确认两端互指与相邻时间序号。
- TestS04BusinessKey 用不同请求号认领同一合成业务标识，成功写入一次。

真实路径包括 datastore 初始化、XORM SyncStructs、DoTransaction、TransactionService.doCreateTransaction 与原生模型。probe_* 表及状态约束仅用于本次实验。未运行正式对账 API、后台调度、完整迁移或所有数据库引擎。日志中的同秒唯一键重排和 probe_target_failure 是有意触发的测试路径。实际结果以断言为准。
