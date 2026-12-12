# eaprofile：业务画像插件与 `ea/profile` 库

> **读者**
> - 开发：新增 / 修改业务属性解析、消费方切换、插件钩子
> - 运维：调度配置、上线顺序、指标与排障
> - Code Review：分层边界、是否允许改社区文件、评审清单
>
> **状态**：1a（PR-A～PR5）已合入 EA 仓 `for-upgrading`；1b 地基已在本仓 **`upgrading-1.16.1`**（基于社区 v1.16.1）落地：`ActionExcluded`、`ea/profile`、`ea/gpumodel`、1b 版 `eaprofile`、`PendingReason`/`JobUpdateHook` + capacity 分类、守卫默认阻断。剩余：业务插件分批移植（7d）、gang 统计迁移、jobbackoff 等（11）。  
> **维护约定**：本文是该子系统的**长期手册**。迁移全貌与工作量见 [`../upgrading.md`](../upgrading.md)；GPU 型号见 [`gpumodel.md`](./gpumodel.md)；抢占者门控与 delay 剪切见 [`preemptor-gate.md`](./preemptor-gate.md)。改代码时同步更新本文对应章节与文末变更记录。

---

## 0. 分支约定

升级改造不直接堆在 `gpu-numa` 上，也不在集成分支里开干，按三层使用：

```
# 1a（EasyAlgorithm 仓）
origin/gpu-numa              ← 线上/主开发基线，尽量稳
       │
       ▼
for-upgrading                ← 升级集成分支：只合并各 upgrade-* ，联调与观察
       │
       ├── upgrade-eaprofile           ← 1a PR-A（ea/profile + eaprofile）
       ├── upgrade-profile-consumers   ← 1a PR-B（消费方改读 profile）
       ├── upgrade-remove-api-fields   ← 1a PR-C / PR6（删除 api 业务字段）
       ├── upgrade-gpumodel            ← 1a PR4（ea/gpumodel + 节点/任务型号画像）
       ├── upgrade-preemptor-gate      ← 1a PR5（抢占者 ActionExcludedFn + delay 剪切）
       └── upgrade-…

# 1b（volcano-sh 仓，社区 v1.16.1）
v1.16.1
       │
       ▼
upgrading-1.16.1             ← 1b 落地点；对照 ea-origin/for-upgrading 移植，不 merge
```

| 分支 | 职责 | 不要做 |
|---|---|---|
| `gpu-numa` | 日常修 bug、与升级无关的功能；1a 观察通过后再接收 `for-upgrading` | 不直接合未验证完的下沉改造 |
| `for-upgrading` | 从最新 `gpu-numa` 拉出；合并各 `upgrade-*`；集成验证 | 不在上面直接写大块功能代码 |
| `upgrade-*` | 单个可评审单元；PR 默认打向 `for-upgrading` | 不把多个 PR 的改动混在同一功能分支 |
| `upgrading-1.16.1` | 1b：在社区 v1.16.1 上移植 L1/L2 与翻译钩子 | 不 merge `for-upgrading`；大块 EA 插件按专题分批合入 |

**日常流程**

1. 从 `for-upgrading`（或已同步的 `gpu-numa`）拉 `upgrade-<topic>`
2. 开发、单测、按本文 CR 清单自检
3. 向 **`for-upgrading`** 提 PR 并合入
4. 在 `for-upgrading` 上联调；定期把 `gpu-numa` 的新提交 merge/rebase 进来，避免漂太远
5. 1a 整段（或约定的里程碑）观察通过后，再提 **`for-upgrading` → `gpu-numa`** 的集成 PR

**当前对应关系**

| 分支 | 内容 |
|---|---|
| `upgrade-eaprofile` | **PR-A（已合入 `for-upgrading`）**：`ea/profile`、`eaprofile`、`verify-base-layer.sh`、本手册 |
| `upgrade-profile-consumers` | **PR-B（已完成）**：插件 / action 消费方改读 `profile.Of` |
| `upgrade-remove-api-fields` | **PR-C / PR6（本分支）**：删除 api 业务字段与旧解析；枚举迁入 `profile` |
| `upgrade-gpumodel` | **PR4 / PR4'（本分支，进行中 / 待评审）**：`ea/gpumodel`、`NodeProfile` / `TaskGPU` / `TaskRequest`、消费方迁移、删除 api 的 GPU / 节点字段 |
| `upgrade-preemptor-gate` | **PR5（已合入 `for-upgrading`）**：细则见 [`preemptor-gate.md`](./preemptor-gate.md) |
| `for-upgrading` | 1a 集成分支；已含 PR-A～PR5 |
| `upgrading-1.16.1` | **1b 落地点**（本仓）；已含 ActionExcluded + `ea/*` + 1b `eaprofile` |

---

## 1. 定位

把挂在社区 `api` / `actions` 上的业务概念（可回收、弹性、作业属性、在线超时、GPU 型号等）集中到：

| 层 | 路径 | 职责 |
|---|---|---|
| **L1 库** | `pkg/scheduler/ea/profile` | 纯解析 + 会话画像表；不依赖插件、不依赖 prometheus |
| **L2 插件** | `pkg/scheduler/plugins/eaprofile` | 每个会话 `Build` / `Reset`；后续承担翻译、门控、自检、指标 |
| **L1 库** | `pkg/scheduler/ea/gpumodel` | GPU 型号注册表（由 eaframework 构建；细则见 [`gpumodel.md`](./gpumodel.md)） |

**不做的事（划给别的插件）：**

- 作业排序、按属性高低抢占 → `task-property`
- 配额 / inqueue → `capacity`
- 延迟调度 → `delayschedule`
- 退避 → `jobbackoff`

决策：**不**把画像逻辑并入 `task-property`，保持职责清晰。线上配置需显式启用 `eaprofile`。

---

## 2. 架构与依赖

```
L2  plugins/eaprofile
      OnSessionOpen  → profile.Build(jobs, queues, nodes)
      OnSessionClose → profile.Reset()
      （后续）translate / victim / gate / selfcheck / metrics
        │
        ▼
L1  ea/profile          ea/gpumodel
      Parse* / Of / QueueOf / NodeOf / TaskGPU / TaskRequest
        │
        ▼
L0  社区 api / framework / actions
      只允许通用扩展点；禁止新增业务名词
```

依赖方向：**L0 ← L1 ← L2**。

- L0 **不得** `import pkg/scheduler/ea/...`
- L1 **不得** import 任何 `plugins/*`
- 内部新增的 action 文件（如 `relax.go`）可以依赖 L1，不能依赖 L2

守卫脚本：`hack/verify-base-layer.sh`（相对基线 `v1.16.1` 扫描社区文件中的业务词）。默认 `BLOCK=1` 阻断；`BLOCK=0` 报告模式。

---

## 3. 库接口（开发）

### 3.1 画像类型

```go
type JobProfile struct {
    Property           profile.JobProperty // prod-high / prod-medium / exp-high / exp-medium / elastic-sla
    Type               profile.JobType     // online_infer / offline_infer / train
    Reclaimable        bool                // 可被其他队列回收
    InQueuePreemptable bool                // 同队列可被高优抢
    Elastic            bool                // 弹性作业
    ReqSLA             bool                // 整机卡（原 ReqSLAMachine）
    PermitOnGPU        uint8
}

type QueueProfile struct {
    SkipQuotaPreempt bool
    PreemptLow       bool
    HasReclaimable   bool // 会话内预计算（Build）；未建表时为 false
}
```

`JobProperty` / `JobType` / `TaskProperty` / `TaskType` 及其常量已在 PR-C 从 `api/types.go` 迁入 `ea/profile/types_enums.go`。注解 key 常量（`JobReclaimable`、`TaskPropertyKey` 等）仍留在 `api/constants.go`。

### 3.2 导出函数

| 函数 | 含义 |
|---|---|
| `ParseJob(pg)` | 从 PodGroup 解析作业画像（含 `setDefaultPreemptProperty`） |
| `ParseQueue(q)` | 从 Queue 解析队列画像 |
| `TaskElastic(pod)` / `TaskPodPreemptable(pod)` / `TaskOnlineTimeout(pod)` | Pod 级，缺省 false |
| `Build(jobs, queues, nodes)` | 建会话表；返回 `BuildStats`（含非法注解计数） |
| `Reset()` | 清空会话表 |
| `Of(job)` / `QueueOf(q)` | 查表；未命中则直接解析 `job.PodGroup` / `q.Queue`（**不再**回退到 `JobInfo`/`QueueInfo` 字段，这些字段已删除）。`QueueOf` 未命中时 `HasReclaimable=false` |
| `QueueHasReclaimable(q, jobsByQueue)` | 优先用会话表的 `HasReclaimable`；未建表则遍历 `jobsByQueue` 逐个解析 `Reclaimable \|\| Elastic` |
| `TaskElasticOf` / `TaskPodPreemptableOf` / `TaskOnlineTimeoutOf` | 仅解析 `ti.Pod`（nil 安全），不再读 TaskInfo 字段 |
| `JobMinResources(job)` / `JobElasticResources(job)` | 弹性作业未设 `MinResources` 时的最小资源估算；`api.JobInfo.GetMinResources` 只保留社区语义 |
| `IsReplicaGangJob(job)` | 弹性推理作业且 `replica-gang=true` |
| `IsElasticInferJob(job)` | 弹性推理作业判定 |
| `NodeOf(node)` | 节点画像（`NodeProfile`：型号、设备资源名、节点池类型 `NodeScheduleType`、每卡 CPU/内存比例）；表未命中则现场计算 |
| `TaskGPU(task)` | 任务 GPU 型号 `gpumodel.ID`；有会话表时只查表（不在表里即 None），无表时现场计算 |
| `TaskRequest(task)` | 有 jdos 型号标签且型号已知时，把设备资源名改成型号资源名后的请求（原 `ResreqReplaceScalar`），否则返回 `task.Resreq`；只读 |
| `PendingResources(job)` | Pending 任务的 `TaskRequest` 之和（原 `JobInfo.GetPendingResources`） |
| `TaskIsTrain(pod)` | 原 `TaskInfo.IsTrain` |

### 3.3 消费方替换规则（PR2+）

| 原写法 | 新写法 |
|---|---|
| `job.ReclaimAble` | `profile.Of(job).Reclaimable` |
| `job.Elasticable` | `profile.Of(job).Elastic` |
| `job.Preemptable`（内部语义） | `profile.Of(job).InQueuePreemptable` |
| `job.JobProperty` / `JobType` / `ReqSLAMachine` / `PermitedOnGPU` | `.Property` / `.Type` / `.ReqSLA` / `.PermitOnGPU` |
| `task.Elastic` | `profile.TaskElastic(task.Pod)` |
| `queue.PreemptLow` 等 | `profile.QueueOf(queue).*` |
| `api.IsElasticInferJob(job)`（已删除） | `profile.IsElasticInferJob(job)` |
| `api.IsReplicaGangJob(job)`（已删除） | `profile.IsReplicaGangJob(job)` |
| `job.GetMinResources()` / `GetElasticResources()`（弹性语义） | `profile.JobMinResources(job)` / `profile.JobElasticResources(job)` |

热点路径先 `p := profile.Of(job)` 再复用。

### 3.4 必须保留的行为 quirk

- `parseAnnotationsToBool`：`Annotations` 或 `Labels` 任一为空 → `false`（与旧 `ParseAnnotationsToBool` 一致）
- 可回收优先 `volcano.sh/preemptable`，再 `scheduling.k8s.io/reclaimable`
- `setDefaultPreemptProperty` 按属性覆盖；弹性作业强制 `Reclaimable`/`InQueuePreemptable` 为 false
- 非法布尔值汇总进 `BuildStats.InvalidKeys`，由插件每会话打一次日志，禁止每秒 Warning

---

## 4. 插件与配置（运维）

### 4.1 当前能力

- `OnSessionOpen`：`profile.Build`（作业、队列、节点画像 + 任务型号 / 改名后请求）；GPU 注册表为 `gpumodel.Builtin()`（eaframework 构建，无热加载）
- `OnSessionClose`：`profile.Reset`
- 无型号 ConfigMap 参数；翻译 / 受害者 / 门控钩子后续 PR

**未启用 `eaprofile` 时**：`Of` / `QueueOf` 现场解析 PodGroup / Queue，作业级判定与改造前一致；但 `QueueProfile.HasReclaimable` 只有 `Build` 才会置位（`QueueHasReclaimable` 会遍历 `JobsByQueue` 兜底）。PR-C 之后 api 字段已不存在，**生产配置必须启用 `eaprofile`**（单测可改用 `profile.Build` 或 `profiletest` 辅助）。
**启用后**：会话内每个作业只解析一次，决策与现场解析一致。

### 4.2 配置要求

必须在 **tier1 靠前、早于 `capacity`**（capacity 的 `OnSessionOpen` 算 inqueue；1b 翻译 `SchGated` 后更依赖此顺序）：

```yaml
tiers:
- plugins:
  - name: jobbackoff
    # ...
  - name: eaprofile          # 必加；须早于 capacity
  - name: task-property
  - name: capacity
    # ...
- plugins:
  - name: cooldown           # 此 tier 不得放受害者插件（规则见 upgrading 4.6.7）
```

参数：

| 参数 | 默认 | 含义 |
|---|---|---|
| `eaprofile.preemptor-gate` | true | 抢占者 `ActionExcludedFn`（细则见 [`preemptor-gate.md`](./preemptor-gate.md)） |
| `eaprofile.online-timeout-gate` | true | 在线超时 → SchGated（1b） |

GPU 型号表由 `ea/gpumodel.Builtin()` 从 eaframework 构建，**无** `gpu-model-file` 参数（见 [`gpumodel.md`](./gpumodel.md)）。

### 4.3 上线检查

1. `factory` 已注册 `eaprofile`（本仓库已加）
2. ConfigMap / 调度 conf 已加 `name: eaprofile` 且位于 capacity 之前
3. 滚动后看日志：`eaprofile: profile build done`（`-v=4`）或非法注解 Warning
4. 回滚：去掉配置行或回退镜像即可；未切换消费方时去掉插件不影响决策

### 4.4 指标（规划，PR 后续落地）

| 指标 | 类型 | 含义 |
|---|---|---|
| `volcano_eaprofile_jobs` | Gauge | 本会话建画像作业数 |
| `volcano_eaprofile_invalid_annotations` | Gauge | 非法注解数（按 key） |
| `volcano_eaprofile_translated_tasks` | Gauge | 翻译为 true 的任务数（1b） |
| `volcano_eaprofile_preempt_gate_rejected_total` | Counter | 抢占者过滤拒绝次数 |
| `volcano_eaprofile_config_violation` | Gauge | 配置违规（R1/R2/R3） |

建议告警：`config_violation == 1` 持续 5 分钟；`translated_tasks{kind="schgated"}` 陡增时排查上游在线超时。

---

## 5. 目录与源码索引

```
pkg/scheduler/ea/profile/
├── types.go           JobProfile / QueueProfile / BuildStats
├── types_enums.go     JobProperty / JobType / TaskProperty / TaskType（PR-C 自 api 迁入）
├── parse_job.go       ParseJob、setDefaultPreemptProperty
├── parse_queue.go     ParseQueue
├── parse_task.go      TaskElastic / TaskPodPreemptable / TaskOnlineTimeout
├── table.go           Build / Reset / Of / QueueOf / QueueHasReclaimable
├── helpers.go         IsElasticInferJob / IsReplicaGangJob / JobMinResources
├── node.go            NodeScheduleType / NodeProfile / parseNode / NodeOf
├── task_gpu.go        TaskGPU / TaskRequest / PendingResources / TaskIsTrain
├── profiletest/       单测辅助：用注解表达 reclaimable / elastic / property 等
└── *_test.go

pkg/scheduler/ea/gpumodel/        （叶子包；完整索引见 gpumodel.md §11）

pkg/scheduler/plugins/eaprofile/
├── eaprofile.go       New / OnSessionOpen / OnSessionClose
└── eaprofile_test.go
# 后续：translate.go victim.go gate.go selfcheck.go metrics.go

hack/verify-base-layer.sh
```

注册：`pkg/scheduler/plugins/factory.go` → `eaprofile.New`。

---

## 6. Code Review 清单

评审涉及本子系统的 PR 时按项勾选（可复制到 PR 描述）：

**分层**

- [ ] 未在社区已有文件（相对 `v1.16.0` 的 api/framework/actions/cache/metrics/conf/util）中新增业务名词
- [ ] 业务解析只进 `ea/profile` / `ea/gpumodel`，不进插件互相 import
- [ ] L0 未 import `pkg/scheduler/ea/...`（`scheduling_unit` 临时例外见 [`gpumodel.md`](./gpumodel.md) §10）
- [ ] 跑过 `./hack/verify-base-layer.sh`，新增泄漏有说明或已消除

**行为**

- [ ] 解析变更有与旧 `SetPodGroup` / `NewQueueInfo` / `NewTaskInfo` 的等价性测试
- [ ] 保留第 3.4 节 listed quirks，或在本文与测试中显式记录行为变更
- [ ] `Build` 后表只读；`Of` 未命中不写回；`OnSessionClose` 调用 `Reset`

**配置与运维**

- [ ] 若新增插件参数 / 指标 / 告警，已更新本文第 4 节
- [ ] 若要求配置顺序或新的受害者插件名单，已更新本文与 `upgrading.md` 相关节
- [ ] `eaprofile` 仍位于 capacity 之前（或文档说明了新顺序约束）

**范围**

- [ ] 未把排序 / 属性抢占逻辑塞进 `eaprofile`（那是 `task-property`）
- [ ] 未把配额 / PendingReason 定稿塞进 `eaprofile`（那是 `capacity` 等）

---

## 7. 验证命令

```bash
go test ./pkg/scheduler/ea/profile/ -count=1
go test ./pkg/scheduler/ea/profile/ -race -count=1
go test ./pkg/scheduler/plugins/eaprofile/ -count=1
./hack/verify-base-layer.sh
```

---

## 8. 实施进度与路线图

迁移阶段定义见 [`../upgrading.md`](../upgrading.md) 第 6 节。此处只维护**本子系统**进度，方便日常开发对齐。

| 阶段 | 内容 | 状态 |
|---|---|---|
| 1a PR-A（原 PR1） | `ea/profile` + `eaprofile` 建表/清空；`verify-base-layer.sh` 报告模式 | **已合入 `for-upgrading`** |
| 1a PR-B（原 PR2+PR3） | 插件 + action 消费方改读 `profile.Of`（判断逻辑先不动） | **已完成** |
| 1a PR4 | `ea/gpumodel` + 节点/任务型号画像 + 消费方迁移；删除 api GPU 字段。细则见 [`gpumodel.md`](./gpumodel.md) | **已合入 `for-upgrading`**；内置表由 eaframework 构建 |
| ~~1a PR4'~~ | ~~`eaprofile.gpu-model-file` 热加载~~ | **已取消** |
| 1a PR5 | 抢占者 `ActionExcludedFn` + delay 剪切。细则见 [`preemptor-gate.md`](./preemptor-gate.md) | **已合入 `for-upgrading`** |
| 1a PR-C（原 PR6） | 删除 api 业务字段与旧解析；枚举迁入 `profile` | **已完成（`upgrade-remove-api-fields`）** |
| 1b-7a | L0：`ActionExcludedFn` + preempt/reclaim 入口 | **已完成（`upgrading-1.16.1`）** |
| 1b-7b | L1：移植 `ea/profile`、`ea/gpumodel`（注解 key 在 `annot.go`） | **已完成（`upgrading-1.16.1`）** |
| 1b-7c | L2：1b 版 `eaprofile`（翻译 + 受害者钩子 + gate + selfcheck + metrics） | **已完成（`upgrading-1.16.1`）** |
| 1b-7d | 分批移植 EA 业务插件 / 内部 action | **未开始**（社区树无 property/slaNode/queue-reclaim 等；capacity 仅先落地 PendingReason 分类） |
| 1b-8/9 | SchGated / Preemptable 并集 + 钩子（设计见 upgrading §4.3 / §4.4） | **已完成**（含在 7c） |
| 1b-10 | PendingReason → capacity `OnSessionClose`；gang 统计 → `JobUpdateHook` | **进行中**：L0 + capacity classify 已落地；gang 统计待迁 |
| 1b-11 | jobbackoff / job-lifecycle / node-metrics | **未开始** |
| 1b-12 | `verify-base-layer.sh` 阻断模式 | **已完成**（默认 `BASE=v1.16.1` / `BLOCK=1`） |

1a 完成标准：api 层无业务字段；action 不再读 api 业务字段。可单独上线观察。  
1b 地基完成标准：见 [`../upgrading.md`](../upgrading.md) §6.2；完整 1b 还需 7d / 10（gang）/ 11。

---

## 9. 相关文档

| 文档 | 用途 |
|---|---|
| [`../upgrading.md`](../upgrading.md) | 分层拆分总方案、1a/1b、工作量、待确认问题 |
| [`gpumodel.md`](./gpumodel.md) | GPU 型号注册表、节点/任务画像、消费方改造 |
| [`preemptor-gate.md`](./preemptor-gate.md) | 1a PR5：抢占者门控 + delay 剪切 |
| [`../user-guide/how_to_use_eaprofile.md`](../user-guide/how_to_use_eaprofile.md) | 运维向：如何配置与启用 |
| `upgrading.md` 附录 A | `task-property` / preempt 改造示例 |
| `upgrading.md` 附录 B | 为何 1b 不切 gangpreempt / gangreclaim |

---

## 10. 变更记录

| 日期 | 说明 |
|---|---|
| 2026-11-23 | 初版：从 PR1 实施说明提升为长期手册；独立 `eaprofile`（不并入 task-property）；PR1 建表/清空已落地 |
| 2026-11-23 | 增加第 0 节分支约定：`gpu-numa` / `for-upgrading` / `upgrade-*`；创建集成分支并合入 PR-A |
| 2026-11-23 | PR-A 收尾完成；开出 PR-B 分支 `upgrade-profile-consumers`（消费方改读 profile） |
| 2026-11-23 | PR-B：插件 / action / cache / framework 改读 `profile`；`Of`/`QueueOf`/`Task*Of` 在无会话表时回退到仍存在的 api 字段，保证单测与未启 eaprofile 时行为不变 |
| 2026-11-23 | PR-B 完成；PR-C：删除 api 业务字段与旧解析，`Of`/`QueueOf` 未命中只解析 PodGroup/Queue，不再回退 api 字段；`HasReclaimable` 需 `eaprofile`（或测试里 `Build`）才预计算；新增 `profiletest` 单测辅助 |
| 2026-11-23 | PR4 / PR4'（`upgrade-gpumodel`）：新增叶子包 `ea/gpumodel`；`profile` 增加 `NodeProfile` / `TaskGPU` / `TaskRequest` / `TaskIsTrain` / `PendingResources`；消费方改读 `profile`；api 删除 GPU 相关字段；非测试代码不再 import eaframework。细则迁至 [`gpumodel.md`](./gpumodel.md) |
| 2026-11-23 | 从 `upgrading.md` §4.2 拆出独立手册 [`gpumodel.md`](./gpumodel.md)；本文只保留交叉引用与进度 |
| 2026-11-26 | 取消 `eaprofile.gpu-model-file`；GPU 表改由 `gpumodel.Builtin()` 从 eaframework 构建 |
| 2026-11-26 | PR5（`upgrade-preemptor-gate`）：抢占者 gate + delay 剪切；细则拆出 [`preemptor-gate.md`](./preemptor-gate.md) |
| 2026-12-12 | 1b 目标改为社区 **v1.16.1**；落地点 `upgrading-1.16.1`；地基（7a/7b/7c + 8/9）已落地；§0/§8 与 upgrading §6.2 对齐进度 |
