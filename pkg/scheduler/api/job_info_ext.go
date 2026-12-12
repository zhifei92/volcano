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

package api

import (
	scheduling "volcano.sh/apis/pkg/apis/scheduling"
)

// Scheduling-process state kept on JobInfo (not business profile attributes).
// See docs/upgrading.md §4.4.3 / §5.1.

const (
	// JobLastPendingReason records the latest pending reason on PodGroup annotations.
	JobLastPendingReason = "scheduling.k8s.io/lastReason"

	// QueueOverused is the generic allocate-time reason when a queue (or job-level
	// quota check) rejects the candidate. capacity.OnSessionClose classifies it
	// into NotEnoughQuotaReason / WaitingForMinReason using the job profile.
	QueueOverused = "QueueOverused"

	// NotEnoughQuotaReason means allocating would exceed the queue's max / group quota.
	NotEnoughQuotaReason = "NotEnoughQuota"
	// WaitingForMinReason means allocating would exceed the queue's guaranteed min.
	WaitingForMinReason = "WaitingForMinResource"
	// NotGuaranteeMin means the queue min is not overused but the job still cannot run.
	NotGuaranteeMin = "NotGuaranteeMin"

	// PodGroupOverusedType is the PodGroup condition type written when quota
	// would be overused if the job were allocated.
	PodGroupOverusedType scheduling.PodGroupConditionType = "WillOverused"

	// PodGroupWaitingForMin is an in-session PodGroup phase used while waiting
	// for min quota. JobUpdater may later normalize it to Pending/Inqueue.
	PodGroupWaitingForMin scheduling.PodGroupPhase = "Waiting"
)
