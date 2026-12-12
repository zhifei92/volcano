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
	"strconv"

	v1 "k8s.io/api/core/v1"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"

	"volcano.sh/volcano/pkg/scheduler/api"
)

// TaskElastic reports whether the pod is elastic. Default is false.
func TaskElastic(pod *v1.Pod) bool {
	if pod == nil {
		return false
	}
	if len(pod.Annotations) > 0 {
		if value, found := pod.Annotations[PodElasticAble]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				return false
			}
			return b
		}
	}
	if len(pod.Labels) > 0 {
		if value, found := pod.Labels[PodElasticAble]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				return false
			}
			return b
		}
	}
	return false
}

// TaskPodPreemptable parses volcano.sh/preemptable from the pod. Default is false.
func TaskPodPreemptable(pod *v1.Pod) bool {
	if pod == nil {
		return false
	}
	if len(pod.Annotations) > 0 {
		if value, found := pod.Annotations[v1beta1.PodPreemptable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				return false
			}
			return b
		}
	}
	if len(pod.Labels) > 0 {
		if value, found := pod.Labels[v1beta1.PodPreemptable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				return false
			}
			return b
		}
	}
	return false
}

// TaskOnlineTimeout reports whether the pod carries the online scheduling-timeout status.
func TaskOnlineTimeout(pod *v1.Pod) bool {
	if pod == nil {
		return false
	}
	status, ok := pod.Annotations[JDosSchedulingStatus]
	return ok && status == JDosSchedulingFalse
}

// TaskElasticOf reports whether the task's pod is elastic (nil-safe).
func TaskElasticOf(ti *api.TaskInfo) bool {
	if ti == nil {
		return false
	}
	return TaskElastic(ti.Pod)
}

// TaskPodPreemptableOf parses volcano.sh/preemptable from the task's pod (nil-safe).
func TaskPodPreemptableOf(ti *api.TaskInfo) bool {
	if ti == nil {
		return false
	}
	return TaskPodPreemptable(ti.Pod)
}

// TaskOnlineTimeoutOf reports whether the task's pod carries the online
// scheduling-timeout status annotation (nil-safe).
func TaskOnlineTimeoutOf(ti *api.TaskInfo) bool {
	if ti == nil {
		return false
	}
	return TaskOnlineTimeout(ti.Pod)
}
