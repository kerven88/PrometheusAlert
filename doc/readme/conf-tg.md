# PrometheusAlert全家桶Telegram配置说明

-----------------

TG机器人TOKEN获取方式: 登录Telegram联系`@BotFather`创建机器人

```
#---------------------↓telegram接口-----------------------
#是否开启telegram告警通道,可同时开始多个通道0为关闭,1为开启
open-tg=0
#tg机器人token
TG_TOKEN=xxxxx
#tg消息模式 个人消息或者频道消息 0为关闭(推送给个人)，1为开启(推送给频道)
TG_MODE_CHAN=0
#tg用户ID 数字
TG_USERID=xxxxx
#tg频道name或者id, 频道name需要以@开始
TG_CHANNAME=xxxxx
#tg api地址, 可以配置为代理地址
#TG_API_PROXY="https://api.telegram.org/bot%s/%s"
```

## 显示恢复时的指标值

在 PrometheusAlert 的 `app.conf` 中设置 `prometheus_recovery_url` 为 Prometheus 的服务地址，例如 `http://prometheus-operated.monitoring.svc:9090`。使用镜像自带配置时，也可以在 PrometheusAlert 容器中设置 `PROMETHEUS_RECOVERY_URL`。当前配置对应一个 Prometheus 查询端点。保留 Alertmanager webhook 的 `send_resolved: true`，并在模板管理中更新 webhook 实际使用的 [Telegram 模板](../../example/templates/prometheus-tg.tmpl)。

需要恢复值的 Prometheus 规则可以在 `annotations` 中添加 `recovery_query`，以及可选的 `recovery_name` 和 `recovery_unit`。PrometheusAlert 使用每条恢复告警的 `startsAt` 和 `endsAt` 分别查询触发和恢复时的同一指标。表达式应返回有限的标量或仅含一条样本的即时向量。查询失败、返回空结果或多条时序时，模板在「恢复详情」里将对应时间点的值显示为「不可用」，恢复通知仍会发送。

下面是在 Prometheus ConfigMap 中现有规则文件的 `groups[].rules[]` 里配置的一条规则：

```yaml
- alert: NodeMemoryAvailableLow
  expr: |
    (
      node_memory_MemAvailable_bytes{job=~"node-exporter|ec2-middleware"}
      /
      node_memory_MemTotal_bytes{job=~"node-exporter|ec2-middleware"}
    ) * 100 < 15
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: "节点可用内存不足"
    description: '节点 {{ $labels.instance }} 可用内存已连续 5 分钟低于 15%，当前剩余 {{ printf "%.2f" $value }}%。'
    recovery_name: "内存使用率"
    recovery_unit: "%"
    recovery_query: >-
      round(10000 * (1 -
        node_memory_MemAvailable_bytes{job={{ printf "%q" $labels.job }},instance={{ printf "%q" $labels.instance }}}
        /
        node_memory_MemTotal_bytes{job={{ printf "%q" $labels.job }},instance={{ printf "%q" $labels.instance }}}
      )) / 100
```

## MySQL 8.x 行锁诊断

参见 [采集器配置、授权和验证](../../internal/rowlocks/README.md)。启用后，MySQLRowLockWait、MySQLRowLockBlocking 和 MySQLRowLockTotalTimeHigh 触发通知可附带最近五分钟采到的阻塞事务、等待事务和 SQL 摘要。
