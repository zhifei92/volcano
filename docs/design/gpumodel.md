# gpumodel：GPU 型号注册表与节点 / 任务画像

> **读者**
> - 开发：新增型号（升 eaframework）、改解析规则、消费方切换
> - 运维：无独立型号配置；随调度器发版
> - Code Review：仅 `gpumodel` 依赖 eaframework、与映射表等价、是否允许改社区文件
>
> **状态**：PR4（`ea/gpumodel` + 节点 / 任务型号画像 + 消费方迁移）已合入 `for-upgrading`；内置表改为**进程内从 eaframework 映射表构建**（取消 ConfigMap / `gpu-model-file`）；reserve jdos Idle 查型号资源名的行为**等价保留**（修复单独立项）。
>
> **维护约定**：本文是该子系统的**长期手册**。迁移全貌与工作量见 [`../upgrading.md`](../upgrading.md)；会话画像生命周期与 `eaprofile` 配置见 [`eaprofile.md`](./eaprofile.md)。改代码时同步更新本文对应章节与文末变更记录。

---

## 0. 分支与进度

| 分支 | 内容 |
|---|---|
| `upgrade-gpumodel` | **PR4**：`ea/gpumodel`、画像扩展、消费方迁移；内置表由 eaframework 构建（无 ConfigMap） |
| `for-upgrading` | 集成分支；已含 PR4 |

分支三层约定见 [`eaprofile.md`](./eaprofile.md) 第 0 节。

| 阶段 | 内容 | 状态 |
|---|---|---|
| 1a PR4 | `ea/gpumodel` + 节点/任务型号画像 + 消费方迁移；删除 api 的 `GPUResID`、`GPUTypeMark`、`ReserveFor*` 等 | **已合入 `for-upgrading`** |
| ~~1a PR4'~~ | ~~`eaprofile.gpu-model-file` 热加载~~ | **已取消**：改为仅 eaframework 构建内置表 |
| 后续 | reserve jdos Idle 改用 `GPUDevice`；`scheduling_unit` 汇总逻辑挪出 api | 未开始 |

---

## 1. 定位

把挂在社区 `api` 上的 GPU 型号 / 节点调度类型逻辑集中到：

| 层 | 路径 | 职责 |
|---|---|---|
| **L1 包** | `pkg/scheduler/ea/gpumodel` | 型号注册表：启动时从 eaframework 映射表构建；标签 / 资源名 ↔ 型号；**不** import volcano `api`；**唯一**生产依赖 eaframework 的调度器包 |
| **L1 库** | `pkg/scheduler/ea/profile` | 会话画像：`NodeProfile`、`TaskGPU`、`TaskRequest`、`TaskIsTrain`；生命周期与作业画像相同 |
| **L2 插件** | `pkg/scheduler/plugins/eaprofile` | `OnSessionOpen` → `profile.Build`（含节点与任务型号） |

**分工：**

- `gpumodel` 只管**规则**（表驱动查找）。
- `profile` 管**本会话每个对象的结果**（缓存表）。
- 插件只负责加载时机与 Build / Reset，不互相 import 解析逻辑。

**不做的事：**

- 作业排序、属性抢占 → `task-property`
- 配额 / inqueue → `capacity`（只消费 `TaskRequest` / Canonical）
- 修复 reserve 在 jdos 上查 Idle 的历史行为 → 单独立项（见第 10 节）

---

## 2. 设计概览

```
eaframework/resource   映射表（GPUModuleToResNum / GPUIDToResName / ...）
                 │ 仅 gpumodel.Builtin() 读取一次
                 ▼
ea/gpumodel      Registry + 查找 API（标签/资源名 → 型号 → 资源名/设备名/类型）
                 ▲
ea/profile       画像表扩展：NodeProfile、任务型号、按型号改名后的请求、IsTrain
                 在 eaprofile 的 OnSessionOpen 中与作业画像一起构建
                 ▲
插件             reserve / queue-reclaim / slaNode / capacity / priority / predicates ...
                 读 profile.NodeOf / profile.TaskGPU / profile.TaskRequest
```

- **`gpumodel` 不 import volcano 的 `api`。** 任何地方都能用，不会产生 `api → gpumodel → api` 循环。
- **eaframework 只在 `gpumodel` 生产代码中出现一次**（构建内置表）。插件 / profile / api 消费方不直接 import。不必为了去依赖而手抄一份 YAML；加新型号 = 升 eaframework + 发版。
- **不做 ConfigMap 热加载。** 避免挂载路径、校验失败静默沿用旧表、多集群漂移等问题。
- **会话缓存放在 `profile`，不放在 `gpumodel`。** 与作业画像同一套生命周期（见 [`eaprofile.md`](./eaprofile.md)）。

**分层约束（与 eaprofile 一致）：** L0 ← L1 ← L2。理想状态下 L0 **不得** import `pkg/scheduler/ea/...`。当前 `scheduling_unit.go` / 关卡相关代码仍直接调 `gpumodel`（无环）；更好做法是把汇总逻辑挪进 replica-gang，改用 `profile.TaskRequest`。

---

## 3. 迁移前现状

基础层与 GPU 型号、节点类型相关的逻辑分三组，全部依赖私有模块 eaframework（`coding.jd.com/EasyAlgorithm/eaframework/resource`，v1.5.27）中写死的映射表：

| 组 | 函数 / 字段 | 位置 | 做什么 |
|---|---|---|---|
| 任务 | `TaskInfo.GPUResID`（在 `NewTaskInfo` 中由 `GetGPUTypeID` 算出） | `job_info.go` | 有 `jdos.jd.com/gpu.model` 标签时（依次查 labels、annotations、nodeSelector）用 `GPUModuleToResNum[标签值]`，否则扫描 `Resreq` 中第一个在 `GPUResNameToID` 里的标量资源 |
| | `GetGPUDeviceName` | `job_info.go` | 有标签时用 `GPUModuleToDevice[标签值]`，否则用 `GPUIDToResName[GPUResID]` |
| | `ResreqReplaceScalar` | `job_info.go` | 有标签且型号已知时，把 `Resreq` 里的 `GPUModuleToDevice[标签值]`（如 `nvidia.com/gpu`）改名为 `GPUIDToResName[id]`（如 `nvidia.com/V100`），用于按型号记配额 |
| | `IsTrain` | `job_info.go` | Pod 标签 `easy-algo` 或 `easyalgo.jd.com/hybrid-app-type` 等于 `train` |
| 节点 | `GPUTypeMark`、`GPUResourceName` | `node_info.go`，`NewNodeInfo` / `SetNode` 中赋值 | 节点上的型号 ID 和设备资源名，规则与任务一致：节点标签优先，其次看 `Allocatable` |
| | `ReserveForSLATask` / `SloTask` / `NtbTask` / `CPUTask` | `SetReserveNodeInfo` | 节点标签 `scheduling-type` 取值为 `slaNode` / `bufferNode` / `notebook` / `permitCPUNode` |
| | `ResourceNameGPU`、`RatioCPU`、`RatioMem` | `SetReserveRatio` | 节点上只有一个 GPU 厂商时，按 `Allocatable` 算出每卡对应的 CPU（毫核）和内存（GiB×1000），作为比例校验的缺省值 |
| | `HasGPUTask(jobID)` | `node_info.go` | 遍历 `node.Tasks`，判断某作业在该节点上是否有 GPU 任务 |
| 资源 | `Resource.GetGPUTypeID`、`GetGPUCanonicalAndDeviceResourceNames`、`ReplaceScalar` | `resource_info.go` | 由资源名反查型号；求 Pod/API 中的规范资源名和型号资源名；改名 |
| | `FilteredIgnoredScalarResources`、`IntersectionWithIgnoredScalarResources` | `resource_info.go` | 求两个资源的交集，忽略 `pods` |

消费方（不含 `api` 内部互相调用）：

| 消费方 | 用到的 |
|---|---|
| reserve | `GPUResID`、`GPUTypeMark`、`IsTrain`、`HasGPUTask`、`PermitedOnGPU`、`GPUIDToResName` |
| queue-reclaim | `GPUTypeMark`、`GPUResourceName`、`GPUResID`、`GetGPUDeviceName`、`IsTrain`、`ReserveFor*`、`GPUResNameToID` / `GPUIDToResName` |
| slaNode | `ReserveForSLATask`、`IsTrain`、`GetGPUDeviceName` |
| predicates（proportional） | `GetGPUDeviceName`、`ResourceNameGPU`、`RatioCPU`、`RatioMem` |
| capacity | `ResreqReplaceScalar`、`GetGPUCanonicalAndDeviceResourceNames`、`ReplaceScalar`、`IntersectionWithIgnoredScalarResources` |
| priority | `GPUResID > 0`（TaskOrder 中 GPU 副本优先） |
| relax（内部 action 文件） | `GPUResID` 相等比较 |
| replica-gang、`api/scheduling_unit.go` | `GetGPUCanonicalAndDeviceResourceNames`、`ResreqReplaceScalar` |
| `metrics/*` | `ScalarResourceTypesConvert`、几个 vGPU 资源名常量、`GPUTypeMark` |
| archimedes | `api.LookupGPUModel`、`IsTrain`、`GetGPUTypeID` |

**读代码时发现的事实：**

1. **节点信息本来就是每个会话重算一次。** `NodeInfo.Clone` 调用 `NewNodeInfo(ni.Node.DeepCopy())`，而 `NewNodeInfo` 每次都会执行 `SetReserveNodeInfo`、`GetGPUTypeID`、`SetReserveRatio`。Snapshot 每个会话都会克隆所有节点，所以挪进画像表后计算量不变，cache 侧处理节点更新时还能少算一次。
2. **eaframework 中调度器实际用到的只有映射表。** `ScalarResourceTypesConvert` 的特殊转换器只在第二个参数非空时生效，而调度器调用时第二个参数一律传 `""`，所以全部可以用表驱动替代。
3. **reserve 插件疑似有缺陷。** 它用 `GPUIDToResName[node.GPUTypeMark]` 查 `node.Idle`，即型号资源名，比如 `nvidia.com/V100`。但 jdos 节点的 device plugin 上报的是 `nvidia.com/gpu`（`GPUModuleToDevice`），所以在 jdos 节点上永远查到 0，"节点有空闲 GPU"的判断一直不成立。迁移时**先等价保留**，修复单独立项（见第 10 节）。
4. **v1.16 的 proportional 已经从 predicates 挪到 `resource-strategy-fit`，配置格式也变了。** 本节只处理它对节点画像的依赖，配置迁移不在本文范围。

---

## 4. 型号注册表

### 4.1 数据模型

```go
package gpumodel // pkg/scheduler/ea/gpumodel

type ID uint8

const None ID = 0

const LabelKey = "jdos.jd.com/gpu.model"

type Model struct {
	ID        ID
	Label     string          // jdos 标签值，如 "V100"；为空表示没有标签映射（如 K40）
	Type      string          // 业务类型，如 "v100"；用于指标的 gpu_type 标签
	Resource  v1.ResourceName // 型号专属资源名，如 nvidia.com/V100；按型号记配额用
	Device    v1.ResourceName // 打了 jdos 标签的节点上 device plugin 实际上报的资源名，如 nvidia.com/gpu
	Canonical v1.ResourceName // Pod/API 中使用的规范资源名；缺省等于 Resource，HC 例外
	Virtual   bool            // 虚拟卡（vcuda-core）：有型号 ID，但不参与按型号的配额回收
}
```

| 原 eaframework 映射 | 新注册表中的对应 |
|---|---|
| `GPUModuleToResNum[label]` | `byLabel[label].ID` |
| `GPUModuleToDevice[label]` | `byLabel[label].Device` |
| `GPUIDToResName[id]` | `byID[id].Resource` |
| `GPUResNameToID[res]` | `byResource[res].ID` |
| `ScalarResourceTypesConvert(res, "")` | `typeOf[res]`，包含型号和虚拟资源 |
| `ScalarResourceTypes[type]`（只在求规范名时用） | `Model.Canonical` |
| `extractVendorSet` 用到的 `GPUIDToResName` 值 + `GPUJdsVRatioResoure` | 所有 `Model.Resource` 的厂商前缀 + `vendorResources` |
| `getSingleVendorResource` 的优先资源 | `preferredResources` |

### 4.2 内置表如何从 eaframework 构建

`Builtin()` 在进程内 `sync.Once` 调用 `fileFromEaframework()`：

| 字段 | 来源 |
|---|---|
| `Model.ID` / `Resource` | `GPUIDToResName` |
| `Model.Label` | `GPUModuleToResNum` 反查（无标签的型号如 K40 为空） |
| `Model.Device` | `GPUModuleToDevice[label]`（仅有 label 时） |
| `Model.Type` | `ScalarResourceTypesConvert(resource, "")` |
| `Model.Canonical` | `ScalarResourceTypes[type]`（vcuda-core 等不在表内则空） |
| `Model.Virtual` | `id == VGPUResNum` |
| `virtualResources` | jdos vcuda-core/memory/ratio（不在 `GPUResNameToID` 中） |
| `vendorResources` | `[GPUJdsVRatioResoure]`（调度器侧常量） |
| `preferredResources` | `[GPUJdsVRatioResoure, VGPUCoreResource]` |
| `skipScalarResources` | `[GPUJdsVCoreResource, GPUJdsVMemResource, VGPUMemoryResource]` |

后三组列表在 eaframework 中没有单独成表，作为调度器侧常量与派生型号放在一起。`NewRegistry` 仍做 ID / label / resource / type 唯一性及「有 label 必有 device」校验；构建失败则 panic（单测覆盖）。

**加新型号**：升 eaframework 依赖并发版调度器，不必改 ConfigMap。

### 4.3 不做配置文件热加载

已明确取消 `eaprofile.gpu-model-file` / ConfigMap 方案：运维容错差，且与「单点依赖 eaframework」目标重叠。YAML `Parse` 仅保留给校验单测。
---

## 5. `gpumodel` 接口

```go
func Builtin() *Registry
func Current() *Registry // 等同 Builtin()

// LookupLabel 依次查 labels、annotations、nodeSelector，与原 api.LookupGPUModel 一致。
func LookupLabel(pod *v1.Pod) (string, bool)

// 任务
func (r *Registry) TaskModel(pod *v1.Pod, req map[v1.ResourceName]float64) ID
func (r *Registry) TaskDevice(pod *v1.Pod, id ID) v1.ResourceName
func (r *Registry) RenameByLabel(pod *v1.Pod, req map[v1.ResourceName]float64) (map[v1.ResourceName]float64, bool)

// 节点
func (r *Registry) NodeModel(node *v1.Node, alloc map[v1.ResourceName]float64) ID
func (r *Registry) NodeDevice(node *v1.Node, id ID) v1.ResourceName
func (r *Registry) SingleVendorResource(alloc map[v1.ResourceName]float64) (v1.ResourceName, bool)

// 资源
func (r *Registry) ModelByResources(res map[v1.ResourceName]float64) ID
func (r *Registry) ModelByResourceName(name v1.ResourceName) (ID, bool)
func (r *Registry) CanonicalAndModelResource(res map[v1.ResourceName]float64) (canonical, model v1.ResourceName, ok bool)
func (r *Registry) ResourceOf(id ID) v1.ResourceName
func (r *Registry) IsVirtual(id ID) bool
func (r *Registry) TypeOf(name v1.ResourceName) (string, bool)
func (r *Registry) SkipScalar(name v1.ResourceName) bool
```

与原函数的对应关系和语义：

| 原函数 | 新函数 | 语义要点（等价性测试逐条覆盖） |
|---|---|---|
| `TaskInfo.GetGPUTypeID` | `TaskModel` | 有标签时只看标签，**标签值未知返回 None**，不回退去扫描资源；没有标签时扫描 `req` 中值大于 0、且在 `byResource` 里的第一个资源 |
| `TaskInfo.GetGPUDeviceName` | `TaskDevice` | 有标签时返回 `byLabel[label].Device`，标签未知返回 `""`；没有标签时返回 `ResourceOf(id)` |
| `TaskInfo.ResreqReplaceScalar` | `RenameByLabel` | 只有"有标签、型号已知且不是 None"时才把 `Device` 改名为 `Resource`，否则返回 `false`，调用方直接用原 `Resreq` |
| `NodeInfo.GetGPUTypeID` / `GetGPUDeviceName` | `NodeModel` / `NodeDevice` | 规则与任务相同，只是标签只看 `node.Labels` |
| `getSingleVendorResource` | `SingleVendorResource` | 只统计值不为 0 的资源；厂商数不等于 1 时返回 false；同一厂商有多个资源时，取 `preferredResources` 中的第一个命中项 |
| `Resource.GetGPUTypeID` | `ModelByResources` | 同"没有标签"的扫描规则 |
| `GetGPUCanonicalAndDeviceResourceNames` | `CanonicalAndModelResource` | **原函数名里的"device"实际返回的是型号资源名（`GPUIDToResName[id]`），不是设备名**。新函数改名以免误用；`Canonical` 为空时返回 false（vcuda-core） |
| `ScalarResourceTypesConvert(res, "")` | `TypeOf` | 包含 `virtualResources` |

**一处有意的行为差异：** 原实现扫描资源时遍历的是 Go map，如果一个 Pod 同时请求了多种 GPU 资源，结果是随机的。新实现改为按资源名排序后取第一个，结果确定。正常的 Pod 不会同时请求多种 GPU，等价性测试中跳过这种情况，并在升级总方案的回放对比节注明。

---

## 6. 画像表扩展（`ea/profile`）

```go
type NodeScheduleType uint8

const (
	NodeScheduleNone NodeScheduleType = iota
	NodeScheduleSLA       // scheduling-type=slaNode       原 ReserveForSLATask
	NodeScheduleBuffer    // scheduling-type=bufferNode    原 ReserveForSloTask
	NodeScheduleNotebook  // scheduling-type=notebook      原 ReserveForNtbTask
	NodeScheduleCPUPermit // scheduling-type=permitCPUNode 原 ReserveForCPUTask
)

func (t NodeScheduleType) Reserved() bool { return t != NodeScheduleNone }

type NodeProfile struct {
	GPU           gpumodel.ID      // 原 GPUTypeMark
	GPUDevice     v1.ResourceName  // 原 GPUResourceName
	ScheduleType  NodeScheduleType // 原 ReserveFor* 四个布尔值；同一标签只可能命中一个
	RatioResource v1.ResourceName  // 原 ResourceNameGPU
	RatioCPU      float64          // 原 RatioCPU，毫核/卡
	RatioMem      float64          // 原 RatioMem，GiB×1000/卡
}

func NodeOf(node *api.NodeInfo) NodeProfile
func TaskGPU(task *api.TaskInfo) gpumodel.ID
func TaskRequest(task *api.TaskInfo) *api.Resource // 原 ResreqReplaceScalar；返回值只读
func TaskIsTrain(pod *v1.Pod) bool                  // 原 TaskInfo.IsTrain
```

**`Build` 增加两部分：**

```go
func Build(jobs map[api.JobID]*api.JobInfo, queues map[api.QueueID]*api.QueueInfo,
	nodes map[string]*api.NodeInfo) BuildStats {
	reg := gpumodel.Current()
	// ...作业、队列画像见 eaprofile.md / upgrading.md...
	t.nodes = make(map[string]NodeProfile, len(nodes))
	for name, n := range nodes {
		t.nodes[name] = parseNode(reg, n)
	}
	t.taskGPU = make(map[api.TaskID]gpumodel.ID)
	t.taskReq = make(map[api.TaskID]*api.Resource)
	seen := make(map[api.TaskID]struct{})
	addTask := func(task *api.TaskInfo) {
		if _, ok := seen[task.UID]; ok {
			return
		}
		seen[task.UID] = struct{}{}
		if g := reg.TaskModel(task.Pod, task.Resreq.ScalarResources); g != gpumodel.None {
			t.taskGPU[task.UID] = g
		}
		if renamed, ok := reg.RenameByLabel(task.Pod, task.Resreq.ScalarResources); ok {
			r := task.Resreq.Clone()
			r.ScalarResources = renamed
			t.taskReq[task.UID] = r
		}
	}
	for _, job := range jobs {
		for _, task := range job.Tasks {
			addTask(task)
		}
	}
	for _, n := range nodes {
		for _, task := range n.Tasks { // 作业不在 Snapshot 中的任务（如 PodGroup 缺失）也要覆盖
			addTask(task)
		}
	}
	// ...
}
```

- **为什么只存非 None 和改过名的条目**：绝大多数任务是 CPU 任务，或者没有 jdos 标签，不存可以省内存。会话里所有任务都已经在 `Build` 中处理过，所以查不到就说明是 None 或者没改名：
  - `TaskGPU` 查不到时，表存在就返回 None；表不存在（关闭阶段，或插件不在配置里）就现场计算。
  - `TaskRequest` 查不到时，表存在就直接返回 `task.Resreq`，和原函数一样返回原指针；表不存在就现场计算。
- **`node.Tasks` 中的任务是 `job.Tasks` 的克隆，但 UID 相同**，所以按 UID 查表对两边都适用。会话中 Statement 克隆出来的任务也保持原 UID。
- **`node.Tasks` 也要遍历**：作业不在 `ssn.Jobs` 中的任务仍然会留在节点上，比如 PodGroup 缺失的作业。只遍历 `job.Tasks` 的话，reserve 会把这类 GPU 任务当成 CPU 任务计数。
- **`parseNode`** 依次调用 `NodeModel`、`NodeDevice`、读 `scheduling-type` 标签、`SingleVendorResource`，再按原公式计算比例：

```go
func parseNode(reg *gpumodel.Registry, n *api.NodeInfo) NodeProfile {
	p := NodeProfile{}
	if n == nil || n.Node == nil {
		return p
	}
	p.GPU = reg.NodeModel(n.Node, n.Allocatable.ScalarResources)
	p.GPUDevice = reg.NodeDevice(n.Node, p.GPU)
	p.ScheduleType = parseScheduleType(n.Node.Labels[MachineScheduleTypeKey])
	if res, ok := reg.SingleVendorResource(n.Allocatable.ScalarResources); ok {
		if total := n.Allocatable.ScalarResources[res]; total != 0 {
			p.RatioResource = res
			p.RatioCPU = math.Max(n.Allocatable.MilliCPU, 0) / total
			p.RatioMem = math.Max(n.Allocatable.Memory, 0) / GiB / total * 1000
		}
	}
	return p
}
```

实现上若 `n.Node == nil` 仍需按旧 `SetReserveRatio` 算比例（proportional 单测依赖），与上方面板片段在 nil Node 分支上略有差异，以代码为准。

- **开销估算**：
  - 节点部分与原来 `NodeInfo.Clone` 中的计算量相同。
  - 任务部分：以 3 万个任务计，每个任务做几次 map 查找，约 5 到 10ms。升级方案基准测试的目标是 `OnSessionOpen` 总耗时在 20ms 以内。
  - 如果超标，改为跨会话缓存：键用任务 UID 加 Pod 的 ResourceVersion，每个会话剔除已消失的任务。

---

## 7. 消费方改造

| 消费方 | 原写法 | 新写法 |
|---|---|---|
| reserve | `task.GPUResID > NoGPUResNum` | `profile.TaskGPU(task) != gpumodel.None` |
| | `node.GPUTypeMark` | `profile.NodeOf(node).GPU` |
| | `task.IsTrain()` | `profile.TaskIsTrain(task.Pod)` |
| | `job.PermitedOnGPU` | `profile.Of(job).PermitOnGPU` |
| | `node.HasGPUTask(job)` | 插件私有函数 `hasGPUTask(node, job)`，见第 8 节 |
| | `earesource.GPUIDToResName[mark]` | `gpumodel.Current().ResourceOf(mark)`，先等价保留第 3 节第 3 条的行为 |
| queue-reclaim | `gpuTypeName(id)`（排除 None 和 VGPU） | `reg.ResourceOf(id)`，并用 `id == None \|\| reg.IsVirtual(id)` 排除 |
| | `node.GPUTypeMark`、`node.GPUResourceName` | `NodeOf(node).GPU`、`NodeOf(node).GPUDevice` |
| | `task.GetGPUDeviceName()` | `reg.TaskDevice(task.Pod, profile.TaskGPU(task))` |
| | `node.ReserveForSLATask \|\| ...`（四个） | `NodeOf(node).ScheduleType.Reserved()` |
| | `earesource.GPUResNameToID[name]` | `reg.ModelByResourceName(name)` |
| slaNode | `node.ReserveForSLATask`、`task.IsTrain()`、`node.GetGPUDeviceName()` | `NodeOf(node).ScheduleType == NodeScheduleSLA`、`TaskIsTrain`、`NodeOf(node).GPUDevice` |
| capacity | `t.ResreqReplaceScalar()` | `profile.TaskRequest(t)` |
| | `res.GetGPUCanonicalAndDeviceResourceNames()` | `reg.CanonicalAndModelResource(res.ScalarResources)` |
| | `res.ReplaceScalar(a, b)` | 插件私有函数 `replaceScalar(res, a, b)`，原样搬过来 |
| | `api.IntersectionWithIgnoredScalarResources` | 插件私有函数，忽略 `v1.ResourcePods`。这是唯一的调用方，所以不留在 api |
| priority（社区插件，内部改了 TaskOrder） | `lv.GPUResID > 0` | `profile.TaskGPU(lv) != gpumodel.None` |
| predicates proportional → v1.16 `resource-strategy-fit` | `node.GetGPUDeviceName()`、`node.ResourceNameGPU` / `RatioCPU` / `RatioMem` | `NodeOf(node).GPUDevice`、`NodeOf(node).RatioResource` / `RatioCPU` / `RatioMem`；按型号改名用 `gpumodel.LookupLabel` 读节点标签 |
| relax | `task.GPUResID != preemptor.GPUResID` | `profile.TaskGPU(task) != profile.TaskGPU(preemptor)` |
| replica-gang | `GetGPUCanonicalAndDeviceResourceNames` | `reg.CanonicalAndModelResource` |
| `api/scheduling_unit.go`（内部新增的 api 文件） | `t.ResreqReplaceScalar()` | 直接调用 `gpumodel.RenameByLabel`（叶子包，无循环依赖）。更好的做法是把汇总逻辑挪进 replica-gang 插件，届时改用 `profile.TaskRequest` |
| metrics | `ScalarResourceTypesConvert`、vGPU 常量、`GPUTypeMark` | `reg.TypeOf`、`reg.SkipScalar`、`NodeOf(node).GPU`；随 node-metrics 及队列指标的插件化一起搬走 |
| archimedes | `api.LookupGPUModel`、`IsTrain`、`GetGPUTypeID` | `gpumodel.LookupLabel`、`profile.TaskIsTrain`、`reg.NodeModel` |

改完后可以从 `api` 中删除：

- `TaskInfo` 的 `GPUResID`；
- `NodeInfo` 的 `GPUTypeMark`、`GPUResourceName`、`ResourceNameGPU`、`RatioCPU`、`RatioMem`、`ReserveFor*` 字段；
- 上述所有方法，以及 `vendorSet` 全局变量；
- `api` 包对 eaframework 的 import。

---

## 8. reserve 插件改造示例

`HasGPUTask` 原本遍历 `node.Tasks`，改成插件私有函数后语义不变，只把字段读取换成查画像表：

```go
func hasGPUTask(node *api.NodeInfo, job api.JobID) bool {
	for _, t := range node.Tasks {
		if t.Job == job && profile.TaskGPU(t) != gpumodel.None {
			return true
		}
	}
	return false
}
```

**为什么不改成预先计算的计数表：** 原函数会看到 `node.Tasks` 中所有状态的任务。被驱逐的任务在会话里仍以 Releasing 状态留在节点上，但同时会触发 `DeallocateFunc`。如果用事件维护计数，驱逐后计数会减掉，结果就和原来不一样了。所以保持遍历，每次的开销和原来相同。

`getCandidateNodes` 与 predicate 的改动：

```go
for _, task := range node.Tasks {
	if profile.TaskGPU(task) == gpumodel.None {         // 原 task.GPUResID <= NoGPUResNum
		used.cpuPods++
		// ...
	}
}
rs.available[node.Name] = profile.NodeOf(node).GPU      // 原 node.GPUTypeMark

predictFn := func(task *api.TaskInfo, node *api.NodeInfo) error {
	np := profile.NodeOf(node)
	if profile.TaskGPU(task) != gpumodel.None || np.GPU == gpumodel.None {
		return nil
	}
	isTrain := profile.TaskIsTrain(task.Pod)
	if !rs.enableServing && !isTrain {
		return nil
	}
	// ...
	if isTrain {
		if profile.Of(job).PermitOnGPU == profile.GPUNodeAdmit && rs.permitedOnGPU || hasGPUTask(node, task.Job) {
			return nil
		}
	}
	// ...
	if isTrain && !rs.permitRunOnFree {
		gpuRes := gpumodel.Current().ResourceOf(nodeGPUTypeMark) // nodeGPUTypeMark 来自 rs.available；等价保留，修复时改为 np.GPUDevice
		if node.Idle.ScalarResources[gpuRes] > 0 {
			return api.NewFitError(task, node, ErrNoPermit.Error())
		}
	}
	return nil
}
```

`AllocateFunc` / `DeallocateFunc` 中的 `event.Task.GPUResID > NoGPUResNum` 也改为 `profile.TaskGPU(event.Task) != gpumodel.None`。

---

## 9. 测试

| 测试 | 内容 |
|---|---|
| 注册表等价性 | 内置表由 eaframework 构建后，对标签 / 资源名 / 设备 / 规范名 / 类型 / skip / preferred 与原映射表逐项对照；并覆盖 TaskModel 标签优先、多 GPU 确定性扫描等包装语义 |
| 节点画像 | 四种 `scheduling-type`；单厂商、多厂商、vGPU 加物理卡混合、优先资源命中；`Allocatable` 为 0 或负数 |
| 消费方 | reserve、queue-reclaim、slaNode、capacity 的现有单测全部通过；reserve 增加"驱逐后的任务仍算节点上有 GPU 任务"的用例 |
| 回放对比 | 升级方案日志对比中，增加 reserve / slaNode 的过滤结果和 capacity 按型号统计的队列用量 |

### 验证命令

```bash
go test ./pkg/scheduler/ea/gpumodel/ -count=1
go test ./pkg/scheduler/ea/gpumodel/ -race -count=1
go test ./pkg/scheduler/ea/profile/ -count=1
go test ./pkg/scheduler/plugins/eaprofile/ ./pkg/scheduler/plugins/reserve/ \
  ./pkg/scheduler/plugins/queue-reclaim/ ./pkg/scheduler/plugins/slaNode/ \
  ./pkg/scheduler/plugins/capacity/ -count=1
```

---

## 10. 待办与已知偏差

1. **reserve jdos Idle**：继续用 `ResourceOf(mark)` 查型号资源名；确认后改为 `NodeOf(node).GPUDevice`（见升级方案待确认问题）。
2. **L0 → `ea/gpumodel`**：`api/scheduling_unit.go`（及关卡相关）直接 import；目标是把汇总逻辑挪进 replica-gang，改用 `profile.TaskRequest`。
3. **`IntersectionWithIgnoredScalarResources`**：社区 v1.16 也有；已按设计挪进 capacity 私有函数。若需与上游 api 表面完全一致，可再加回 api 薄封装。
4. **长期是否去 eaframework**：当前保留单点依赖即可；若映射表固化且不再跟库同步，再考虑手抄常量表并删依赖。

---

## 11. 目录与源码索引

```
pkg/scheduler/ea/gpumodel/             # 唯一生产依赖 eaframework 的调度器包
├── model.go           ID / None / LabelKey / Model / Registry 结构
├── builtin.go         fileFromEaframework → Builtin()
├── registry.go        校验、构造、TaskModel / NodeModel / RenameByLabel / ...
├── load.go            Current / Parse（测试用 YAML）/ Reset（no-op）
└── gpumodel_test.go   与 eaframework 映射表及包装语义的等价性测试

pkg/scheduler/ea/profile/              # 会话画像（与 eaprofile 共用）
├── node.go            NodeScheduleType / NodeProfile / parseNode / NodeOf
├── task_gpu.go        TaskGPU / TaskRequest / PendingResources / TaskIsTrain
└── table.go           Build 填充 nodes / taskGPU / taskReq

pkg/scheduler/plugins/eaprofile/
└── eaprofile.go       OnSessionOpen：profile.Build
```

---

## 12. Code Review 清单

**分层**

- [ ] `gpumodel` 未 import volcano `api` / 任何 `plugins/*`
- [ ] 生产代码中 **仅** `ea/gpumodel` import eaframework；插件 / profile 不直接引用
- [ ] 业务 GPU 解析只进 `ea/gpumodel` 或 `ea/profile`，不进插件互相 import
- [ ] 新增 L0 → `ea/...` 有说明或已计划迁出
- [ ] 跑过 `./hack/verify-base-layer.sh`，新增泄漏有说明或已消除

**行为**

- [ ] `Builtin()` 由 eaframework 映射表构建；等价性测试通过
- [ ] 标签优先：未知标签 → None，不回退扫描资源
- [ ] 多 GPU 资源扫描按资源名排序（有意差异已注明）
- [ ] reserve Idle 仍用型号资源名（等价保留）或已按确认项修复
- [ ] `hasGPUTask` 仍遍历 `node.Tasks`（含 Releasing），未改成事件计数减掉
- [ ] 未重新引入 ConfigMap / `gpu-model-file` 热加载

---

## 13. 相关文档

| 文档 | 用途 |
|---|---|
| [`../upgrading.md`](../upgrading.md) | 分层拆分总方案、1a/1b、工作量、待确认问题 |
| [`eaprofile.md`](./eaprofile.md) | 画像插件、Build/Reset、配置、CR 清单 |
| [`../user-guide/how_to_use_eaprofile.md`](../user-guide/how_to_use_eaprofile.md) | 运维向：如何启用（含 gpu-model-file 时一并更新） |

---

## 14. 变更记录

| 日期 | 说明 |
|---|---|
| 2026-11-23 | 初版：从 `upgrading.md` §4.2 拆出独立长期手册；对齐 `upgrade-gpumodel` 已实现内容 |
| 2026-11-26 | 内置表改为 `Builtin()` 从 eaframework 映射表构建；取消 ConfigMap / `eaprofile.gpu-model-file` 热加载 |
