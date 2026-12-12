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
	"sync/atomic"

	v1 "k8s.io/api/core/v1"

	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/ea/gpumodel"
)

type sessionTable struct {
	jobs   map[api.JobID]JobProfile
	queues map[api.QueueID]QueueProfile
	nodes  map[string]NodeProfile
	// taskGPU only holds tasks with a GPU model (!= None); absent means None.
	taskGPU map[api.TaskID]gpumodel.ID
	// taskReq only holds tasks whose request was renamed per model; absent means task.Resreq.
	taskReq map[api.TaskID]*api.Resource
}

var current atomic.Pointer[sessionTable]

// Build builds the session profile table from jobs, queues and nodes.
// Besides job / queue profiles it fills the node profiles and the per-task GPU
// model and renamed request (tasks of jobs and tasks placed on nodes, deduped by UID).
func Build(jobs map[api.JobID]*api.JobInfo, queues map[api.QueueID]*api.QueueInfo,
	nodes map[string]*api.NodeInfo) BuildStats {
	reg := gpumodel.Current()
	stats := BuildStats{Jobs: len(jobs), InvalidKeys: map[string]int{}}
	report := func(key string) { stats.InvalidKeys[key]++ }

	t := &sessionTable{
		jobs:   make(map[api.JobID]JobProfile, len(jobs)),
		queues: make(map[api.QueueID]QueueProfile, len(queues)),
		nodes:  make(map[string]NodeProfile, len(nodes)),

		taskGPU: make(map[api.TaskID]gpumodel.ID),
		taskReq: make(map[api.TaskID]*api.Resource),
	}
	hasReclaimable := map[api.QueueID]bool{}
	for id, job := range jobs {
		if job == nil {
			continue
		}
		p := parseJob(job.PodGroup, report)
		t.jobs[id] = p
		if p.Reclaimable || p.Elastic {
			hasReclaimable[job.Queue] = true
		}
	}
	for id, q := range queues {
		if q == nil {
			continue
		}
		qp := parseQueue(q.Queue, report)
		qp.HasReclaimable = hasReclaimable[id]
		t.queues[id] = qp
	}

	for name, n := range nodes {
		if n == nil {
			continue
		}
		t.nodes[name] = parseNode(reg, n)
	}

	seen := make(map[api.TaskID]struct{})
	addTask := func(task *api.TaskInfo) {
		if task == nil {
			return
		}
		if _, ok := seen[task.UID]; ok {
			return
		}
		seen[task.UID] = struct{}{}
		if g := taskGPU(reg, task); g != gpumodel.None {
			t.taskGPU[task.UID] = g
		}
		if r, ok := taskRequest(reg, task); ok && !sameScalars(r.ScalarResources, task.Resreq.ScalarResources) {
			t.taskReq[task.UID] = r
		}
	}
	for _, job := range jobs {
		if job == nil {
			continue
		}
		for _, task := range job.Tasks {
			addTask(task)
		}
	}
	// Tasks whose job is not in the snapshot (e.g. PodGroup missing) still sit on nodes.
	for _, n := range nodes {
		if n == nil {
			continue
		}
		for _, task := range n.Tasks {
			addTask(task)
		}
	}
	current.Store(t)
	return stats
}

// Reset clears the session profile table. Call from OnSessionClose.
func Reset() { current.Store(nil) }

// Of returns the job profile. Looks up the session table first; on miss,
// parses the job's PodGroup directly (same rules as Build). Callers that need
// the precomputed queue-level HasReclaimable flag must run Build (eaprofile).
func Of(job *api.JobInfo) JobProfile {
	if job == nil {
		return JobProfile{}
	}
	if t := current.Load(); t != nil {
		if p, ok := t.jobs[job.UID]; ok {
			return p
		}
	}
	return parseJob(job.PodGroup, nil)
}

// QueueOf returns the queue profile. Looks up the session table first; on miss,
// parses the queue object (HasReclaimable is false: it is only set by Build;
// use QueueHasReclaimable when a JobsByQueue fallback is needed).
func QueueOf(q *api.QueueInfo) QueueProfile {
	if q == nil {
		return QueueProfile{}
	}
	if t := current.Load(); t != nil {
		if p, ok := t.queues[q.UID]; ok {
			return p
		}
	}
	return parseQueue(q.Queue, nil)
}

// QueueHasReclaimable returns whether the queue has reclaim/elastic victims.
// Uses the session table when present; otherwise iterates jobsByQueue and
// parses each job's PodGroup.
func QueueHasReclaimable(q *api.QueueInfo, jobsByQueue map[api.QueueID]map[api.JobID]*api.JobInfo) bool {
	if q == nil {
		return false
	}
	if t := current.Load(); t != nil {
		if p, ok := t.queues[q.UID]; ok {
			return p.HasReclaimable
		}
	}
	for _, job := range jobsByQueue[q.UID] {
		if job == nil {
			continue
		}
		if p := Of(job); p.Reclaimable || p.Elastic {
			return true
		}
	}
	return false
}

func sameScalars(a, b map[v1.ResourceName]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
