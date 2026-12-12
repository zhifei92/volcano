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

// Package profile is the L1 business-profile library used by task-property
// (and later by other plugins) to read job/queue/pod business attributes
// without hanging those fields on community api types.
package profile

// JobProfile is the session-level business image of a job.
// Fields are parsed from the PodGroup (see ParseJob).
type JobProfile struct {
	Property           JobProperty // prod-high / prod-medium / exp-high / exp-medium / elastic-sla
	Type               JobType     // online_infer / offline_infer / train
	Reclaimable        bool        // was ji.ReclaimAble
	InQueuePreemptable bool        // was ji.Preemptable: preemptable by higher-priority jobs in the same queue
	Elastic            bool        // was ji.Elasticable
	ReqSLA             bool        // was ji.ReqSLAMachine
	PermitOnGPU        uint8       // was ji.PermitedOnGPU
}

// QueueProfile is the session-level business image of a queue.
type QueueProfile struct {
	SkipQuotaPreempt bool
	PreemptLow       bool
	HasReclaimable   bool // precomputed by Build for the session
}

// BuildStats summarizes invalid annotations seen while building the table.
// The plugin is responsible for logging and metrics; this package does not
// depend on prometheus.
type BuildStats struct {
	Jobs        int
	InvalidKeys map[string]int // annotation key -> count
}
