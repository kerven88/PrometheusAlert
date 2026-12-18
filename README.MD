# PrometheusAlert全家桶

![author](https://img.shields.io/badge/author-jikun.zhang-blueviolet.svg)
![license](https://img.shields.io/github/license/feiyu563/PrometheusAlert.svg)
![last commit](https://img.shields.io/github/last-commit/feiyu563/PrometheusAlert.svg)
![issues](https://img.shields.io/github/issues/feiyu563/PrometheusAlert.svg)
![stars](https://img.shields.io/github/stars/feiyu563/PrometheusAlert.svg)
![forks](https://img.shields.io/github/forks/feiyu563/PrometheusAlert.svg)
[![docker](https://img.shields.io/docker/pulls/feiyu563/prometheus-alert.svg)](https://hub.docker.com/r/feiyu563/prometheus-alert)

[![GitHub Release](https://img.shields.io/github/release/feiyu563/PrometheusAlert.svg)](https://github.com/feiyu563/PrometheusAlert/releases)

[![Travis](https://img.shields.io/badge/language-Go-green.svg)]()
[![Travis](https://img.shields.io/badge/language-JavaScript-yellow.svg)]()
[![Travis](https://img.shields.io/badge/language-Shell-blue.svg)]()

<br/>

## 项目介绍

PrometheusAlert是开源的运维告警中心消息转发系统，支持主流的监控系统Prometheus、Zabbix，日志系统Graylog2，Graylog3、数据可视化系统Grafana、SonarQube。阿里云-云监控，以及所有支持WebHook接口的系统发出的预警消息，支持将收到的这些消息发送到钉钉，微信，email，飞书，腾讯短信，腾讯电话，阿里云短信，阿里云电话，华为短信，百度云短信，容联云电话，七陌短信，七陌语音，TeleGram，百度Hi(如流)，Kafka等。

![it](doc/images/it.png)

--------------------------------------

* 如果这个项目能为您带来帮助，我将感到非常荣幸！同时非常欢迎您加入PrometheusAlert全家桶的微信群一起探讨关于PrometheusAlert新一期的开发计划。
* PrometheusAlert的成长离不开所有爱好运维和开发的朋友们的支持！如果您也对这个项目感兴趣，请点击一下 Star 以示鼓励，谢谢

<br/>

## 项目架构

PrometheusAlert 后端使用了 [beego](https://github.com/beego/beego) 框架，前端使用了 [AdminLTE](https://github.com/ColorlibHQ/AdminLTE) （基于 Bootstrap 和 Jquery）模板。

项目文件：

```
├── cmd: 脚本
├── conf： 配置
├── controllers：控制器
├── db：默认的 sqlite 数据
├── doc：文档
├── docker-entrypoint.sh：容器运行入口文件
├── Dockerfile
├── example：示例文件
├── go.mod
├── go.sum
├── LICENSE
├── main.go
├── Makefile
├── models：模型
├── PrometheusAlertVoicePlugin
├── README.MD
├── routers：路由
├── static：静态资源
├── views：前端模板
└── zabbixclient
```

<br/>

## 快速开始

你可以通过以下方式快速开始：

- 通过源代码构建
- 下载发行版本
- 通过 Docker 运行

<br/>

### 构建

应用信息和构建相关的命令都写入了 Makefile，请确保安装`make`, `git`, `go`命令。如有特定需要，请自行修改 Makefile。

默认构建生成的文件是 `./PrometheusAlert`。

```sh
# 构建
go build

# 本地测试运行
cp conf/app-example.conf conf/app.conf # 复制配置文件
go run main.go #或者直接使用bee run

# 测试应用健康
curl http://localhost:8080/health
```

<br/>

### 下载发行版本

通过下载编译好的发行版本，解压后运行。

```sh
#打开PrometheusAlert releases页面，根据需要选择需要的版本下载到本地解压并进入解压后的目录
如linux版本(https://github.com/feiyu563/PrometheusAlert/releases/download/v5.0.0/PrometheusAlert-linux-amd64.tar.gz)

# wget https://github.com/feiyu563/PrometheusAlert/releases/download/v5.0.0/PrometheusAlert-linux-amd64.tar.gz && tar zxvf PrometheusAlert-linux-amd64.tar.gz

#运行PrometheusAlert
# ./PrometheusAlert (#后台运行请执行 nohup ./PrometheusAlert &)

#启动后可使用浏览器打开以下地址查看：http://127.0.0.1:8080
#默认登录帐号和密码在app.conf中有配置

# 使用 supervisor 来守护启动。
# 配置参考 example/supervisor/prometheusalert.ini
# 如果需要将日志输出到控制台，请修改 app.conf 中 logtype=console
```

<br/>

### 从源码构建 Docker 镜像

在仓库根目录使用项目的 `Dockerfile` 构建本地镜像，构建上下文是当前目录。

```sh
docker build -t prometheus-alert:local .
```

构建完成后，使用下方的启动命令，将最后一行的镜像名替换为 `prometheus-alert:local`。构建过程需要访问基础镜像仓库、Alpine 软件源和 Go 模块代理。

如果 Buildx 拉取基础镜像时提示镜像层或内容描述符找不到，可以用 `--build-arg GO_IMAGE=完整镜像地址` 和 `--build-arg ALPINE_IMAGE=完整镜像地址` 指定可访问的镜像仓库。构建和运行阶段应使用相同的 Alpine 版本。

### 通过 Docker 启动

配置文件 app.conf 的内容可以使用环境变量的方式初始化。

所设置的变量前缀必须以 `PA_` 开始，后面使用配置文件的配置项名称，**但是需要将配置项中所有的 `-` 替换为 `_`**。

特别注意的是使用环境变量对配置项中的大小写并不敏感。

示例

```sh
docker run -d \
-p 8080:8080 \
-e PA_LOGIN_USER=prometheusalert \
-e PA_LOGIN_PASSWORD=prometheusalert \
-e PA_TITLE=PrometheusAlert \
-e PA_OPEN_FEISHU=1 \
-e PA_OPEN_DINGDING=1 \
-e PA_OPEN_WEIXIN=1 \
feiyu563/prometheus-alert:master
```

<br/>

### 配置文件

配置文件位于 `conf/app.conf`，默认采用 INI 格式解析。

所有的配置文件内容请[点击此处](https://github.com/feiyu563/PrometheusAlert/blob/master/conf/app-example.conf)查看。

<br/>

### Elasticsearch 和 Grafana 历史告警分析

PrometheusAlert 可以将通知记录异步写入 Elasticsearch，再通过 Grafana 查询历史告警、统计告警趋势和通知发送状态。项目提供了 Dashboard 和初始化脚本，配置示例基于 Elasticsearch 8.17 和 Grafana 12/13 的 Elasticsearch 数据源，无需部署 Kibana。

#### 1. 开启告警记录和 Elasticsearch 写入

修改 `conf/app.conf`。

```ini
# 开启系统数据库中的告警记录
AlertRecord=1

# 额外将通知记录写入 Elasticsearch
alert_to_es=1
to_es_url=http://127.0.0.1:9200

# Elasticsearch 开启认证时填写
# to_es_user=prometheusalert
# to_es_pwd=your-password
```

将 `to_es_url` 替换为 PrometheusAlert 实际可访问的 Elasticsearch 地址。配置多个 ES 节点时，使用分号分隔地址。修改后重启 PrometheusAlert，使 Elasticsearch 客户端按新配置初始化。

告警记录按年月写入 `prometheusalert-YYYYMM` 索引，例如 `prometheusalert-202612`，时间字段为 `@timestamp`。接收到新告警后，可以检查 ES 中是否已生成记录。

```bash
export ES_URL="http://127.0.0.1:9200"

curl -fsS "$ES_URL/_cat/indices/prometheusalert-*?v"
curl -fsS "$ES_URL/prometheusalert-*/_count?pretty"
```

若只需要 PrometheusAlert 自带的告警历史页面，可以设置 `AlertRecord=1`、`alert_to_es=0`，此时仍会向系统数据库写入告警记录。

#### 2. 初始化 Elasticsearch Runtime Mapping 和索引模板

服务名称、告警级别、实例、主机、告警状态和告警名称存放在原始告警 JSON（`original_payload`）中。Runtime Mapping 在查询时将它们解析成可筛选和聚合的字段，已有历史索引无需重新写入数据。

初始化所需文件均位于 `example/templates` 目录。

| 文件 | 用途 |
| --- | --- |
| [prometheusalert-elasticsearch-setup.sh](example/templates/prometheusalert-elasticsearch-setup.sh) | 自动配置 ES、备份并合并模板、执行验证 |
| [prometheusalert-elasticsearch-runtime-mapping.json](example/templates/prometheusalert-elasticsearch-runtime-mapping.json) | 已有索引的 Runtime Mapping |
| [prometheusalert-elasticsearch-index-template.json](example/templates/prometheusalert-elasticsearch-index-template.json) | 创建新索引模板时使用的基础配置 |
| [prometheusalert-grafana-dashboard.json](example/templates/prometheusalert-grafana-dashboard.json) | Grafana Dashboard 导入文件 |

在能访问 Elasticsearch 的机器上，将前三个 ES 配置文件放在同一目录。安装 `curl` 和 `jq` 后执行脚本。

```bash
cd example/templates
export ES_URL="http://127.0.0.1:9200"
bash prometheusalert-elasticsearch-setup.sh "$ES_URL"
```

如果 ES 开启认证，可在执行脚本前设置 `ES_USERNAME`、`ES_PASSWORD`，或者设置 `ES_API_KEY`。可以通过 `bash prometheusalert-elasticsearch-setup.sh --help` 查看参数。手工执行 curl 查询时，也需要按 ES 的认证方式添加认证参数。

脚本会自动完成以下操作。

1. 查找下个月索引实际匹配的 composable index template。
2. 如果已有 PrometheusAlert 专用模板，例如 `prometheusalert-template`，备份并合并 Runtime Mapping，保留原模板的优先级、匹配规则、settings、aliases、其他 mappings 和组件模板配置。备份默认写入当前目录下的 `prometheusalert-es-backups/`，可通过 `ES_BACKUP_DIR` 指定位置。
3. 如果没有专用模板，则创建 `prometheusalert-grafana-runtime`，自动选择高于现有模板的优先级；如果原模板为通用模板，则继承其配置并将新模板的匹配范围限定为 `prometheusalert-*`。
4. 更新现有打开状态的告警索引，并模拟验证下个月的索引配置。
5. 验证运行时字段可搜索、可聚合，并查询实际告警样本。

脚本可重复执行。对于已有匹配模板导致的 `400 illegal_argument_exception` 优先级冲突，直接运行脚本即可自动合并现有专用模板。

#### 3. 在 Grafana 中配置 Elasticsearch 数据源并导入 Dashboard

在 Grafana 中进入 **Connections → Data sources → Add new data source**，选择 Elasticsearch 并填写以下配置。

| 配置项 | 值 |
| --- | --- |
| URL | `http://127.0.0.1:9200`（替换为 Grafana 实际可访问的 ES 地址） |
| Index name | `prometheusalert-*` |
| Pattern | No pattern（使用索引通配符） |
| Time field name | `@timestamp` |

按 ES 的认证配置填写用户名和密码或其他认证参数，然后点击 **Save & test**。

进入 **Dashboards → Import**，上传 [Grafana Dashboard JSON](example/templates/prometheusalert-grafana-dashboard.json)，选择刚创建的 Elasticsearch 数据源并导入。更新模板时可以重新导入同一个 JSON 并覆盖已有 Dashboard。

Dashboard 提供服务名称、告警级别、告警实例、告警主机和触发 / 恢复状态五个筛选器，包含告警记录总数、触发和恢复数量、通知失败数量、历史告警曲线、级别与发送状态分布、服务、实例及主机排行、告警详情等 13 个面板。告警级别使用固定配色，`warning` 为黄色、`critical` 为红色、`info` 为蓝色。

#### 4. 告警字段和统计口径

| ES 字段 | 来源及含义 |
| --- | --- |
| `alert_service` | 告警标签 `middleware`，缺失或为空时显示 `-` |
| `alert_severity` | 告警标签 `severity` |
| `alert_instance` | 告警标签 `instance` |
| `alert_node` | 告警标签 `node`，缺失或为空时使用 `instance`，两者均缺失时显示 `-` |
| `alert_state` | 原始告警状态 `firing`（触发）或 `resolved`（恢复） |
| `alert_name` | 告警标签 `alertname` |
| `status` | 通知发送状态，例如 `success`、`failed`、`muted` |
| `channel` | 通知渠道，例如 `tg` |
| `@timestamp` | PrometheusAlert 写入记录的时间 |

如需按服务名称统计，可在 Prometheus 的目标配置中增加 `middleware` 标签。以下示例将目标标识为 `redis-prod`。

```yaml
static_configs:
  - targets:
      - 192.168.1.10:9100
    labels:
      service: Middleware
      middleware: redis-prod
      env: Production
```

确保告警规则保留该标签。历史告警如果缺少 `middleware`，服务名称会显示为 `-`。

统计以 Elasticsearch 通知记录为单位，重复通知、多渠道发送都会产生各自的记录。建议 Prometheus 告警采用默认的逐条拆分模式（`split` 不设置为 `false`），使每条通知记录中的服务、实例和状态对应同一条告警。未拆分的分组通知可能包含多个标签值。

#### 5. 查询验证与故障排查

如果 Grafana 导入后显示 0 条记录，先确认时间范围覆盖实际告警记录，并检查 ES 数据源连通性和 `AlertRecord`、`alert_to_es` 开关。然后检查 Runtime Mapping 是否已经生效。

```bash
curl -fsS "$ES_URL/prometheusalert-*/_count?pretty"

curl -fsS -X POST "$ES_URL/prometheusalert-*/_search?pretty" \
  -H 'Content-Type: application/json' \
  -d '{
    "size": 5,
    "_source": false,
    "fields": [
      "@timestamp",
      "alert_service",
      "alert_severity",
      "alert_instance",
      "alert_node",
      "alert_state",
      "alert_name"
    ],
    "query": {"term": {"source.keyword": "Prometheus"}},
    "sort": [{"@timestamp": "desc"}]
  }'
```

使用以下命令查看当前索引模板及其优先级。

```bash
curl -fsS "$ES_URL/_index_template?filter_path=index_templates.name,index_templates.index_template.index_patterns,index_templates.index_template.priority&pretty"
```

如果历史数据存在但查询结果缺少运行时字段（例如升级 Dashboard 后缺少 `alert_node`），请先将第 2 步的初始化脚本和两个 Elasticsearch JSON 配置文件全部更新为最新版本，再运行脚本并刷新 Grafana。脚本会检查 Dashboard 所需的六个运行时字段及配置文件的一致性，并同步现有索引和未来月份的索引模板。

<br/>

### Telegram 恢复通知显示指标值

1. 在 PrometheusAlert 的 `conf/app.conf` 中设置 `prometheus_recovery_url = http://prometheus-operated.monitoring.svc:9090`，并替换为实际的 Prometheus 服务地址。使用镜像自带配置时，也可设置容器环境变量 `PROMETHEUS_RECOVERY_URL`。
2. 确认 Alertmanager 的 webhook receiver 设置了 `send_resolved: true`。在 PrometheusAlert 的模板管理中，将 webhook 的 `tpl` 参数所指向的模板更新为 [Telegram 模板](example/templates/prometheus-tg.tmpl)。
3. 在 Prometheus ConfigMap 的 `data` 中，找到已加载规则文件的对应键，将示例添加到 `groups[].rules[]`。应用 ConfigMap 后重载规则。

#### NodeMemoryAvailableLow 规则示例

告警在节点可用内存连续 5 分钟低于 15% 时触发。恢复通知使用同一条 `recovery_query` 分别按告警的 `startsAt` 和 `endsAt` 查询，在「恢复详情」中显示触发和恢复时的内存使用率。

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

其他告警规则可使用同一流程，只需定义各自的 `recovery_query`，并按需设置 `recovery_name` 和 `recovery_unit`。查询应返回一个有限的标量或一条即时向量样本。查询失败、无结果或结果包含多条时序时，恢复通知仍会发送，对应时间点的值会显示为「不可用」。

#### Telegram 触发示例

```text
🔥 Prometheus 告警触发

告警名称: NodeMemoryAvailableLow
告警级别: warning
告警实例: node-01:9100
告警主机: node-01:9100
开始时间: 2026-12-16T06:09:41.322Z
告警摘要: 节点可用内存不足
告警详情: 节点 node-01:9100 可用内存已连续 5 分钟低于 15%，当前剩余 13.00%。
```

#### Telegram 恢复示例

告警触发时可用内存为 13.00%，对应使用率 87%。恢复时可用内存为 18.42%，对应使用率 81.58%。

```text
✅ Prometheus 告警恢复

告警名称: NodeMemoryAvailableLow
告警级别: warning
告警实例: node-01:9100
告警主机: node-01:9100
开始时间: 2026-12-16T06:09:41.322Z
恢复时间: 2026-12-16T06:10:41.322Z
告警摘要: 节点可用内存不足
告警详情（告警期间）: 节点 node-01:9100 可用内存已连续 5 分钟低于 15%，当前剩余 13.00%。
恢复详情: 内存使用率，触发告警值: 87%，恢复值: 81.58%
```

### 运行效果图

程序运行后，访问默认地址 `http://localhost:8080` 的效果如下。

![dashboard](doc/images/dashboard.png)

![dashboard-test](doc/images/template.png)

<br/>

## 特性

PrometheusAlert 具备如下特性：

 - 支持任意包含WebHook接口系统的消息作为消息来源，常见的如Prometheus，Zabbix，Graylog2，Graylog3，Grafana，SonarQube和其他WebHook接口的系统。
 - 支持多种类型的发送目标，支持钉钉，企业微信，email，飞书，腾讯短信，腾讯语音，阿里云短信，阿里云语音，华为短信，百度云短信，容联云电话，七陌短信，七陌语音，TeleGram，百度Hi(如流)。
 - 针对Prometheus增加了告警级别，并且支持按照不同级别发送消息到不同目标对象。
 - 简化Prometheus分组配置，支持按照具体消息发送到单个或多个接收方。
 - 增加手机号码配置项和号码自动轮询配置，可固定发送给单一个人告警信息，也可以通过自动轮询的方式发送到多个人员且支持按照不同日期发送到不同人员。
 - 增加Dashboard，提供配置测试，告警消息模版自定义，告警模版测试等功能
 - 增加自定义告警消息模版支持，可以通过自定义模版对任意服务WebHook进行支持
 - 增加代理支持
 - 增加支持mysql、sqlite3(默认)、postgres作为模版存储，便于集群化部署
 - 增加支持钉钉，企业微信的@某人功能
 - 增加支持阿里云-云监控告警
 - 增加随机轮询，目前仅针对ddurl，fsurl，wxurl有效，默认情况下如果上述Url配置的是多个地址，则多个地址全部发送，如开启该选项，则从多个地址中随机取一个地址发送，主要是为了避免消息发送频率过高导致触发部分机器人拦截消息
 - 增加支持将 Prometheus 告警记录写入到 ES7.x 和 ES 8.x，可通过 Kibana 进行界面查看告警记录和配置表格导出。
 - 提供 Elasticsearch Runtime Mapping 初始化脚本和 Grafana 历史告警分析 Dashboard，支持按服务、级别、实例和触发/恢复状态筛选统计。
 - 增加支持将Gitlab webhook event推送到企微和钉钉。
 - 增加告警路由和告警记录功能，可通过页面查看告警历史和操作告警消息路由。
 - 增加告警语音播报插件。
 - 增加支持飞书机器人应用。
 - 增加告警组，可以将通知媒介写到告警组里面，便于配置和修改。
 - 增加热加载配置接口
 - 增加钉钉加签

<br/>

## 致谢以下伙伴对PrometheusAlert的贡献

 - [@cyancow](https://github.com/cyancow)
 - [@birkh8792](https://github.com/birkh8792)
 - [@minibear2333](https://github.com/minibear2333)
 - [@bigdimple](https://github.com/bigdimple)
 - [@ysicing](https://github.com/ysicing)
 - [@Zhang21](https://github.com/Zhang21)
 - [@jicki](https://github.com/jicki)
 - [@guvmao](https://github.com/guvmao)
 - [@lusson-luo](https://github.com/lusson-luo)

<br/>

## PrometheusAlert全家桶新手入门

--------------------------------------

### 系统接入PrometheusAlert流程

#### PrometheusAlert的原理就是通过自定义模版接口`/prometheusalert`接收各种告警系统或者任何带有WebHook功能的系统发来的消息，然后将收到的消息经过自定义模板渲染成消息文本，最终转发给不同的接收目标。

#### 一般情况下如果使用的是钉钉，企业微信、飞书等机器人作为接收目标的，可以不去配置PrometheusAlert的配置文件app.conf；但是如果需要使用如短信，电话，邮箱等功能，则需要先配置好app.conf中的相关配置项方可使用。

- 1.安装好PrometheusAlert 参考：[安装部署PrometheusAlert](doc/readme/base-install.md)
- 2.配置 app.conf [可选] 参考：[【 app.conf 默认参数配置】](doc/readme/conf.md)
- 3.配置告警系统接入PrometheusAlert 参考：[【告警系统接入PrometheusAlert配置】](doc/readme/system.md)

-------------------------------------

### 目录

* [【PrometheusAlert入门】](doc/readme/base-install.md)
  * [安装部署PrometheusAlert](doc/readme/base-install.md)
  * [接口说明](doc/readme/base-restful.md)
  * [Metrics指标](doc/readme/base-metrics.md)
  * [其他配置](doc/readme/base-other.md)

* [【 app.conf 默认参数配置】](doc/readme/conf.md)
  * [钉钉告警配置](doc/readme/conf-dingding.md)
  * [飞书告警配置](doc/readme/conf-feishu.md)
  * [企业微信告警配置](doc/readme/conf-wechat.md)
  * [企业微信应用告警配置](doc/readme/conf-workwechat.md)
  * [阿里云短信和电话告警配置](doc/readme/conf-aliyun.md)
  * [腾讯云短信和电话告警配置](doc/readme/conf-tx.md)
  * [容联云电话告警配置](doc/readme/conf-rly.md)
  * [华为云短信配置](doc/readme/conf-hw.md)
  * [百度云短信配置](doc/readme/conf-bd.md)
  * [Email配置](doc/readme/conf-email.md)
  * [七陌短信和电话告警配置](doc/readme/conf-7moor.md)
  * [TeleGram告警配置](doc/readme/conf-tg.md)
  * [Bark告警配置](doc/readme/conf-bark.md)
  * [百度Hi(如流)告警配置](doc/readme/conf-ruliu.md)
  * [告警记录-ES接入配置](doc/readme/conf-es.md)
  * [Elasticsearch 和 Grafana 历史告警分析](#elasticsearch-和-grafana-历史告警分析)
  * [语音播报](doc/readme/conf-voice.md)
  * [飞书机器人应用](doc/readme/conf-feishuapp.md)
  * [告警消息转发至Kafka配置](doc/readme/conf-kafka.md)
  * [告警组配置](doc/readme/alertgroup.md)
  * [热加载配置](doc/readme/hotreload.md)

* [【告警系统接入PrometheusAlert配置】](doc/readme/system.md)
  * [Prometheus 接入配置](doc/readme/system-prometheus.md)
  * [graylog接入配置](doc/readme/system-graylog.md)
  * [grafana接入配置](doc/readme/system-grafana.md)
  * [zabbix（内置固定消息模版）接入配置](doc/readme/system-zabbix.md)
  * [sonarqube接入配置](doc/readme/system-sonarqube.md)
  * [jenkins接入配置](doc/readme/system-jenkins.md)
  * [阿里云-云监控（自定义消息模版）接入配置](doc/readme/system-yunjiankong.md)
  * [Gitlab webhook接入配置](doc/readme/system-gitlab.md)
  * [【WebHook】](doc/readme/system-webhook.md)
  * [★ 进阶用法--自定义模版](doc/readme/system-customtpl.md)
  * [★ 进阶用法--自定义模版函数(时区转换、文本操作等)](doc/readme/system-func.md)
  * [★ 进阶用法--自定义模版参数说明](doc/readme/system-var.md)
  * [★ 进阶用法--go模版语法](doc/readme/system-go-template.md)

* [【Dashboard页面功能使用】](doc/readme/web.md)
  * [【告警路由功能】](doc/readme/web-router.md)

* [【版本更新说明】](https://github.com/feiyu563/PrometheusAlert/releases)
* [【如何对PrometheusAlert进行二次开发】](https://github.com/feiyu563/PrometheusAlert/wiki/%E5%A6%82%E4%BD%95%E8%BF%9B%E8%A1%8C%E3%80%90PrometheusAlert%E3%80%91%E4%BA%8C%E6%AC%A1%E5%BC%80%E5%8F%91)
* [通用自定义模板共享链接](https://github.com/feiyu563/PrometheusAlert/issues/30)
* [Prometheus rules共享链接](https://github.com/feiyu563/PrometheusAlert/issues/89)
* [【如何捐赠】](doc/readme/donate.md)

--------------------------------------

项目源码

--------------------------------------

 - [【GitHub】: PrometheusAlert](https://github.com/feiyu563/PrometheusAlert)
 - [【码云】: PrometheusAlert](https://gitee.com/feiyu563/PrometheusAlert)

--------------------------------------

加入PrometheusAlert微信交流群

--------------------------------------


![me](doc/images/wx.png)

---

Email: 244217140@qq.com

----
