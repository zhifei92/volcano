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
	schutil "volcano.sh/volcano/pkg/scheduler/plugins/util"
)

func preemptableFn(ssn *framework.Session) api.EvictableFn {
	return func(preemptor *api.TaskInfo, preemptees []*api.TaskInfo) ([]*api.TaskInfo, int) {
		victims := make([]*api.TaskInfo, 0, len(preemptees))
		for _, v := range preemptees {
			if v.Job == preemptor.Job {
				if profile.TaskPodPreemptable(v.Pod) || profile.TaskElastic(v.Pod) {
					victims = append(victims, v)
				}
				continue
			}
			job, ok := ssn.Jobs[v.Job]
			if !ok {
				continue
			}
			p := profile.Of(job)
			if p.Reclaimable || p.InQueuePreemptable || (p.Elastic && profile.TaskElastic(v.Pod)) {
				victims = append(victims, v)
			}
		}
		return victims, schutil.Permit
	}
}

func reclaimableFn(ssn *framework.Session) api.EvictableFn {
	return func(reclaimer *api.TaskInfo, reclaimees []*api.TaskInfo) ([]*api.TaskInfo, int) {
		victims := make([]*api.TaskInfo, 0, len(reclaimees))
		for _, v := range reclaimees {
			if job, ok := ssn.Jobs[v.Job]; ok {
				if p := profile.Of(job); p.Reclaimable || p.Elastic {
					victims = append(victims, v)
				}
			}
		}
		return victims, schutil.Permit
	}
}
