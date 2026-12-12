# 抢占者门控与延迟调度下沉（1a PR5）

> **读者**
> - 开发：改抢占者过滤规则、延迟调度条件、ActionExcluded 语义
> - 运维：调度 conf 中 `eaprofile` / `delay-schedule` 开关与顺序
> - Code Review：action 是否仍含业务过滤、是否误用 Permit
>
> **状态**：1a 已合入 EA 仓 `for-upgrading`；1b 地基中 preemptor gate 已随 `eaprofile` 移植到本仓 `upgrading-1.16.1`（社区 v1.16.1）。
>
> **维护约定**：本文是 PR5 两项改造的**长期手册**。画像插件总览见 [`eaprofile.md`](./eaprofile.md)；迁移全貌见 [`../upgrading.md`](../upgrading.md)。改代码时同步更新本文与文末变更记录。

---

## 0. 范围与分支

| 项 | 内容 |
|---|---|
| 分支 | `upgrade-preemptor-gate` → 合入 `for-upgrading` |
| A. 抢占者门控 | `eaprofile` 注册 `ActionExcludedFn`；`preempt.go` 删除内联业务过滤 |
| B. 延迟调度剪切 | `HandleJobDelayScheduling` 与 JobInfo delay 辅助方法迁入 `plugins/delayschedule` |

分支三层约定见 [`eaprofile.md`](./eaprofile.md) 第 0 节。

| 阶段 | 状态 |
|---|---|
| 1a PR5 | **已合入 `for-upgrading`** |
| 1b | **地基已完成（`upgrading-1.16.1`）**：`IsActionExcluded` + eaprofile gate / `PreemptableFn` / `ReclaimableFn`；完整清单见 upgrading §6.2 |

---

## 1. 为什么要做

改造前：

1. **抢占者过滤**写在社区 action `preempt.go` 里（读 `Reclaimable` / `PreemptLow` / 队列是否有可回收作业）。这是业务规则，不能留在 L0。
2. **延迟调度**的条件写入与清理在 `framework/session.go`（`HandleJobDelayScheduling`），唯一调用方却是 `delay-schedule` 插件。framework 不应背业务 delay 语义。

PR5 把两者都沉到插件，action / framework 只保留通用扩展点 `IsActionExcluded` / `UpdatePodGroupCondition`。

---

## 2. 抢占者门控（`eaprofile`）

### 2.1 定位

| 层 | 路径 | 职责 |
|---|---|---|
| L2 | `plugins/eaprofile/gate.go` | `preemptorGateFn`：只对 `preempt` 投票 Reject / Abstain |
| L2 | `plugins/eaprofile/eaprofile.go` | `OnSessionOpen`：`Build` 后按需 `AddActionExcludedFn` |
| L0 | `actions/preempt` | 只调用 `ssn.IsActionExcluded(job, "preempt")`，不再内联业务判断 |

**不做的事：**

- 受害者细则 → 1b 的 `PreemptableFn` / `ReclaimableFn`（见 upgrading §4.4.2）
- reclaim 抢占者过滤 → 本 gate **只拦 preempt**（见下）
- 作业排序 / 属性高低 → `task-property`

### 2.2 规则（与改造前 `preempt.go` 等价）

对作业 `job`、队列 `qinfo = ssn.Queues[job.Queue]`，当且仅当以下任一成立时 **Reject**（排除出 preempt 抢占者候选）：

1. `profile.Of(job).Reclaimable` —— 作业本身是可回收方，不应当抢占者；或
2. `!profile.QueueOf(qinfo).PreemptLow && !profile.QueueHasReclaimable(qinfo, ssn.JobsByQueue)` —— 队列既不允许抢低优，又没有可回收/弹性受害者可抢。

否则 **Abstain**。

实现（摘录）：

```go
func preemptorGateFn(ssn *framework.Session) api.ActionExcludedFn {
	return func(obj interface{}, action string) int {
		if action != api.ActionPreempt {
			return schutil.Abstain
		}
		job, ok := obj.(*api.JobInfo)
		if !ok || job == nil {
			return schutil.Abstain
		}
		qinfo := ssn.Queues[job.Queue]
		if profile.Of(job).Reclaimable ||
			(!profile.QueueOf(qinfo).PreemptLow &&
				!profile.QueueHasReclaimable(qinfo, ssn.JobsByQueue)) {
			return schutil.Reject
		}
		return schutil.Abstain // 永不 Permit
	}
}
```

`QueueHasReclaimable` 在 `Build` 已填 `QueueProfile.HasReclaimable` 时走预计算，否则扫描 `JobsByQueue` 兜底——与删除前 `preempt.go` 内联写法一致。

### 2.3 设计取舍

| 问题 | 结论 |
|---|---|
| 为什么不用 `JobStarvingFn`？ | reclaim 也调 `JobStarving`，分不清 action，会误拦 reclaim 抢占者 |
| 为什么永不 Permit？ | ActionExcluded 一旦某 tier Permit，后续 tier 不再投票，会绕过 `delay-schedule` / jobbackoff / reservation 等门控 |
| 为什么 action 字符串用 `api.ActionPreempt`？ | 避免插件 import `actions/preempt` |
| 关闭门控怎么办？ | `eaprofile.preemptor-gate: false` 紧急止血；关闭后 reclaimable 作业可再当抢占者 |

### 2.4 配置与运维

```yaml
tiers:
- plugins:
  - name: eaprofile          # 须早于 capacity；enableActionExcluded 默认 true，勿关
    # arguments:
    #   eaprofile.preemptor-gate: false   # 仅紧急止血
  - name: delay-schedule     # 延迟调度门控（见第 3 节）
  - name: task-property
  - name: capacity
```

| 参数 | 默认 | 含义 |
|---|---|---|
| `eaprofile.preemptor-gate` | `true` | 是否注册抢占者 `ActionExcludedFn` |

**硬依赖：** 生产配置必须启用 `eaprofile`，且插件选项 `enableActionExcluded` 为 true。去掉 eaprofile 或关掉 ActionExcluded 后，`preempt` **不再**过滤 reclaimable 抢占者。

运维步骤摘要见 [`../user-guide/how_to_use_eaprofile.md`](../user-guide/how_to_use_eaprofile.md)。

### 2.5 与 preempt action 的衔接

```
preempt.Execute
  └─ for job in Jobs:
       … JobValid / Queue / JobStarving …
       if ssn.IsActionExcluded(job, "preempt") { skip }   ← eaprofile gate 在此投票
       if ssn.IsBackoffBlocked(job) { skip }
       push as preemptor candidate
```

`IsActionExcluded` 按 tier 聚合：任一插件 Reject → 排除；某 tier 有 Permit → 提前放行后续 tier（因此本 gate 禁止 Permit）。

---

## 3. 延迟调度剪切（`delay-schedule`）

### 3.1 定位

| 层 | 路径 | 职责 |
|---|---|---|
| L2 | `plugins/delayschedule/delay.go` | 条件写入/清理；原 JobInfo delay 辅助逻辑（包内私有） |
| L2 | `plugins/delayschedule/delayschedule.go` | `OnSessionOpen` 遍历作业；注册全 action 的 `ActionExcludedFn` |
| L0 | `framework.Session` | 只提供通用 `UpdatePodGroupCondition`；**不再**有 `HandleJobDelayScheduling` |
| L0 | `api.JobInfo` | 保留字段 `TargetScheduleTime` 与解析；保留常量 `DelayScheduleMessagePrefix` / `DelayedScheduleReason` |

### 3.2 行为（原样搬迁）

**OnSessionOpen：**

1. 注册 `ActionExcludedFn`：若 `TargetScheduleTime` 仍在未来 → 对任意 action **Reject**；否则 Abstain。投票不改 status（纯投票）。
2. 对每个作业调用 `handleJobDelayScheduling(ssn, job, now)`：
   - 仍 blocked：若尚无 delay condition，则写 `PendingReason` / `JobFitErrors`，并经 `ssn.UpdatePodGroupCondition` 写入 Unschedulable condition；
   - 已到期：清 delay 相关 FitErrors / PendingReason，并只删除 delay 相关 condition（不覆盖其他插件的 Unschedulable）。

### 3.3 从 api / framework 迁出的符号

| 原位置 | 新位置 |
|---|---|
| `Session.HandleJobDelayScheduling` | `delayschedule.handleJobDelayScheduling` |
| `Session.clearJobDelaySchedulingCondition` | `delayschedule.clearJobDelaySchedulingCondition` |
| `JobInfo.IsDelaySchedulingBlocked` 等 6 个方法 / 包级条件判断 | `delayschedule` 包内私有函数 |
| `api.DelayScheduleMessagePrefix`、`DelayedScheduleReason` | **仍留 api**（PendingReason / 日志约定） |
| `JobInfo.TargetScheduleTime` 及注解解析 | **仍留 api**（会话快照字段；后续可再评估） |

### 3.4 配置

插件名：`delay-schedule`（已在 `factory.go` 注册）。需 `enableActionExcluded`（默认 true）。与 `eaprofile` 同属 ActionExcluded 投票者；二者均永不 Permit，顺序上只要都在 preempt / allocate 会调用 `IsActionExcluded` 即可。

---

## 4. 目录与源码索引

```
pkg/scheduler/plugins/eaprofile/
├── eaprofile.go       New / OnSessionOpen（Build + 可选注册 gate）
├── gate.go            preemptorGateFn
├── gate_test.go
└── eaprofile_test.go

pkg/scheduler/plugins/delayschedule/
├── delayschedule.go   PluginName / OnSessionOpen / actionExcludedFn
├── delay.go           handle / clear / 原 JobInfo delay 辅助
└── delay_test.go      原 session_delay / job_info_delay 用例

pkg/scheduler/actions/preempt/preempt.go
└── 仅 IsActionExcluded；无 Reclaimable / PreemptLow 内联过滤
```

---

## 5. 测试

| 测试 | 内容 |
|---|---|
| gate 语义 | reclaimable→Reject；PreemptLow→Abstain；无 PreemptLow 且无受害者→Reject；非 preempt action→Abstain；永不 Permit |
| gate 开关 | `eaprofile.preemptor-gate: false` 不注册；OpenSession + `IsActionExcluded` 联调 |
| preempt 单测 | tiers 中加入 `eaprofile` 且 `EnabledActionExcluded=true`；原"可回收不能抢"等用例仍过 |
| delay | blocked 写 condition；已有 condition 不重写；到期清理且保留其他 Unschedulable；ActionExcluded 对未来目标时间 Reject |

```bash
go test ./pkg/scheduler/plugins/eaprofile/ ./pkg/scheduler/plugins/delayschedule/ \
  ./pkg/scheduler/actions/preempt/ -count=1
```

---

## 6. Code Review 清单

**抢占者门控**

- [ ] `preempt.go` 无 `Reclaimable` / `PreemptLow` / `QueueHasReclaimable` 内联过滤
- [ ] gate 只对 `api.ActionPreempt` 投票；返回值只有 Reject / Abstain
- [ ] 未 import `actions/preempt`
- [ ] 默认开启；关闭路径有文档说明
- [ ] preempt 相关单测 tiers 含 eaprofile + EnabledActionExcluded

**延迟调度**

- [ ] `framework/session.go` 无 `HandleJobDelayScheduling`
- [ ] api 无 delay 辅助方法（常量与 `TargetScheduleTime` 字段除外）
- [ ] 清理 condition 时不误删其他 Unschedulable
- [ ] ActionExcluded 投票与 condition 更新分离（Open 写状态，Fn 只投票）

**分层**

- [ ] 未在社区已有 action/framework 文件新增业务名词
- [ ] 跑过 `./hack/verify-base-layer.sh`

---

## 7. 相关文档

| 文档 | 用途 |
|---|---|
| [`eaprofile.md`](./eaprofile.md) | 画像插件总手册、分支约定、路线图 |
| [`../upgrading.md`](../upgrading.md) | §4.4.1 门控动机；§6.1 PR5 |
| [`../user-guide/how_to_use_eaprofile.md`](../user-guide/how_to_use_eaprofile.md) | 运维启用与 `preemptor-gate` |
| `jobbackoff-plugin-design.md` | 同类 ActionExcluded 永不 Permit 约定 |

---

## 8. 变更记录

| 日期 | 说明 |
|---|---|
| 2026-11-26 | 初版：从 upgrading §4.4.1 / PR5 实现拆出独立手册（抢占者 gate + delay 剪切）；对齐 `upgrade-preemptor-gate` |
