# MySQL 8.x 行锁告警

三条行锁规则使用现有 Alertmanager Webhook、Telegram 机器人配置和恢复查询。采集器内置于 PrometheusAlert，不需要部署独立脚本或新 HTTP 端口。

1. 在目标 MySQL 上用管理员账号创建专用用户。以下示例和 [grants.sql](grants.sql) 允许来自 172.31.0.0/16 的连接，请确认 MySQL 看到的 Pod 或出口地址在此范围内。旧账号需要补充 performance_schema.global_status 的 SELECT 权限。新版采集器无需 PROCESS。

   ```sql
   CREATE USER 'promalert_monitor'@'172.31.0.0/16' IDENTIFIED BY '替换成随机密码' REQUIRE SSL;
   SOURCE internal/rowlocks/grants.sql
   ```

   用管理员账号检查以下 consumer 是否启用。历史记录关闭或容量不足时，空闲持锁连接的 SQL 可能缺失。采集器不会修改数据库配置。

   ```sql
   SELECT NAME, ENABLED FROM performance_schema.setup_consumers
   WHERE NAME IN ('events_statements_current','events_statements_history','statements_digest');
   ```

2. 在仓库根目录用 `go build -o PrometheusAlert .` 构建，或按现有流程重建镜像。通过 Secret 向运行服务注入以下环境变量并重启。键必须与告警的 instance 完全一致，值是 Go MySQL DSN。可添加多个键。示例要求服务器证书受信任并匹配主机名。未设置变量时关闭采集。

   EKS 部署时，在 Tpay-Prod/monitor 下执行以下命令。将 rowlock-secret.yaml 中的 REPLACE_WITH_MYSQL_PASSWORD 替换为实际密码，填写后请勿提交到 Git。先创建 Secret，再将 prometheus-alert.yaml 的镜像切换到含采集器的版本并应用。仅更新 Secret 时还需重启 Deployment。

   ```sh
   kubectl config current-context
   kubectl apply -f rowlock-secret.yaml
   kubectl apply -f prometheus-alert.yaml
   # 后续只轮换密码时执行
   # kubectl -n monitoring rollout restart deployment/prometheus-alert-center
   ```

   默认连接 172.31.11.10:3306，tls=true 要求证书包含该 IP 且 CA 受容器信任。若证书使用 DNS 名称，将 Secret 中 tcp(...) 内的 IP 改为证书对应的数据库域名，告警 instance 仍保持 172.31.11.10:3306。

3. 在模板管理中将实际使用的 Prometheus 类型 Telegram 模板更新为 [prometheus-tg.tmpl](../../example/templates/prometheus-tg.tmpl)。自定义模板可只复制 firing 分支中的 包含三条行锁告警名的条件块。建议保留默认逐条拆分，避免分组消息过长。仅向可信接收方开放 Webhook 和通知渠道，SQL 摘要仍会包含库表名、列名，也可能进入告警记录。

4. 在隔离测试库中创建 `demo.t(id INT PRIMARY KEY,n INT)` 并插入一行 (1,0)。连接 A 执行 `BEGIN; UPDATE demo.t SET n=1 WHERE id=1;`，连接 B 执行 `UPDATE demo.t SET n=2 WHERE id=1;`。等待几秒后在 A 执行 `ROLLBACK;`。五分钟内向已有测试 Webhook 发一条模拟告警验证历史回查。单次等待通常无法达到生产规则阈值。以下命令会发出真实测试通知，使用测试群地址。

   ```sh
   curl -H 'Content-Type: application/json' "$TEST_WEBHOOK_URL" -d '{
     "status":"firing","alerts":[{"status":"firing",
     "labels":{"alertname":"MySQLRowLockWait","instance":"172.31.11.10:3306","severity":"warning"},
     "annotations":{"summary":"行锁测试","description":"验证已释放的锁等待"}}]}'
   ```

每个实例正常每秒读取 global_status。当前存在等待、相邻读数新增至少 5 次等待或累计新增至少 100 ms 时，切换为每 100 ms 查询 data_lock_waits，一次最多 32 条。每秒重新评估，竞争时续期 30 秒，连续高频最多 120 秒，再冷却 60 秒。冷却期有等待仍按秒采集。每个实例串行执行，查询慢或失败时实际间隔会变长。只有发现新的等待关系才关联 [sample.sql](sample.sql) 中的语句表。

进程内保留最近 5 分钟样本，多副本独立采集。通知展示本进程计数器差值和实际覆盖秒数，重启或计数器回退后重新累计，与 Prometheus 外推值可能有差异。按双方事务、请求线程、事件和请求锁 ID 去重，展示连续观测时间最长的三条。首次查询返回到末次查询开始之间的时间为毫秒下界，单次命中无法计时。短等待可能漏采，尤其在切换高频前。若两次查询间锁已释放，可能只获得事务 ID。

只读取 DIGEST_TEXT，每条最多 160 字符。MySQL 8.4 中锁事件编号可能指向下一事件，因此按线程和语句事件范围找候选，优先使用覆盖该边界的历史语句。锁复用或历史淘汰时无法保证还原最初加锁语句。等待方取该线程正在执行的语句。采集失败不会阻塞原告警。

### 连接故障与恢复

每个实例独立退避。临时故障依次等待 5、10、30、60、300 秒，后续最多每 5 分钟重试一次。认证、授权、证书验证等配置错误直接等待 300 秒。失败时退出高频模式，保留窗口内的历史数据。修复配置后，若修改了 Secret 注入的环境变量，需重启 Pod 才能读取新值。

搜索日志中的 `row lock sampling failed` 查看失败阶段、分类原因、连续失败次数和下次重试间隔。阶段分别为全局计数器 global_status、锁等待关系 data_lock_waits 和语句摘要 statement_digests。恢复后输出一次 `row lock sampling recovered`，记录故障时长并重置退避。日志不输出原始数据库错误文本或 DSN。
