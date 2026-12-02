package host

import (
	"strings"
	"testing"
)

func TestDiagnoseGPULogRuntimeFloor(t *testing.T) {
	const skipped = "reims-vgpu INFO reims_vgpu_vulkan::rt_platform: not a candidate for the rt platform's device: Intel(R) UHD Graphics: the device is below the runtime's floor: it lacks VkPhysicalDeviceFeatures.shaderInt64"
	const noCandidate = "reims-vgpu INFO reims_vgpu_vulkan::device_choice: no candidate was listed"
	const refusal = "reims-vgpu: MTLCreateSystemDefaultDevice: metal2vulkan-runtime refused it (Intel(R) UHD Graphics: the device is below the runtime's floor: it lacks VkPhysicalDeviceFeatures.shaderInt64); refused (rt-refused-no-device), the first of its kind"
	const selected = "reims-vgpu INFO reims_vgpu_vulkan::rt_platform: the rt platform's device: NVIDIA GeForce RTX 4070 Ti (10de:2782), driver NVIDIA 610.88"
	const unrelated = "qemu-system-x86_64.exe: Failed to bind socket: Address already in use"
	const counter = "reims-vgpu: degradation counts: rt-refused-no-device 1"

	tests := []struct {
		name       string
		lines      []string
		wantCode   string
		wantDetail string
	}{
		{
			name:       "no compatible adapter",
			lines:      []string{skipped, noCandidate, refusal, counter},
			wantCode:   "gpu_vulkan_floor",
			wantDetail: refusal,
		},
		{
			name:  "running with a compatible adapter",
			lines: []string{skipped, selected},
		},
		{
			name:  "compatible adapter followed by an unrelated failure",
			lines: []string{skipped, selected, unrelated},
		},
		{
			name:  "older wording for a skipped adapter",
			lines: []string{strings.Replace(skipped, "below the runtime's floor", "below the floor", 1), selected, unrelated},
		},
		{
			name:  "counter alone",
			lines: []string{skipped, counter},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, detail := DiagnoseGPULog(strings.Join(tt.lines, "\n"))
			if code != tt.wantCode || detail != tt.wantDetail {
				t.Fatalf("DiagnoseGPULog = (%q, %q), want (%q, %q)", code, detail, tt.wantCode, tt.wantDetail)
			}
		})
	}
}
