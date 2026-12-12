/*
Copyright 2025 The Volcano Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package profile

// Business annotation / label keys and related constants live here so community
// api types stay free of EasyAlgorithm business nouns (1b L0 rule).

const (
	EnablePreemptLowPriority = "scheduling.k8s.io/enablePreemptLowPriority"

	MachineScheduleTypeKey = "scheduling-type"
	SlaMachineLabel        = "slaNode"
	BufferMachineLabel     = "bufferNode"
	CPUPermitMachineLabel  = "permitCPUNode"
	NotebookMachineLabel   = "notebook"

	JobPreemptable          = "scheduling.k8s.io/preemptable"
	JobElasticable          = "scheduling.k8s.io/elasticable"
	JobReclaimable          = "scheduling.k8s.io/reclaimable"
	PodElasticAble          = JobElasticable
	TaskTypeKey             = "scheduling.k8s.io/task_type"
	TaskPropertyKey         = "scheduling.k8s.io/task_property"
	JobPropertyLabelKey     = "job-property"
	JobPriorityClassAnnoKey = "scheduling.k8s.io/priorityClassName"
	JobHighPriorClass       = "high-priority"
	JobMidPriorClass        = "medium-priority"

	PermitOnGPUNode  = "scheduling.k8s.io/gpuNodePermitted"
	RequestSLAMachine = "scheduling.k8s.io/sla"

	QueueSkipQuotaPreemptKey  = "volcano.sh/queue.skipQuotaPreempt"
	QueueSkipQuotaPreemptName = "online-queue"

	HybridAppLabelKey  = "easyalgo.jd.com/hybrid-app-type"
	EasyAlgoNodeKey    = "easy-algo"
	ServingNodeLabel   = "serving"
	TrainNodeLabel     = "train"
	ColocationNodeLabel = "colocation"

	JDosSchedulingStatus = "jdos.jd.com/SchedulingStatus"
	JDosSchedulingTrue   = "True"
	JDosSchedulingFalse  = "False"

	ReplicaGangAnnotationKey = "scheduling.volcano.sh/replica-gang"

	GPUNodeDefault = 0
	GPUNodeAdmit   = 1
	GPUNodeDeny    = 2

	// MemoryGB is 1 GiB in bytes (used by node ratio).
	MemoryGB = 1 << 30
	// MillionValue scales milli-ratio style fields.
	MillionValue = 1000
)
