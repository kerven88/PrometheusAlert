# EKS 原生 Deployment 配置管理

[部署补丁](eks-deployment.patch) 基于 `infra-gamecenter-prod-tf` 中 `scripts/monitoring/deployment` 的 01、02、04 清单，命名空间为 `monitor`。

- Prometheus 和 Alertmanager 各增加一个配置 sidecar、一个 1 GiB 的 `gp3` 配置 PVC 和一个集群内 Service。现有监控数据继续使用原来的 PVC。
- 初始化容器从现有 ConfigMap 复制 YAML。Prometheus 规则放在配置目录顶层，供当前 API 管理。Alertmanager 的通知模板保留原有 ConfigMap 挂载。
- 初始化成功后，运行配置以 PVC 中的文件为准。更新原 ConfigMap 中的主配置或规则不会覆盖已经初始化的 PVC。既有两个监控 Deployment 都是单副本并使用 `Recreate`，更新期间会短暂停机。PrometheusAlert 补丁也使用 `Recreate`，让同一时间只有一个 Pod 使用现有 SQLite 数据卷。

## 构建镜像

在 PrometheusAlert 仓库根目录执行，先将镜像变量设为自己的 ECR 仓库和新版本标签。构建平台需要匹配监控节点的架构。

```sh
docker build -f cmd/monitor-config-api/Dockerfile -t "$MONITOR_CONFIG_IMAGE" .
docker build -t "$PROMETHEUS_ALERT_IMAGE" .
docker push "$MONITOR_CONFIG_IMAGE"
docker push "$PROMETHEUS_ALERT_IMAGE"
```

## 准备令牌

先确认 kubectl 指向目标 EKS 集群。以下命令分别创建两份随机令牌。若 Secret 已存在，使用已有令牌或通过部署流程轮换。

```sh
(
  set -eu
  umask 077
  token_dir="$(mktemp -d)"
  trap 'rm -rf "$token_dir"' EXIT
  for service in prometheus alertmanager; do
    openssl rand -hex 32 | tr -d '\n' > "$token_dir/$service"
    kubectl -n monitor create secret generic "$service-config-api-token" \
      --from-file=token="$token_dir/$service"
  done
)
```

补丁会通过 `secretKeyRef` 将令牌同时注入配置 sidecar 和 PrometheusAlert。PrometheusAlert 的 `app.conf` 使用环境变量占位符。

## Deployment 配置挂载

以下片段对应补丁中的 `spec.template.spec`。合并时保留现有容器的镜像、参数、探针和运行数据卷。两个 Pod 都使用 `fsGroup: 65534`，初始化容器和主容器、sidecar 使用 UID/GID `65534`，以便读取权限为 `0600` 的配置文件。每个初始化容器都把 `writable-config` 挂到 `/work`，复制完成后创建 `/work/.initialized`。

### Prometheus

```yaml
# spec.template.spec 下的配置挂载节选
initContainers:
  - name: seed-monitor-config
    volumeMounts:
      - name: writable-config
        mountPath: /work
      - name: config
        mountPath: /seed/config
        readOnly: true
      - name: alert-rules
        mountPath: /seed/rules
        readOnly: true
containers:
  - name: prometheus
    volumeMounts:
      - name: writable-config
        mountPath: /etc/prometheus
        readOnly: true
      - name: data
        mountPath: /prometheus
  - name: monitor-config-api
    args:
      - -listen=0.0.0.0:9095
      - -dir=/etc/prometheus
      - -reload-url=http://127.0.0.1:9090
    volumeMounts:
      - name: writable-config
        mountPath: /etc/prometheus
volumes:
  - name: writable-config
    persistentVolumeClaim:
      claimName: prometheus-configuration
  - name: config
    configMap:
      name: prometheus-config
  - name: alert-rules
    configMap:
      name: prometheus-alert-rules
  - name: data
    persistentVolumeClaim:
      claimName: prometheus-data
```

Prometheus 使用 `--config.file=/etc/prometheus/prometheus.yml` 和已有的 `--web.enable-lifecycle`。初始化时将 `/seed/config/prometheus.yml` 和 `/seed/rules/*.yml` 复制到 `/work`。补丁同步把 `rule_files` 中的路径调整为 `/etc/prometheus/<规则文件>.yml`，例如 `/etc/prometheus/node-alerts.yml`。

### Alertmanager

```yaml
# spec.template.spec 下的配置挂载节选
initContainers:
  - name: seed-monitor-config
    volumeMounts:
      - name: writable-config
        mountPath: /work
      - name: config
        mountPath: /seed
        readOnly: true
containers:
  - name: alertmanager
    volumeMounts:
      - name: writable-config
        mountPath: /etc/alertmanager
        readOnly: true
      - name: templates
        mountPath: /etc/alertmanager/templates
        readOnly: true
      - name: data
        mountPath: /alertmanager
      - name: tmp
        mountPath: /tmp
  - name: monitor-config-api
    args:
      - -listen=0.0.0.0:9095
      - -dir=/etc/alertmanager
      - -reload-url=http://127.0.0.1:9093
    volumeMounts:
      - name: writable-config
        mountPath: /etc/alertmanager
volumes:
  - name: writable-config
    persistentVolumeClaim:
      claimName: alertmanager-configuration
  - name: config
    configMap:
      name: alertmanager-config
  - name: templates
    configMap:
      name: alertmanager-config
      items:
        - key: notification.tmpl
          path: notification.tmpl
  - name: data
    persistentVolumeClaim:
      claimName: alertmanager-data
  - name: tmp
    emptyDir: {}
```

Alertmanager 使用 `--config.file=/etc/alertmanager/alertmanager.yml`。初始化时创建 `/work/templates` 并把 `/seed/alertmanager.yml` 复制到 `/work`。配置中的 `/etc/alertmanager/templates/*.tmpl` 继续读取 ConfigMap 中的通知模板。

## PrometheusAlert 的 app.conf

在 `04-prometheusalert.yaml` 的 ConfigMap `prometheus-alert-center-conf` 中，将以下四项加入 `data.app.conf`。Deployment 继续将该键挂载到 `/app/conf/app.conf`。

```ini
prometheus_config_api_url=http://prometheus-config-api.monitor.svc:9095/configs
prometheus_config_api_token=${MONITOR_PROMETHEUS_CONFIG_TOKEN}
alertmanager_config_api_url=http://alertmanager-config-api.monitor.svc:9095/configs
alertmanager_config_api_token=${MONITOR_ALERTMANAGER_CONFIG_TOKEN}
```

在 PrometheusAlert 容器的 `env` 中加入以下两项。相同的 Secret 已由补丁分别注入两个 sidecar 的 `MONITOR_CONFIG_TOKEN`。

```yaml
- name: MONITOR_PROMETHEUS_CONFIG_TOKEN
  valueFrom:
    secretKeyRef:
      name: prometheus-config-api-token
      key: token
- name: MONITOR_ALERTMANAGER_CONFIG_TOKEN
  valueFrom:
    secretKeyRef:
      name: alertmanager-config-api-token
      key: token
```

## 合并部署清单

在基础设施仓库根目录运行。将补丁路径换成实际绝对路径。

```sh
git apply --check /path/to/eks-deployment.patch
git apply /path/to/eks-deployment.patch
```

将两个 `monitor-config-api:REPLACE_ME` 替换为同一个配置服务镜像，将 `prometheus-alert:REPLACE_ME` 替换为新构建的控制台镜像。审查变更后，使用现有的部署流程一起应用四份清单。上线后确认三个 Deployment 的 rollout 状态，再从监控配置页面验证两个文件列表和重新加载。

```sh
kubectl -n monitor rollout status deployment/prometheus
kubectl -n monitor rollout status deployment/alertmanager
kubectl -n monitor rollout status deployment/prometheus-alert-center
```
