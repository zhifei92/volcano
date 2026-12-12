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

package gpumodel

import (
	"fmt"

	"sigs.k8s.io/yaml"
)

// Parse decodes and validates a registry definition in YAML.
// Used by unit tests; production uses Builtin() from eaframework maps.
func Parse(data []byte) (*Registry, error) {
	var f File
	if err := yaml.UnmarshalStrict(data, &f); err != nil {
		return nil, fmt.Errorf("parse gpu model table: %w", err)
	}
	return NewRegistry(f)
}

// Current returns the active registry (the eaframework-backed builtin table).
func Current() *Registry {
	return Builtin()
}

// Reset is a no-op retained for test call sites that previously cleared a
// ConfigMap-loaded table. The registry is always the builtin one.
func Reset() {}
