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

// Package profiletest provides unit-test helpers that express business
// attributes (reclaimable, elastic, property, ...) as PodGroup/Pod/Queue
// annotations, which is the only source ea/profile parses from.
package profiletest

import (
	"strconv"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"volcano.sh/apis/pkg/apis/scheduling"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"

	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/ea/profile"
)

func ensurePodGroup(job *api.JobInfo) *api.PodGroup {
	if job.PodGroup == nil {
		job.PodGroup = &api.PodGroup{}
	}
	if job.PodGroup.Annotations == nil {
		job.PodGroup.Annotations = map[string]string{}
	}
	return job.PodGroup
}

// SetJobAnnotation sets one annotation on the job's PodGroup (created if nil).
func SetJobAnnotation(job *api.JobInfo, key, value string) {
	ensurePodGroup(job).Annotations[key] = value
}

// SetReclaimable sets volcano.sh/preemptable, i.e. profile.JobProfile.Reclaimable
// (before property defaults are applied).
func SetReclaimable(job *api.JobInfo, v bool) {
	SetJobAnnotation(job, v1beta1.PodPreemptable, strconv.FormatBool(v))
}

// SetInQueuePreemptable sets scheduling.k8s.io/preemptable, i.e.
// profile.JobProfile.InQueuePreemptable (before property defaults are applied).
func SetInQueuePreemptable(job *api.JobInfo, v bool) {
	SetJobAnnotation(job, profile.JobPreemptable, strconv.FormatBool(v))
}

// SetElastic sets scheduling.k8s.io/elasticable on the PodGroup.
func SetElastic(job *api.JobInfo, v bool) {
	SetJobAnnotation(job, profile.JobElasticable, strconv.FormatBool(v))
}

// SetReqSLA sets the request-SLA-machine annotation. parseAnnotationsToBool
// requires both annotations and labels to be non-empty, so a placeholder label
// is added when the PodGroup has none.
func SetReqSLA(job *api.JobInfo, v bool) {
	pg := ensurePodGroup(job)
	pg.Annotations[profile.RequestSLAMachine] = strconv.FormatBool(v)
	if len(pg.Labels) == 0 {
		pg.Labels = map[string]string{"profiletest": "reqsla"}
	}
}

// SetProperty makes parseJobProperty yield p.
func SetProperty(job *api.JobInfo, p profile.JobProperty) {
	pg := ensurePodGroup(job)
	delete(pg.Annotations, profile.TaskPropertyKey)
	delete(pg.Annotations, profile.JobPriorityClassAnnoKey)
	switch p {
	case profile.JobPropertyProdHigh:
		pg.Annotations[profile.TaskPropertyKey] = string(profile.PropertyProd)
		pg.Annotations[profile.JobPriorityClassAnnoKey] = profile.JobHighPriorClass
	case profile.JobPropertyProdMedium:
		pg.Annotations[profile.TaskPropertyKey] = string(profile.PropertyProd)
	case profile.JobPropertyExpHigh:
		pg.Annotations[profile.TaskPropertyKey] = string(profile.PropertyExp)
		pg.Annotations[profile.JobPriorityClassAnnoKey] = profile.JobHighPriorClass
	case profile.JobPropertyExpMedium:
		pg.Annotations[profile.TaskPropertyKey] = string(profile.PropertyExp)
	case profile.JobPropertyElasticSLA:
		pg.Annotations[profile.TaskPropertyKey] = string(profile.PropertyElasOffInfer)
	}
}

// SetType makes parseJobType yield t.
func SetType(job *api.JobInfo, t profile.JobType) {
	pg := ensurePodGroup(job)
	delete(pg.Annotations, profile.TaskTypeKey)
	switch t {
	case profile.JobTypeTrain:
		pg.Annotations[profile.TaskTypeKey] = string(profile.TypeTrain)
	case profile.JobTypeOfflineInfer:
		pg.Annotations[profile.TaskTypeKey] = string(profile.TypeOfflineInfer)
	case profile.JobTypeOnlineInfer:
		pg.Annotations[profile.TaskTypeKey] = string(profile.TypeOnlineInfer)
	}
}

func ensurePod(task *api.TaskInfo) *v1.Pod {
	if task.Pod == nil {
		task.Pod = &v1.Pod{}
	}
	if task.Pod.Annotations == nil {
		task.Pod.Annotations = map[string]string{}
	}
	return task.Pod
}

// SetTaskElastic sets the pod elastic annotation read by profile.TaskElastic.
func SetTaskElastic(task *api.TaskInfo, v bool) {
	ensurePod(task).Annotations[profile.PodElasticAble] = strconv.FormatBool(v)
}

// SetTaskOnlineTimeout sets the pod annotation read by profile.TaskOnlineTimeout.
func SetTaskOnlineTimeout(task *api.TaskInfo, v bool) {
	pod := ensurePod(task)
	if v {
		pod.Annotations[profile.JDosSchedulingStatus] = profile.JDosSchedulingFalse
		return
	}
	delete(pod.Annotations, profile.JDosSchedulingStatus)
}

func ensureQueue(q *api.QueueInfo) *scheduling.Queue {
	if q.Queue == nil {
		q.Queue = &scheduling.Queue{ObjectMeta: metav1.ObjectMeta{Name: q.Name}}
	}
	if q.Queue.Annotations == nil {
		q.Queue.Annotations = map[string]string{}
	}
	return q.Queue
}

// SetQueueSkipQuotaPreempt sets the queue skip-quota-preempt annotation.
func SetQueueSkipQuotaPreempt(q *api.QueueInfo, v bool) {
	ensureQueue(q).Annotations[profile.QueueSkipQuotaPreemptKey] = strconv.FormatBool(v)
}

// SetQueuePreemptLow sets the enable-preempt-low-priority annotation.
func SetQueuePreemptLow(q *api.QueueInfo, v bool) {
	ensureQueue(q).Annotations[profile.EnablePreemptLowPriority] = strconv.FormatBool(v)
}
