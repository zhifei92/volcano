/*
Copyright 2025 The Volcano Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/VERSION-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package profile

import (
	"testing"

	"github.com/stretchr/testify/assert"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/ea/gpumodel"
)

func newNode(name string, labels map[string]string, cpu, mem string, scalars map[string]string) *api.NodeInfo {
	alloc := v1.ResourceList{
		v1.ResourceCPU:    resource.MustParse(cpu),
		v1.ResourceMemory: resource.MustParse(mem),
		v1.ResourcePods:   resource.MustParse("110"),
	}
	for k, v := range scalars {
		alloc[v1.ResourceName(k)] = resource.MustParse(v)
	}
	return api.NewNodeInfo(&v1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels},
		Status:     v1.NodeStatus{Allocatable: alloc, Capacity: alloc},
	})
}

func newTask(uid, nodeName string, labels map[string]string, scalars map[string]string) *api.TaskInfo {
	req := v1.ResourceList{v1.ResourceCPU: resource.MustParse("1"), v1.ResourceMemory: resource.MustParse("1Gi")}
	for k, v := range scalars {
		req[v1.ResourceName(k)] = resource.MustParse(v)
	}
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			UID: types.UID(uid), Name: uid, Namespace: "ns", Labels: labels,
			Annotations: map[string]string{"scheduling.k8s.io/group-name": "pg"},
		},
		Spec: v1.PodSpec{
			NodeName: nodeName,
			Containers: []v1.Container{{
				Name: "c", Resources: v1.ResourceRequirements{Requests: req},
			}},
		},
		Status: v1.PodStatus{Phase: v1.PodRunning},
	}
	if nodeName == "" {
		pod.Status.Phase = v1.PodPending
	}
	return api.NewTaskInfo(pod)
}

func TestParseNode(t *testing.T) {
	Reset()
	reg := gpumodel.Builtin()
	gib := 1.0 // 1 GiB

	cases := []struct {
		name string
		node *api.NodeInfo
		want NodeProfile
	}{
		{
			name: "cpu node",
			node: newNode("n", nil, "32", "64Gi", nil),
			want: NodeProfile{},
		},
		{
			name: "gpu node without label: model from allocatable, ratio per card",
			node: newNode("n", nil, "32", "64Gi", map[string]string{"nvidia.com/gpu": "4"}),
			want: NodeProfile{
				GPU: 2, GPUDevice: "nvidia.com/gpu", RatioResource: "nvidia.com/gpu",
				RatioCPU: 32000.0 / 4000, RatioMem: 64 / 4000.0 * gib * 1000,
			},
		},
		{
			name: "jdos label: model and device from the label",
			node: newNode("n", map[string]string{gpumodel.LabelKey: "V100"}, "32", "64Gi", map[string]string{"nvidia.com/gpu": "8"}),
			want: NodeProfile{
				GPU: 4, GPUDevice: "nvidia.com/gpu", RatioResource: "nvidia.com/gpu",
				RatioCPU: 32000.0 / 8000, RatioMem: 64 / 8000.0 * 1000,
			},
		},
		{
			name: "unknown jdos label: no model, no device",
			node: newNode("n", map[string]string{gpumodel.LabelKey: "nope"}, "32", "64Gi", map[string]string{"nvidia.com/gpu": "8"}),
			want: NodeProfile{
				RatioResource: "nvidia.com/gpu", RatioCPU: 32000.0 / 8000, RatioMem: 64 / 8000.0 * 1000,
			},
		},
		{
			name: "two vendors: no ratio",
			node: newNode("n", nil, "32", "64Gi", map[string]string{"nvidia.com/gpu": "4", "huawei.com/Ascend910": "2"}),
			want: NodeProfile{GPU: 10, GPUDevice: "huawei.com/Ascend910"}, // sorted by resource name: huawei first
		},
		{
			name: "same vendor, several resources: no ratio",
			node: newNode("n", nil, "32", "64Gi", map[string]string{"nvidia.com/gpu": "4", "nvidia.com/V100": "2"}),
			want: NodeProfile{GPU: 4, GPUDevice: "nvidia.com/V100"}, // deterministic: sorted by resource name
		},
		{
			name: "zero gpu resource is ignored",
			node: newNode("n", nil, "32", "64Gi", map[string]string{"nvidia.com/gpu": "0"}),
			want: NodeProfile{},
		},
		{
			name: "vcuda ratio resource is preferred over vcuda-core in the same vendor",
			node: newNode("n", nil, "16", "32Gi", map[string]string{"vgpu.jdos.io/vcuda-ratio": "400", "vgpu.jdos.io/vcuda-core": "4"}),
			want: NodeProfile{RatioResource: "vgpu.jdos.io/vcuda-ratio", RatioCPU: 16000.0 / 400000, RatioMem: 32 / 400000.0 * 1000},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, parseNode(reg, tc.node))
			assert.Equal(t, tc.want, NodeOf(tc.node), "NodeOf without table computes directly")
		})
	}

	assert.Equal(t, NodeProfile{}, NodeOf(nil))
	assert.Equal(t, NodeProfile{}, parseNode(reg, &api.NodeInfo{}))
}

func TestParseNodeScheduleType(t *testing.T) {
	reg := gpumodel.Builtin()
	for label, want := range map[string]NodeScheduleType{
		SlaMachineLabel:       NodeScheduleSLA,
		BufferMachineLabel:    NodeScheduleBuffer,
		NotebookMachineLabel:  NodeScheduleNotebook,
		CPUPermitMachineLabel: NodeScheduleCPUPermit,
		"some-queue-name":         NodeScheduleNone,
		"":                        NodeScheduleNone,
	} {
		n := newNode("n", map[string]string{MachineScheduleTypeKey: label}, "4", "8Gi", nil)
		got := parseNode(reg, n).ScheduleType
		assert.Equal(t, want, got, label)
		assert.Equal(t, want != NodeScheduleNone, got.Reserved(), label)
	}
	// no label at all
	assert.Equal(t, NodeScheduleNone, parseNode(reg, newNode("n", nil, "4", "8Gi", nil)).ScheduleType)
}

func TestParseNodeRatioNonPositive(t *testing.T) {
	reg := gpumodel.Builtin()
	// Negative / zero Allocatable cpu & memory clamp to 0.
	n := &api.NodeInfo{
		Name: "n",
		Allocatable: &api.Resource{
			MilliCPU: -1, Memory: -1,
			ScalarResources: map[v1.ResourceName]float64{"nvidia.com/gpu": 4000},
		},
	}
	got := parseNode(reg, n)
	assert.Equal(t, v1.ResourceName("nvidia.com/gpu"), got.RatioResource)
	assert.Zero(t, got.RatioCPU)
	assert.Zero(t, got.RatioMem)

	// A node without Allocatable must not panic.
	assert.Equal(t, NodeProfile{}, parseNode(reg, &api.NodeInfo{Name: "x"}))
}

func TestTaskGPUAndRequestWithoutTable(t *testing.T) {
	Reset()

	cpuTask := newTask("t-cpu", "", nil, nil)
	assert.Equal(t, gpumodel.None, TaskGPU(cpuTask))
	assert.Same(t, cpuTask.Resreq, TaskRequest(cpuTask))

	plain := newTask("t-gpu", "", nil, map[string]string{"nvidia.com/V100": "1"})
	assert.Equal(t, gpumodel.ID(4), TaskGPU(plain))
	assert.Same(t, plain.Resreq, TaskRequest(plain), "no label: not renamed")

	labeled := newTask("t-label", "", map[string]string{gpumodel.LabelKey: "V100"}, map[string]string{"nvidia.com/gpu": "2"})
	assert.Equal(t, gpumodel.ID(4), TaskGPU(labeled))
	req := TaskRequest(labeled)
	assert.NotSame(t, labeled.Resreq, req)
	assert.Equal(t, labeled.Resreq.ScalarResources["nvidia.com/gpu"], req.ScalarResources["nvidia.com/V100"])
	assert.NotContains(t, req.ScalarResources, v1.ResourceName("nvidia.com/gpu"))
	assert.Contains(t, labeled.Resreq.ScalarResources, v1.ResourceName("nvidia.com/gpu"), "original request untouched")
	assert.Equal(t, labeled.Resreq.MilliCPU, req.MilliCPU)

	unknown := newTask("t-unknown", "", map[string]string{gpumodel.LabelKey: "nope"}, map[string]string{"nvidia.com/V100": "1"})
	assert.Equal(t, gpumodel.None, TaskGPU(unknown), "unknown label does not scan resources")
	assert.Same(t, unknown.Resreq, TaskRequest(unknown))

	// label present, device not requested: nothing to rename
	noDevice := newTask("t-nodev", "", map[string]string{gpumodel.LabelKey: "V100"}, nil)
	assert.Equal(t, gpumodel.ID(4), TaskGPU(noDevice))
	assert.NotContains(t, TaskRequest(noDevice).ScalarResources, v1.ResourceName("nvidia.com/V100"))

	// nil safety
	assert.Equal(t, gpumodel.None, TaskGPU(nil))
	assert.Nil(t, TaskRequest(nil))
	noPod := &api.TaskInfo{Resreq: api.NewResource(v1.ResourceList{"nvidia.com/A10": resource.MustParse("1")})}
	assert.Equal(t, gpumodel.ID(5), TaskGPU(noPod))
	assert.Same(t, noPod.Resreq, TaskRequest(noPod))
}

func TestTaskIsTrain(t *testing.T) {
	assert.False(t, TaskIsTrain(nil))
	assert.False(t, TaskIsTrain(&v1.Pod{}))
	assert.True(t, TaskIsTrain(&v1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{EasyAlgoNodeKey: TrainNodeLabel}}}))
	assert.True(t, TaskIsTrain(&v1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{HybridAppLabelKey: TrainNodeLabel}}}))
	assert.False(t, TaskIsTrain(&v1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{EasyAlgoNodeKey: ServingNodeLabel}}}))
}

func TestBuildFillsNodeAndTaskGPU(t *testing.T) {
	Reset()
	defer Reset()

	node := newNode("n1", map[string]string{
		gpumodel.LabelKey:          "V100",
		MachineScheduleTypeKey: SlaMachineLabel,
	}, "32", "64Gi", map[string]string{"nvidia.com/gpu": "8"})
	cpuNode := newNode("n2", nil, "8", "16Gi", nil)

	// job task (labeled GPU task, renamed request) and a plain CPU task
	gpuTask := newTask("gpu", "n1", map[string]string{gpumodel.LabelKey: "V100"}, map[string]string{"nvidia.com/gpu": "2"})
	cpuTask := newTask("cpu", "n2", nil, nil)
	job := api.NewJobInfo("ns/job")
	job.AddTaskInfo(gpuTask)
	job.AddTaskInfo(cpuTask)
	assert.NoError(t, node.AddTask(gpuTask))
	assert.NoError(t, cpuNode.AddTask(cpuTask))

	// A task that only lives on a node (its job is not in the snapshot).
	orphan := newTask("orphan", "n1", nil, map[string]string{"huawei.com/Ascend910": "1"})
	assert.NoError(t, node.AddTask(orphan))

	// Duplicated UID on the node (clone) must be handled once and consistently.
	assert.NotNil(t, node.Tasks[api.PodKey(gpuTask.Pod)])

	Build(map[api.JobID]*api.JobInfo{job.UID: job}, nil,
		map[string]*api.NodeInfo{"n1": node, "n2": cpuNode})

	np := NodeOf(node)
	assert.Equal(t, gpumodel.ID(4), np.GPU)
	assert.Equal(t, v1.ResourceName("nvidia.com/gpu"), np.GPUDevice)
	assert.Equal(t, NodeScheduleSLA, np.ScheduleType)
	assert.Equal(t, NodeProfile{}, NodeOf(cpuNode))

	// session table is used: lookup must come from the table
	tbl := current.Load()
	assert.NotNil(t, tbl)
	assert.Contains(t, tbl.nodes, "n1")
	assert.Len(t, tbl.taskGPU, 2, "only GPU tasks are stored")
	assert.Len(t, tbl.taskReq, 1, "only renamed requests are stored")

	assert.Equal(t, gpumodel.ID(4), TaskGPU(gpuTask))
	assert.Equal(t, gpumodel.None, TaskGPU(cpuTask))
	assert.Equal(t, gpumodel.ID(10), TaskGPU(orphan), "tasks only on nodes are covered")

	req := TaskRequest(gpuTask)
	assert.Contains(t, req.ScalarResources, v1.ResourceName("nvidia.com/V100"))
	assert.NotContains(t, req.ScalarResources, v1.ResourceName("nvidia.com/gpu"))
	assert.Same(t, cpuTask.Resreq, TaskRequest(cpuTask))

	// Clone has the same UID: the table applies to it as well.
	assert.Equal(t, gpumodel.ID(4), TaskGPU(gpuTask.Clone()))
	// Same result for the node's copy of the task.
	for _, nt := range node.Tasks {
		if nt.UID == gpuTask.UID {
			assert.Equal(t, gpumodel.ID(4), TaskGPU(nt))
		}
	}

	// A task unknown to the table is None (the session table is authoritative).
	late := newTask("late", "", nil, map[string]string{"nvidia.com/A100": "1"})
	assert.Equal(t, gpumodel.None, TaskGPU(late))

	Reset()
	assert.Equal(t, gpumodel.ID(7), TaskGPU(late), "without a table it is computed directly")
}

func TestPendingResources(t *testing.T) {
	Reset()
	defer Reset()

	job := api.NewJobInfo("ns/job")
	pending := newTask("p1", "", map[string]string{gpumodel.LabelKey: "A100"}, map[string]string{"nvidia.com/gpu": "1"})
	running := newTask("r1", "n1", map[string]string{gpumodel.LabelKey: "A100"}, map[string]string{"nvidia.com/gpu": "1"})
	job.AddTaskInfo(pending)
	job.AddTaskInfo(running)

	got := PendingResources(job)
	assert.Equal(t, pending.Resreq.ScalarResources["nvidia.com/gpu"], got.ScalarResources["nvidia.com/A100"])
	assert.Equal(t, pending.Resreq.MilliCPU, got.MilliCPU, "only pending tasks")
	assert.NotContains(t, got.ScalarResources, v1.ResourceName("nvidia.com/gpu"))
	assert.True(t, PendingResources(nil).IsEmpty())
}
