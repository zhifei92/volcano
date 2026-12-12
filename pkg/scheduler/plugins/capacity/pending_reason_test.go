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
	"testing"

	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"

	"volcano.sh/volcano/pkg/scheduler/api"
)

func TestClassifyPendingReason(t *testing.T) {
	ner := schedulingv1beta1.NotEnoughResourcesReason
	cases := []struct {
		name        string
		pending     string
		overused    bool
		reclaimable bool
		elastic     bool
		wantReason  string
		wantCond    bool
		wantPhase   bool
	}{
		{
			name: "QueueOverused reclaimable",
			pending: api.QueueOverused, reclaimable: true,
			wantReason: api.NotEnoughQuotaReason, wantCond: true,
		},
		{
			name: "QueueOverused non-reclaimable",
			pending: api.QueueOverused, reclaimable: false,
			wantReason: api.WaitingForMinReason, wantCond: true, wantPhase: true,
		},
		{
			name: "NER overused reclaimable",
			pending: ner, overused: true, reclaimable: true,
			wantReason: api.NotEnoughQuotaReason,
		},
		{
			name: "NER overused non-reclaimable non-elastic",
			pending: ner, overused: true, reclaimable: false, elastic: false,
			wantReason: api.WaitingForMinReason,
		},
		{
			name: "NER overused non-reclaimable elastic",
			pending: ner, overused: true, reclaimable: false, elastic: true,
			wantReason: ner,
		},
		{
			name: "NER not overused non-reclaimable non-elastic",
			pending: ner, overused: false, reclaimable: false, elastic: false,
			wantReason: api.NotGuaranteeMin,
		},
		{
			name: "NER not overused reclaimable",
			pending: ner, overused: false, reclaimable: true, elastic: false,
			wantReason: ner,
		},
		{
			name: "NER not overused elastic",
			pending: ner, overused: false, reclaimable: false, elastic: true,
			wantReason: ner,
		},
		{
			name: "NotGuaranteeMin overused non-reclaimable",
			pending: api.NotGuaranteeMin, overused: true, reclaimable: false,
			wantReason: api.WaitingForMinReason,
		},
		{
			name: "passthrough unknown",
			pending: "CustomReason",
			wantReason: "CustomReason",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyPendingReason(tc.pending, tc.overused, tc.reclaimable, tc.elastic)
			if got.Reason != tc.wantReason {
				t.Fatalf("reason: got %q want %q", got.Reason, tc.wantReason)
			}
			if got.WriteCond != tc.wantCond {
				t.Fatalf("WriteCond: got %v want %v", got.WriteCond, tc.wantCond)
			}
			if got.SetWaitPhase != tc.wantPhase {
				t.Fatalf("SetWaitPhase: got %v want %v", got.SetWaitPhase, tc.wantPhase)
			}
		})
	}
}
