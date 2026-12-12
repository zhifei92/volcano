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
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"volcano.sh/volcano/pkg/scheduler/ea/profile"
	"volcano.sh/volcano/pkg/scheduler/metrics"
)

var (
	jobsGauge = promauto.NewGauge(prometheus.GaugeOpts{
		Subsystem: metrics.VolcanoSubSystemName,
		Name:      "eaprofile_jobs",
		Help:      "Number of jobs in the eaprofile session table",
	})
	translatedTasks = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Subsystem: metrics.VolcanoSubSystemName,
		Name:      "eaprofile_translated_tasks",
		Help:      "Number of tasks translated by eaprofile",
	}, []string{"kind"})
	preemptGateRejected = promauto.NewCounter(prometheus.CounterOpts{
		Subsystem: metrics.VolcanoSubSystemName,
		Name:      "eaprofile_preempt_gate_rejected_total",
		Help:      "Times eaprofile preemptor gate rejected a job",
	})
	invalidAnnotations = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Subsystem: metrics.VolcanoSubSystemName,
		Name:      "eaprofile_invalid_annotations",
		Help:      "Invalid annotations seen while building the profile table",
	}, []string{"key"})
	configViolation = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Subsystem: metrics.VolcanoSubSystemName,
		Name:      "eaprofile_config_violation",
		Help:      "eaprofile config self-check violation (1 = violated)",
	}, []string{"rule"})
)

func reportBuildStats(stats profile.BuildStats) {
	jobsGauge.Set(float64(stats.Jobs))
	invalidAnnotations.Reset()
	for k, n := range stats.InvalidKeys {
		invalidAnnotations.WithLabelValues(k).Set(float64(n))
	}
}

func updateTranslatedGauge(schGated, preemptable int) {
	translatedTasks.WithLabelValues("schgated").Set(float64(schGated))
	translatedTasks.WithLabelValues("preemptable").Set(float64(preemptable))
}

func incPreemptGateRejected() {
	preemptGateRejected.Inc()
}

func updateConfigViolation(v *violations) {
	for _, rule := range []string{ruleSelfHooksDisabled, ruleVictimAfterSelf, ruleMustBeforeReaders} {
		val := 0.0
		if v.Has(rule) {
			val = 1
		}
		configViolation.WithLabelValues(rule).Set(val)
	}
}
