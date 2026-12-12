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

package profile

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"volcano.sh/apis/pkg/apis/scheduling"
)

func buildPodGroup(name, ns, queue string, minMember int32) *scheduling.PodGroup {
	return &scheduling.PodGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
		},
		Spec: scheduling.PodGroupSpec{
			Queue:     queue,
			MinMember: minMember,
		},
		Status: scheduling.PodGroupStatus{
			Phase: scheduling.PodGroupInqueue,
		},
	}
}

// BuildAPIPodGroupV1Anno returns a PodGroup with annotations (test helper).
func BuildAPIPodGroupV1Anno(name, ns, queue string, minMember int32, anno map[string]string) *scheduling.PodGroup {
	pg := buildPodGroup(name, ns, queue, minMember)
	pg.Annotations = anno
	return pg
}

// BuildAPIPodGroupV1Label returns a PodGroup with labels and annotations (test helper).
func BuildAPIPodGroupV1Label(name, ns, queue string, minMember int32, labels map[string]string, anno map[string]string) *scheduling.PodGroup {
	pg := buildPodGroup(name, ns, queue, minMember)
	pg.Labels = labels
	pg.Annotations = anno
	return pg
}

// BuildAPIPodGroupV1WithPrioCls returns a PodGroup with priority class (test helper).
func BuildAPIPodGroupV1WithPrioCls(name, ns, queue string, minMember int32, labels map[string]string, anno map[string]string, cls string) *scheduling.PodGroup {
	pg := buildPodGroup(name, ns, queue, minMember)
	pg.Labels = labels
	pg.Annotations = anno
	pg.Spec.PriorityClassName = cls
	return pg
}
