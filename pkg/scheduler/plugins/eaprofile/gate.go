/*
Copyright 2026 The Volcano Authors.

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
	"k8s.io/klog/v2"

	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/ea/profile"
	"volcano.sh/volcano/pkg/scheduler/framework"
	schutil "volcano.sh/volcano/pkg/scheduler/plugins/util"
)

// preemptorGateFn returns the ActionExcludedFn that keeps jobs which must not
// act as preemptors out of the preempt action:
//   - the job itself is reclaimable (it is a victim, not a preemptor), or
//   - the queue neither allows preempting low-priority jobs nor holds any
//     reclaimable/elastic victim jobs.
//
// It only votes Reject or Abstain, never Permit, and ignores every action
// other than preempt.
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
		qp := profile.QueueOf(qinfo)
		hasVictims := qp.HasReclaimable
		if !hasVictims {
			// Live fallback when the session table was not built (tests / misconfig).
			for _, j := range ssn.Jobs {
				if j == nil || j.Queue != job.Queue {
					continue
				}
				jp := profile.Of(j)
				if jp.Reclaimable || jp.Elastic {
					hasVictims = true
					break
				}
			}
		}
		if profile.Of(job).Reclaimable || (!qp.PreemptLow && !hasVictims) {
			klog.V(3).Infof("eaprofile: skip job %s for preemption (reclaimable or queue has no victims)", job.Name)
			incPreemptGateRejected()
			return schutil.Reject
		}
		return schutil.Abstain
	}
}
