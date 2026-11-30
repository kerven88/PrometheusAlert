# Prometheus 和 Alertmanager 远程配置管理

在监控服务所在主机或容器旁部署 `monitor-config-api`。每个实例管理一个配置目录，并将变更应用到同一个 Prometheus 或 Alertmanager 实例。配置目录应是服务实际读取的目录，并允许配置 API 进程读写。容器部署时挂载整个目录，以便服务能读取原子替换后的文件。

## 构建和启动

```sh
go build -o monitor-config-api ./cmd/monitor-config-api
```

为每个实例设置独立的 `MONITOR_CONFIG_TOKEN`，长度至少 32 字节。在 **Prometheus** 主机上运行：

```sh
./monitor-config-api -listen 127.0.0.1:9095 -dir /etc/prometheus -reload-url http://127.0.0.1:9090
```

在 **Alertmanager** 主机上运行：

```sh
./monitor-config-api -listen 127.0.0.1:9096 -dir /etc/alertmanager -reload-url http://127.0.0.1:9093
```

跨主机访问时，通过 HTTPS 反向代理将各实例的 `/configs` 暴露给 PrometheusAlert。Prometheus 启动参数需包含 `--web.enable-lifecycle`。如果重新加载入口要求 Bearer 认证，可为对应实例设置 `MONITOR_RELOAD_TOKEN`。

## 设置 PrometheusAlert

将配置 API 的完整 URL 和对应令牌填入 `conf/app.conf`，然后重启 PrometheusAlert。

```ini
prometheus_config_api_url=https://prometheus-config.example.com/configs
prometheus_config_api_token=<与 Prometheus 配置 API 实例相同的令牌>
alertmanager_config_api_url=https://alertmanager-config.example.com/configs
alertmanager_config_api_token=<与 Alertmanager 配置 API 实例相同的令牌>
```

原有的 `prometheus_config_dir` 和 `alertmanager_config_dir` 由配置 API 实例的 `-dir` 参数取代。监控配置页面可查看、新建、编辑和删除目录顶层的 YAML 文件，单个文件上限为 1 MiB。保存和删除后，配置 API 会请求相应监控服务的 `POST /-/reload`。如果重新加载失败或超时，页面会提示磁盘上的文件已修改。可返回列表修正文件，或点击「重新加载」重试。新建文件的权限为 `0600`，因此配置服务与读取新文件的监控进程需使用同一系统用户，或由部署环境调整文件访问权限。
