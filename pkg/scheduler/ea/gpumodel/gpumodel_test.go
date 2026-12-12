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
	"strings"
	"testing"

	earesource "coding.jd.com/EasyAlgorithm/eaframework/resource"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ---- reference implementations: the original api functions, built on eaframework ----

func refTaskModel(pod *v1.Pod, req map[v1.ResourceName]float64) uint8 {
	if val, ok := LookupLabel(pod); ok {
		return earesource.GPUModuleToResNum[val]
	}
	return refResourcesModel(req)
}

// refResourcesModel is Resource.GetGPUTypeID. The original iterates a Go map, so
// with several GPU resources the result is random; callers keep a single one.
func refResourcesModel(req map[v1.ResourceName]float64) uint8 {
	for k, v := range req {
		if id, ok := earesource.GPUResNameToID[string(k)]; ok && v > 0 {
			return id
		}
	}
	return earesource.NoGPUResNum
}

func refTaskDevice(pod *v1.Pod, id uint8) string {
	if val, ok := LookupLabel(pod); ok {
		return earesource.GPUModuleToDevice[val]
	}
	return earesource.GPUIDToResName[id]
}

func refRename(pod *v1.Pod, req map[v1.ResourceName]float64) (map[v1.ResourceName]float64, bool) {
	val, ok := LookupLabel(pod)
	if !ok {
		return nil, false
	}
	id, ok := earesource.GPUModuleToResNum[val]
	if !ok || id == earesource.NoGPUResNum {
		return nil, false
	}
	oldName, newName := v1.ResourceName(earesource.GPUModuleToDevice[val]), v1.ResourceName(earesource.GPUIDToResName[id])
	out := map[v1.ResourceName]float64{}
	for k, v := range req {
		out[k] = v
	}
	if v, exist := out[oldName]; exist {
		delete(out, oldName)
		out[newName] = v
	}
	return out, true
}

func refCanonicalAndDevice(req map[v1.ResourceName]float64) (v1.ResourceName, v1.ResourceName, bool) {
	id := refResourcesModel(req)
	if id == earesource.NoGPUResNum {
		return "", "", false
	}
	name := earesource.GPUIDToResName[id]
	typ, ok := earesource.ScalarResourceTypesConvert(name, "")
	if !ok {
		return "", "", false
	}
	orig, ok := earesource.ScalarResourceTypes[typ]
	if !ok {
		return "", "", false
	}
	return v1.ResourceName(orig), v1.ResourceName(name), true
}

func refVendorSet() map[string]struct{} {
	vendors := map[string]struct{}{}
	for _, resName := range earesource.GPUIDToResName {
		parts := strings.Split(resName, "/")
		if len(parts) > 1 && parts[0] != "" {
			vendors[parts[0]] = struct{}{}
		}
	}
	parts := strings.Split(earesource.GPUJdsVRatioResoure, "/")
	if len(parts) > 1 && parts[0] != "" {
		vendors[parts[0]] = struct{}{}
	}
	return vendors
}

// refSingleVendor is the original getSingleVendorResource.
func refSingleVendor(alloc map[v1.ResourceName]float64) (v1.ResourceName, bool) {
	vendors := refVendorSet()
	found := map[string][]v1.ResourceName{}
	for name, value := range alloc {
		parts := strings.Split(string(name), "/")
		if len(parts) > 1 && parts[0] != "" && value != 0 {
			if _, ok := vendors[parts[0]]; ok {
				found[parts[0]] = append(found[parts[0]], name)
			}
		}
	}
	if len(found) != 1 {
		return "", false
	}
	for _, names := range found {
		if len(names) == 1 {
			return names[0], true
		}
		for _, n := range names {
			if n == earesource.GPUJdsVRatioResoure || n == earesource.VGPUCoreResource {
				return n, true
			}
		}
	}
	return "", false
}

func podWithLabel(label string) *v1.Pod {
	return &v1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{LabelKey: label}}}
}

func nodeWithLabel(label string) *v1.Node {
	return &v1.Node{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{LabelKey: label}}}
}

// ---- builtin table vs eaframework ----

func TestBuiltinEquivalentToEaframework(t *testing.T) {
	reg := Builtin()

	// ID <-> model resource name
	if got, want := len(reg.byID), len(earesource.GPUIDToResName); got != want {
		t.Fatalf("model count = %d, want %d (GPUIDToResName)", got, want)
	}
	if got, want := len(reg.byResource), len(earesource.GPUResNameToID); got != want {
		t.Fatalf("resource count = %d, want %d (GPUResNameToID)", got, want)
	}
	for id, name := range earesource.GPUIDToResName {
		if got := reg.ResourceOf(ID(id)); string(got) != name {
			t.Errorf("ResourceOf(%d) = %q, want %q", id, got, name)
		}
	}
	for name, id := range earesource.GPUResNameToID {
		got, ok := reg.ModelByResourceName(v1.ResourceName(name))
		if !ok || uint8(got) != id {
			t.Errorf("ModelByResourceName(%q) = (%d,%v), want (%d,true)", name, got, ok, id)
		}
	}
	if _, ok := reg.ModelByResourceName("example.com/unknown"); ok {
		t.Errorf("unknown resource must not resolve")
	}

	// label <-> id / device
	if got, want := len(reg.byLabel), len(earesource.GPUModuleToResNum); got != want {
		t.Fatalf("label count = %d, want %d (GPUModuleToResNum)", got, want)
	}
	for label, id := range earesource.GPUModuleToResNum {
		m := reg.byLabel[label]
		if m == nil || uint8(m.ID) != id {
			t.Errorf("label %q: model = %+v, want id %d", label, m, id)
			continue
		}
		if string(m.Device) != earesource.GPUModuleToDevice[label] {
			t.Errorf("label %q: device = %q, want %q", label, m.Device, earesource.GPUModuleToDevice[label])
		}
	}
	for label := range earesource.GPUModuleToDevice {
		if _, ok := earesource.GPUModuleToResNum[label]; !ok {
			t.Errorf("eaframework label %q has a device but no id", label)
		}
	}

	// type: ScalarResourceTypesConvert(res, "") including virtual resources
	names := map[string]struct{}{}
	for _, n := range earesource.GPUIDToResName {
		names[n] = struct{}{}
	}
	for _, n := range []string{
		earesource.GPUJdsVCoreResource, earesource.GPUJdsVMemResource, earesource.GPUJdsVRatioResoure,
		earesource.VGPUMemoryResource, "example.com/unknown", "cpu", "",
	} {
		names[n] = struct{}{}
	}
	for n := range names {
		wantT, wantOK := earesource.ScalarResourceTypesConvert(n, "")
		gotT, gotOK := reg.TypeOf(v1.ResourceName(n))
		if gotT != wantT || gotOK != wantOK {
			t.Errorf("TypeOf(%q) = (%q,%v), want (%q,%v)", n, gotT, gotOK, wantT, wantOK)
		}
	}

	// canonical names: ScalarResourceTypes[type]
	for id, name := range earesource.GPUIDToResName {
		typ, _ := earesource.ScalarResourceTypesConvert(name, "")
		wantCanonical, wantOK := earesource.ScalarResourceTypes[typ]
		m := reg.byID[ID(id)]
		if wantOK != (m.Canonical != "") || string(m.Canonical) != wantCanonical {
			t.Errorf("id %d (%s): canonical = %q, want %q (ok=%v)", id, name, m.Canonical, wantCanonical, wantOK)
		}
	}

	// virtual: only vcuda-core, which has no canonical name
	for id := range earesource.GPUIDToResName {
		if got, want := reg.IsVirtual(ID(id)), id == earesource.VGPUResNum; got != want {
			t.Errorf("IsVirtual(%d) = %v, want %v", id, got, want)
		}
	}

	// skip scalar resources == metrics.IsSkipScalarResource
	for _, n := range []string{
		earesource.GPUJdsVCoreResource, earesource.GPUJdsVMemResource, earesource.VGPUMemoryResource,
		earesource.GPUJdsVRatioResoure, earesource.VGPUCoreResource, earesource.GPUP40Resource, "cpu",
	} {
		want := n == earesource.GPUJdsVCoreResource || n == earesource.GPUJdsVMemResource || n == earesource.VGPUMemoryResource
		if got := reg.SkipScalar(v1.ResourceName(n)); got != want {
			t.Errorf("SkipScalar(%q) = %v, want %v", n, got, want)
		}
	}

	// vendors
	want := refVendorSet()
	if len(reg.vendors) != len(want) {
		t.Errorf("vendors = %v, want %v", reg.vendors, want)
	}
	for v := range want {
		if _, ok := reg.vendors[v]; !ok {
			t.Errorf("vendor %q missing", v)
		}
	}
	if len(reg.preferredResources) != 2 ||
		string(reg.preferredResources[0]) != earesource.GPUJdsVRatioResoure ||
		string(reg.preferredResources[1]) != earesource.VGPUCoreResource {
		t.Errorf("preferredResources = %v", reg.preferredResources)
	}
}

func TestTaskSemanticsEquivalentToEaframework(t *testing.T) {
	reg := Builtin()

	labels := []string{"", "unknown", "K40", "k40"} // "" = label present but empty
	for l := range earesource.GPUModuleToResNum {
		labels = append(labels, l)
	}
	for _, label := range labels {
		pod := podWithLabel(label)
		// request something unrelated to the label: a known label never scans resources
		req := map[v1.ResourceName]float64{earesource.GPUV100Resource: 1, "cpu": 1}

		wantID := refTaskModel(pod, req)
		gotID := reg.TaskModel(pod, req)
		if uint8(gotID) != wantID {
			t.Errorf("label %q: TaskModel = %d, want %d", label, gotID, wantID)
		}
		if got, want := string(reg.TaskDevice(pod, gotID)), refTaskDevice(pod, wantID); got != want {
			t.Errorf("label %q: TaskDevice = %q, want %q", label, got, want)
		}

		devReq := map[v1.ResourceName]float64{
			v1.ResourceName(earesource.GPUModuleToDevice[label]): 2, "cpu": 1000,
		}
		wantR, wantOK := refRename(pod, devReq)
		gotR, gotOK := reg.RenameByLabel(pod, devReq)
		if gotOK != wantOK {
			t.Errorf("label %q: RenameByLabel ok = %v, want %v", label, gotOK, wantOK)
			continue
		}
		if wantOK && !equalMap(gotR, wantR) {
			t.Errorf("label %q: RenameByLabel = %v, want %v", label, gotR, wantR)
		}
		if _, has := devReq[v1.ResourceName(earesource.GPUModuleToDevice[label])]; !has && label != "" && label != "unknown" && label != "K40" && label != "k40" {
			t.Errorf("input request must not be modified")
		}
	}

	// no label: scan resources, one GPU resource per pod
	plain := &v1.Pod{}
	for name, id := range earesource.GPUResNameToID {
		req := map[v1.ResourceName]float64{v1.ResourceName(name): 1, "cpu": 4}
		if got := reg.TaskModel(plain, req); uint8(got) != id {
			t.Errorf("TaskModel(%s) = %d, want %d", name, got, id)
		}
		if got, want := string(reg.TaskDevice(plain, ID(id))), earesource.GPUIDToResName[id]; got != want {
			t.Errorf("TaskDevice(%s) = %q, want %q", name, got, want)
		}
		if got := refResourcesModel(req); uint8(got) != id {
			t.Fatalf("reference mismatch for %s", name)
		}
		canonical, model, ok := reg.CanonicalAndModelResource(req)
		wc, wm, wok := refCanonicalAndDevice(req)
		if canonical != wc || model != wm || ok != wok {
			t.Errorf("CanonicalAndModelResource(%s) = (%q,%q,%v), want (%q,%q,%v)", name, canonical, model, ok, wc, wm, wok)
		}
		// zero quantity is not a request
		if got := reg.TaskModel(plain, map[v1.ResourceName]float64{v1.ResourceName(name): 0}); got != None {
			t.Errorf("TaskModel with zero %s = %d, want None", name, got)
		}
		if got := reg.ModelByResources(map[v1.ResourceName]float64{v1.ResourceName(name): 1}); uint8(got) != id {
			t.Errorf("ModelByResources(%s) = %d, want %d", name, got, id)
		}
	}
	if got := reg.TaskModel(plain, nil); got != None {
		t.Errorf("TaskModel(nil req) = %d, want None", got)
	}
	if got := reg.TaskModel(nil, map[v1.ResourceName]float64{"nvidia.com/V100": 1}); got != 4 {
		t.Errorf("TaskModel(nil pod) = %d, want 4", got)
	}
	if c, m, ok := reg.CanonicalAndModelResource(map[v1.ResourceName]float64{"cpu": 1}); ok || c != "" || m != "" {
		t.Errorf("no gpu must return false, got (%q,%q,%v)", c, m, ok)
	}
	// vcuda-core has a model id but no canonical name
	if _, _, ok := reg.CanonicalAndModelResource(map[v1.ResourceName]float64{"tencent.com/vcuda-core": 50}); ok {
		t.Errorf("vcuda-core must not have a canonical name")
	}
}

func TestTaskModelLabelWinsOverResources(t *testing.T) {
	reg := Builtin()
	req := map[v1.ResourceName]float64{"nvidia.com/V100": 1}

	// unknown label: None, resources are NOT scanned
	if got := reg.TaskModel(podWithLabel("nope"), req); got != None {
		t.Errorf("unknown label must give None, got %d", got)
	}
	if got := reg.TaskDevice(podWithLabel("nope"), 4); got != "" {
		t.Errorf("unknown label device = %q, want empty", got)
	}
	// known label wins over resources
	if got := reg.TaskModel(podWithLabel("A100"), req); got != 7 {
		t.Errorf("A100 label = %d, want 7", got)
	}
	// annotation and nodeSelector lookup order: labels, annotations, nodeSelector
	pod := &v1.Pod{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{LabelKey: "H800"}}}
	pod.Spec.NodeSelector = map[string]string{LabelKey: "A10"}
	if l, ok := LookupLabel(pod); !ok || l != "H800" {
		t.Errorf("LookupLabel annotations = (%q,%v)", l, ok)
	}
	pod.Annotations = nil
	if l, ok := LookupLabel(pod); !ok || l != "A10" {
		t.Errorf("LookupLabel nodeSelector = (%q,%v)", l, ok)
	}
	if _, ok := LookupLabel(&v1.Pod{}); ok {
		t.Errorf("LookupLabel without label must be false")
	}
	if _, ok := LookupLabel(nil); ok {
		t.Errorf("LookupLabel(nil) must be false")
	}
}

func TestTaskModelDeterministicWithMultipleGPUResources(t *testing.T) {
	reg := Builtin()
	req := map[v1.ResourceName]float64{
		"nvidia.com/V100": 1, "nvidia.com/A100": 1, "nvidia.com/A10": 1, "huawei.com/HC": 1,
	}
	// sorted by resource name: huawei.com/HC first
	for i := 0; i < 50; i++ {
		if got := reg.ModelByResources(req); got != 20 {
			t.Fatalf("ModelByResources = %d, want 20 (huawei.com/HC)", got)
		}
	}
}

func TestRenameByLabel(t *testing.T) {
	reg := Builtin()
	req := map[v1.ResourceName]float64{"nvidia.com/gpu": 2000, "cpu": 4}

	got, ok := reg.RenameByLabel(podWithLabel("V100"), req)
	if !ok || got["nvidia.com/V100"] != 2000 {
		t.Fatalf("V100 rename = (%v,%v)", got, ok)
	}
	if _, has := got["nvidia.com/gpu"]; has {
		t.Errorf("device resource must be renamed away: %v", got)
	}
	if req["nvidia.com/gpu"] != 2000 || len(req) != 2 {
		t.Errorf("input must not be modified: %v", req)
	}
	// P40: device == resource, a no-op rename that still reports ok
	got, ok = reg.RenameByLabel(podWithLabel("P40"), req)
	if !ok || got["nvidia.com/gpu"] != 2000 {
		t.Errorf("P40 rename = (%v,%v)", got, ok)
	}
	// device not requested: ok with an unchanged copy
	got, ok = reg.RenameByLabel(podWithLabel("V100"), map[v1.ResourceName]float64{"cpu": 1})
	if !ok || len(got) != 1 {
		t.Errorf("no device = (%v,%v)", got, ok)
	}
	// no label / unknown label: not applicable
	if _, ok := reg.RenameByLabel(&v1.Pod{}, req); ok {
		t.Errorf("no label must be false")
	}
	if _, ok := reg.RenameByLabel(podWithLabel("zzz"), req); ok {
		t.Errorf("unknown label must be false")
	}
	if _, ok := reg.RenameByLabel(nil, req); ok {
		t.Errorf("nil pod must be false")
	}
}

func TestNodeSemanticsEquivalentToEaframework(t *testing.T) {
	reg := Builtin()
	labels := []string{"", "unknown"}
	for l := range earesource.GPUModuleToResNum {
		labels = append(labels, l)
	}
	for _, label := range labels {
		node := nodeWithLabel(label)
		alloc := map[v1.ResourceName]float64{earesource.GPUA100Resource: 8}
		wantID := earesource.GPUModuleToResNum[label]
		id := reg.NodeModel(node, alloc)
		if uint8(id) != wantID {
			t.Errorf("label %q: NodeModel = %d, want %d", label, id, wantID)
		}
		if got, want := string(reg.NodeDevice(node, id)), earesource.GPUModuleToDevice[label]; got != want {
			t.Errorf("label %q: NodeDevice = %q, want %q", label, got, want)
		}
	}
	for name, id := range earesource.GPUResNameToID {
		node := &v1.Node{}
		alloc := map[v1.ResourceName]float64{v1.ResourceName(name): 8}
		got := reg.NodeModel(node, alloc)
		if uint8(got) != id {
			t.Errorf("NodeModel(%s) = %d, want %d", name, got, id)
		}
		if gotDev, want := string(reg.NodeDevice(node, got)), earesource.GPUIDToResName[id]; gotDev != want {
			t.Errorf("NodeDevice(%s) = %q, want %q", name, gotDev, want)
		}
	}
	if reg.NodeModel(nil, map[v1.ResourceName]float64{"nvidia.com/V100": 1}) != None || reg.NodeDevice(nil, 4) != "" {
		t.Errorf("nil node must give None / empty")
	}
}

func TestSingleVendorResourceEquivalent(t *testing.T) {
	reg := Builtin()
	cases := []map[v1.ResourceName]float64{
		nil,
		{},
		{"cpu": 4},
		{"nvidia.com/gpu": 8},
		{"nvidia.com/K40": 1},
		{"nvidia.com/gpu": 0},
		{"nvidia.com/gpu": -1},
		{"nvidia.com/gpu": 8, "cpu": 4, "pods": 100},
		{"nvidia.com/gpu": 8, "huawei.com/Ascend910": 8},                 // two vendors
		{"huawei.com/Ascend910": 8, "huawei.com/HC": 8},                  // one vendor, no preferred
		{"vgpu.jdos.io/vcuda-ratio": 400},                                // extra vendor resource
		{"vgpu.jdos.io/vcuda-ratio": 400, "vgpu.jdos.io/vcuda-core": 4},  // one vendor, preferred hit
		{"vgpu.jdos.io/vcuda-ratio": 400, "nvidia.com/gpu": 4},           // vGPU + physical not supported
		{"tencent.com/vcuda-core": 400, "tencent.com/vcuda-memory": 100}, // preferred vcuda-core
		{"example.com/foo": 1},                                           // unknown vendor
		{"nogroup": 1},                                                   // no "/"
		{"nvidia.com/gpu": 0, "huawei.com/Ascend910": 2},                 // zero ignored
	}
	for i, alloc := range cases {
		wantRes, wantOK := refSingleVendor(alloc)
		gotRes, gotOK := reg.SingleVendorResource(alloc)
		if gotRes != wantRes || gotOK != wantOK {
			t.Errorf("case %d %v: got (%q,%v), want (%q,%v)", i, alloc, gotRes, gotOK, wantRes, wantOK)
		}
	}
}

func TestIsVendorResource(t *testing.T) {
	reg := Builtin()
	for name, want := range map[v1.ResourceName]bool{
		"nvidia.com/gpu":           true,
		"huawei.com/Ascend910":     true,
		"cambricon.com/mlu":        true,
		"mthreads.com/gpu":         true,
		"tencent.com/vcuda-memory": true, // vendor of a model resource
		"vgpu.jdos.io/vcuda-ratio": true, // vendorResources
		"example.com/gpu":          false,
		"cpu":                      false,
		"/gpu":                     false,
		"":                         false,
	} {
		if got := reg.IsVendorResource(name); got != want {
			t.Errorf("IsVendorResource(%q) = %v, want %v", name, got, want)
		}
	}
}

func equalMap(a, b map[v1.ResourceName]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// ---- validation / loading ----

func TestParseValidate(t *testing.T) {
	good := `
models:
- {id: 1, label: X, type: x, resource: a.com/X, device: a.com/gpu}
- {id: 2, label: "", type: y, resource: a.com/Y}
virtualResources:
- {resource: v.com/v, type: vt}
`
	reg, err := Parse([]byte(good))
	if err != nil {
		t.Fatalf("Parse good: %v", err)
	}
	if m := reg.byID[2]; m == nil || m.Canonical != "a.com/Y" {
		t.Errorf("canonical must default to resource: %+v", m)
	}
	if typ, ok := reg.TypeOf("v.com/v"); !ok || typ != "vt" {
		t.Errorf("virtual resource type = (%q,%v)", typ, ok)
	}

	bad := map[string]string{
		"id zero":           `models: [{id: 0, type: x, resource: a.com/X}]`,
		"id too large":      `models: [{id: 256, type: x, resource: a.com/X}]`,
		"dup id":            `models: [{id: 1, type: x, resource: a.com/X}, {id: 1, type: y, resource: a.com/Y}]`,
		"dup label":         `models: [{id: 1, label: L, type: x, resource: a.com/X, device: d}, {id: 2, label: L, type: y, resource: a.com/Y, device: d}]`,
		"dup resource":      `models: [{id: 1, type: x, resource: a.com/X}, {id: 2, type: y, resource: a.com/X}]`,
		"dup type":          `models: [{id: 1, type: x, resource: a.com/X}, {id: 2, type: x, resource: a.com/Y}]`,
		"label no device":   `models: [{id: 1, label: L, type: x, resource: a.com/X}]`,
		"empty resource":    `models: [{id: 1, type: x}]`,
		"empty type":        `models: [{id: 1, resource: a.com/X}]`,
		"virtual dup":       `{models: [{id: 1, type: x, resource: a.com/X}], virtualResources: [{resource: a.com/X, type: z}]}`,
		"unknown field":     `models: [{id: 1, type: x, resource: a.com/X, bogus: 1}]`,
		"malformed yaml":    `models: [`,
		"virtual dup type":  `{models: [{id: 1, type: x, resource: a.com/X}], virtualResources: [{resource: a.com/Z, type: x}]}`,
		"virtual empty res": `{models: [{id: 1, type: x, resource: a.com/X}], virtualResources: [{type: z}]}`,
	}
	for name, doc := range bad {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestCurrentIsBuiltin(t *testing.T) {
	if Current() != Builtin() {
		t.Errorf("Current must be the eaframework-backed builtin table")
	}
	Reset() // no-op; kept for call-site compatibility
	if Current() != Builtin() {
		t.Errorf("Reset must not change Current")
	}
}
