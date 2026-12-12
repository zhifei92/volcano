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

package capacity

import (
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"

	"volcano.sh/apis/pkg/apis/scheduling"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"

	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/ea/profile"
	"volcano.sh/volcano/pkg/scheduler/framework"
)

// classifyPendingResult is the outcome of PendingReason classification.
type classifyPendingResult struct {
	Reason       string
	WriteCond    bool
	SetWaitPhase bool
}

// classifyPendingReason maps allocate's generic PendingReason into the final
// reason using reclaimable / elastic profile bits and whether the queue (or
// job) is still overused at session close. Table: docs/upgrading.md §4.4.3.
func classifyPendingReason(pending string, overused, reclaimable, elastic bool) classifyPendingResult {
	switch pending {
	case api.QueueOverused:
		if reclaimable {
			return classifyPendingResult{Reason: api.NotEnoughQuotaReason, WriteCond: true}
		}
		return classifyPendingResult{Reason: api.WaitingForMinReason, WriteCond: true, SetWaitPhase: true}

	case schedulingv1beta1.NotEnoughResourcesReason:
		if overused {
			if reclaimable {
				return classifyPendingResult{Reason: api.NotEnoughQuotaReason}
			}
			if !elastic {
				return classifyPendingResult{Reason: api.WaitingForMinReason}
			}
			return classifyPendingResult{Reason: schedulingv1beta1.NotEnoughResourcesReason}
		}
		if !reclaimable && !elastic {
			return classifyPendingResult{Reason: api.NotGuaranteeMin}
		}
		return classifyPendingResult{Reason: schedulingv1beta1.NotEnoughResourcesReason}

	case api.NotGuaranteeMin:
		// allocate may still write NotGuaranteeMin historically; refine when overused.
		if overused && !reclaimable {
			return classifyPendingResult{Reason: api.WaitingForMinReason}
		}
		return classifyPendingResult{Reason: pending}

	default:
		return classifyPendingResult{Reason: pending}
	}
}

func (cp *capacityPlugin) classifyPendingReasons(ssn *framework.Session) {
	for _, job := range ssn.Jobs {
		if job.IsReady() || job.PendingReason == "" {
			continue
		}
		queue := ssn.Queues[job.Queue]
		if queue == nil {
			continue
		}
		jp := profile.Of(job)
		overused := ssn.Overused(queue)
		result := classifyPendingReason(job.PendingReason, overused, jp.Reclaimable, jp.Elastic)
		if result.Reason == job.PendingReason && !result.WriteCond && !result.SetWaitPhase {
			continue
		}
		prev := job.PendingReason
		job.PendingReason = result.Reason
		klog.V(5).Infof("capacity: classify pending reason job=%s/%s from=%q to=%q overused=%v reclaimable=%v elastic=%v",
			job.Namespace, job.Name, prev, job.PendingReason, overused, jp.Reclaimable, jp.Elastic)

		if result.SetWaitPhase && job.PodGroup != nil {
			job.PodGroup.Status.Phase = api.PodGroupWaitingForMin
		}
		if result.WriteCond {
			msg := "queue quota would be overused if the job were allocated"
			if result.Reason == api.WaitingForMinReason {
				msg = "queue min quota would be overused for non-reclaimable job when allocating"
			} else if result.Reason == api.NotEnoughQuotaReason {
				msg = "queue max quota would be overused for reclaimable job when allocating"
			}
			jc := &scheduling.PodGroupCondition{
				Type:               api.PodGroupOverusedType,
				Status:             v1.ConditionTrue,
				LastTransitionTime: metav1.Now(),
				TransitionID:       string(ssn.UID),
				Reason:             result.Reason,
				Message:            msg,
			}
			if err := ssn.UpdatePodGroupCondition(job, jc); err != nil {
				klog.Errorf("capacity: failed to update overused condition for job <%s/%s>: %v",
					job.Namespace, job.Name, err)
			}
		}
	}
}
