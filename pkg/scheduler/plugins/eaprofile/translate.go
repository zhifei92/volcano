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

package eaprofile

import (
	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/ea/profile"
	"volcano.sh/volcano/pkg/scheduler/framework"
)

func translateSchGated(ssn *framework.Session) int {
	n := 0
	for _, job := range ssn.Jobs {
		for _, t := range job.TaskStatusIndex[api.Pending] {
			if !t.SchGated && profile.TaskOnlineTimeout(t.Pod) {
				t.SchGated = true
				n++
			}
		}
	}
	return n
}

func translatePreemptable(ssn *framework.Session, failClosed bool) int {
	eligible := func(t *api.TaskInfo, job *api.JobInfo) bool {
		if failClosed {
			return false
		}
		p := profile.Of(job)
		return profile.TaskPodPreemptable(t.Pod) || profile.TaskElastic(t.Pod) ||
			p.Reclaimable || p.InQueuePreemptable
	}
	for _, job := range ssn.Jobs {
		for _, t := range job.Tasks {
			t.Preemptable = eligible(t, job)
		}
	}
	n := 0
	for _, node := range ssn.Nodes {
		for id, nt := range node.Tasks {
			job, ok := ssn.Jobs[nt.Job]
			switch {
			case !ok:
				nt.Preemptable = false
			case job.Tasks[id] != nil:
				nt.Preemptable = job.Tasks[id].Preemptable
			default:
				nt.Preemptable = eligible(nt, job)
			}
			if nt.Preemptable {
				n++
			}
		}
	}
	return n
}

func overrideJobPreemptable(ssn *framework.Session) {
	for _, job := range ssn.Jobs {
		job.Preemptable = profile.Of(job).InQueuePreemptable
	}
}
