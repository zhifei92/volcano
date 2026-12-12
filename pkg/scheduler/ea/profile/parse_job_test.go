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
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"volcano.sh/apis/pkg/apis/scheduling"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"

	"volcano.sh/volcano/pkg/scheduler/api"
)

func TestParseJob(t *testing.T) {
	tests := []struct {
		name string
		pg   *scheduling.PodGroup
		want JobProfile
	}{
		{name: "nil", want: JobProfile{}},
		{
			name: "prod-medium train",
			want: JobProfile{Property: JobPropertyProdMedium, Type: JobTypeTrain, InQueuePreemptable: true},
			pg:   BuildAPIPodGroupV1Anno("pg1", "ns1", "queue1", 1, map[string]string{TaskPropertyKey: string(PropertyProd), TaskTypeKey: string(TypeTrain)}),
		},
		{
			name: "exp-medium online",
			want: JobProfile{Property: JobPropertyExpMedium, Type: JobTypeOnlineInfer, Reclaimable: true, InQueuePreemptable: true},
			pg:   BuildAPIPodGroupV1Anno("pg2", "ns1", "queue1", 1, map[string]string{TaskPropertyKey: string(PropertyExp), TaskTypeKey: string(TypeOnlineInfer)}),
		},
		{
			name: "exp-medium offline",
			want: JobProfile{Property: JobPropertyExpMedium, Type: JobTypeOfflineInfer, Reclaimable: true, InQueuePreemptable: true},
			pg:   BuildAPIPodGroupV1Anno("pg3", "ns1", "queue1", 1, map[string]string{TaskPropertyKey: string(PropertyExp), TaskTypeKey: string(TypeOfflineInfer)}),
		},
		{
			name: "unsupported values",
			want: JobProfile{},
			pg:   BuildAPIPodGroupV1Anno("pg4", "ns1", "queue1", 1, map[string]string{TaskPropertyKey: "not-support", TaskTypeKey: "not-support"}),
		},
		{
			name: "empty annotations",
			want: JobProfile{},
			pg:   BuildAPIPodGroupV1Anno("pg5", "ns1", "queue1", 1, nil),
		},
		{
			name: "elastic-sla via label",
			want: JobProfile{Property: JobPropertyElasticSLA, Type: JobTypeOfflineInfer, Elastic: true},
			pg: BuildAPIPodGroupV1Label("pg6", "ns1", "queue1", 1,
				map[string]string{JobPropertyLabelKey: string(PropertyElasOffInfer)},
				map[string]string{TaskTypeKey: string(TypeOfflineInfer)}),
		},
		{
			name: "elastic-sla via annotation",
			want: JobProfile{Property: JobPropertyElasticSLA, Type: JobTypeOfflineInfer, Elastic: true},
			pg:   BuildAPIPodGroupV1Anno("pg7", "ns1", "queue1", 1, map[string]string{TaskTypeKey: string(TypeOfflineInfer), TaskPropertyKey: string(PropertyElasOffInfer)}),
		},
		{
			name: "prod-high via PriorityClassName",
			want: JobProfile{Property: JobPropertyProdHigh, Type: JobTypeOfflineInfer},
			pg:   BuildAPIPodGroupV1WithPrioCls("pg8", "ns1", "queue1", 1, nil, map[string]string{TaskTypeKey: string(TypeOfflineInfer), TaskPropertyKey: string(PropertyProd)}, JobHighPriorClass),
		},
		{
			name: "exp-high via PriorityClassName",
			want: JobProfile{Property: JobPropertyExpHigh, Type: JobTypeTrain, InQueuePreemptable: true},
			pg:   BuildAPIPodGroupV1WithPrioCls("pg9", "ns1", "queue1", 1, nil, map[string]string{TaskTypeKey: string(TypeTrain), TaskPropertyKey: string(PropertyExp)}, JobHighPriorClass),
		},
		{
			name: "exp-high via annotation priority",
			want: JobProfile{Property: JobPropertyExpHigh, Type: JobTypeTrain, InQueuePreemptable: true},
			pg:   BuildAPIPodGroupV1Anno("pg10", "ns1", "queue1", 1, map[string]string{TaskTypeKey: string(TypeTrain), TaskPropertyKey: string(PropertyExp), JobPriorityClassAnnoKey: JobHighPriorClass}),
		},
		{
			name: "prod-medium mid priority",
			want: JobProfile{Property: JobPropertyProdMedium, Type: JobTypeTrain, InQueuePreemptable: true},
			pg:   BuildAPIPodGroupV1Anno("pg11", "ns1", "queue1", 1, map[string]string{TaskTypeKey: string(TypeTrain), TaskPropertyKey: string(PropertyProd), JobPriorityClassAnnoKey: JobMidPriorClass}),
		},
		{
			name: "explicit reclaimable true",
			want: JobProfile{Property: JobPropertyProdMedium, Type: JobTypeTrain, InQueuePreemptable: true},
			pg: BuildAPIPodGroupV1Anno("pg12", "ns1", "queue1", 1, map[string]string{
				TaskPropertyKey: string(PropertyProd),
				TaskTypeKey:     string(TypeTrain),
				JobReclaimable:  "true",
			}),
		},
		{
			name: "volcano.sh/preemptable true on prod",
			want: JobProfile{Property: JobPropertyProdMedium, Type: JobTypeTrain, InQueuePreemptable: true},
			pg: BuildAPIPodGroupV1Anno("pg13", "ns1", "queue1", 1, map[string]string{
				TaskPropertyKey:    string(PropertyProd),
				TaskTypeKey:        string(TypeTrain),
				v1beta1.PodPreemptable: "true",
			}),
		},
		{
			name: "invalid reclaimable",
			want: JobProfile{Property: JobPropertyExpMedium, Type: JobTypeTrain, Reclaimable: true, InQueuePreemptable: true},
			pg: BuildAPIPodGroupV1Anno("pg14", "ns1", "queue1", 1, map[string]string{
				TaskPropertyKey: string(PropertyExp),
				TaskTypeKey:     string(TypeTrain),
				JobReclaimable:  "not-a-bool",
			}),
		},
		{
			name: "req sla with both labels and annotations",
			want: JobProfile{Property: JobPropertyProdMedium, Type: JobTypeTrain, InQueuePreemptable: true, ReqSLA: true},
			pg: func() *scheduling.PodGroup {
				pg := BuildAPIPodGroupV1Anno("pg15", "ns1", "queue1", 1, map[string]string{
					TaskPropertyKey:   string(PropertyProd),
					TaskTypeKey:       string(TypeTrain),
					RequestSLAMachine: "true",
				})
				pg.Labels = map[string]string{"keep": "nonempty"}
				return pg
			}(),
		},
		{
			name: "req sla missing labels (ParseAnnotationsToBool quirk)",
			want: JobProfile{Property: JobPropertyProdMedium, Type: JobTypeTrain, InQueuePreemptable: true},
			pg: BuildAPIPodGroupV1Anno("pg16", "ns1", "queue1", 1, map[string]string{
				TaskPropertyKey:   string(PropertyProd),
				TaskTypeKey:       string(TypeTrain),
				RequestSLAMachine: "true",
			}),
		},
		{
			name: "permit on gpu true",
			want: JobProfile{Property: JobPropertyProdMedium, InQueuePreemptable: true, PermitOnGPU: GPUNodeAdmit},
			pg: BuildAPIPodGroupV1Anno("pg17", "ns1", "queue1", 1, map[string]string{
				TaskPropertyKey: string(PropertyProd),
				PermitOnGPUNode: "true",
			}),
		},
		{
			name: "permit on gpu false",
			want: JobProfile{Property: JobPropertyProdMedium, InQueuePreemptable: true, PermitOnGPU: GPUNodeDeny},
			pg: BuildAPIPodGroupV1Anno("pg18", "ns1", "queue1", 1, map[string]string{
				TaskPropertyKey: string(PropertyProd),
				PermitOnGPUNode: "false",
			}),
		},
		{
			name: "elasticable annotation forces reclaimable/preemptable off",
			want: JobProfile{Property: JobPropertyExpMedium, Elastic: true},
			pg: BuildAPIPodGroupV1Anno("pg19", "ns1", "queue1", 1, map[string]string{
				TaskPropertyKey: string(PropertyExp),
				JobElasticable:  "true",
			}),
		},
	}

	for i, tc := range tests {
		t.Run(fmt.Sprintf("%d_%s", i, tc.name), func(t *testing.T) {
			var pg *api.PodGroup
			if tc.pg != nil {
				pg = &api.PodGroup{PodGroup: *tc.pg}
			}
			assert.Equal(t, tc.want, ParseJob(pg))
		})
	}
}

func TestParseQueue(t *testing.T) {
	tests := []struct {
		name  string
		queue *scheduling.Queue
		want  QueueProfile
	}{
		{name: "nil"},
		{
			name: "default",
			want: QueueProfile{},
			queue: &scheduling.Queue{
				ObjectMeta: metav1.ObjectMeta{Name: "q1"},
				Spec:       scheduling.QueueSpec{Weight: 1},
			},
		},
		{
			name: "online-queue skip by name",
			want: QueueProfile{SkipQuotaPreempt: true},
			queue: &scheduling.Queue{
				ObjectMeta: metav1.ObjectMeta{Name: QueueSkipQuotaPreemptName},
				Spec:       scheduling.QueueSpec{Weight: 1},
			},
		},
		{
			name: "skip by annotation",
			want: QueueProfile{SkipQuotaPreempt: true},
			queue: &scheduling.Queue{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "q2",
					Annotations: map[string]string{QueueSkipQuotaPreemptKey: "true"},
				},
				Spec: scheduling.QueueSpec{Weight: 1},
			},
		},
		{
			name: "preempt low true",
			want: QueueProfile{PreemptLow: true},
			queue: &scheduling.Queue{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "q3",
					Annotations: map[string]string{EnablePreemptLowPriority: "true"},
				},
				Spec: scheduling.QueueSpec{Weight: 1},
			},
		},
		{
			name: "preempt low invalid",
			want: QueueProfile{},
			queue: &scheduling.Queue{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "q4",
					Annotations: map[string]string{EnablePreemptLowPriority: "maybe"},
				},
				Spec: scheduling.QueueSpec{Weight: 1},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseQueue(tc.queue)
			if tc.queue == nil {
				assert.Equal(t, QueueProfile{}, got)
				return
			}
			assert.Equal(t, tc.want, got)
			assert.False(t, got.HasReclaimable, "HasReclaimable is session-scoped; ParseQueue leaves it false")
		})
	}
}

type taskWant struct{ elastic, preemptable, onlineTimeout bool }

func TestTaskLevel(t *testing.T) {
	tests := []struct {
		name string
		pod  *v1.Pod
		want taskWant
	}{
		{name: "nil"},
		{name: "empty", pod: &v1.Pod{}},
		{
			name: "elastic annotation true",
			want: taskWant{elastic: true},
			pod: &v1.Pod{ObjectMeta: metav1.ObjectMeta{
				Annotations: map[string]string{PodElasticAble: "true"},
			}},
		},
		{
			name: "elastic label true",
			want: taskWant{elastic: true},
			pod: &v1.Pod{ObjectMeta: metav1.ObjectMeta{
				Labels: map[string]string{PodElasticAble: "true"},
			}},
		},
		{
			name: "elastic invalid",
			want: taskWant{},
			pod: &v1.Pod{ObjectMeta: metav1.ObjectMeta{
				Annotations: map[string]string{PodElasticAble: "x"},
			}},
		},
		{
			name: "preemptable annotation true",
			want: taskWant{preemptable: true},
			pod: &v1.Pod{ObjectMeta: metav1.ObjectMeta{
				Annotations: map[string]string{v1beta1.PodPreemptable: "true"},
			}},
		},
		{
			name: "preemptable label false",
			want: taskWant{},
			pod: &v1.Pod{ObjectMeta: metav1.ObjectMeta{
				Labels: map[string]string{v1beta1.PodPreemptable: "false"},
			}},
		},
		{
			name: "online timeout",
			want: taskWant{onlineTimeout: true},
			pod: &v1.Pod{ObjectMeta: metav1.ObjectMeta{
				Annotations: map[string]string{JDosSchedulingStatus: JDosSchedulingFalse},
			}},
		},
		{
			name: "online still scheduling",
			want: taskWant{},
			pod: &v1.Pod{ObjectMeta: metav1.ObjectMeta{
				Annotations: map[string]string{JDosSchedulingStatus: JDosSchedulingTrue},
			}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.pod == nil {
				assert.False(t, TaskElastic(nil))
				assert.False(t, TaskPodPreemptable(nil))
				assert.False(t, TaskOnlineTimeout(nil))
				return
			}
			ti := &api.TaskInfo{Pod: tc.pod}
			assert.Equal(t, tc.want.elastic, TaskElastic(tc.pod), "Elastic")
			assert.Equal(t, tc.want.preemptable, TaskPodPreemptable(tc.pod), "Preemptable")
			assert.Equal(t, tc.want.onlineTimeout, TaskOnlineTimeout(tc.pod), "OnlineTimeout")
			assert.Equal(t, tc.want.elastic, TaskElasticOf(ti))
			assert.Equal(t, tc.want.preemptable, TaskPodPreemptableOf(ti))
			assert.Equal(t, tc.want.onlineTimeout, TaskOnlineTimeoutOf(ti))
		})
	}
	assert.False(t, TaskElasticOf(nil))
	assert.False(t, TaskPodPreemptableOf(&api.TaskInfo{}))
	assert.False(t, TaskOnlineTimeoutOf(nil))
}

func TestParseJobPropertyAndType(t *testing.T) {
	tests := []struct {
		pg           *scheduling.PodGroup
		wantProperty JobProperty
		wantType     JobType
		property     string
		taskType     string
		reclaimable  bool
		preemptable  bool
		elasticable  bool
	}{
		{
			pg: nil, wantProperty: JobPropertyNone, wantType: JobTypeNone,
			property: "none", taskType: "none",
		},
		{
			pg:           BuildAPIPodGroupV1Anno("pg1", "ns1", "queue1", 1, map[string]string{TaskPropertyKey: string(PropertyProd), TaskTypeKey: string(TypeTrain)}),
			wantProperty: JobPropertyProdMedium, wantType: JobTypeTrain,
			property: string(PropertyProdMedium), taskType: string(TypeTrain),
			preemptable: true, reclaimable: false,
		},
		{
			pg:           BuildAPIPodGroupV1Anno("pg2", "ns1", "queue1", 1, map[string]string{TaskPropertyKey: string(PropertyExp), TaskTypeKey: string(TypeOnlineInfer)}),
			wantProperty: JobPropertyExpMedium, wantType: JobTypeOnlineInfer,
			property: string(PropertyExpMedium), taskType: string(TypeOnlineInfer),
			reclaimable: true, preemptable: true,
		},
		{
			pg:           BuildAPIPodGroupV1Anno("pg3", "ns1", "queue1", 1, map[string]string{TaskPropertyKey: string(PropertyExp), TaskTypeKey: string(TypeOfflineInfer)}),
			wantProperty: JobPropertyExpMedium, wantType: JobTypeOfflineInfer,
			property: string(PropertyExpMedium), taskType: string(TypeOfflineInfer),
			reclaimable: true, preemptable: true,
		},
		{
			pg:           BuildAPIPodGroupV1Anno("pg4", "ns1", "queue1", 1, map[string]string{TaskPropertyKey: "not-support", TaskTypeKey: "not-support"}),
			wantProperty: JobPropertyNone, wantType: JobTypeNone,
			property: string(PropertyNone), taskType: string(TypeNone),
		},
		{
			pg:           BuildAPIPodGroupV1Anno("pg5", "ns1", "queue1", 1, nil),
			wantProperty: JobPropertyNone, wantType: JobTypeNone,
			property: string(PropertyNone), taskType: string(TypeNone),
		},
		{
			pg: BuildAPIPodGroupV1Label("pg6", "ns1", "queue1", 1, map[string]string{JobPropertyLabelKey: string(PropertyElasOffInfer)},
				map[string]string{TaskTypeKey: string(TypeOfflineInfer)}), // can not set task_property annotations
			wantProperty: JobPropertyElasticSLA, wantType: JobTypeOfflineInfer,
			property: string(PropertyElasOffInfer), taskType: string(TypeOfflineInfer),
			elasticable: true,
		},
		{
			pg:           BuildAPIPodGroupV1Anno("pg7", "ns1", "queue1", 1, map[string]string{TaskTypeKey: string(TypeOfflineInfer), TaskPropertyKey: string(PropertyElasOffInfer)}), // can not set task_property annotations
			wantProperty: JobPropertyElasticSLA, wantType: JobTypeOfflineInfer,
			property: string(PropertyElasOffInfer), taskType: string(TypeOfflineInfer),
			elasticable: true,
		},
		{
			pg:           BuildAPIPodGroupV1WithPrioCls("pg8", "ns1", "queue1", 1, nil, map[string]string{TaskTypeKey: string(TypeOfflineInfer), TaskPropertyKey: string(PropertyProd)}, JobHighPriorClass),
			wantProperty: JobPropertyProdHigh, wantType: JobTypeOfflineInfer,
			property: string(PropertyProdHigh), taskType: string(TypeOfflineInfer),
		},
		{
			pg:           BuildAPIPodGroupV1WithPrioCls("pg9", "ns1", "queue1", 1, nil, map[string]string{TaskTypeKey: string(TypeTrain), TaskPropertyKey: string(PropertyExp)}, JobHighPriorClass),
			wantProperty: JobPropertyExpHigh, wantType: JobTypeTrain,
			property: string(PropertyExpHigh), taskType: string(TypeTrain),
			reclaimable: false, preemptable: true,
		},
		{
			pg:           BuildAPIPodGroupV1Anno("pg10", "ns1", "queue1", 1, map[string]string{TaskTypeKey: string(TypeTrain), TaskPropertyKey: string(PropertyExp), JobPriorityClassAnnoKey: JobHighPriorClass}),
			wantProperty: JobPropertyExpHigh, wantType: JobTypeTrain,
			property: string(PropertyExpHigh), taskType: string(TypeTrain),
			elasticable: false, preemptable: true, reclaimable: false,
		},
		{
			pg:           BuildAPIPodGroupV1Anno("pg10", "ns1", "queue1", 1, map[string]string{TaskTypeKey: string(TypeTrain), TaskPropertyKey: string(PropertyProd), JobPriorityClassAnnoKey: JobMidPriorClass}),
			wantProperty: JobPropertyProdMedium, wantType: JobTypeTrain,
			property: string(PropertyProdMedium), taskType: string(TypeTrain),
			elasticable: false, preemptable: true, reclaimable: false,
		},
	}

	for i, ca := range tests {
		assert.Equal(t, ca.wantProperty, parseJobProperty(ca.pg), fmt.Sprintf("case %d", i))
		assert.Equal(t, ca.wantType, parseJobType(ca.pg), fmt.Sprintf("case %d", i))
		assert.Equal(t, ca.property, parseJobProperty(ca.pg).String(), fmt.Sprintf("case %d", i))
		assert.Equal(t, ca.taskType, parseJobType(ca.pg).String(), fmt.Sprintf("case %d", i))
		if ca.pg != nil {
			got := ParseJob(&api.PodGroup{PodGroup: *ca.pg})
			assert.Equal(t, ca.reclaimable, got.Reclaimable, fmt.Sprintf("case %d Reclaimable", i))
			assert.Equal(t, ca.preemptable, got.InQueuePreemptable, fmt.Sprintf("case %d InQueuePreemptable", i))
			assert.Equal(t, ca.elasticable, got.Elastic, fmt.Sprintf("case %d Elastic", i))
		}
	}
}
