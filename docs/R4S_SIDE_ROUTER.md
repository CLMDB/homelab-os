# NanoPi R4S 旁路由 + 华硕主路由（ASUSWRT）适配说明

本分支基于上游 `imetn/homelab-os`，新增以下适配能力：

1. **旁路由只读安全模式（`HOMELAB_SIDE_ROUTER=1`）**
   - 拦截所有会修改宿主机网络、防火墙、代理节点、容器状态与文件的写操作（返回 `403`）。
   - 关闭 `:4443` 救援端口、guardian 守护进程、防火墙 reconciler 与 autopilot 自动切换。
   - 保留登录、设备别名、户型图、宿主机服务登记、测速、Ping / DNS 查询等本地看板能力。

2. **华硕原厂固件只读数据源（`"source": "asus"`）**
   - 通过 OpenSSH `ControlMaster` 长连接复用只读轮询华硕主路由，不改主路由配置。
   - 读取全屋 `dnsmasq.leases`、`ip -4 neigh`、`custom_clientlist`（自定义中文设备名）、各 `wl*` 虚拟接口的终端信号（RSSI / SNR / 协商速率 / 流量）、2.4G / 5G 射频参数，以及每 2 秒一次的 `ppp0` / WAN 实时外网吞吐。

3. **NanoPi R4S 硬件与前端外观适配**
   - 物理网口 `<= 2` 个时，自动切换为 NanoPi R4S 金属外壳双网口视图（USB-C 供电 + `ETH0` / `ETH1` 状态灯与插线效果）。
   - 自动读取后端 `hostName` 显示真实硬件型号与处理器信息。

## 快速构建与部署（arm64）

```sh
# 1. 编译 arm64 静态后端
cd agent
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='-s -w' -o ../homelab-agent-arm64 .

# 2. 构建前端
cd ..
pnpm install --frozen-lockfile
pnpm build
```

在 R4S 上参考 `agent/site.r4s-asus.example.json` 配置 `site.json`（权限 `chmod 600`），安装 `openssh-client` 并将公钥添加到华硕后台（仅限 LAN），重启 `/etc/init.d/homelab-agent` 即可。
