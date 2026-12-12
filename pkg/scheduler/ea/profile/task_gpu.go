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
	v1 "k8s.io/api/core/v1"

	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/ea/gpumodel"
)

// taskGPU computes the GPU model of a task without the session table.
func taskGPU(reg *gpumodel.Registry, task *api.TaskInfo) gpumodel.ID {
	var scalars map[v1.ResourceName]float64
	if task.Resreq != nil {
		scalars = task.Resreq.ScalarResources
	}
	return reg.TaskModel(task.Pod, scalars)
}

// taskRequest computes the per-model renamed request of a task without the
// session table. ok is false when the request is not renamed.
func taskRequest(reg *gpumodel.Registry, task *api.TaskInfo) (*api.Resource, bool) {
	if task.Pod == nil || task.Resreq == nil {
		return nil, false
	}
	renamed, ok := reg.RenameByLabel(task.Pod, task.Resreq.ScalarResources)
	if !ok {
		return nil, false
	}
	r := task.Resreq.Clone()
	r.ScalarResources = renamed
	return r, true
}

// TaskGPU returns the GPU model of a task (gpumodel.None for CPU tasks and
// tasks with an unknown model label).
// Looks up the session table when it was built (tasks that are absent are
// None); without a table it is computed directly.
func TaskGPU(task *api.TaskInfo) gpumodel.ID {
	if task == nil {
		return gpumodel.None
	}
	if t := current.Load(); t != nil {
		return t.taskGPU[task.UID]
	}
	return taskGPU(gpumodel.Current(), task)
}

// TaskRequest returns the task's request with the device resource renamed to the
// model resource (e.g. nvidia.com/gpu -> nvidia.com/V100) when the pod carries a
// known model label, for per-model quota accounting. Otherwise it returns
// task.Resreq itself. The result is read-only.
func TaskRequest(task *api.TaskInfo) *api.Resource {
	if task == nil {
		return nil
	}
	if t := current.Load(); t != nil {
		if r, ok := t.taskReq[task.UID]; ok {
			return r
		}
		return task.Resreq
	}
	if r, ok := taskRequest(gpumodel.Current(), task); ok {
		return r
	}
	return task.Resreq
}

// PendingResources sums TaskRequest of the job's Pending tasks (the per-model
// version of api.JobInfo.GetPendingResources).
func PendingResources(job *api.JobInfo) *api.Resource {
	pending := api.EmptyResource()
	if job == nil {
		return pending
	}
	for _, task := range job.TaskStatusIndex[api.Pending] {
		pending.Add(TaskRequest(task))
	}
	return pending
}

// TaskIsTrain reports whether the pod is a train task: label easy-algo or
// easyalgo.jd.com/hybrid-app-type equals "train".
func TaskIsTrain(pod *v1.Pod) bool {
	if pod == nil {
		return false
	}
	if val, ok := pod.Labels[EasyAlgoNodeKey]; ok && val == TrainNodeLabel {
		return true
	}
	if val, ok := pod.Labels[HybridAppLabelKey]; ok && val == TrainNodeLabel {
		return true
	}
	return false
}
